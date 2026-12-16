package primarysources

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/articles"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/arxiv"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/providerbudget"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/publication"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/reading"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/readinglanguage"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/sources"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/translation"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/translationstorage"
	"github.com/jackc/pgx/v5/pgxpool"
)

const englishPaperAbstract = "We propose a method for the detection of anomalies in the logs of distributed systems. The approach is evaluated on three datasets and it outperforms the baselines that are used in practice."

func paperLanguageFixture(t *testing.T, legacy bool, abstracts ...string) (*pgxpool.Pool, context.Context, int64) {
	t.Helper()
	pool, ctx := isolated(t)
	now := time.Now().UTC().Truncate(time.Second)
	abstract := englishPaperAbstract
	wantLanguage := "en"
	if len(abstracts) > 0 {
		abstract = abstracts[0]
		wantLanguage = "und"
	}
	body := fmt.Sprintf(`<feed xmlns="http://www.w3.org/2005/Atom" xmlns:arxiv="http://arxiv.org/schemas/atom"><updated>%s</updated>
	<entry><id>oai:arXiv.org:2612.00001v1</id><title>Synthetic language research</title><summary>%s</summary>
	<category term="cs.SE"/><arxiv:announce_type>new</arxiv:announce_type><link rel="alternate" href="https://arxiv.org/abs/2612.00001"/></entry></feed>`, now.Format(time.RFC3339), abstract)
	batch, err := arxiv.Parse([]byte(body), now)
	if err != nil || len(batch.Items) != 1 || batch.Items[0].Language != wantLanguage {
		t.Fatalf("parse: %+v %v", batch, err)
	}
	if legacy {
		batch.Items[0].Language = "und"
	}
	round := Papers{Pool: pool, Publish: publication.NewProduction(pool).PublishPrimary, Fetch: func(context.Context) (arxiv.Batch, error) { return batch, nil }}
	if result, err := round.Run(ctx); err != nil || result.Published != 1 {
		t.Fatalf("publish: %+v %v", result, err)
	}
	var id int64
	if err := pool.QueryRow(ctx, `SELECT id FROM articles`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return pool, ctx, id
}

func TestDetectedPaperQueuesAndReadsSyntheticTranslation(t *testing.T) {
	pool, ctx, id := paperLanguageFixture(t, false)
	store := translationstorage.New(pool)
	reader := reading.Service{Load: (articles.Store{Pool: pool}).ReadPublished, Admit: sources.ReadingPermissions, LookupTranslation: store.Lookup}
	doc, err := reader.Read(ctx, id, "pt-BR", "")
	if err != nil || doc.Status != readinglanguage.Queued || doc.OriginalLanguage != "en" || doc.Scope != readinglanguage.TitleSummary {
		t.Fatalf("queued reader: %+v %v", doc, err)
	}
	generator := &paperGenerator{}
	if result, err := store.RunOfflinePass(ctx, generator, translationstorage.QueuePosition{}, 2); err != nil || result.Claimed != 2 || generator.calls != 2 {
		t.Fatalf("execute: %+v %v calls=%d", result, err, generator.calls)
	}
	doc, err = reader.Read(ctx, id, "pt-BR", "")
	if err != nil || doc.Status != readinglanguage.Translated || doc.Content == nil || doc.Content.Title != "Título sintético" || doc.TranslationKind != readinglanguage.Machine || doc.Research != nil {
		t.Fatalf("translated: %+v %v", doc, err)
	}
	doc, err = reader.Read(ctx, id, "pt-BR", "original")
	if err != nil || doc.Content == nil || doc.Content.Summary != englishPaperAbstract {
		t.Fatalf("original lost: %+v %v", doc, err)
	}
}

type paperGenerator struct{ calls int }

func (g *paperGenerator) GenerateClaimed(_ context.Context, r translation.Request, _ func(context.Context, providerbudget.Reservation) error) (translation.Generated, error) {
	g.calls++
	id, err := r.InputID()
	if err != nil {
		return translation.Generated{}, err
	}
	data, _ := json.Marshal(map[string]string{"contract_version": translation.Version, "input_id": id, "target_language": string(r.Key.Target), "title": "Título sintético", "summary": "Resumo sintético para teste, sem chamada externa."})
	return translation.Generated{Body: io.NopCloser(bytes.NewReader(data)), Provenance: translation.Provenance{Provider: "synthetic", Model: "synthetic", PromptVersion: "synthetic"}}, nil
}

func TestLegacyPaperLanguageRepairIsAtomicAndIdempotent(t *testing.T) {
	pool, ctx, id := paperLanguageFixture(t, true)
	store := publication.NewProduction(pool)
	var originalHash []byte
	if err := pool.QueryRow(ctx, `SELECT content_hash FROM articles WHERE id=$1`, id).Scan(&originalHash); err != nil {
		t.Fatal(err)
	}
	preview, err := store.RepairPaperLanguage(ctx, id, false)
	if err != nil || preview.Language != "en" || preview.Changed || preview.Version != 1 {
		t.Fatalf("preview: %+v %v", preview, err)
	}
	var jobs int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM translation_jobs`).Scan(&jobs); err != nil || jobs != 0 {
		t.Fatal("preview wrote jobs", jobs, err)
	}
	var wg sync.WaitGroup
	results := make(chan articles.PaperLanguageRepair, 2)
	errors := make(chan error, 2)
	for range 2 {
		wg.Go(func() { result, err := store.RepairPaperLanguage(ctx, id, true); results <- result; errors <- err })
	}
	wg.Wait()
	close(results)
	close(errors)
	for err := range errors {
		if err != nil {
			t.Fatal(err)
		}
	}
	changes := 0
	for result := range results {
		if result.Changed {
			changes++
		}
	}
	if changes != 1 {
		t.Fatalf("concurrent changes=%d", changes)
	}
	var language, evidence, status, summary string
	var version, events, bindings int
	if err := pool.QueryRow(ctx, `SELECT original_language,language_evidence,publication_status,summary,content_version FROM articles WHERE id=$1`, id).Scan(&language, &evidence, &status, &summary, &version); err != nil || language != "en" || evidence != "arxiv_function_words_v1" || status != "published" || summary != englishPaperAbstract || version != 2 {
		t.Fatalf("repair state %s %s %s %d %v", language, evidence, status, version, err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM translation_jobs`).Scan(&jobs); err != nil || jobs != 2 {
		t.Fatal("missing locale jobs", jobs, err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM publication_events WHERE article_id=$1 AND kind='content_changed' AND from_hash=$2 AND from_version=1 AND to_version=2`, id, originalHash).Scan(&events); err != nil || events != 1 {
		t.Fatal("history missing", events, err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM articles a JOIN paper_metadata m ON m.article_id=a.id AND m.content_version=a.content_version AND m.content_hash=a.content_hash JOIN article_discovery d ON d.article_id=a.id AND d.content_version=a.content_version AND d.content_hash=a.content_hash WHERE a.id=$1`, id).Scan(&bindings); err != nil || bindings != 1 {
		t.Fatal("stale bindings", bindings, err)
	}
	var allowance int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM publication_events WHERE reason='primary_source' AND action_key LIKE 'primary:%'`).Scan(&allowance); err != nil || allowance != 1 {
		t.Fatal("correction consumed a new-paper slot", allowance, err)
	}
	// Reapplying the correction must not create another version or new jobs.
	if result, err := store.RepairPaperLanguage(ctx, id, true); err != nil || result.Changed {
		t.Fatal(result, err)
	}
	articleStore := articles.Store{Pool: pool}
	stored, err := articleStore.ReadPublished(ctx, id)
	if err != nil || stored.Research == nil {
		t.Fatal(stored, err)
	}
	item := stored.Candidate
	item.ExternalID = item.Research.ID
	if counts, err := articleStore.Save(ctx, "arxiv", []articles.Candidate{item}, time.Now().UTC(), 0, 0); err != nil || counts.Unchanged != 1 || counts.Updated != 0 || counts.Rejected != 0 {
		t.Fatal("same announcement changed repaired snapshot", counts, err)
	}
}

func TestPaperLanguageRepairRollsBackWhenQueueFails(t *testing.T) {
	pool, ctx, id := paperLanguageFixture(t, true)
	_, err := pool.Exec(ctx, `CREATE FUNCTION fail_paper_queue() RETURNS trigger LANGUAGE plpgsql AS $$BEGIN RAISE EXCEPTION 'synthetic queue failure'; END$$;
	CREATE TRIGGER fail_queue BEFORE INSERT ON translation_jobs FOR EACH ROW EXECUTE FUNCTION fail_paper_queue()`)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := publication.NewProduction(pool).RepairPaperLanguage(ctx, id, true); err == nil {
		t.Fatal("queue failure accepted")
	}
	var language, status string
	var version, events, jobs int
	if err := pool.QueryRow(ctx, `SELECT original_language,publication_status,content_version FROM articles WHERE id=$1`, id).Scan(&language, &status, &version); err != nil || language != "und" || status != "published" || version != 1 {
		t.Fatal(language, status, version, err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM publication_events`).Scan(&events); err != nil || events != 1 {
		t.Fatal("partial events", events, err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM translations`).Scan(&jobs); err != nil || jobs != 0 {
		t.Fatal("partial intents", jobs, err)
	}
}

func TestPaperLanguageRepairPreservesWithdrawnAndRejectsCorruption(t *testing.T) {
	pool, ctx, id := paperLanguageFixture(t, true)
	if _, err := pool.Exec(ctx, `UPDATE articles SET publication_status='withdrawn',withheld_reason='withdrawn' WHERE id=$1`, id); err != nil {
		t.Fatal(err)
	}
	if result, err := publication.NewProduction(pool).RepairPaperLanguage(ctx, id, true); err != nil || result.Changed {
		t.Fatal(result, err)
	}
	// Corruption beyond the short excerpt must be rejected before any mutation.
	if _, err := pool.Exec(ctx, `UPDATE articles SET publication_status='published',withheld_reason='primary_source' WHERE id=$1;`, id); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE paper_metadata SET metadata=jsonb_set(metadata,'{abstract}',to_jsonb($2::text)) WHERE article_id=$1`, id, englishPaperAbstract+strings.Repeat("x", 1001)); err != nil {
		t.Fatal(err)
	}
	if _, err := publication.NewProduction(pool).RepairPaperLanguage(ctx, id, true); err == nil {
		t.Fatal("mismatched stored abstract accepted")
	}
}

func TestAmbiguousPapersStayPublishedWithoutTranslationJobs(t *testing.T) {
	pool, ctx, id := paperLanguageFixture(t, false, "LLM agents, RAG, GPU kernels: benchmarks.")
	result, err := publication.NewProduction(pool).RepairPaperLanguage(ctx, id, true)
	if err != nil || result.Language != "und" || result.Changed {
		t.Fatal(result, err)
	}
	var language, status string
	var version, jobs int
	if err := pool.QueryRow(ctx, `SELECT original_language,publication_status,content_version FROM articles WHERE id=$1`, id).Scan(&language, &status, &version); err != nil || language != "und" || status != "published" || version != 1 {
		t.Fatal(language, status, version, err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM translation_jobs`).Scan(&jobs); err != nil || jobs != 0 {
		t.Fatal(jobs, err)
	}
}

func TestPaperLanguageRepairPreservesContextCausesWhileWaitingForCollection(t *testing.T) {
	for _, parentCancel := range []bool{true, false} {
		name := "transaction deadline"
		if parentCancel {
			name = "parent cancellation"
		}
		t.Run(name, func(t *testing.T) {
			pool, ctx, id := paperLanguageFixture(t, true)
			blocker, err := pool.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer blocker.Rollback(context.Background())
			if _, err := blocker.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('collection:arxiv',0))`); err != nil {
				t.Fatal(err)
			}
			callCtx, cancel := context.WithCancel(ctx)
			defer cancel()
			done := make(chan error, 1)
			go func() { _, err := publication.NewProduction(pool).RepairPaperLanguage(callCtx, id, true); done <- err }()
			if parentCancel {
				// Cancel only after the repair is actually blocked on the advisory
				// lock, rather than accidentally exercising BeginTx cancellation.
				deadline := time.After(3 * time.Second)
				ticker := time.NewTicker(10 * time.Millisecond)
				defer ticker.Stop()
			wait:
				for {
					var waiting bool
					if err := pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM pg_locks WHERE locktype='advisory' AND NOT granted)`).Scan(&waiting); err != nil {
						t.Fatal(err)
					}
					if waiting {
						break wait
					}
					select {
					case <-deadline:
						t.Fatal("repair never waited on the collection lock")
					case <-ticker.C:
					}
				}
				cancel()
			}
			want := context.DeadlineExceeded
			if parentCancel {
				want = context.Canceled
			}
			select {
			case err := <-done:
				if !errors.Is(err, want) {
					t.Fatalf("lost context cause: got %v want %v", err, want)
				}
			case <-time.After(7 * time.Second):
				t.Fatal("repair did not honor its deadline")
			}
			var version, jobs int
			if err := pool.QueryRow(ctx, `SELECT content_version FROM articles WHERE id=$1`, id).Scan(&version); err != nil || version != 1 {
				t.Fatal("canceled repair revised the article", version, err)
			}
			if err := pool.QueryRow(ctx, `SELECT count(*) FROM translation_jobs`).Scan(&jobs); err != nil || jobs != 0 {
				t.Fatal("canceled repair created jobs", jobs, err)
			}
		})
	}
}

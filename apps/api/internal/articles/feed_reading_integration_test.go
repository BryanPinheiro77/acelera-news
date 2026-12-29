package articles_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/articles"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/platform/database"
	rl "github.com/BryanPinheiro77/acelera-news/apps/api/internal/readinglanguage"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/sources"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestLocalizedFeedPostgres(t *testing.T) {
	pool := isolatedDatabase(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := database.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	store := articles.Store{Pool: pool}
	source, _ := sources.Find("infoq")
	if err := store.AdmitSource(ctx, source); err != nil {
		t.Fatal(err)
	}
	fixture := articles.Candidate{ExternalID: "synthetic-localized-feed", URL: "https://www.infoq.com/news/synthetic-localized-feed/",
		Title: "Synthetic original title", Summary: "Synthetic original summary", Language: "en"}
	save := func(at time.Time) {
		t.Helper()
		if _, err := store.Save(ctx, source.ID, []articles.Candidate{fixture}, at, 0, 0); err != nil {
			t.Fatal(err)
		}
	}
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	const publish = `UPDATE articles SET publication_status='published',display_summary=COALESCE(display_summary,summary),evidence_status='passed',withheld_reason=''`
	now := time.Now().UTC()
	save(now)
	exec(publish)
	permissions := rl.Permissions{ReadOriginal: true, Translate: true}
	admit := func(id, scope string, readingScope rl.Scope) rl.Permissions {
		if id != source.ID || scope != "metadata_and_summary" || readingScope != rl.TitleSummary {
			t.Fatal("admission received unexpected source or scope")
		}
		return permissions
	}
	read := func(locale rl.Locale, want rl.ReadingStatus) articles.Article {
		t.Helper()
		items, err := articles.LocalizedFeedWithFixtureAdmission(store, ctx, 20, articles.Position{}, articles.Filter{}, locale, admit)
		if err != nil || len(items) != 1 || items[0].Reading == nil || items[0].Reading.Status != want {
			t.Fatalf("locale %s: expected %s, got %+v (%v)", locale, want, items, err)
		}
		item := items[0]
		if item.Title != fixture.Title || item.Summary != fixture.Summary || item.URL != fixture.URL ||
			(want != rl.Translated && (item.Reading.Content != nil || item.Reading.TranslationKind != "" || item.Reading.DisplayLanguage != "en")) {
			t.Fatalf("wrong original or fallback projection: %+v", item)
		}
		return item
	}
	id := read("pt-BR", rl.Unavailable).ID
	read("en", rl.Original)
	exec(`INSERT INTO translations (article_id, content_version, content_hash, original_language, content_scope, target_language)
		SELECT id,content_version,content_hash,original_language,'title_summary',target
		FROM articles CROSS JOIN (VALUES ('pt-BR'),('es')) AS targets(target)`)
	exec(`INSERT INTO translation_jobs (translation_id) SELECT id FROM translations WHERE target_language='pt-BR'`)
	read("pt-BR", rl.Queued)
	permissions.Translate = false
	read("pt-BR", rl.Unavailable)
	permissions.Translate = true
	exec(`INSERT INTO translation_job_leases(translation_id,owner_token,expires_at)
		SELECT id,repeat('A',26),clock_timestamp()+interval '1 minute' FROM translations WHERE target_language='pt-BR'`)
	read("pt-BR", rl.Queued)
	exec(`INSERT INTO translation_attempts (translation_id,request_id) SELECT id,'fixture-' || target_language FROM translations`)
	exec(`UPDATE translations t SET current_attempt_id=a.id FROM translation_attempts a WHERE a.translation_id=t.id`)
	read("pt-BR", rl.Pending)
	exec(`UPDATE translation_job_leases SET expires_at=clock_timestamp()-interval '1 second'`)
	read("pt-BR", rl.Unavailable)
	// Portuguese runs longer than English: a translated summary may exceed the
	// 1,000-character original excerpt, up to translation.MaxTranslatedSummaryRunes.
	longSummary := strings.Repeat("Resumo sintético mais longo. ", 41)
	exec(`INSERT INTO translation_results (attempt_id,outcome,reason,translation_kind,title,summary,provider,model,prompt_version)
		SELECT id,'ready','translation_completed','machine','Título sintético','` + longSummary + `','fixture','fixture','fixture'
		FROM translation_attempts WHERE request_id='fixture-pt-BR'`)
	exec(`INSERT INTO translation_results (attempt_id,outcome,reason)
		SELECT id,'failed','provider_failure' FROM translation_attempts WHERE request_id='fixture-es'`)
	if got := read("pt-BR", rl.Translated).Reading; got.Content == nil || got.Content.Title != "Título sintético" ||
		got.Content.Summary != longSummary || got.DisplayLanguage != "pt-BR" || got.TranslationKind != rl.Machine {
		t.Fatalf("wrong translation: %+v", got)
	}
	read("es", rl.Failed)
	real, err := store.LocalizedFeed(ctx, 20, articles.Position{}, articles.Filter{}, "pt-BR")
	// ADR 0044: real admission now allows translated title and summary.
	if err != nil || len(real) != 1 || real[0].Reading == nil || real[0].Reading.Status != rl.Translated ||
		real[0].Reading.Content == nil || real[0].Reading.Content.Title != "Título sintético" {
		t.Fatalf("real admission did not serve the ready translation: %+v %v", real, err)
	}
	permissions.ReadOriginal = false
	if items, err := articles.LocalizedFeedWithFixtureAdmission(store, ctx, 20, articles.Position{}, articles.Filter{}, "pt-BR", admit); err == nil || items != nil {
		t.Fatalf("denied original returned feed data: %+v %v", items, err)
	}
	permissions.ReadOriginal = true
	fixture.Title = "Synthetic corrected title"
	save(now.Add(time.Second))
	exec(publish)
	if got := read("pt-BR", rl.Unavailable).ID; got != id {
		t.Fatalf("correction changed article identity: %d", got)
	}
	second := fixture
	second.ExternalID += "-second"
	second.URL += "second/"
	if _, err := store.Save(ctx, source.ID, []articles.Candidate{second}, now.Add(2*time.Second), 0, 0); err != nil {
		t.Fatal(err)
	}
	exec(publish)
	config := pool.Config()
	var reads int
	config.ConnConfig.Tracer = feedQueryTrace(func(sql string) {
		if !strings.HasPrefix(sql, "SELECT ") && !strings.HasPrefix(sql, "WITH ") {
			return
		}
		reads++
		if reads == 2 {
			// Withdraw between the article query and its translation query.
			exec(`UPDATE articles SET publication_status='withheld',withheld_reason='fixture-withdrawal'`)
		}
	})
	instrumented, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatal(err)
	}
	defer instrumented.Close()
	window, err := (articles.Store{Pool: instrumented}).LocalizedFeed(ctx, 20, articles.Position{}, articles.Filter{}, "pt-BR")
	if err != nil || reads != 2 || len(window) != 2 || window[1].ID != id || window[0].ID <= id {
		t.Fatalf("feed snapshot or query count changed: %+v, %d reads (%v)", window, reads, err)
	}
	if items, err := store.LocalizedFeed(ctx, 20, articles.Position{}, articles.Filter{}, "pt-BR"); err != nil || len(items) != 0 {
		t.Fatalf("withheld translation leaked: %+v %v", items, err)
	}
	var keys, attempts, results int
	err = pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM translations),(SELECT count(*) FROM translation_attempts),
		(SELECT count(*) FROM translation_results)`).Scan(&keys, &attempts, &results)
	if err != nil || keys != 2 || attempts != 2 || results != 2 {
		t.Fatalf("translation history changed: %d keys, %d attempts, %d results (%v)", keys, attempts, results, err)
	}
}

type feedQueryTrace func(string)

func (record feedQueryTrace) TraceQueryStart(ctx context.Context, _ *pgx.Conn, event pgx.TraceQueryStartData) context.Context {
	record(event.SQL)
	return ctx
}

func (feedQueryTrace) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

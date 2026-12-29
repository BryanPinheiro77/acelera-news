package primarysources

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/articles"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/publication"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/sbc"
)

// ADR 0052: SBC papers are stored as peer-reviewed papers with their event's
// topics, published up to the daily cap in turn across events and only
// within the window; an unavailable event does not stop the others.
func TestProceedingsPublishBalancedRecentPapers(t *testing.T) {
	pool, ctx := isolated(t)
	now := time.Now().UTC().Truncate(time.Second)
	papers := func(event string, n int, published time.Time) []articles.Candidate {
		var items []articles.Candidate
		for i := range n {
			number := fmt.Sprint(1000 + i)
			date := published.AddDate(0, 0, -i)
			items = append(items, articles.Candidate{ExternalID: "article/" + number,
				URL:   "https://sol.sbc.org.br/index.php/" + event + "/article/view/" + number,
				Title: "Artigo sintético " + event + " " + number, Summary: "Resumo sintético.", Author: "Autora Fictícia",
				Language: "pt-BR", Published: &date})
		}
		return items
	}
	harvest := map[string][]articles.Candidate{
		"sbc-sbseg":  papers("sbseg", 30, now.AddDate(0, 0, -2)),
		"sbc-bracis": append(papers("bracis", 3, now.AddDate(0, 0, -1)), papers("bracis", 1, now.Add(-ProceedingsWindow-48*time.Hour))[0]),
	}
	harvest["sbc-bracis"][3].ExternalID, harvest["sbc-bracis"][3].URL = "article/9", "https://sol.sbc.org.br/index.php/bracis/article/view/9"
	round := Proceedings{Pool: pool, Events: []string{"sbc-sbseg", "sbc-bracis", "sbc-eniac"}, Publish: publication.NewProduction(pool).PublishPrimary,
		Fetch: func(_ context.Context, id string, since time.Time) (sbc.Batch, error) {
			if since.After(now.Add(-ProceedingsWindow + time.Minute)) {
				t.Errorf("harvest window starts at %s", since)
			}
			if id == "sbc-eniac" {
				return sbc.Batch{}, errors.New("synthetic outage")
			}
			return sbc.Batch{Items: harvest[id], FetchedAt: now}, nil
		}}
	result, err := round.Run(ctx)
	if err == nil || result.Collected != 34 || result.Published != DailyProceedingsLimit {
		t.Fatalf("%+v %v", result, err)
	}
	counts := map[string]int{}
	rows, err := pool.Query(ctx, `SELECT a.source_id FROM articles a JOIN article_discovery d ON d.article_id=a.id
		WHERE a.publication_status='published' AND a.withheld_reason='primary_source' AND d.content_type='paper'
		AND a.language_evidence='record_metadata'`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var source string
		_ = rows.Scan(&source)
		counts[source]++
	}
	rows.Close()
	if counts["sbc-bracis"] != 3 || counts["sbc-sbseg"] != DailyProceedingsLimit-3 {
		t.Fatalf("unbalanced or misclassified: %v", counts)
	}
	var old, topics string
	if err := pool.QueryRow(ctx, `SELECT publication_status FROM articles WHERE source_entry_id='article/9'`).Scan(&old); err != nil || old != "withheld" {
		t.Fatalf("paper before the window: %s %v", old, err)
	}
	if err := pool.QueryRow(ctx, `SELECT array_to_string(d.topics, ',') FROM article_discovery d JOIN articles a ON a.id=d.article_id
		WHERE a.source_id='sbc-sbseg' LIMIT 1`).Scan(&topics); err != nil || topics != "security" {
		t.Fatalf("event topics: %q %v", topics, err)
	}
	var failures int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM collection_runs WHERE source_id='sbc-eniac' AND status='failed'`).Scan(&failures); err != nil || failures != 1 {
		t.Fatalf("outage not recorded: %d %v", failures, err)
	}
	// Portuguese papers are queued for translation into English and Spanish.
	var queued int
	if err := pool.QueryRow(ctx, `SELECT count(DISTINCT t.article_id) FROM translations t JOIN articles a ON a.id=t.article_id
		WHERE a.source_id LIKE 'sbc-%' AND t.target_language='en'`).Scan(&queued); err != nil || queued != DailyProceedingsLimit {
		t.Fatalf("translation intents: %d %v", queued, err)
	}
	// The public listing marks them peer-reviewed; arXiv papers stay unmarked.
	listed, err := articles.Store{Pool: pool}.ListPublished(ctx, 50, 0)
	if err != nil || len(listed) != DailyProceedingsLimit || !listed[0].PeerReviewed {
		t.Fatalf("listing: %d %v", len(listed), err)
	}
	again, err := round.Run(ctx)
	if again.Published != 0 || again.Collected != 0 {
		t.Fatalf("second pass exceeded the cap or stored unchanged papers: %+v %v", again, err)
	}
}

// A failed candidate read is an error, and nothing is published from a
// partial list.
func TestProceedingsReportUnreadableCandidates(t *testing.T) {
	pool, ctx := isolated(t)
	published := 0
	date := time.Now().UTC().AddDate(0, 0, -3)
	paper := articles.Candidate{ExternalID: "article/1", URL: "https://sol.sbc.org.br/index.php/sbbd/article/view/1",
		Title: "Artigo sintético", Summary: "Resumo sintético.", Language: "pt-BR", Published: &date}
	round := Proceedings{Pool: pool, Events: []string{"sbc-sbbd", "sbc-sbes"},
		Publish: func(context.Context, int64, int, []byte) (publication.Result, error) {
			published++
			return publication.Result{}, nil
		},
		Fetch: func(ctx context.Context, id string, _ time.Time) (sbc.Batch, error) {
			if id == "sbc-sbbd" {
				return sbc.Batch{Items: []articles.Candidate{paper}, FetchedAt: time.Now()}, nil
			}
			// After the first event is stored, reading a candidate's date
			// fails while the rows stream, which pgx reports only in rows.Err.
			if _, err := pool.Exec(ctx, `ALTER TABLE articles RENAME TO articles_data;
				CREATE VIEW articles AS SELECT id,content_version,content_hash,source_id,publication_status,evidence_status,
				published_at + make_interval(secs => 1/(id-id)) AS published_at FROM articles_data`); err != nil {
				t.Fatal(err)
			}
			return sbc.Batch{FetchedAt: time.Now()}, nil
		}}
	if _, err := round.Run(ctx); err == nil || published != 0 {
		t.Fatalf("unreadable candidates: %v, %d published", err, published)
	}
}

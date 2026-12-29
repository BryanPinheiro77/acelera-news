//go:build discoverybrowser

package articles_test

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/articlebody"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/articles"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/platform/database"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/platform/httpapi"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/reading"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/sources"
)

// Explicitly opted-in browser fixture, excluded from ordinary tests and application builds.
func TestDiscoveryBrowserFixture(t *testing.T) {
	if os.Getenv("ACELERA_E2E") == "1" {
		dsn := os.Getenv("TEST_DATABASE_URL")
		cfg, err := pgx.ParseConfig(dsn)
		if dsn == "" || err != nil || cfg.Host != "127.0.0.1" || cfg.Database != "acelera_ci" || cfg.TLSConfig != nil || len(cfg.Fallbacks) != 0 {
			t.Fatal("E2E requires a disposable loopback PostgreSQL database named acelera_ci with sslmode=disable")
		}
	}
	pool := isolatedDatabase(t)
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	if err := database.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	store := articles.Store{Pool: pool}
	source, err := sources.Find("infoq")
	if err != nil {
		t.Fatal("missing fixture source policy")
	}
	if err := store.AdmitSource(ctx, source); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE sources SET name='Fictional publisher — UI fixture'`); err != nil {
		t.Fatal(err)
	}
	var sequence atomic.Int64
	add := func(kind articles.ContentType, topics []articles.Topic, published bool) error {
		n := sequence.Add(1)
		item := articles.Candidate{ExternalID: fmt.Sprintf("ui-fixture-%d", n), URL: fmt.Sprintf("https://www.infoq.com/news/synthetic-ui-fixture-%d/", n), Title: fmt.Sprintf("Synthetic publication %02d — technology, research and software", n), Summary: "Fictional publication for local discovery tests. This is not a real news report or paper. The summary checks readable cards, source attribution and topic navigation.", Language: "en"}
		if _, err := store.Save(ctx, source.ID, []articles.Candidate{item}, time.Now(), 0, 0); err != nil {
			return err
		}
		var id int64
		var version int
		var hash []byte
		if err := pool.QueryRow(ctx, `SELECT id,content_version,content_hash FROM articles WHERE source_entry_id=$1`, item.ExternalID).Scan(&id, &version, &hash); err != nil {
			return err
		}
		if err := store.SetClassification(ctx, id, version, hash, articles.Classification{Type: kind, Topics: topics}); err != nil {
			return err
		}
		if !published {
			return nil
		}
		// The first story is published credited to its outlet only (ADR 0057).
		reason := map[bool]string{true: "source_attributed", false: ""}[n == 1]
		_, err := pool.Exec(ctx, `UPDATE articles SET evidence_status='passed',publication_status='published',display_summary=COALESCE(display_summary,summary),withheld_reason=$2 WHERE id=$1`, id, reason)
		return err
	}
	topics := []articles.Topic{articles.TopicAI, articles.TopicSecurity, articles.TopicDevelopment, articles.TopicScience, articles.TopicOpenSource, articles.TopicWeb}
	for i := 0; i < 42; i++ {
		kind := articles.ContentNews
		labels := []articles.Topic{topics[i%len(topics)]}
		if i%3 == 1 {
			kind = articles.ContentPaper
		}
		if i%3 == 2 {
			kind = articles.ContentSecurityAdvisory
			labels = []articles.Topic{articles.TopicSecurity}
		}
		if err := add(kind, labels, true); err != nil {
			t.Fatal(err)
		}
	}
	if err := add(articles.ContentNews, []articles.Topic{articles.TopicAI}, false); err != nil {
		t.Fatal(err)
	}
	// Story 44 is another report of story 4, grouped under it (ADR 0067): it
	// leaves feed lists, and story 4 lists it as "also in".
	if err := add(articles.ContentNews, []articles.Topic{articles.TopicAI}, true); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO story_duplicates(article_id, primary_id, similarity, article_version, article_hash, primary_version, primary_hash)
		SELECT d.id, p.id, 0.5, d.content_version, d.content_hash, p.content_version, p.content_hash FROM articles d, articles p WHERE d.source_entry_id='ui-fixture-44' AND p.source_entry_id='ui-fixture-4'`); err != nil {
		t.Fatal(err)
	}
	// The fourth story (news, confirmed) has a fictional AI-written body in
	// every locale (ADR 0058), written from its page and one registry page.
	for _, language := range []string{"pt-BR", "en", "es"} {
		_, err := pool.Exec(ctx, `WITH a AS (SELECT id, content_version, content_hash, original_url FROM articles WHERE source_entry_id='ui-fixture-4'),
			t AS (INSERT INTO article_body_attempts(article_id, content_version, language, outcome, finished_at)
				SELECT id, content_version, $1, 'written', clock_timestamp() FROM a RETURNING id)
			INSERT INTO article_bodies(article_id, content_version, content_hash, language, paragraphs, sources, prompt_version, model, attempt_id)
			SELECT a.id, a.content_version, a.content_hash, $1,
				ARRAY['Fictional body paragraph one (' || $1 || ') for UI tests.', 'Fictional body paragraph two.', 'Fictional body paragraph three.'],
				jsonb_build_array(jsonb_build_object('url', a.original_url, 'role', 'original'),
					jsonb_build_object('url', 'https://www.registry.invalid/report', 'role', 'corroborating')),
				'article-body-v1', 'synthetic-model', t.id FROM a, t`, language)
		if err != nil {
			t.Fatal(err)
		}
	}
	reader := reading.Service{Load: store.ReadPublished, Admit: sources.ReadingPermissions, LoadBody: articlebody.Store{Pool: pool}.Read,
		BodyPending: func(ctx context.Context, id int64, language string) (bool, error) {
			return articlebody.Store{Pool: pool}.Pending(ctx, id, language, sources.ArticleBodyIDs(), sources.PrimaryIDs())
		}}
	mux := http.NewServeMux()
	stop := make(chan struct{})
	var once sync.Once
	mux.HandleFunc("POST /__fixture/publish", func(w http.ResponseWriter, r *http.Request) {
		if err := add(articles.ContentNews, []articles.Topic{articles.TopicAI}, true); err != nil {
			http.Error(w, "fixture failed", 500)
			return
		}
		w.WriteHeader(204)
	})
	mux.HandleFunc("POST /__fixture/stop", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204); once.Do(func() { close(stop) }) })
	mux.Handle("/", httpapi.NewLocalizedHandler(pool.Ping, store.ListPublished, reader.Read, store.Discover, store.LocalizedFeed, 4))
	listener, err := net.Listen("tcp", "127.0.0.1:8082")
	if err != nil {
		t.Fatal(err)
	}
	server := http.Server{Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	t.Cleanup(func() { server.Close() })
	go server.Serve(listener)
	t.Log("SYNTHETIC_DISCOVERY_FIXTURE_READY on loopback 8082")
	select {
	case <-stop:
	case <-ctx.Done():
	case <-time.After(40 * time.Minute):
	}
}

package articles_test

import (
	"context"
	"testing"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/articles"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/platform/database"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/sources"
)

// Issue #110: search matches folded words in the displayed title and summary
// and in the ready translation for the reader's language, published only.
func TestSearchPublishedCatalogPostgres(t *testing.T) {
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
	candidates := []articles.Candidate{
		{ExternalID: "s-k8s", URL: "https://www.infoq.com/news/s-k8s/", Title: "Kubernetes 1.40 ships sidecars", Summary: "The release adds native sidecars.", Language: "en"},
		{ExternalID: "s-breach", URL: "https://www.infoq.com/news/s-breach/", Title: "Retailer confirms data breach", Summary: "Attackers accessed customer records.", Language: "en"},
		{ExternalID: "s-withheld", URL: "https://www.infoq.com/news/s-withheld/", Title: "Kubernetes rumor", Summary: "Unverified.", Language: "en"},
	}
	if _, err := store.Save(ctx, source.ID, candidates, time.Now().UTC(), 0, 0); err != nil {
		t.Fatal(err)
	}
	exec := func(sql string) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
	// Publish two; the partial one displays only its first sentence.
	exec(`UPDATE articles SET publication_status='published',evidence_status='passed',withheld_reason='',display_summary=summary WHERE source_entry_id='s-k8s'`)
	exec(`UPDATE articles SET publication_status='published',evidence_status='passed',withheld_reason='partial_summary',display_summary='' WHERE source_entry_id='s-breach'`)
	// A ready pt-BR translation of the breach story.
	exec(`INSERT INTO translations (article_id,content_version,content_hash,original_language,content_scope,target_language)
		SELECT id,content_version,content_hash,original_language,'title_summary','pt-BR' FROM articles WHERE source_entry_id='s-breach'`)
	exec(`INSERT INTO translation_attempts (translation_id,request_id) SELECT id,'fixture-search' FROM translations`)
	exec(`UPDATE translations t SET current_attempt_id=a.id FROM translation_attempts a WHERE a.translation_id=t.id`)
	exec(`INSERT INTO translation_results (attempt_id,outcome,reason,translation_kind,title,summary,provider,model,prompt_version)
		SELECT id,'ready','translation_completed','machine','Varejista confirma vazamento de dados','','fixture','fixture','fixture' FROM translation_attempts`)

	search := func(q string, locale string) []string {
		t.Helper()
		filter, err := articles.Filter{}.WithSearch(q)
		if err != nil {
			t.Fatal(err)
		}
		var items []articles.Article
		if locale == "" {
			items, err = store.Discover(ctx, 20, articles.Position{}, filter)
		} else {
			items, err = store.LocalizedFeed(ctx, 20, articles.Position{}, filter, "pt-BR")
		}
		if err != nil {
			t.Fatal(err)
		}
		var ids []string
		for _, item := range items {
			ids = append(ids, item.ExternalID)
		}
		return ids
	}
	for _, c := range []struct {
		q, locale string
		want      []string
	}{
		{"kubernetes", "", []string{"s-k8s"}}, // The withheld rumor never appears.
		{"KUBE", "", []string{"s-k8s"}},
		{"sidecars release", "", []string{"s-k8s"}},
		{"kubernetes breach", "", nil},
		{"breach", "", []string{"s-breach"}},
		{"customer", "", nil}, // Cut from the partial display; never searchable.
		{"vazamento", "", nil},
		{"vazamento", "pt-BR", []string{"s-breach"}},
		{"VAZAMENTO dados", "pt-BR", []string{"s-breach"}},
	} {
		got := search(c.q, c.locale)
		if len(got) != len(c.want) || (len(got) == 1 && got[0] != c.want[0]) {
			t.Fatalf("%q (%s): got %v want %v", c.q, c.locale, got, c.want)
		}
	}
}

package articles_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/articles"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/platform/database"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/platform/httpapi"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/sources"
)

func TestDiscoveryPostgresSelectionSnapshotAndVisibility(t *testing.T) {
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
	values := []articles.Classification{
		{Type: articles.ContentNews, Topics: []articles.Topic{articles.TopicAI, articles.TopicSecurity}},
		{Type: articles.ContentPaper, Topics: []articles.Topic{articles.TopicSecurity}},
		{Type: articles.ContentSecurityAdvisory, Topics: []articles.Topic{articles.TopicSecurity}},
		{Type: articles.ContentUnknown},
		{Type: articles.ContentPaper, Topics: []articles.Topic{articles.TopicScience}},
	}
	ids := []int64{}
	var firstHash []byte
	for i, value := range values {
		fixture := articles.Candidate{ExternalID: fmt.Sprintf("discovery-%d", i), URL: fmt.Sprintf("https://www.infoq.com/news/discovery-%d/", i), Title: "Synthetic discovery fixture", Summary: "Synthetic content, not real news.", Language: "en"}
		if _, err := store.Save(ctx, source.ID, []articles.Candidate{fixture}, time.Now(), 0, 0); err != nil {
			t.Fatal(err)
		}
		var id int64
		var version int
		var hash []byte
		if err := pool.QueryRow(ctx, `SELECT id,content_version,content_hash FROM articles WHERE source_entry_id=$1`, fixture.ExternalID).Scan(&id, &version, &hash); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
		if i == 0 {
			firstHash = hash
		}
		if err := store.SetClassification(ctx, id, version, hash, value); err != nil {
			t.Fatal(err)
		}
	}
	query := func(area string, topics []string, limit int, before int64) []articles.Article {
		t.Helper()
		filter, err := articles.AreaFilter(area, topics)
		if err != nil {
			t.Fatal(err)
		}
		items, err := store.Discover(ctx, limit, before, filter)
		if err != nil {
			t.Fatal(err)
		}
		return items
	}
	if len(query("", nil, 20, 0)) != 0 {
		t.Fatal("withheld fixtures leaked")
	}
	if _, err := pool.Exec(ctx, `UPDATE articles SET evidence_status='passed',publication_status='published',display_summary=COALESCE(display_summary,summary)`); err != nil {
		t.Fatal(err)
	}
	if items := query("news", []string{"ai", "security"}, 20, 0); len(items) != 2 || items[0].ID != ids[2] || items[1].ID != ids[0] {
		t.Fatal("OR, advisory or duplicate-row behavior", items)
	}
	if items := query("papers", []string{"security"}, 20, 0); len(items) != 1 || items[0].ID != ids[1] || items[0].SourceName != "InfoQ" || items[0].Published != nil {
		t.Fatal("non-AI paper or provenance")
	}
	if len(query("papers", []string{"web"}, 20, 0)) != 0 {
		t.Fatal("empty intersection")
	}
	first := query("papers", nil, 1, 0)
	filter, _ := articles.AreaFilter("papers", nil)
	boundary, err := articles.DecodeCursor(filter, articles.EncodeCursor(filter, first[0].ID))
	if err != nil || len(query("papers", nil, 20, boundary)) != 1 {
		t.Fatal("keyset pagination")
	}
	if len(query("", nil, 20, 0)) != 5 {
		t.Fatal("unknown lost from unfiltered query")
	}
	if _, err := pool.Exec(ctx, `DELETE FROM article_discovery WHERE article_id=$1`, ids[3]); err != nil {
		t.Fatal(err)
	}
	unknownRows := query("", nil, 20, 0)
	foundUnknown := false
	for _, item := range unknownRows {
		if item.ID == ids[3] {
			foundUnknown = item.ContentType == articles.ContentUnknown && len(item.Topics) == 0
		}
	}
	if !foundUnknown {
		t.Fatal("missing classification not projected as unknown")
	}
	handler := httpapi.NewHandler(pool.Ping, store.ListPublished, nil, store.Discover)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest("GET", "/v1/articles?area=news&topic=ai&topic=security&limit=1", nil))
	var page struct {
		Items []articles.Article `json:"items"`
		Next  string             `json:"next_cursor"`
	}
	if response.Code != 200 || json.Unmarshal(response.Body.Bytes(), &page) != nil || len(page.Items) != 1 || page.Next == "" || page.Items[0].ContentType != articles.ContentSecurityAdvisory {
		t.Fatal("database-backed HTTP projection", response.Code, response.Body.String())
	}
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest("GET", "/v1/articles?area=news&topic=ai&topic=security&limit=1&cursor="+page.Next, nil))
	if response.Code != 200 || json.Unmarshal(response.Body.Bytes(), &page) != nil || len(page.Items) != 1 || page.Items[0].ID != ids[0] {
		t.Fatal("database-backed HTTP continuation")
	}
	if err := store.SetClassification(ctx, ids[0], 2, firstHash, values[0]); err == nil {
		t.Fatal("stale write accepted")
	}
	if err := store.SetClassification(ctx, ids[0], 1, firstHash, articles.Classification{Type: articles.ContentSecurityAdvisory}); err == nil {
		t.Fatal("invalid advisory accepted")
	}
	if _, err := pool.Exec(ctx, `UPDATE article_discovery SET topics='{}' WHERE content_type='security-advisory'`); err == nil {
		t.Fatal("database advisory constraint absent")
	}
	if _, err := pool.Exec(ctx, `UPDATE articles SET title='Synthetic correction',content_version=content_version+1,content_hash=decode(repeat('ef',32),'hex') WHERE id=$1`, ids[0]); err != nil {
		t.Fatal(err)
	}
	// Corrected content must not reuse the previous discovery snapshot. Existing
	// publication triggers may also withhold the corrected article independently.
	if len(query("news", []string{"ai"}, 20, 0)) != 0 {
		t.Fatal("stale classification exposed")
	}
	// Re-publish this corrected synthetic row so this assertion cannot pass only
	// because the existing publication trigger withheld the source correction.
	if _, err := pool.Exec(ctx, `UPDATE articles SET evidence_status='passed',publication_status='published',display_summary=COALESCE(display_summary,summary) WHERE id=$1`, ids[0]); err != nil {
		t.Fatal(err)
	}
	if len(query("news", []string{"ai"}, 20, 0)) != 0 {
		t.Fatal("old discovery metadata matched corrected published content")
	}
	var correctedHash []byte
	if err := pool.QueryRow(ctx, `SELECT content_hash FROM articles WHERE id=$1`, ids[0]).Scan(&correctedHash); err != nil {
		t.Fatal(err)
	}
	if err := store.SetClassification(ctx, ids[0], 2, correctedHash, values[0]); err != nil {
		t.Fatal(err)
	}
	if len(query("news", []string{"ai"}, 20, 0)) != 1 {
		t.Fatal("fresh classification missing")
	}
	if _, err := pool.Exec(ctx, `UPDATE article_discovery SET content_hash=decode(repeat('cd',32),'hex') WHERE article_id=$1`, ids[0]); err != nil {
		t.Fatal(err)
	}
	if len(query("news", []string{"ai"}, 20, 0)) != 0 {
		t.Fatal("hash mismatch ignored")
	}
	if _, err := pool.Exec(ctx, `UPDATE articles SET publication_status='withdrawn' WHERE id=$1`, ids[1]); err != nil {
		t.Fatal(err)
	}
	if len(query("papers", []string{"security"}, 20, 0)) != 0 {
		t.Fatal("withdrawn publication exposed")
	}
	if err := store.SetClassification(ctx, ids[0], 1, firstHash, values[0]); err == nil {
		t.Fatal("old snapshot accepted after correction")
	}
	if _, err := store.Discover(contextCanceled(), 20, 0, filter); err == nil {
		t.Fatal("cancellation ignored")
	}
}

func contextCanceled() context.Context {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	return ctx
}

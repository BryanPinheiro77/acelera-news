package articles_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/articles"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/platform/database"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/sources"
)

// Collected news starts as "news" with the source's default topics, so the
// news area and topic pages show it before verification refines it; a
// content change resets the classification for the new version.
func TestCollectedNewsIsClassifiedByDefaultAndRefinedPerVersion(t *testing.T) {
	pool := isolatedDatabase(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := database.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	store := articles.Store{Pool: pool}
	source, _ := sources.Find("bleepingcomputer")
	if err := store.AdmitSource(ctx, source); err != nil {
		t.Fatal(err)
	}
	c := articles.Candidate{ExternalID: "cls-1", URL: "https://www.bleepingcomputer.com/news/security/cls-1/", Title: "Ransomware hits a hospital chain", Summary: "Systems were encrypted.", Language: "en"}
	if _, err := store.Save(ctx, source.ID, []articles.Candidate{c}, time.Now().UTC(), 0, 0); err != nil {
		t.Fatal(err)
	}
	read := func() (string, []string, int, []byte, int64) {
		t.Helper()
		var kind string
		var topics []string
		var version int
		var hash []byte
		var id int64
		if err := pool.QueryRow(ctx, `SELECT d.content_type,d.topics,a.content_version,a.content_hash,a.id FROM articles a
			JOIN article_discovery d ON d.article_id=a.id AND d.content_version=a.content_version AND d.content_hash=a.content_hash`).Scan(&kind, &topics, &version, &hash, &id); err != nil {
			t.Fatal(err)
		}
		return kind, topics, version, hash, id
	}
	kind, topics, version, hash, id := read()
	if kind != "news" || !slices.Equal(topics, []string{"security"}) {
		t.Fatalf("default classification: %s %v", kind, topics)
	}
	if err := store.SetClassification(ctx, id, version, hash, articles.Classification{Type: articles.ContentSecurityAdvisory, Topics: []articles.Topic{articles.TopicSecurity, articles.TopicWeb}}); err != nil {
		t.Fatal(err)
	}
	if kind, topics, _, _, _ = read(); kind != "security-advisory" || !slices.Equal(topics, []string{"security", "web"}) {
		t.Fatalf("refined classification: %s %v", kind, topics)
	}
	if err := store.SetClassification(ctx, id, version, hash, articles.Classification{Type: "paper", Topics: []articles.Topic{"cooking"}}); err == nil {
		t.Fatal("an unknown classification was stored")
	}
	// Unchanged content keeps the refined classification.
	if _, err := store.Save(ctx, source.ID, []articles.Candidate{c}, time.Now().UTC(), 0, 0); err != nil {
		t.Fatal(err)
	}
	if kind, _, _, _, _ = read(); kind != "security-advisory" {
		t.Fatal("an unchanged collection reset the classification")
	}
	c.Summary = "Systems were encrypted; backups restored service."
	if _, err := store.Save(ctx, source.ID, []articles.Candidate{c}, time.Now().UTC(), 0, 0); err != nil {
		t.Fatal(err)
	}
	if kind, topics, _, _, _ = read(); kind != "news" || !slices.Equal(topics, []string{"security"}) {
		t.Fatalf("a changed story kept the old version's classification: %s %v", kind, topics)
	}
}

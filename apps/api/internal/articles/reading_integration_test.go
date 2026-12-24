package articles_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/articles"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/platform/database"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/reading"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/sources"
)

func TestPublishedReadingVisibilityAndSnapshot(t *testing.T) {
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
	fixture := articles.Candidate{ExternalID: "synthetic-reader", URL: "https://www.infoq.com/news/synthetic-reader/", Title: "Synthetic reading fixture", Summary: "Synthetic permitted summary", Language: "en"}
	if _, err := store.Save(ctx, source.ID, []articles.Candidate{fixture}, time.Now().UTC(), 0, 0); err != nil {
		t.Fatal(err)
	}
	var id int64
	if err := pool.QueryRow(ctx, `SELECT id FROM articles WHERE source_entry_id=$1`, fixture.ExternalID).Scan(&id); err != nil {
		t.Fatal(err)
	}
	for _, hiddenID := range []int64{id, id + 1} {
		if _, err := store.ReadPublished(ctx, hiddenID); !errors.Is(err, articles.ErrNotFound) {
			t.Fatal("withheld or unknown ID exposed")
		}
	}
	// Publish only synthetic fixtures in a random isolated test schema.
	if _, err := pool.Exec(ctx, `UPDATE articles SET evidence_status='passed',publication_status='published',display_summary=COALESCE(display_summary,summary),withheld_reason='' WHERE id=$1`, id); err != nil {
		t.Fatal(err)
	}
	item, err := store.ReadPublished(ctx, id)
	if err != nil || item.Snapshot.ContentVersion != 1 || item.Snapshot.ContentHash == ([32]byte{}) || item.Snapshot.ArticleID != id || item.Title != fixture.Title {
		t.Fatalf("%+v %v", item, err)
	}
	reader := reading.Service{Load: store.ReadPublished, Admit: sources.ReadingPermissions}
	doc, err := reader.Read(ctx, id, "en", "")
	if err != nil || doc.Content == nil || doc.Content.Summary != fixture.Summary || doc.Published != nil {
		t.Fatal("permitted original/provenance lost")
	}
	// The reader lists related publications by the current classification
	// (issue #215): collection classified InfoQ news as development.
	if doc.ContentType != articles.ContentNews || len(doc.Topics) != 1 || doc.Topics[0] != articles.TopicDevelopment {
		t.Fatalf("collected: %q %v", doc.ContentType, doc.Topics)
	}
	var hash []byte
	if err := pool.QueryRow(ctx, `SELECT content_hash FROM articles WHERE id=$1`, id).Scan(&hash); err != nil {
		t.Fatal(err)
	}
	classification := articles.Classification{Type: articles.ContentNews, Topics: []articles.Topic{articles.TopicAI, articles.TopicSecurity}}
	if err := store.SetClassification(ctx, id, 1, hash, classification); err != nil {
		t.Fatal(err)
	}
	if doc, err = reader.Read(ctx, id, "en", ""); err != nil || doc.ContentType != articles.ContentNews || len(doc.Topics) != 2 {
		t.Fatalf("%q %v %v", doc.ContentType, doc.Topics, err)
	}
	if _, err := pool.Exec(ctx, `UPDATE articles SET publication_status='withdrawn',withheld_reason='synthetic' WHERE id=$1`, id); err != nil {
		t.Fatal(err)
	}
	if _, err := store.ReadPublished(ctx, id); !errors.Is(err, articles.ErrNotFound) {
		t.Fatal("withdrawn publication exposed")
	}
	if _, err := pool.Exec(ctx, `UPDATE articles SET publication_status='published',display_summary=COALESCE(display_summary,summary),withheld_reason='' WHERE id=$1`, id); err != nil {
		t.Fatal(err)
	}
	fixture.Title = "Synthetic correction"
	if _, err := store.Save(ctx, source.ID, []articles.Candidate{fixture}, time.Now().UTC(), 0, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := store.ReadPublished(ctx, id); !errors.Is(err, articles.ErrNotFound) {
		t.Fatal("corrected unverified content exposed")
	}
}

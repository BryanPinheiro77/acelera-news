package articles_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/articles"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/platform/database"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/reading"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/readinglanguage"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/sources"
)

func TestResearchVersionsAbstractAndReading(t *testing.T) {
	pool := isolatedDatabase(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := database.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	store := articles.Store{Pool: pool}
	if _, err := sources.Find("arxiv"); err != nil {
		t.Fatal("arXiv must be admitted as a primary source")
	}
	// Test-only source row and publication permission, never the runtime registry.
	if err := store.AdmitSource(ctx, sources.Source{ID: "arxiv", Name: "Synthetic arXiv fixture", FeedURL: "https://example.test/atom", WebsiteURL: "https://example.test", PermissionURL: "https://example.test/terms"}); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Truncate(time.Second)
	announced := now.Add(-6 * time.Hour)
	meta := articles.ResearchMetadata{ID: "2612.00001", Version: 1, Abstract: strings.Repeat("x", 1000) + "first original ending", Creator: "Fictional author", Categories: []string{"cs.CR", "cs.DB"}, AnnounceType: "new", FeedGeneratedAt: now, AnnouncedAt: &announced}
	item := articles.Candidate{Research: &meta, ExternalID: meta.ID, URL: "https://arxiv.org/abs/" + meta.ID, Title: "Synthetic research fixture", Summary: strings.Repeat("x", 1000), Author: meta.Creator, Language: "und"}
	save := func(want articles.Counts) {
		t.Helper()
		got, err := store.Save(ctx, "arxiv", []articles.Candidate{item}, now, 0, 0)
		if err != nil || got != want {
			t.Fatalf("save %+v want %+v: %v", got, want, err)
		}
	}
	save(articles.Counts{Inserted: 1})
	var id int64
	if err := pool.QueryRow(ctx, `SELECT id FROM articles`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	if _, err := store.ReadPublished(ctx, id); !errors.Is(err, articles.ErrNotFound) {
		t.Fatal("withheld research leaked")
	}
	meta.AnnounceType = "cross"
	meta.FeedGeneratedAt = now.Add(time.Hour)
	save(articles.Counts{Unchanged: 1})
	var version int64
	if err := pool.QueryRow(ctx, `SELECT content_version FROM articles`).Scan(&version); err != nil || version != 1 {
		t.Fatal("cross-list changed content identity")
	}
	// A change beyond the card excerpt must invalidate approval and advance the snapshot.
	meta.Abstract = strings.Repeat("x", 1000) + "corrected original ending"
	meta.Version = 2
	save(articles.Counts{Updated: 1})
	meta.Version = 1
	meta.Abstract = "stale version"
	save(articles.Counts{Unchanged: 1})
	meta.Version = 2
	meta.FeedGeneratedAt = now
	save(articles.Counts{Unchanged: 1})
	if _, err := pool.Exec(ctx, `UPDATE articles SET evidence_status='passed',publication_status='published',display_summary=COALESCE(display_summary,summary),withheld_reason=''`); err != nil {
		t.Fatal(err)
	}
	stored, err := store.ReadPublished(ctx, id)
	if err != nil || stored.Research == nil || stored.Research.Version != 2 || !strings.HasSuffix(stored.Research.Abstract, "corrected original ending") || stored.Snapshot.ContentVersion != 2 {
		t.Fatalf("stored research: %+v %v", stored, err)
	}
	var contentType string
	var topics []string
	if err := pool.QueryRow(ctx, `SELECT content_type,topics FROM article_discovery WHERE article_id=$1`, id).Scan(&contentType, &topics); err != nil || contentType != "paper" || strings.Join(topics, ",") != "development,security" {
		t.Fatalf("classification: %s %v %v", contentType, topics, err)
	}
	feed, err := store.ListPublished(ctx, 10, 0)
	if err != nil || len(feed) != 1 || feed[0].Research != nil {
		t.Fatal("abstract leaked into discovery payload")
	}
	// Cards date a paper by its arXiv announcement, never as a publication.
	discovered, err := store.Discover(ctx, 10, articles.Position{}, articles.Filter{})
	if err != nil || len(discovered) != 1 || discovered[0].Published != nil || discovered[0].AnnouncedAt == nil || !discovered[0].AnnouncedAt.Equal(announced) {
		t.Fatalf("announcement: %+v %v", discovered, err)
	}
	reader := reading.Service{Load: store.ReadPublished, Admit: sources.ReadingPermissions}
	doc, err := reader.Read(ctx, id, "pt-BR", "original")
	// ADR 0047: arXiv is admitted for its title and summary excerpt; the
	// complete abstract still needs its separate permission.
	if err != nil || doc.Content == nil || doc.Research != nil {
		t.Fatal("real admission must show the summary excerpt without the full abstract", err)
	}
	reader.Admit = func(string, string, readinglanguage.Scope) readinglanguage.Permissions {
		return readinglanguage.Permissions{ReadOriginal: true, ReadAbstract: true}
	}
	// Permission for the short summary alone does not grant abstract reading.
	summaryReader := reader
	summaryReader.Admit = func(string, string, readinglanguage.Scope) readinglanguage.Permissions {
		return readinglanguage.Permissions{ReadOriginal: true}
	}
	summaryDoc, summaryErr := summaryReader.Read(ctx, id, "pt-BR", "original")
	if summaryErr != nil || summaryDoc.Content == nil || summaryDoc.Research != nil {
		t.Fatal("summary permission expanded to abstract")
	}
	doc, err = reader.Read(ctx, id, "pt-BR", "original")
	if err != nil || doc.Research == nil || doc.Research.Abstract != stored.Research.Abstract || doc.Research.ReviewStatus != "unknown" || doc.Scope != readinglanguage.ResearchAbstract {
		t.Fatalf("original projection: %+v %v", doc, err)
	}
	if doc.Research.Authors == nil {
		t.Fatal("missing structured authors must serialize as an empty public list")
	}
	wire, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	var roundTrip struct {
		Research struct {
			Authors []string `json:"authors"`
			Creator string   `json:"creator"`
		} `json:"research"`
	}
	if json.Unmarshal(wire, &roundTrip) != nil || roundTrip.Research.Authors == nil || roundTrip.Research.Creator != meta.Creator {
		t.Fatal("creator-only public JSON lost its empty authors array")
	}
	doc, err = reader.Read(ctx, id, "pt-BR", "")
	if err != nil || doc.Research != nil || doc.Content != nil {
		t.Fatal("abstract silently substituted for unavailable translation")
	}
	// A stale metadata binding must never be used for another article snapshot.
	if _, err := pool.Exec(ctx, `UPDATE paper_metadata SET content_version=1 WHERE article_id=$1`, id); err != nil {
		t.Fatal(err)
	}
	stored, err = store.ReadPublished(ctx, id)
	if err != nil || stored.Research != nil {
		t.Fatal("stale research metadata projected")
	}
}

func TestResearchBatchRollbackAndMissingMetadata(t *testing.T) {
	pool := isolatedDatabase(t)
	ctx := context.Background()
	if err := database.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	store := articles.Store{Pool: pool}
	if err := store.AdmitSource(ctx, sources.Source{ID: "arxiv", Name: "Synthetic source", FeedURL: "https://example.test", WebsiteURL: "https://example.test", PermissionURL: "https://example.test"}); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	m := articles.ResearchMetadata{ID: "2612.00002", Version: 1, Abstract: "Synthetic abstract", Categories: []string{"cs.SE"}, AnnounceType: "new", FeedGeneratedAt: now}
	good := articles.Candidate{Research: &m, ExternalID: m.ID, URL: "https://arxiv.org/abs/" + m.ID, Title: "Synthetic title", Summary: m.Abstract, Language: "und"}
	bad := good
	bad.Research = nil
	if _, err := store.Save(ctx, "arxiv", []articles.Candidate{good, bad}, now, 0, 0); err == nil {
		t.Fatal("missing research accepted")
	}
	var count int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM articles`).Scan(&count); err != nil || count != 0 {
		t.Fatal("batch left partial records")
	}
	if _, err := store.Save(ctx, "arxiv", []articles.Candidate{good}, now, 0, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE paper_metadata SET metadata=metadata-'abstract'`); err == nil {
		t.Fatal("schema accepted missing abstract")
	}
	if _, err := pool.Exec(ctx, `UPDATE paper_metadata SET metadata=jsonb_set(metadata,'{version}','null')`); err == nil {
		t.Fatal("schema accepted null research version")
	}
}

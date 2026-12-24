package primarysources

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/articles"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/arxiv"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/kev"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/platform/database"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/publication"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func isolated(t *testing.T) (*pgxpool.Pool, context.Context) {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set TEST_DATABASE_URL for isolated primary source tests")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	t.Cleanup(cancel)
	admin, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(admin.Close)
	var value [8]byte
	_, _ = rand.Read(value[:])
	quoted := pgx.Identifier{"primary_" + hex.EncodeToString(value[:])}.Sanitize()
	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+quoted); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cleanup, stop := context.WithTimeout(context.Background(), 5*time.Second)
		defer stop()
		_, _ = admin.Exec(cleanup, "DROP SCHEMA "+quoted+" CASCADE")
	})
	cfg, _ := pgxpool.ParseConfig(dsn)
	cfg.ConnConfig.RuntimeParams["search_path"] = quoted[1 : len(quoted)-1]
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := database.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	return pool, ctx
}

// ADR 0047: papers publish directly up to the daily cap, taken in turn across
// categories; a second pass the same day publishes nothing more.
func TestPapersPublishBalancedUpToTheDailyCap(t *testing.T) {
	pool, ctx := isolated(t)
	now := time.Now().UTC().Truncate(time.Second)
	var items []articles.Candidate
	add := func(n int, category string) {
		for range n {
			id := fmt.Sprintf("2612.%05d", len(items)+1)
			meta := articles.ResearchMetadata{ID: id, Version: 1, Abstract: "Synthetic abstract for " + id, Creator: "Fictional author",
				Categories: []string{category}, PrimaryCategory: category, AnnounceType: "new", FeedGeneratedAt: now}
			items = append(items, articles.Candidate{Research: &meta, ExternalID: id, URL: "https://arxiv.org/abs/" + id,
				Title: "Synthetic paper " + id, Summary: meta.Abstract, Author: meta.Creator, Language: "en"})
		}
	}
	add(170, "cs.LG")
	add(20, "cs.CR")
	add(5, "cs.SE")
	round := Papers{Pool: pool, Publish: publication.NewProduction(pool).PublishPrimary,
		Fetch: func(context.Context) (arxiv.Batch, error) { return arxiv.Batch{Items: items, FetchedAt: now}, nil }}
	result, err := round.Run(ctx)
	if err != nil || result.Collected != len(items) || result.Published != DailyPaperLimit {
		t.Fatalf("%+v %v", result, err)
	}
	counts := map[string]int{}
	rows, err := pool.Query(ctx, `SELECT m.metadata->>'primary_category' FROM articles a JOIN paper_metadata m ON m.article_id=a.id
		WHERE a.publication_status='published' AND a.withheld_reason='primary_source' AND a.display_summary=a.summary`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var c string
		_ = rows.Scan(&c)
		counts[c]++
	}
	rows.Close()
	if counts["cs.CR"] != 20 || counts["cs.SE"] != 5 || counts["cs.LG"] != DailyPaperLimit-25 {
		t.Fatalf("unbalanced: %v", counts)
	}
	// Published English papers are queued for translation into Portuguese.
	var queued int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM translations t JOIN articles a ON a.id=t.article_id
		WHERE a.source_id='arxiv' AND a.publication_status='published' AND t.target_language='pt-BR'`).Scan(&queued); err != nil || queued != DailyPaperLimit {
		t.Fatalf("translation intents for papers: %d %v", queued, err)
	}
	again, err := round.Run(ctx)
	if err != nil || again.Published != 0 {
		t.Fatalf("second pass exceeded the cap: %+v %v", again, err)
	}
}

// Only KEV entries added within the window are published; the historical
// catalog stays withheld.
func TestAdvisoriesPublishOnlyRecentEntries(t *testing.T) {
	pool, ctx := isolated(t)
	released := time.Now().UTC().Truncate(time.Second)
	record := func(id string, added time.Time) articles.KEVRecord {
		return articles.KEVRecord{CVEID: id, Vendor: "Fictional vendor", Product: "Synthetic product", Name: "Synthetic vulnerability",
			DateAdded: added.Format(time.DateOnly), Description: "Synthetic description.", RequiredAction: "Synthetic action.",
			DueDate: added.AddDate(0, 0, 21).Format(time.DateOnly), RansomwareUse: "Unknown"}
	}
	catalog := articles.KEVCatalog{Version: "synthetic-v1", Released: released.Format(time.RFC3339), Count: 3, Records: []articles.KEVRecord{
		record("CVE-2026-99990001", released.AddDate(0, 0, -1)),
		record("CVE-2026-99990002", released.AddDate(0, 0, -10)),
		record("CVE-2021-99990003", released.AddDate(-3, 0, 0)),
	}}
	round := Advisories{Pool: pool, Publish: publication.NewProduction(pool).PublishPrimary,
		Fetch: func(context.Context, articles.KEVState) (kev.Response, error) {
			return kev.Response{Catalog: catalog, Validators: articles.KEVValidators{ETag: `"synthetic"`}, CheckedAt: released}, nil
		}}
	result, err := round.Run(ctx)
	if err != nil || result.Collected != 3 || result.Published != 2 {
		t.Fatalf("%+v %v", result, err)
	}
	var old string
	if err := pool.QueryRow(ctx, `SELECT publication_status FROM articles WHERE source_entry_id='CVE-2021-99990003'`).Scan(&old); err != nil || old != "withheld" {
		t.Fatalf("historical entry: %s %v", old, err)
	}
	var reason string
	if err := pool.QueryRow(ctx, `SELECT reason FROM publication_events WHERE reason='primary_source' LIMIT 1`).Scan(&reason); err != nil || !strings.Contains(reason, "primary") {
		t.Fatal("publication is not audited as primary_source", err)
	}
	// The feed shows when CISA listed the entry, newest listing first, and
	// the reader gets the whole catalog record.
	store := articles.Store{Pool: pool}
	listed, err := store.Discover(ctx, 10, 0, articles.Filter{})
	if err != nil || len(listed) != 2 || listed[0].CatalogAdded == "" {
		t.Fatalf("feed: %+v %v", listed, err)
	}
	read, err := store.ReadPublished(ctx, listed[0].ID)
	if err != nil || read.Advisory == nil || read.Advisory.RequiredAction != "Synthetic action." || read.CatalogAdded != read.Advisory.DateAdded || read.Advisory.CVEID != "CVE-2026-99990001" {
		t.Fatalf("reader: %+v %v", read.Advisory, err)
	}
}

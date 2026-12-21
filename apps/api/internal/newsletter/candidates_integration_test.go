package newsletter

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/platform/database"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/sources"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func isolated(t *testing.T) (*pgxpool.Pool, context.Context) {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set TEST_DATABASE_URL for isolated newsletter tests")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	t.Cleanup(cancel)
	admin, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(admin.Close)
	schema := "newsletter_" + rand.Text()
	quoted := pgx.Identifier{schema}.Sanitize()
	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+quoted); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		c, stop := context.WithTimeout(context.Background(), 5*time.Second)
		defer stop()
		_, _ = admin.Exec(c, "DROP SCHEMA "+quoted+" CASCADE")
	})
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = quoted
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := database.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	_, err = pool.Exec(ctx, `INSERT INTO sources(id,name,feed_url,website_url,permission_url,content_scope)
		VALUES('infoq','Fictional publisher fixture','https://fixture.invalid/feed','https://fixture.invalid','https://fixture.invalid/terms','metadata_and_summary'),
		('revoked-fixture','Fictional revoked fixture','https://fixture.invalid/revoked','https://fixture.invalid','https://fixture.invalid/terms','metadata_and_summary'),
		('cisa-kev','Synthetic KEV fixture','https://fixture.invalid/kev','https://www.cisa.gov/','https://fixture.invalid/terms','metadata_and_summary')`)
	if err != nil {
		t.Fatal(err)
	}
	return pool, ctx
}

// Every title/summary here is fictional. Historical events are seeded directly
// with explicit timestamps; real immutable event history is never rewritten.
func seed(t *testing.T, pool *pgxpool.Pool, ctx context.Context, id int64, source, kind string, first time.Time, sourceDate *time.Time, status string, stale bool) {
	t.Helper()
	_, err := pool.Exec(ctx, `INSERT INTO articles(id,source_id,source_entry_id,original_url,title,summary,display_summary,author,original_language,collected_at,last_seen_at,
		content_hash,published_at,publication_status,evidence_status) OVERRIDING SYSTEM VALUE
		VALUES($1::bigint,$2,CASE WHEN $2='cisa-kev' THEN 'CVE-2099-'||($1::bigint+1000)::text ELSE $1::bigint::text END,
		CASE WHEN $2='cisa-kev' THEN 'https://www.cisa.gov/known-exploited-vulnerabilities-catalog' ELSE 'https://fixture.invalid/'||$1::bigint::text END,
		CASE WHEN $2='cisa-kev' THEN 'Synthetic CVE-2099-'||($1::bigint+1000)::text||' advisory' ELSE 'Synthetic story '||$1::bigint::text END,
		'Synthetic original summary','Synthetic permitted summary','','en',$3,$3,decode(repeat('01',32),'hex'),$4,$5,'passed')`, id, source, first, sourceDate, status)
	if err != nil {
		t.Fatal(err)
	}
	version := 1
	if stale {
		version = 2
	}
	_, err = pool.Exec(ctx, `INSERT INTO article_discovery(article_id,content_version,content_hash,content_type,topics)
		VALUES($1,$2,decode(repeat('01',32),'hex'),$3,ARRAY['security'])`, id, version, kind)
	if err != nil {
		t.Fatal(err)
	}
	_, err = pool.Exec(ctx, `INSERT INTO publication_events(article_id,kind,reason,from_version,to_version,from_hash,to_hash,from_status,to_status,from_evidence,to_evidence,occurred_at)
		VALUES($1,'state_changed','synthetic',1,1,decode(repeat('01',32),'hex'),decode(repeat('01',32),'hex'),'withheld','published','not_checked','passed',$2)`, id, first)
	if err != nil {
		t.Fatal(err)
	}
}

func TestWeeklyPoolPreservesEligibilityAndEntireWeek(t *testing.T) {
	pool, ctx := isolated(t)
	cutoff := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)
	inside := cutoff.Add(-time.Hour)
	old := cutoff.Add(-Week - time.Second)
	future := cutoff.Add(time.Second)
	seed(t, pool, ctx, 1, "infoq", "news", cutoff.Add(-Week), nil, "published", false)
	seed(t, pool, ctx, 2, "infoq", "security-advisory", inside, &inside, "published", false)
	seed(t, pool, ctx, 3, "infoq", "paper", inside, nil, "published", false)
	seed(t, pool, ctx, 4, "infoq", "news", inside, nil, "withdrawn", false)
	seed(t, pool, ctx, 5, "infoq", "news", inside, nil, "published", true)
	seed(t, pool, ctx, 6, "revoked-fixture", "news", inside, nil, "published", false)
	seed(t, pool, ctx, 7, "infoq", "news", old, nil, "published", false)
	seed(t, pool, ctx, 8, "infoq", "news", inside, &old, "published", false)
	seed(t, pool, ctx, 9, "infoq", "news", inside, &future, "published", false)
	seed(t, pool, ctx, 10, "infoq", "news", cutoff, nil, "published", false)
	// Re-publication cannot make an old story newly eligible.
	_, err := pool.Exec(ctx, `INSERT INTO publication_events(article_id,kind,reason,from_version,to_version,from_hash,to_hash,from_status,to_status,from_evidence,to_evidence,occurred_at)
		VALUES(7,'state_changed','synthetic-republish',1,1,decode(repeat('01',32),'hex'),decode(repeat('01',32),'hex'),'withheld','published','not_checked','passed',$1)`, inside)
	if err != nil {
		t.Fatal(err)
	}
	items, err := LoadCandidates(ctx, pool, cutoff)
	if err != nil || len(items) != 2 || items[0].ID != 1 || items[1].ID != 2 {
		t.Fatalf("eligible pool: %+v %v", items, err)
	}
	if items[0].Summary != "Synthetic permitted summary" || items[0].SourcePublishedAt != nil {
		t.Fatal("source text/date semantics lost")
	}
	// Ordinary HTTP/reader withdrawal must be visible in a fresh load.
	if _, err := pool.Exec(ctx, `UPDATE articles SET publication_status='withdrawn' WHERE id=1`); err != nil {
		t.Fatal(err)
	}
	items, err = LoadCandidates(ctx, pool, cutoff)
	if err != nil || len(items) != 1 || items[0].ID != 2 {
		t.Fatal(items, err)
	}
}

func TestPoolDoesNotSilentlyRankTheNewestSubset(t *testing.T) {
	pool, ctx := isolated(t)
	cutoff := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)
	seed(t, pool, ctx, 1, "infoq", "news", cutoff.Add(-time.Hour), nil, "published", false)
	_, err := pool.Exec(ctx, `INSERT INTO articles(id,source_id,source_entry_id,original_url,title,summary,display_summary,author,original_language,collected_at,last_seen_at,content_hash,publication_status,evidence_status) OVERRIDING SYSTEM VALUE
		SELECT n,'infoq',n::text,'https://fixture.invalid/'||n,'Synthetic overflow','Synthetic original','Synthetic permitted','','en',$1,$1,decode(repeat('01',32),'hex'),'published','passed' FROM generate_series(2,$2) n;
		INSERT INTO article_discovery SELECT n,1,decode(repeat('01',32),'hex'),'news',ARRAY['ai'] FROM generate_series(2,$2) n;
		INSERT INTO publication_events(article_id,kind,reason,from_version,to_version,from_hash,to_hash,from_status,to_status,from_evidence,to_evidence,occurred_at)
		SELECT n,'state_changed','synthetic',1,1,decode(repeat('01',32),'hex'),decode(repeat('01',32),'hex'),'withheld','published','not_checked','passed',$1 FROM generate_series(2,$2) n`, pgx.QueryExecModeSimpleProtocol, cutoff.Add(-time.Hour), MaxCandidates+1)
	if err != nil {
		t.Fatal(err)
	}
	items, err := LoadCandidates(ctx, pool, cutoff)
	if !errors.Is(err, ErrOverflow) || items != nil {
		t.Fatalf("partial pool accepted: %d %v", len(items), err)
	}
}

func TestPreparationRechecksPublicationAndRankingInputs(t *testing.T) {
	for _, change := range []string{"withdrawal", "new version", "classification", "forged highlight"} {
		t.Run(change, func(t *testing.T) {
			pool, ctx := isolated(t)
			seed(t, pool, ctx, 1, "infoq", "news", rankingCutoff.Add(-time.Hour), nil, "published", false)
			assessor := assessorFunc(func(_ context.Context, r Request) (Response, error) {
				response := Response{Version: r.Version, InputID: r.InputID, Items: []Assessment{assessment(r.Candidates[0], 4, 4, 4)}}
				if change == "withdrawal" {
					if _, err := pool.Exec(ctx, `UPDATE articles SET publication_status='withdrawn' WHERE id=1`); err != nil {
						t.Fatal(err)
					}
				}
				if change == "new version" {
					if _, err := pool.Exec(ctx, `UPDATE articles SET title='Synthetic corrected title' WHERE id=1`); err != nil {
						t.Fatal(err)
					}
				}
				if change == "classification" {
					if _, err := pool.Exec(ctx, `UPDATE article_discovery SET content_type='paper' WHERE article_id=1`); err != nil {
						t.Fatal(err)
					}
				}
				return response, nil
			})
			selection, err := PrepareRanking(ctx, pool, rankingCutoff, assessor)
			if change == "forged highlight" {
				if err != nil || len(selection.Highlights) != 1 {
					t.Fatal(selection, err)
				}
				selection.Highlights[0].Candidate.Summary = "Invented text that was never published"
				if err := Revalidate(ctx, pool, selection); !errors.Is(err, ErrStale) {
					t.Fatal("forged highlight passed", err)
				}
			} else if !errors.Is(err, ErrStale) || len(selection.Highlights) != 0 {
				t.Fatal("stale selection escaped", selection, err)
			}
		})
	}
}

func TestRankingRoundtripIsReadOnly(t *testing.T) {
	pool, ctx := isolated(t)
	seed(t, pool, ctx, 1, "infoq", "news", rankingCutoff.Add(-time.Hour), nil, "published", false)
	items, err := LoadCandidates(ctx, pool, rankingCutoff)
	if err != nil {
		t.Fatal(err)
	}
	scores := map[int64]Assessment{1: assessment(items[0], 4, 3, 3)}
	selection, err := PrepareRanking(ctx, pool, rankingCutoff, syntheticAssessor(scores))
	if err != nil || selection.Evaluated != 1 || len(selection.Highlights) != 1 || selection.Highlights[0].Score != 35 {
		t.Fatal(selection, err)
	}
	if err := Revalidate(ctx, pool, selection); err != nil {
		t.Fatal(err)
	}
	var events, translations, attempts int
	if err := pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM publication_events),(SELECT count(*) FROM translations),(SELECT count(*) FROM provider_attempts)`).Scan(&events, &translations, &attempts); err != nil || events != 1 || translations != 0 || attempts != 0 {
		t.Fatal("ranking wrote domain/provider state", events, translations, attempts, err)
	}
}

func TestFreshnessRevalidationPreservesDistinctKEVEntriesAtOneURL(t *testing.T) {
	pool, ctx := isolated(t)
	for id := int64(1); id <= 2; id++ {
		seed(t, pool, ctx, id, sources.KEVSourceID, "security-advisory", rankingCutoff.Add(-time.Hour), nil, "published", false)
	}
	items, err := LoadCandidates(ctx, pool, rankingCutoff)
	if err != nil || len(items) != 2 {
		t.Fatal(items, err)
	}
	items, err = canonicalPool(items, rankingCutoff)
	if err != nil {
		t.Fatal(err)
	}
	selection := Selection{Version: RankingVersion, PoolID: poolID(items, rankingCutoff), Cutoff: rankingCutoff, Evaluated: len(items), Highlights: []Highlight{}}
	for _, c := range items {
		if c.URL != sources.KEVWebsiteURL {
			t.Fatal("fixture did not use the shared catalog URL", c.URL)
		}
		a := assessment(c, 4, 4, 4)
		a.Event = &Event{Subject: "synthetic vendor", Action: "exploited-vulnerability", Object: fmt.Sprintf("CVE-2099-%d", c.ID+1000), Quote: c.Title}
		selection.Highlights = append(selection.Highlights, Highlight{Candidate: c, Assessment: a, Score: 40})
	}
	if err := Revalidate(ctx, pool, selection); err != nil {
		t.Fatal("shared URL invalidated distinct eligible CVEs", err)
	}
	selection.Highlights[1].Assessment.Event = selection.Highlights[0].Assessment.Event
	// Use the second record's own quote while repeating the inferred event.
	duplicate := *selection.Highlights[1].Assessment.Event
	duplicate.Quote = selection.Highlights[1].Candidate.Title
	selection.Highlights[1].Assessment.Event = &duplicate
	if err := Revalidate(ctx, pool, selection); !errors.Is(err, ErrAssessment) {
		t.Fatal("duplicate event was no longer rejected", err)
	}
}

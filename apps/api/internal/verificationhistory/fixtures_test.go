package verificationhistory_test

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/articles"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/platform/database"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/sources"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/verification"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/verificationhistory"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
func want(t *testing.T, err, expected error) {
	t.Helper()
	if !errors.Is(err, expected) {
		t.Fatalf("got %v, want %v", err, expected)
	}
}

// Synthetic metadata lives in a random schema, isolated from real collections.
func fixture(t *testing.T) (verificationhistory.Store, context.Context, int64, articles.Candidate) {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set TEST_DATABASE_URL for isolated PostgreSQL history tests")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	t.Cleanup(cancel)
	admin, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal("invalid integration database configuration")
	}
	var value [8]byte
	if _, err := rand.Read(value[:]); err != nil {
		admin.Close()
		t.Fatal(err)
	}
	name := "acelera_history_test_" + hex.EncodeToString(value[:])
	quoted := pgx.Identifier{name}.Sanitize()
	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+quoted); err != nil {
		admin.Close()
		t.Fatal("history test schema creation failed")
	}
	var pool *pgxpool.Pool
	t.Cleanup(func() {
		if pool != nil {
			pool.Close()
		}
		cleanup, stop := context.WithTimeout(context.Background(), 5*time.Second)
		defer stop()
		if _, err := admin.Exec(cleanup, "DROP SCHEMA "+quoted+" CASCADE"); err != nil {
			t.Error("history test schema cleanup failed")
		}
		admin.Close()
	})
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal("invalid integration database configuration")
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = name
	pool, err = pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal("history test pool creation failed")
	}
	for range 2 {
		must(t, database.Migrate(ctx, pool))
	}
	source, err := sources.Find("infoq")
	must(t, err)
	a := articles.Store{Pool: pool}
	must(t, a.AdmitSource(ctx, source))
	candidate := articles.Candidate{ExternalID: "synthetic-history-article", URL: "https://www.infoq.com/news/synthetic-history-article/", Title: "Synthetic beta announced.", Summary: "Synthetic vendor announcement, not a verified fact.", Language: "en"}
	_, err = a.Save(ctx, source.ID, []articles.Candidate{candidate}, time.Now().UTC(), 0, 0)
	must(t, err)
	var id int64
	must(t, pool.QueryRow(ctx, `SELECT id FROM articles WHERE source_entry_id=$1`, candidate.ExternalID).Scan(&id))
	return verificationhistory.Store{Pool: pool}, ctx, id, candidate
}

func versions() verificationhistory.Versions {
	return verificationhistory.Versions{ExtractionPrompt: "synthetic-extract-v1", AssessmentPrompt: "synthetic-assess-v1", Model: "synthetic-model-v1"}
}

func assessed(c verificationhistory.Capture) (verification.Request, verification.Assessment) {
	subject := strings.Fields(c.Input.Title)[0]
	r := verification.Request{ArticleID: c.Input.ArticleID, ContentVersion: c.Input.ContentVersion, Title: c.Input.Title, Summary: c.Input.Summary,
		Claims: []verification.Claim{{ID: "title", Field: "title", End: len(c.Input.Title), Kind: verification.KindSubjectFact, Subject: subject}, {ID: "summary", Field: "summary", End: len(c.Input.Summary), Kind: verification.KindSubjectFact, Subject: subject}},
		Evidence: []verification.Evidence{{ID: "synthetic-document", URL: "https://synthetic.invalid/release", Text: c.Input.Title + " " + c.Input.Summary,
			RetrievedAt: time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC), Admitted: true, Primary: true,
			Tier: verification.TierPrimary, Domain: "synthetic.invalid", Subject: subject}}}
	snapshot, _ := verification.SnapshotID(r)
	a := verification.Assessment{ContractVersion: verification.ContractVersion, SnapshotID: snapshot, Claims: []verification.ClaimAssessment{}}
	for _, claim := range r.Claims {
		a.Claims = append(a.Claims, verification.ClaimAssessment{ClaimID: claim.ID, Verdict: "supported", Rationale: "Synthetic fixture rationale: never persist this text.",
			Citations: []verification.Citation{{EvidenceID: r.Evidence[0].ID, Quote: r.Evidence[0].Text, Relation: "supports"}}})
	}
	return r, a
}

func assertWithheld(t *testing.T, s verificationhistory.Store, ctx context.Context, id int64) {
	t.Helper()
	var publication, evidence string
	must(t, s.Pool.QueryRow(ctx, `SELECT publication_status,evidence_status FROM articles WHERE id=$1`, id).Scan(&publication, &evidence))
	if publication != "withheld" || evidence != "not_checked" {
		t.Fatalf("history changed visibility: %s %s", publication, evidence)
	}
	items, err := (articles.Store{Pool: s.Pool}).ListPublished(ctx, 10, 0)
	must(t, err)
	if len(items) != 0 {
		t.Fatal("history made a synthetic article public")
	}
}

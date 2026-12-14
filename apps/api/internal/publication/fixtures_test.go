package publication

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

func fixture(t *testing.T) (*Store, context.Context, int64, articles.Candidate) {
	t.Helper()
	source, err := sources.Find("infoq")
	must(t, err)
	candidate := articles.Candidate{ExternalID: "synthetic-publication", URL: "https://www.infoq.com/news/synthetic-publication/", Title: "Synthetic release announced.", Summary: "Synthetic beta announcement.", Language: "en"}
	s, ctx, id := publicationFixture(t, source, candidate)
	return s, ctx, id, candidate
}

func publicationFixture(t *testing.T, source sources.Source, candidate articles.Candidate) (*Store, context.Context, int64) {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set TEST_DATABASE_URL for isolated PostgreSQL publication tests")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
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
	name := "acelera_publication_test_" + hex.EncodeToString(value[:])
	quoted := pgx.Identifier{name}.Sanitize()
	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+quoted); err != nil {
		admin.Close()
		t.Fatal("publication test schema creation failed")
	}
	var pool *pgxpool.Pool
	t.Cleanup(func() {
		if pool != nil {
			pool.Close()
		}
		cleanup, stop := context.WithTimeout(context.Background(), 5*time.Second)
		defer stop()
		if _, err := admin.Exec(cleanup, "DROP SCHEMA "+quoted+" CASCADE"); err != nil {
			t.Error("publication schema cleanup failed")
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
		t.Fatal("publication test pool creation failed")
	}
	for range 2 {
		must(t, database.Migrate(ctx, pool))
	}
	store := articles.Store{Pool: pool}
	must(t, store.AdmitSource(ctx, source))
	_, err = store.Save(ctx, source.ID, []articles.Candidate{candidate}, time.Now().UTC(), 0, 0)
	must(t, err)
	var id int64
	must(t, pool.QueryRow(ctx, `SELECT id FROM articles WHERE source_entry_id=$1`, candidate.ExternalID).Scan(&id))
	s := New(pool)
	// Private activation is restricted to same-package tests with a random
	// isolated schema and authored synthetic evidence. No live model is involved.
	s.enabled = true
	return s, ctx, id
}

func capture(t *testing.T, s *Store, ctx context.Context, id int64, attempt string) (verification.Request, verification.Assessment) {
	t.Helper()
	h := verificationhistory.Store{Pool: s.pool}
	c, err := h.Begin(ctx, attempt, id, verificationhistory.Versions{ExtractionPrompt: "synthetic-extract-v1", AssessmentPrompt: "synthetic-assess-v1", Model: "synthetic-model-v1"})
	must(t, err)
	subject := strings.Fields(c.Input.Title)[0]
	r := verification.Request{ArticleID: id, ContentVersion: c.Input.ContentVersion, Title: c.Input.Title, Summary: c.Input.Summary,
		Claims:   []verification.Claim{{ID: "title", Field: "title", End: len(c.Input.Title), Kind: verification.KindSubjectFact, Subject: subject}, {ID: "summary", Field: "summary", End: len(c.Input.Summary), Kind: verification.KindSubjectFact, Subject: subject}},
		Evidence: []verification.Evidence{{ID: "synthetic-evidence", URL: "https://synthetic.invalid/release", Text: c.Input.Title + " " + c.Input.Summary, RetrievedAt: time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC), Admitted: true, Primary: true, Tier: verification.TierPrimary, Domain: "synthetic.invalid", Subject: subject}}}
	snapshot, err := verification.SnapshotID(r)
	must(t, err)
	a := verification.Assessment{ContractVersion: verification.ContractVersion, SnapshotID: snapshot, Claims: []verification.ClaimAssessment{}}
	for _, c := range r.Claims {
		a.Claims = append(a.Claims, verification.ClaimAssessment{ClaimID: c.ID, Verdict: "supported", Rationale: "Synthetic supplied verdict.", Citations: []verification.Citation{{EvidenceID: r.Evidence[0].ID, Quote: r.Evidence[0].Text, Relation: "supports"}}})
	}
	return r, a
}

func complete(t *testing.T, s *Store, ctx context.Context, attempt string, r verification.Request, a verification.Assessment) {
	t.Helper()
	_, err := (verificationhistory.Store{Pool: s.pool}).RecordAssessment(ctx, attempt, r, a)
	must(t, err)
}

func state(t *testing.T, s *Store, ctx context.Context, id int64) (string, string, int) {
	t.Helper()
	var status, evidence string
	var version int
	must(t, s.pool.QueryRow(ctx, `SELECT publication_status,evidence_status,content_version FROM articles WHERE id=$1`, id).Scan(&status, &evidence, &version))
	return status, evidence, version
}

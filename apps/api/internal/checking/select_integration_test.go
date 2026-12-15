package checking

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"os"
	"strconv"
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

func selectionFixture(t *testing.T) (*pgxpool.Pool, context.Context) {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set TEST_DATABASE_URL for isolated checking selection tests")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	t.Cleanup(cancel)
	admin, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal("invalid test database configuration")
	}
	t.Cleanup(admin.Close)
	var value [8]byte
	_, _ = rand.Read(value[:])
	quoted := pgx.Identifier{"checking_" + hex.EncodeToString(value[:])}.Sanitize()
	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+quoted); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cleanup, stop := context.WithTimeout(context.Background(), 5*time.Second)
		defer stop()
		_, _ = admin.Exec(cleanup, "DROP SCHEMA "+quoted+" CASCADE")
	})
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal("invalid test database configuration")
	}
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

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// seed saves synthetic withheld candidates e1..eN with increasing publication
// times, so e<N> is the newest.
func seed(t *testing.T, pool *pgxpool.Pool, ctx context.Context, n int) map[string]int64 {
	t.Helper()
	source, err := sources.Find("infoq")
	must(t, err)
	store := articles.Store{Pool: pool}
	must(t, store.AdmitSource(ctx, source))
	base := time.Now().UTC().Add(-48 * time.Hour)
	var items []articles.Candidate
	for i := 1; i <= n; i++ {
		published := base.Add(time.Duration(i) * time.Hour)
		id := "e" + strconv.Itoa(i)
		items = append(items, articles.Candidate{ExternalID: id, URL: "https://www.infoq.com/news/synthetic-" + id + "/",
			Title: "Synthetic news " + id + ".", Summary: "Synthetic summary.", Language: "en", Published: &published})
	}
	_, err = store.Save(ctx, source.ID, items, time.Now().UTC(), 0, 0)
	must(t, err)
	ids := map[string]int64{}
	rows, err := pool.Query(ctx, `SELECT source_entry_id, id FROM articles`)
	must(t, err)
	for rows.Next() {
		var key string
		var id int64
		must(t, rows.Scan(&key, &id))
		ids[key] = id
	}
	return ids
}

func attempt(t *testing.T, pool *pgxpool.Pool, ctx context.Context, attemptID string, articleID int64, failure string) {
	t.Helper()
	history := verificationhistory.Store{Pool: pool}
	_, err := history.Begin(ctx, attemptID, articleID, verificationhistory.Versions{ExtractionPrompt: "synthetic-extract", AssessmentPrompt: "synthetic-assess", Model: "synthetic-model"})
	must(t, err)
	if failure != "" {
		_, err = history.RecordFailure(ctx, attemptID, failure)
		must(t, err)
	}
}

func TestSelectCandidatesAppliesWindowOrderAndRetryRules(t *testing.T) {
	pool, ctx := selectionFixture(t)
	ids := seed(t, pool, ctx, 8)
	// e8 is too old to check; e7 had invalid model output, which is retried; e6 used
	// all three attempts; e5 has two transient failures and stays eligible; e4
	// has an orphaned attempt from a stopped owner; e3 is published.
	_, err := pool.Exec(ctx, `UPDATE articles SET collected_at = clock_timestamp() - interval '8 days' WHERE id=$1`, ids["e8"])
	must(t, err)
	attempt(t, pool, ctx, "t-e7", ids["e7"], "invalid_assessment_output")
	for i := range 3 {
		attempt(t, pool, ctx, "t-e6-"+strconv.Itoa(i), ids["e6"], "provider_failure")
	}
	attempt(t, pool, ctx, "t-e5-1", ids["e5"], "retrieval_failure")
	attempt(t, pool, ctx, "t-e5-2", ids["e5"], "budget_exhausted")
	attempt(t, pool, ctx, "t-e4", ids["e4"], "")
	_, err = pool.Exec(ctx, `ALTER TABLE articles DISABLE TRIGGER USER`)
	must(t, err)
	_, err = pool.Exec(ctx, `UPDATE articles SET publication_status='withdrawn', evidence_status='inconclusive', withheld_reason='source_withdrawn' WHERE id=$1`, ids["e3"])
	must(t, err)
	_, err = pool.Exec(ctx, `ALTER TABLE articles ENABLE TRIGGER USER`)
	must(t, err)

	got, err := SelectCandidates(ctx, pool, MaxPerRound)
	must(t, err)
	want := []int64{ids["e7"], ids["e5"], ids["e4"], ids["e2"], ids["e1"]}
	if len(got) != len(want) {
		t.Fatalf("got %+v want %v", got, want)
	}
	for i, c := range got {
		if c.ArticleID != want[i] || c.ContentVersion != 1 {
			t.Fatalf("got %+v want %v", got, want)
		}
	}
	limited, err := SelectCandidates(ctx, pool, 2)
	must(t, err)
	if len(limited) != 2 || limited[0].ArticleID != ids["e7"] {
		t.Fatalf("limit not applied: %+v", limited)
	}
}

func TestContentChangeResetsTerminalOutcome(t *testing.T) {
	pool, ctx := selectionFixture(t)
	ids := seed(t, pool, ctx, 1)
	for i := range MaxAttempts {
		attempt(t, pool, ctx, "t-e1-"+strconv.Itoa(i), ids["e1"], "invalid_extraction_output")
	}
	if got, err := SelectCandidates(ctx, pool, MaxPerRound); err != nil || len(got) != 0 {
		t.Fatal(got, err)
	}
	source, _ := sources.Find("infoq")
	published := time.Now().UTC()
	_, err := articles.Store{Pool: pool}.Save(ctx, source.ID, []articles.Candidate{{ExternalID: "e1",
		URL: "https://www.infoq.com/news/synthetic-e1/", Title: "Synthetic news e1, corrected.", Summary: "Synthetic summary.",
		Language: "en", Published: &published}}, time.Now().UTC(), 0, 0)
	must(t, err)
	got, err := SelectCandidates(ctx, pool, MaxPerRound)
	if err != nil || len(got) != 1 || got[0].ContentVersion != 2 {
		t.Fatal("a new content version must be checkable again", got, err)
	}
}

func TestSelectCandidatesRejectsUnboundedLimits(t *testing.T) {
	for _, limit := range []int{0, MaxPerRound + 1} {
		if _, err := SelectCandidates(context.Background(), &pgxpool.Pool{}, limit); err == nil {
			t.Fatal("accepted limit", limit)
		}
	}
}

func eligibleAttempt(t *testing.T, pool *pgxpool.Pool, ctx context.Context, attemptID string, articleID int64) {
	t.Helper()
	recordAttempt(t, pool, ctx, attemptID, articleID, "supported", "eligible")
}

func recordAttempt(t *testing.T, pool *pgxpool.Pool, ctx context.Context, attemptID string, articleID int64, summaryVerdict, outcome string) {
	t.Helper()
	history := verificationhistory.Store{Pool: pool}
	c, err := history.Begin(ctx, attemptID, articleID, verificationhistory.Versions{ExtractionPrompt: "synthetic-extract", AssessmentPrompt: "synthetic-assess", Model: "synthetic-model"})
	must(t, err)
	subject := strings.Fields(c.Input.Title)[0]
	r := verification.Request{ArticleID: c.Input.ArticleID, ContentVersion: c.Input.ContentVersion, Title: c.Input.Title, Summary: c.Input.Summary,
		Claims: []verification.Claim{{ID: "title", Field: "title", End: len(c.Input.Title), Kind: verification.KindSubjectFact, Subject: subject},
			{ID: "summary", Field: "summary", End: len(c.Input.Summary), Kind: verification.KindSubjectFact, Subject: subject}},
		Evidence: []verification.Evidence{{ID: "doc", URL: "https://synthetic.invalid/release", Text: c.Input.Title + " " + c.Input.Summary,
			RetrievedAt: time.Now().UTC(), Admitted: true, Primary: true, Tier: verification.TierPrimary, Domain: "synthetic.invalid", Subject: subject}}}
	snapshot, err := verification.SnapshotID(r)
	must(t, err)
	a := verification.Assessment{ContractVersion: verification.ContractVersion, SnapshotID: snapshot}
	for _, claim := range r.Claims {
		assessed := verification.ClaimAssessment{ClaimID: claim.ID, Verdict: "supported", Rationale: "Synthetic.",
			Citations: []verification.Citation{{EvidenceID: "doc", Quote: r.Evidence[0].Text, Relation: "supports"}}}
		if claim.ID == "summary" && summaryVerdict != "supported" {
			assessed = verification.ClaimAssessment{ClaimID: claim.ID, Verdict: summaryVerdict, Rationale: "Synthetic.", Citations: []verification.Citation{}}
		}
		a.Claims = append(a.Claims, assessed)
	}
	result, err := history.RecordAssessment(ctx, attemptID, r, a)
	must(t, err)
	if result.PolicyOutcome != outcome {
		t.Fatal("fixture recorded", result.PolicyOutcome, result.Reason)
	}
}

func TestSelectionRetriesUnappliedEligibleAndIgnoresFutureDatesAndOtherSources(t *testing.T) {
	pool, ctx := selectionFixture(t)
	ids := seed(t, pool, ctx, 3)
	// e1 has an eligible result that was never applied (still withheld), so it
	// stays checkable within the attempt limit.
	eligibleAttempt(t, pool, ctx, "t-e1", ids["e1"])
	// e4 claims a publication date far in the future but was collected three
	// days ago; ordering uses the earlier of the two, so it cannot jump ahead.
	source, _ := sources.Find("infoq")
	future := time.Now().UTC().Add(30 * 24 * time.Hour)
	_, err := articles.Store{Pool: pool}.Save(ctx, source.ID, []articles.Candidate{{ExternalID: "e4",
		URL: "https://www.infoq.com/news/synthetic-e4/", Title: "Synthetic news e4.", Summary: "Synthetic summary.",
		Language: "en", Published: &future}}, time.Now().UTC(), 0, 0)
	must(t, err)
	var e4 int64
	must(t, pool.QueryRow(ctx, `UPDATE articles SET collected_at = clock_timestamp() - interval '3 days' WHERE source_entry_id='e4' RETURNING id`).Scan(&e4))
	other := sources.Source{ID: "synthetic-other", PermissionURL: "https://synthetic.invalid/terms", Name: "Synthetic other",
		FeedURL: "https://synthetic.invalid/feed", WebsiteURL: "https://synthetic.invalid/", Language: "en", ArticleHosts: []string{"synthetic.invalid"}}
	store := articles.Store{Pool: pool}
	must(t, store.AdmitSource(ctx, other))
	published := time.Now().UTC()
	_, err = store.Save(ctx, other.ID, []articles.Candidate{{ExternalID: "x1", URL: "https://synthetic.invalid/x1",
		Title: "Synthetic other news.", Summary: "Synthetic.", Language: "en", Published: &published}}, time.Now().UTC(), 0, 0)
	must(t, err)

	got, err := SelectCandidates(ctx, pool, MaxPerRound)
	must(t, err)
	want := []int64{ids["e3"], ids["e2"], ids["e1"], e4}
	if len(got) != len(want) {
		t.Fatalf("got %+v want %v", got, want)
	}
	for i, c := range got {
		if c.ArticleID != want[i] {
			t.Fatalf("got %+v want %v", got, want)
		}
	}
}

// ADR 0042: a partial result (verified title, unsupported summary) that was
// never applied stays checkable, unlike a plain withheld result.
func TestSelectionRetriesUnappliedPartialResults(t *testing.T) {
	pool, ctx := selectionFixture(t)
	ids := seed(t, pool, ctx, 1)
	recordAttempt(t, pool, ctx, "t-p1", ids["e1"], "insufficient", "withheld")
	var verified *string
	var reason string
	must(t, pool.QueryRow(ctx, `SELECT verified_summary,reason FROM verification_results WHERE attempt_id='t-p1'`).Scan(&verified, &reason))
	if verified == nil || *verified != "" {
		t.Fatalf("verified summary %v reason %s", verified, reason)
	}
	got, err := SelectCandidates(ctx, pool, MaxPerRound)
	must(t, err)
	if len(got) != 1 || got[0].ArticleID != ids["e1"] {
		t.Fatalf("unapplied partial result not retried: %+v", got)
	}
}

package verificationhistory_test

import (
	"bytes"
	"context"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/articles"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/verification"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/verificationhistory"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestHistoryCaptureOutcomeAndImmutability(t *testing.T) {
	s, ctx, id, _ := fixture(t)
	c, err := s.Begin(ctx, "attempt-1", id, versions())
	must(t, err)
	if c.Input.ContentVersion != 1 || len(c.ContentHash) != 32 || c.InputSnapshot == "" || c.SourceID != "infoq" || c.PublishedAt != nil {
		t.Fatal("capture omitted version/source/unknown-date provenance")
	}
	r, a := assessed(c)
	result, err := s.RecordAssessment(ctx, c.AttemptID, r, a)
	must(t, err)
	if result.PolicyOutcome != "eligible" || result.Reason != "offline_policy_satisfied" || result.Applicability != "current" {
		t.Fatalf("unexpected offline result: %+v", result)
	}
	assertWithheld(t, s, ctx, id)
	var manifest string
	must(t, s.Pool.QueryRow(ctx, `SELECT references_manifest::text FROM verification_results WHERE attempt_id=$1`, c.AttemptID).Scan(&manifest))
	if strings.Contains(manifest, r.Evidence[0].Text) || strings.Contains(manifest, a.Claims[0].Rationale) || !strings.Contains(manifest, "text_sha256") || !strings.Contains(manifest, r.Evidence[0].URL) || !strings.Contains(manifest, "quote_sha256") {
		t.Fatal("reference manifest lost identities or archived unpermitted text")
	}
	for _, query := range []string{
		`UPDATE verification_attempts SET title=title`,
		`DELETE FROM verification_attempts`,
		`UPDATE verification_results SET reason=reason`,
		`DELETE FROM verification_results`,
		`TRUNCATE verification_results`,
		`TRUNCATE verification_attempts,verification_results`,
	} {
		if _, err := s.Pool.Exec(ctx, query); err == nil {
			t.Fatalf("history mutation allowed: %s", query)
		}
	}
	if _, err := s.Pool.Exec(ctx, `DELETE FROM articles WHERE id=$1`, id); err == nil {
		t.Fatal("article deletion orphaned history")
	}
}

func TestRetriesRetainOriginalCaptureAndOutcome(t *testing.T) {
	s, ctx, id, candidate := fixture(t)
	c, err := s.Begin(ctx, "retry", id, versions())
	must(t, err)
	r, a := assessed(c)
	first, err := s.RecordAssessment(ctx, c.AttemptID, r, a)
	must(t, err)
	candidate.Title = "Synthetic updated beta announcement."
	_, err = (articles.Store{Pool: s.Pool}).Save(ctx, "infoq", []articles.Candidate{candidate}, time.Now().UTC(), 0, 0)
	must(t, err)
	old, err := s.Begin(ctx, c.AttemptID, id, versions())
	must(t, err)
	if old.Input != c.Input || !old.CapturedAt.Equal(c.CapturedAt) || !bytes.Equal(old.ContentHash, c.ContentHash) {
		t.Fatal("retry silently captured the new article")
	}
	replayed, err := s.RecordAssessment(ctx, c.AttemptID, r, a)
	must(t, err)
	if replayed.Applicability != first.Applicability || !replayed.CompletedAt.Equal(first.CompletedAt) {
		t.Fatal("retry rewrote a historical outcome")
	}
	a.Claims[0].Rationale = "Different synthetic rationale."
	_, err = s.RecordAssessment(ctx, c.AttemptID, r, a)
	want(t, err, verificationhistory.ErrConflict)
	v := versions()
	v.Model = "different-model"
	_, err = s.Begin(ctx, c.AttemptID, id, v)
	want(t, err, verificationhistory.ErrConflict)
	assertWithheld(t, s, ctx, id)
}

func TestStaleAssessmentCannotChangeCurrentArticle(t *testing.T) {
	s, ctx, id, candidate := fixture(t)
	c, err := s.Begin(ctx, "old-version", id, versions())
	must(t, err)
	r, a := assessed(c)
	candidate.Title = "Synthetic correction with a new condition."
	candidate.URL = "https://www.infoq.com/news/synthetic-corrected-location/"
	_, err = (articles.Store{Pool: s.Pool}).Save(ctx, "infoq", []articles.Candidate{candidate}, time.Now().UTC(), 0, 0)
	must(t, err)
	result, err := s.RecordAssessment(ctx, c.AttemptID, r, a)
	must(t, err)
	if result.Applicability != "stale" || result.ObservedVersion != 2 || result.PolicyOutcome != "eligible" {
		t.Fatalf("stale result not distinguished: %+v", result)
	}
	old, err := s.Begin(ctx, c.AttemptID, id, versions())
	must(t, err)
	if old.OriginalURL == candidate.URL {
		t.Fatal("capture lost original source URL")
	}
	fresh, err := s.Begin(ctx, "new-version", id, versions())
	must(t, err)
	if fresh.Input.ContentVersion != 2 || fresh.InputSnapshot == c.InputSnapshot {
		t.Fatal("new version reused old input identity")
	}
	// Even a correct claim manifest cannot substitute a different article version
	// into an already captured attempt.
	r2, a2 := assessed(fresh)
	_, err = s.RecordAssessment(ctx, c.AttemptID, r2, a2)
	want(t, err, verificationhistory.ErrConflict)
	assertWithheld(t, s, ctx, id)
}

func TestFailuresNegativeAndInvalidResultsAreAudited(t *testing.T) {
	s, ctx, id, _ := fixture(t)
	for _, kind := range []string{"insufficient", "contradicted", "invalid_reference", "failure"} {
		t.Run(kind, func(t *testing.T) {
			c, err := s.Begin(ctx, kind, id, versions())
			must(t, err)
			r, a := assessed(c)
			if kind == "failure" {
				result, err := s.RecordFailure(ctx, kind, "provider_failure")
				must(t, err)
				if result.RequestSnapshot != nil || result.PolicyOutcome != "failed" {
					t.Fatal("failure fabricated a completed request")
				}
				_, err = s.RecordFailure(ctx, kind, "provider_failure")
				must(t, err)
				_, err = s.RecordFailure(ctx, kind, "sensitive provider dump")
				want(t, err, verificationhistory.ErrInvalid)
			} else {
				for i := range a.Claims {
					switch kind {
					case "insufficient":
						a.Claims[i].Verdict = "insufficient"
						a.Claims[i].Citations = []verification.Citation{}
					case "contradicted":
						a.Claims[i].Verdict = "contradicted"
						a.Claims[i].Citations[0].Relation = "contradicts"
					case "invalid_reference":
						a.Claims[i].Citations[0].EvidenceID = "invented"
					}
				}
				result, err := s.RecordAssessment(ctx, kind, r, a)
				must(t, err)
				if result.PolicyOutcome != "withheld" {
					t.Fatal("negative result became eligible")
				}
			}
		})
	}
	assertWithheld(t, s, ctx, id)
}

func TestConcurrentCompletionAndContentUpdate(t *testing.T) {
	s, ctx, id, candidate := fixture(t)
	c, err := s.Begin(ctx, "concurrent", id, versions())
	must(t, err)
	r, a := assessed(c)
	results := make(chan error, 13)
	var wg sync.WaitGroup
	for range 12 {
		wg.Go(func() { _, err := s.RecordAssessment(ctx, c.AttemptID, r, a); results <- err })
	}
	wg.Go(func() {
		candidate.Title = "Synthetic concurrent correction."
		_, err := (articles.Store{Pool: s.Pool}).Save(ctx, "infoq", []articles.Candidate{candidate}, time.Now().UTC(), 0, 0)
		results <- err
	})
	wg.Wait()
	close(results)
	for err := range results {
		must(t, err)
	}
	var count int
	var applicability string
	var observedVersion int
	must(t, s.Pool.QueryRow(ctx, `SELECT count(*) FROM verification_results`).Scan(&count))
	must(t, s.Pool.QueryRow(ctx, `SELECT applicability,observed_content_version FROM verification_results WHERE attempt_id=$1`, c.AttemptID).Scan(&applicability, &observedVersion))
	if count != 1 || !(applicability == "current" && observedVersion == 1 || applicability == "stale" && observedVersion == 2) {
		t.Fatal("concurrent result not consistent with observed version")
	}
	assertWithheld(t, s, ctx, id)
}

func TestRollbackCancellationAndMissingCapture(t *testing.T) {
	s, ctx, id, _ := fixture(t)
	c, err := s.Begin(ctx, "rollback", id, versions())
	must(t, err)
	r, a := assessed(c)
	_, err = s.Pool.Exec(ctx, `CREATE FUNCTION reject_history_fixture() RETURNS trigger AS $$
        BEGIN RAISE EXCEPTION 'synthetic insert failure'; END; $$ LANGUAGE plpgsql;
        CREATE TRIGGER reject_history_fixture BEFORE INSERT ON verification_results
        FOR EACH ROW EXECUTE FUNCTION reject_history_fixture();`)
	must(t, err)
	_, err = s.RecordAssessment(ctx, c.AttemptID, r, a)
	want(t, err, verificationhistory.ErrUnavailable)
	var count int
	must(t, s.Pool.QueryRow(ctx, `SELECT count(*) FROM verification_results`).Scan(&count))
	if count != 0 {
		t.Fatal("failed record left partial history")
	}
	_, err = s.Pool.Exec(ctx, `DROP TRIGGER reject_history_fixture ON verification_results`)
	must(t, err)
	_, err = s.RecordAssessment(ctx, c.AttemptID, r, a)
	must(t, err)
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	_, err = s.Begin(canceled, "canceled", id, versions())
	want(t, err, verificationhistory.ErrUnavailable)
	_, err = s.RecordFailure(ctx, "missing-capture", "provider_failure")
	want(t, err, verificationhistory.ErrNotFound)
	assertWithheld(t, s, ctx, id)
}

func TestConcurrentBeginAndSameVersionTampering(t *testing.T) {
	s, ctx, id, _ := fixture(t)
	results := make(chan error, 12)
	var wg sync.WaitGroup
	for range 12 {
		wg.Go(func() { _, err := s.Begin(ctx, "shared-begin", id, versions()); results <- err })
	}
	wg.Wait()
	close(results)
	for err := range results {
		must(t, err)
	}
	var count int
	must(t, s.Pool.QueryRow(ctx, `SELECT count(*) FROM verification_attempts`).Scan(&count))
	if count != 1 {
		t.Fatal("concurrent begin duplicated captured input")
	}
	c, err := s.Begin(ctx, "shared-begin", id, versions())
	must(t, err)
	r, a := assessed(c)
	// Even an out-of-band write that fails to advance the content version must
	// not make an old check look applicable to different displayed text.
	_, err = s.Pool.Exec(ctx, `UPDATE articles SET title='Synthetic out-of-band change.' WHERE id=$1`, id)
	must(t, err)
	result, err := s.RecordAssessment(ctx, c.AttemptID, r, a)
	must(t, err)
	if result.Applicability != "stale" || result.ObservedVersion != 1 {
		t.Fatal("version alone accepted changed content")
	}
	assertWithheld(t, s, ctx, id)
}

func TestHistoryTransactionDeadlineAndRollback(t *testing.T) {
	s, ctx, id, _ := fixture(t)
	c, err := s.Begin(ctx, "slow-history", id, versions())
	must(t, err)
	r, a := assessed(c)
	_, err = s.Pool.Exec(ctx, `CREATE FUNCTION slow_history_fixture() RETURNS trigger AS $$
        BEGIN PERFORM pg_sleep(15); RETURN NEW; END; $$ LANGUAGE plpgsql;
        CREATE TRIGGER slow_history_fixture BEFORE INSERT ON verification_results
        FOR EACH ROW EXECUTE FUNCTION slow_history_fixture();`)
	must(t, err)
	started := time.Now()
	_, err = s.RecordAssessment(context.Background(), c.AttemptID, r, a)
	want(t, err, verificationhistory.ErrUnavailable)
	if time.Since(started) > 10*time.Second {
		t.Fatal("history SQL bypassed its transaction deadline")
	}
	var count int
	must(t, s.Pool.QueryRow(ctx, `SELECT count(*) FROM verification_results`).Scan(&count))
	if count != 0 {
		t.Fatal("canceled slow insert left a partial result")
	}
	_, err = s.Pool.Exec(ctx, `DROP TRIGGER slow_history_fixture ON verification_results`)
	must(t, err)
	_, err = s.RecordAssessment(ctx, c.AttemptID, r, a)
	must(t, err)
}

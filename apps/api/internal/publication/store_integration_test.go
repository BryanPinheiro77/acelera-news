package publication

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/articles"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/evidenceretrieval"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/sources"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/verification"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/verificationhistory"
)

func TestObservedHistoryRequiresPublicationRevalidation(t *testing.T) {
	s, ctx, id, _ := fixture(t)
	const attempt = "observed-history"
	r, assessment := capture(t, s, ctx, id, attempt)
	e := &r.Evidence[0]
	e.URL = "https://go.dev/doc/go1.99"
	var err error
	assessment.SnapshotID, err = verification.SnapshotID(r)
	must(t, err)
	policy := evidenceretrieval.Policy{RunID: "synthetic-release-run", Now: e.RetrievedAt, MaxAge: time.Minute,
		AllowsExcerpt: func(target sources.EvidenceTarget, excerpt string) bool {
			return target.URL == e.URL && excerpt == e.Text
		}}
	snapshot, err := evidenceretrieval.Capture(policy, "go", evidenceretrieval.Observation{
		Origin: evidenceretrieval.DirectOrigin, RequestedURL: e.URL, FinalURL: e.URL, ObservedAt: e.RetrievedAt,
	}, e.Text)
	must(t, err)
	history := verificationhistory.Store{Pool: s.pool}
	result, err := history.RecordObservedAssessment(ctx, attempt, r, assessment, map[string]evidenceretrieval.Snapshot{e.ID: snapshot})
	must(t, err)
	if result.PolicyOutcome != "eligible" {
		t.Fatalf("fixture must be eligible under the offline policy: %+v", result)
	}
	_, err = s.Apply(ctx, attempt)
	want(t, err, ErrConflict)
	status, evidence, _ := state(t, s, ctx, id)
	if status != "withheld" || evidence != "not_checked" {
		t.Fatal("observed result changed visibility without revalidation")
	}
}

func TestAtomicOfflinePublicationAndIdempotency(t *testing.T) {
	s, ctx, id, _ := fixture(t)
	r, a := capture(t, s, ctx, id, "positive")
	complete(t, s, ctx, "positive", r, a)
	first, err := s.Apply(ctx, "positive")
	must(t, err)
	if first.Kind != "assessment_applied" || first.Status != "published" || first.ContentVersion != 1 {
		t.Fatalf("unexpected publication: %+v", first)
	}
	status, evidence, _ := state(t, s, ctx, id)
	if status != "published" || evidence != "passed" {
		t.Fatal("event and article diverged")
	}
	items, err := (articles.Store{Pool: s.pool}).ListPublished(ctx, 10, 0)
	must(t, err)
	if len(items) != 1 || items[0].ID != id {
		t.Fatal("synthetic publication is missing from the read API")
	}
	retry, err := s.Apply(ctx, "positive")
	must(t, err)
	if retry.EventID != first.EventID || !retry.OccurredAt.Equal(first.OccurredAt) {
		t.Fatal("retry duplicated publication")
	}
	for _, query := range []string{`UPDATE publication_events SET reason=reason`, `DELETE FROM publication_events`, `TRUNCATE publication_events`} {
		if _, err := s.pool.Exec(ctx, query); err == nil {
			t.Fatalf("mutable publication history: %s", query)
		}
	}
	// Having a real pool and eligible history still does not enable the public constructor.
	if _, err := New(s.pool).Apply(ctx, "positive"); err != ErrDisabled {
		t.Fatal("constructor activated a real database path")
	}
}

func TestFailedAndInconclusiveResultsNeverNeedManualApproval(t *testing.T) {
	for _, kind := range []string{"insufficient", "contradicted", "failed"} {
		t.Run(kind, func(t *testing.T) {
			s, ctx, id, _ := fixture(t)
			r, a := capture(t, s, ctx, id, "negative")
			if kind == "failed" {
				_, err := (verificationhistory.Store{Pool: s.pool}).RecordFailure(ctx, "negative", "provider_failure")
				must(t, err)
			} else {
				for i := range a.Claims {
					if kind == "insufficient" {
						a.Claims[i].Verdict = "insufficient"
						a.Claims[i].Citations = []verification.Citation{}
					} else {
						a.Claims[i].Verdict = "contradicted"
						a.Claims[i].Citations[0].Relation = "contradicts"
					}
				}
				complete(t, s, ctx, "negative", r, a)
			}
			result, err := s.Apply(ctx, "negative")
			must(t, err)
			if result.Status != "withheld" {
				t.Fatal("negative result became public")
			}
			status, evidence, _ := state(t, s, ctx, id)
			if status != "withheld" || evidence == "passed" {
				t.Fatal("failed/inconclusive result passed evidence")
			}
		})
	}
}

func TestLaterNegativeCheckWithdrawsAndOlderResultsCannotResurrect(t *testing.T) {
	s, ctx, id, _ := fixture(t)
	r, a := capture(t, s, ctx, id, "original-positive")
	complete(t, s, ctx, "original-positive", r, a)
	_, err := s.Apply(ctx, "original-positive")
	must(t, err)
	r, a = capture(t, s, ctx, id, "new-negative")
	for i := range a.Claims {
		a.Claims[i].Verdict = "contradicted"
		a.Claims[i].Citations[0].Relation = "contradicts"
	}
	complete(t, s, ctx, "new-negative", r, a)
	negative, err := s.Apply(ctx, "new-negative")
	must(t, err)
	if negative.Status != "withdrawn" {
		t.Fatal("contradiction left published content visible")
	}
	_, err = s.Apply(ctx, "original-positive")
	must(t, err)
	status, evidence, _ := state(t, s, ctx, id)
	if status != "withdrawn" || evidence != "failed" {
		t.Fatal("replayed positive resurrected a withdrawn article")
	}
	items, err := (articles.Store{Pool: s.pool}).ListPublished(ctx, 10, 0)
	must(t, err)
	if len(items) != 0 {
		t.Fatal("withdrawn article leaked through read API")
	}
}

func TestContentCorrectionInvalidatesApprovalAndRetainsEvents(t *testing.T) {
	s, ctx, id, candidate := fixture(t)
	r, a := capture(t, s, ctx, id, "before-correction")
	complete(t, s, ctx, "before-correction", r, a)
	_, err := s.Apply(ctx, "before-correction")
	must(t, err)
	candidate.Title = "Synthetic corrected announcement with conditions."
	_, err = (articles.Store{Pool: s.pool}).Save(ctx, "infoq", []articles.Candidate{candidate}, time.Now().UTC(), 0, 0)
	must(t, err)
	status, evidence, version := state(t, s, ctx, id)
	if status != "withheld" || evidence != "not_checked" || version != 2 {
		t.Fatal("source correction kept old approval")
	}
	var from, to int
	var previous *string
	must(t, s.pool.QueryRow(ctx, `SELECT from_version,to_version,verification_attempt_id FROM publication_events WHERE kind='content_changed'`).Scan(&from, &to, &previous))
	if from != 1 || to != 2 || previous == nil || *previous != "before-correction" {
		t.Fatal("correction lost prior approval provenance")
	}
	_, err = s.Apply(ctx, "before-correction")
	must(t, err)
	status, _, _ = state(t, s, ctx, id)
	if status != "withheld" {
		t.Fatal("old event replay republished changed content")
	}
	r, a = capture(t, s, ctx, id, "corrected-check")
	complete(t, s, ctx, "corrected-check", r, a)
	_, err = s.Apply(ctx, "corrected-check")
	must(t, err)
	var events, history int
	must(t, s.pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM publication_events),(SELECT count(*) FROM verification_results)`).Scan(&events, &history))
	if events != 3 || history != 2 {
		t.Fatalf("correction overwrote history: %d %d", events, history)
	}
	// A collection heartbeat is not a content correction or publication event.
	_, err = (articles.Store{Pool: s.pool}).Save(ctx, "infoq", []articles.Candidate{candidate}, time.Now().UTC(), 0, 0)
	must(t, err)
	var after int
	must(t, s.pool.QueryRow(ctx, `SELECT count(*) FROM publication_events`).Scan(&after))
	if after != events {
		t.Fatal("unchanged collection generated a correction")
	}
}

func TestStaleAndSupersededOutcomesCannotOverrideCurrentContent(t *testing.T) {
	s, ctx, id, candidate := fixture(t)
	oldRequest, oldAssessment := capture(t, s, ctx, id, "old-version")
	complete(t, s, ctx, "old-version", oldRequest, oldAssessment)
	candidate.Title = "Synthetic second version."
	_, err := (articles.Store{Pool: s.pool}).Save(ctx, "infoq", []articles.Candidate{candidate}, time.Now().UTC(), 0, 0)
	must(t, err)
	stale, err := s.Apply(ctx, "old-version")
	must(t, err)
	if stale.Kind != "ignored_stale" || stale.ContentVersion != 2 {
		t.Fatal("old version was applied")
	}
	// Capture ordering, rather than completion arrival time, prevents an older
	// failed job from withdrawing a newer successful check of the same version.
	_, _ = capture(t, s, ctx, id, "older-job")
	r, a := capture(t, s, ctx, id, "newer-job")
	complete(t, s, ctx, "newer-job", r, a)
	_, err = s.Apply(ctx, "newer-job")
	must(t, err)
	_, err = (verificationhistory.Store{Pool: s.pool}).RecordFailure(ctx, "older-job", "provider_failure")
	must(t, err)
	superseded, err := s.Apply(ctx, "older-job")
	must(t, err)
	if superseded.Kind != "ignored_superseded" {
		t.Fatal("older failed check overrode newer evidence")
	}
	status, _, _ := state(t, s, ctx, id)
	if status != "published" {
		t.Fatal("older failure withdrew newer checked content")
	}
}

func TestWithdrawalBarrierRequiresFreshCheck(t *testing.T) {
	s, ctx, id, _ := fixture(t)
	r, a := capture(t, s, ctx, id, "initial")
	complete(t, s, ctx, "initial", r, a)
	_, err := s.Apply(ctx, "initial")
	must(t, err)
	inflightRequest, inflightAssessment := capture(t, s, ctx, id, "inflight")
	withdrawn, err := s.Withdraw(ctx, "source-signal", id, 1, "source_withdrawn")
	must(t, err)
	if withdrawn.Kind != "withdrawn" || withdrawn.Status != "withdrawn" {
		t.Fatal("source withdrawal was not recorded")
	}
	complete(t, s, ctx, "inflight", inflightRequest, inflightAssessment)
	blocked, err := s.Apply(ctx, "inflight")
	must(t, err)
	if blocked.Kind != "ignored_superseded" {
		t.Fatal("in-flight result bypassed withdrawal barrier")
	}
	_, _ = capture(t, s, ctx, id, "fresh-failure")
	_, err = (verificationhistory.Store{Pool: s.pool}).RecordFailure(ctx, "fresh-failure", "provider_failure")
	must(t, err)
	stillWithdrawn, err := s.Apply(ctx, "fresh-failure")
	must(t, err)
	if stillWithdrawn.Status != "withdrawn" {
		t.Fatal("an inconclusive check cleared withdrawal state")
	}
	r, a = capture(t, s, ctx, id, "after-signal")
	complete(t, s, ctx, "after-signal", r, a)
	_, err = s.Apply(ctx, "after-signal")
	must(t, err)
	replay, err := s.Withdraw(ctx, "source-signal", id, 1, "source_withdrawn")
	must(t, err)
	if replay.EventID != withdrawn.EventID {
		t.Fatal("withdrawal replay duplicated event")
	}
	status, _, _ := state(t, s, ctx, id)
	if status != "published" {
		t.Fatal("withdrawal retry overwrote newer checked state")
	}
	_, err = s.Withdraw(ctx, "source-signal", id, 1, "correction_pending")
	want(t, err, ErrConflict)
	_, err = s.Withdraw(ctx, "wrong-version", id, 2, "source_withdrawn")
	want(t, err, ErrConflict)
}

func TestConcurrentApplyAndCollectionNeverPublishUnexaminedVersion(t *testing.T) {
	s, ctx, id, candidate := fixture(t)
	r, a := capture(t, s, ctx, id, "concurrent")
	complete(t, s, ctx, "concurrent", r, a)
	results := make(chan error, 13)
	var wg sync.WaitGroup
	for range 12 {
		wg.Go(func() { _, err := s.Apply(ctx, "concurrent"); results <- err })
	}
	wg.Go(func() {
		candidate.Title = "Synthetic racing correction."
		_, err := (articles.Store{Pool: s.pool}).Save(ctx, "infoq", []articles.Candidate{candidate}, time.Now().UTC(), 0, 0)
		results <- err
	})
	wg.Wait()
	close(results)
	for err := range results {
		must(t, err)
	}
	status, evidence, version := state(t, s, ctx, id)
	if status != "withheld" || evidence != "not_checked" || version != 2 {
		t.Fatal("racing apply published the unchecked newer version")
	}
	var count int
	must(t, s.pool.QueryRow(ctx, `SELECT count(*) FROM publication_events WHERE action_key='apply:concurrent'`).Scan(&count))
	if count != 1 {
		t.Fatal("concurrent apply created multiple events")
	}
}

func TestEventFailureRollsBackVisibilityCorrectionAndWithdrawal(t *testing.T) {
	s, ctx, id, candidate := fixture(t)
	r, a := capture(t, s, ctx, id, "rollback")
	complete(t, s, ctx, "rollback", r, a)
	install := func() {
		_, err := s.pool.Exec(ctx, `CREATE OR REPLACE FUNCTION reject_publication_fixture() RETURNS trigger AS $$
            BEGIN RAISE EXCEPTION 'synthetic audit failure'; END; $$ LANGUAGE plpgsql;
            CREATE TRIGGER reject_publication_fixture BEFORE INSERT ON publication_events
            FOR EACH ROW EXECUTE FUNCTION reject_publication_fixture();`)
		must(t, err)
	}
	drop := func() {
		_, err := s.pool.Exec(ctx, `DROP TRIGGER reject_publication_fixture ON publication_events`)
		must(t, err)
	}
	install()
	_, err := s.Apply(ctx, "rollback")
	want(t, err, ErrUnavailable)
	status, evidence, version := state(t, s, ctx, id)
	if status != "withheld" || evidence != "not_checked" || version != 1 {
		t.Fatal("failed event left partial publication")
	}
	drop()
	_, err = s.Apply(ctx, "rollback")
	must(t, err)
	install()
	_, err = s.Withdraw(ctx, "failed-withdrawal", id, 1, "correction_pending")
	want(t, err, ErrUnavailable)
	candidate.Title = "Synthetic correction whose transaction must roll back."
	if _, err := (articles.Store{Pool: s.pool}).Save(ctx, "infoq", []articles.Candidate{candidate}, time.Now().UTC(), 0, 0); err == nil {
		t.Fatal("correction succeeded without its audit event")
	}
	status, evidence, version = state(t, s, ctx, id)
	if status != "published" || evidence != "passed" || version != 1 {
		t.Fatal("audit failure left partial withdrawal/correction")
	}
	var events int
	must(t, s.pool.QueryRow(ctx, `SELECT count(*) FROM publication_events`).Scan(&events))
	if events != 1 {
		t.Fatal("rolled-back transitions left extra events")
	}
}

func TestPublicationTransactionDeadlineAndCancellation(t *testing.T) {
	s, ctx, id, _ := fixture(t)
	r, a := capture(t, s, ctx, id, "slow")
	complete(t, s, ctx, "slow", r, a)
	_, err := s.pool.Exec(ctx, `CREATE FUNCTION slow_publication_fixture() RETURNS trigger AS $$
        BEGIN PERFORM pg_sleep(15); RETURN NEW; END; $$ LANGUAGE plpgsql;
        CREATE TRIGGER slow_publication_fixture BEFORE INSERT ON publication_events
        FOR EACH ROW EXECUTE FUNCTION slow_publication_fixture();`)
	must(t, err)
	started := time.Now()
	_, err = s.Apply(context.Background(), "slow")
	want(t, err, ErrUnavailable)
	if time.Since(started) > 10*time.Second {
		t.Fatal("publication SQL exceeded its deadline")
	}
	status, evidence, _ := state(t, s, ctx, id)
	if status != "withheld" || evidence != "not_checked" {
		t.Fatal("timed-out transaction left public state")
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	_, err = s.Apply(canceled, "slow")
	want(t, err, ErrUnavailable)
}

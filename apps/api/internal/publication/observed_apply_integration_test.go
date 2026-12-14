package publication

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/evidenceretrieval"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/sources"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/verification"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/verificationhistory"
)

func TestApplyObservedRejectsUnusableEvidence(t *testing.T) {
	for _, test := range []struct {
		name string
		want error
	}{
		{"expired snapshot", evidenceretrieval.ErrExpired},
		{"shorter current lifetime", evidenceretrieval.ErrExpired},
		{"revoked permission", evidenceretrieval.ErrPermission},
		{"changed excerpt", evidenceretrieval.ErrExcerpt},
		{"replacement observation", verificationhistory.ErrInvalid},
		{"wrong run", evidenceretrieval.ErrRun},
		{"missing excerpt", verificationhistory.ErrInvalid},
	} {
		t.Run(test.name, func(t *testing.T) {
			s, ctx, id, _ := fixture(t)
			maxAge := time.Hour
			if test.name == "expired snapshot" {
				maxAge = time.Second
			}
			const attempt = "observed"
			policy, excerpts := recordObservedResult(t, s, ctx, id, attempt, maxAge)
			switch test.name {
			case "shorter current lifetime":
				policy.MaxAge = time.Second
			case "revoked permission":
				policy.AllowsExcerpt = func(sources.EvidenceTarget, string) bool { return false }
			case "changed excerpt":
				for key, excerpt := range excerpts {
					excerpt.Text += " Changed."
					excerpts[key] = excerpt
				}
			case "replacement observation":
				for key, excerpt := range excerpts {
					ref := excerpt.Snapshot.Reference()
					policy.MaxAge *= 2
					replacement, err := evidenceretrieval.Capture(policy, "go", evidenceretrieval.Observation{
						Origin: evidenceretrieval.DirectOrigin, RequestedURL: ref.Requested.URL,
						FinalURL: ref.Final.URL, ObservedAt: ref.ObservedAt,
					}, excerpt.Text)
					must(t, err)
					excerpt.Snapshot = replacement
					excerpts[key] = excerpt
				}
			case "wrong run":
				policy.RunID = "another-run"
			case "missing excerpt":
				excerpts = nil
			}
			// The capture clock still says the snapshot is fresh. Apply must
			// substitute the current database clock, independent of this value.
			_, err := s.ApplyObserved(ctx, attempt, policy, excerpts)
			want(t, err, ErrEvidence)
			want(t, err, test.want)
			assertNoObservedApply(t, s, ctx, id)
		})
	}
}

func TestApplyObservedChecksRightsAfterArticleLock(t *testing.T) {
	s, ctx, id, _ := fixture(t)
	const attempt = "observed-wait"
	policy, excerpts := recordObservedResult(t, s, ctx, id, attempt, time.Hour)
	var revoked atomic.Bool
	var checked atomic.Bool
	policy.AllowsExcerpt = func(sources.EvidenceTarget, string) bool {
		checked.Store(true)
		return !revoked.Load()
	}

	tx, err := s.pool.Begin(ctx)
	must(t, err)
	defer func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = tx.Rollback(cleanup)
	}()
	_, err = tx.Exec(ctx, "SELECT id FROM articles WHERE id=$1 FOR UPDATE", id)
	must(t, err)
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	applied := make(chan error, 1)
	go func() {
		_, err := s.ApplyObserved(ctx, attempt, policy, excerpts)
		applied <- err
	}()
	poll := time.NewTicker(10 * time.Millisecond)
	defer poll.Stop()
	for {
		var blocked bool
		must(t, s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM pg_stat_activity
			WHERE $1::integer=ANY(pg_blocking_pids(pid)))`, tx.Conn().PgConn().PID()).Scan(&blocked))
		if blocked {
			break
		}
		select {
		case <-ctx.Done():
			t.Fatal("publication did not wait for the article lock")
		case <-poll.C:
		}
	}
	if checked.Load() {
		t.Fatal("publication checked rights before acquiring the article lock")
	}
	revoked.Store(true)
	must(t, tx.Commit(ctx))
	select {
	case err := <-applied:
		want(t, err, evidenceretrieval.ErrPermission)
	case <-ctx.Done():
		t.Fatal("publication did not finish after the article lock was released")
	}
	if !checked.Load() {
		t.Fatal("publication did not recheck rights")
	}
	assertNoObservedApply(t, s, ctx, id)
}

func recordObservedResult(t *testing.T, s *Store, ctx context.Context, id int64, attempt string, maxAge time.Duration) (
	evidenceretrieval.Policy, map[string]verificationhistory.ObservedExcerpt) {
	t.Helper()
	request, assessment := capture(t, s, ctx, id, attempt)
	item := &request.Evidence[0]
	item.URL, item.Domain = "https://go.dev/doc/go1.99", "go.dev"
	must(t, s.pool.QueryRow(ctx, "SELECT clock_timestamp() - interval '1 minute'").Scan(&item.RetrievedAt))
	var err error
	assessment.SnapshotID, err = verification.SnapshotID(request)
	must(t, err)
	policy := evidenceretrieval.Policy{RunID: "synthetic-release-run", Now: item.RetrievedAt, MaxAge: maxAge,
		AllowsExcerpt: func(target sources.EvidenceTarget, excerpt string) bool {
			return target.URL == item.URL && excerpt == item.Text
		}}
	snapshot, err := evidenceretrieval.Capture(policy, "go", evidenceretrieval.Observation{
		Origin: evidenceretrieval.DirectOrigin, RequestedURL: item.URL, FinalURL: item.URL, ObservedAt: item.RetrievedAt,
	}, item.Text)
	must(t, err)
	history := verificationhistory.Store{Pool: s.pool}
	result, err := history.RecordObservedAssessment(ctx, attempt, request, assessment, map[string]evidenceretrieval.Snapshot{item.ID: snapshot})
	must(t, err)
	if result.PolicyOutcome != "eligible" {
		t.Fatalf("fixture must be eligible under the offline policy: %+v", result)
	}
	return policy, map[string]verificationhistory.ObservedExcerpt{item.ID: {Snapshot: snapshot, Text: item.Text}}
}

func assertNoObservedApply(t *testing.T, s *Store, ctx context.Context, id int64) {
	t.Helper()
	status, evidence, _ := state(t, s, ctx, id)
	var count int
	must(t, s.pool.QueryRow(ctx, "SELECT count(*) FROM publication_events").Scan(&count))
	if status != "withheld" || evidence != "not_checked" || count != 0 {
		t.Fatalf("bad evidence changed article or event history: %s/%s, %d events", status, evidence, count)
	}
}

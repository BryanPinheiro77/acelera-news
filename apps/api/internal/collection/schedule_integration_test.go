package collection

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/platform/database"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/sources"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestScheduledConditionalResponseAndFreshness(t *testing.T) {
	var requests atomic.Int32
	var conditional atomic.Bool
	lastModified := time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC).Format(http.TimeFormat)
	schedule, ctx := scheduleFixture(t, func(w http.ResponseWriter, r *http.Request) {
		if requests.Add(1) == 1 {
			w.Header().Set("ETag", `"synthetic-v1"`)
			w.Header().Set("Last-Modified", lastModified)
			_, _ = w.Write([]byte(rssFixture))
			return
		}
		conditional.Store(r.Header.Get("If-None-Match") == `"synthetic-v1"` && r.Header.Get("If-Modified-Since") == lastModified)
		w.WriteHeader(http.StatusNotModified)
	})
	first, err := schedule.RunPass(ctx, []string{"infoq", "infoq"})
	if err != nil || first != (PassResult{Claimed: 1, Completed: 1}) {
		t.Fatal(first, err)
	}
	before := scheduledHealth(t, schedule, ctx)
	if before.LastSuccess == nil || before.LastChanged == nil {
		t.Fatal(before)
	}
	again, err := schedule.RunPass(ctx, []string{"infoq"})
	if err != nil || again != (PassResult{Skipped: 1}) || requests.Load() != 1 {
		t.Fatal(again, err)
	}
	makeCollectionDue(t, schedule, ctx)
	next, err := schedule.RunPass(ctx, []string{"infoq"})
	after := scheduledHealth(t, schedule, ctx)
	if err != nil || next != (PassResult{Claimed: 1, NotModified: 1}) || !conditional.Load() ||
		!after.LastSuccess.After(*before.LastSuccess) || !after.LastChanged.Equal(*before.LastChanged) {
		t.Fatal(next, before, after, err)
	}
	var articles, runs, totalFetched int
	if err := schedule.pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM articles),count(*),sum(fetched) FROM collection_runs`).
		Scan(&articles, &runs, &totalFetched); err != nil || articles != 1 || runs != 2 || totalFetched != 1 {
		t.Fatal(articles, runs, totalFetched, err)
	}
}

func TestScheduledBackoffRespectsServerAndSourceLimits(t *testing.T) {
	var calls atomic.Int32
	schedule, ctx := scheduleFixture(t, func(w http.ResponseWriter, _ *http.Request) {
		switch calls.Add(1) {
		case 1, 2, 3:
			w.WriteHeader(http.StatusServiceUnavailable)
		case 4:
			w.Header().Set("Retry-After", "7200")
			w.WriteHeader(http.StatusTooManyRequests)
		case 5:
			w.Header().Set("Retry-After", "5400")
			w.WriteHeader(http.StatusForbidden)
		default:
			_, _ = w.Write([]byte(rssFixture))
		}
	})
	lookup := schedule.find
	schedule.find = func(id string) (sources.Source, error) {
		source, err := lookup(id)
		source.MinCollectionInterval = 20 * time.Minute
		return source, err
	}
	for i, minutes := range []int{20, 30, 60, 120, 90, 20} {
		if i != 0 {
			makeCollectionDue(t, schedule, ctx)
		}
		result, err := schedule.RunPass(ctx, []string{"infoq"})
		if err != nil || result.Claimed != 1 || calls.Load() != int32(i+1) {
			t.Fatal(result, err, calls.Load())
		}
		health := scheduledHealth(t, schedule, ctx)
		var now time.Time
		if err := schedule.pool.QueryRow(ctx, "SELECT clock_timestamp()").Scan(&now); err != nil {
			t.Fatal(err)
		}
		want := time.Duration(minutes) * time.Minute
		if delay := health.NextDue.Sub(now); delay < want-time.Second || delay > want ||
			(i < 5 && (health.LastFailure != "http_refused" || health.ConsecutiveFailures != min(i+1, 3) || result.Failed != 1)) ||
			(i == 5 && (health.LastFailure != "" || health.ConsecutiveFailures != 0 || result.Completed != 1)) {
			t.Fatalf("pass %d: %+v, %+v", i, result, health)
		}
	}
}

func TestCompetingPassesDoNotFetchSameSource(t *testing.T) {
	entered := make(chan struct{})
	release := make(chan struct{})
	var calls atomic.Int32
	schedule, ctx := scheduleFixture(t, func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			close(entered)
		}
		select {
		case <-release:
			_, _ = w.Write([]byte(rssFixture))
		case <-r.Context().Done():
		}
	})
	first := make(chan error, 1)
	go func() {
		_, err := schedule.RunPass(ctx, []string{"infoq"})
		first <- err
	}()
	defer close(release)
	select {
	case <-entered:
	case err := <-first:
		t.Fatalf("first pass stopped before fetch: %v", err)
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	other := NewSchedule(schedule.pool, schedule.fetcher)
	other.find = schedule.find
	result, err := other.RunPass(ctx, []string{"infoq"})
	if err != nil || result != (PassResult{Skipped: 1}) || calls.Load() != 1 {
		t.Fatal(result, err, calls.Load())
	}
	// Release the simulated request and wait for the first owner to commit.
	release <- struct{}{}
	if err := <-first; err != nil {
		t.Fatal(err)
	}
}

func TestExpiredReservationRecoveryFencesStaleWriter(t *testing.T) {
	schedule, ctx := scheduleFixture(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(rssFixture))
	})
	source, _ := schedule.find("infoq")
	old, err := schedule.claim(ctx, source)
	if err != nil || old.owner == "" {
		t.Fatal(old, err)
	}
	if _, err := schedule.pool.Exec(ctx, `UPDATE collection_schedule SET lease_expires_at=clock_timestamp()-interval '1 second'`); err != nil {
		t.Fatal(err)
	}
	recovery, err := schedule.RunPass(ctx, []string{"infoq"})
	if err != nil || recovery != (PassResult{Skipped: 1}) {
		t.Fatal(recovery, err)
	}
	if health := scheduledHealth(t, schedule, ctx); health.LastFailure != "interrupted" || health.LastSuccess != nil {
		t.Fatal(health)
	}
	makeCollectionDue(t, schedule, ctx)
	newOwner, err := schedule.claim(ctx, source)
	if err != nil || newOwner.owner == "" || newOwner.owner == old.owner {
		t.Fatal(newOwner, err)
	}
	response, err := schedule.fetcher.fetch(ctx, source, feedValidators{})
	if err != nil {
		t.Fatal(err)
	}
	if err := schedule.complete(ctx, old, response); !errors.Is(err, ErrScheduleLeaseLost) {
		t.Fatal("stale owner wrote or got the wrong error", err)
	}
	if err := schedule.complete(ctx, newOwner, response); err != nil {
		t.Fatal(err)
	}
	var runs, articles int
	if err := schedule.pool.QueryRow(ctx, `SELECT count(*),(SELECT count(*) FROM articles) FROM collection_runs`).Scan(&runs, &articles); err != nil ||
		runs != 2 || articles != 1 {
		t.Fatal(runs, articles, err)
	}
}

func TestScheduledExpiredDuringWriteRollsBackCandidatesAndRun(t *testing.T) {
	schedule, ctx := scheduleFixture(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(rssFixture))
	})
	source, _ := schedule.find("infoq")
	claim, err := schedule.claim(ctx, source)
	if err != nil || claim.owner == "" {
		t.Fatal(claim, err)
	}
	response, err := schedule.fetcher.fetch(ctx, source, feedValidators{})
	if err != nil {
		t.Fatal(err)
	}
	lock, err := schedule.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Rollback(ctx)
	if _, err := lock.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('collection:infoq',0))`); err != nil {
		t.Fatal(err)
	}
	var deadline time.Time
	if err := schedule.pool.QueryRow(ctx, `UPDATE collection_schedule SET lease_expires_at=clock_timestamp()+interval '2 seconds'
		RETURNING lease_expires_at`).Scan(&deadline); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- schedule.complete(ctx, claim, response) }()
	waitCtx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	tick := time.NewTicker(10 * time.Millisecond)
	defer tick.Stop()
	var waited bool
	for {
		var blocked, expired bool
		if err := schedule.pool.QueryRow(waitCtx, `SELECT EXISTS(SELECT 1 FROM pg_stat_activity
			WHERE $1::integer=ANY(pg_blocking_pids(pid))), clock_timestamp()>=$2::timestamptz`,
			lock.Conn().PgConn().PID(), deadline).Scan(&blocked, &expired); err != nil {
			t.Fatal(err)
		}
		waited = waited || blocked
		if expired {
			break
		}
		select {
		case err := <-done:
			t.Fatalf("completion exited before the write wait: %v", err)
		case <-waitCtx.Done():
			t.Fatal(waitCtx.Err())
		case <-tick.C:
		}
	}
	if !waited {
		t.Fatal("completion did not reach candidate persistence before expiry")
	}
	if err := lock.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if err := <-done; !errors.Is(err, ErrScheduleLeaseLost) {
		t.Fatal("completion committed after lease expiry", err)
	}

	var articles, runs int
	if err := schedule.pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM articles),(SELECT count(*) FROM collection_runs)`).
		Scan(&articles, &runs); err != nil || articles != 0 || runs != 0 || scheduledHealth(t, schedule, ctx).LastSuccess != nil {
		t.Fatal(articles, runs, err)
	}
}

func scheduleFixture(t *testing.T, handler http.HandlerFunc) (*Schedule, context.Context) {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set TEST_DATABASE_URL for isolated scheduled collection tests")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	t.Cleanup(cancel)
	admin, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal("invalid test database configuration")
	}
	t.Cleanup(admin.Close)
	schema := strings.ToLower("schedule_" + rand.Text())
	quoted := pgx.Identifier{schema}.Sanitize()
	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+quoted); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cleanup, stop := context.WithTimeout(context.Background(), 5*time.Second)
		defer stop()
		if _, err := admin.Exec(cleanup, "DROP SCHEMA "+quoted+" CASCADE"); err != nil {
			t.Error(err)
		}
	})
	config, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal("invalid test database configuration")
	}
	config.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := database.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewTLSServer(handler)
	t.Cleanup(server.Close)
	schedule := NewSchedule(pool, Fetcher{Client: server.Client()})
	schedule.find = func(id string) (sources.Source, error) {
		source, err := sources.Find(id)
		source.FeedURL = server.URL
		return source, err
	}
	return schedule, ctx
}

func makeCollectionDue(t *testing.T, schedule *Schedule, ctx context.Context) {
	t.Helper()
	if _, err := schedule.pool.Exec(ctx, "UPDATE collection_schedule SET next_due_at=clock_timestamp()-interval '1 second'"); err != nil {
		t.Fatal(err)
	}
}

func scheduledHealth(t *testing.T, schedule *Schedule, ctx context.Context) SourceHealth {
	t.Helper()
	health, found, err := schedule.Health(ctx, "infoq")
	if err != nil || !found {
		t.Fatal(health, found, err)
	}
	return health
}

func TestCanceledScheduledFetchRecordsFailureWithoutWritingCandidates(t *testing.T) {
	entered := make(chan struct{})
	stopped := make(chan struct{})
	schedule, fixtureCtx := scheduleFixture(t, func(w http.ResponseWriter, r *http.Request) {
		close(entered)
		<-r.Context().Done()
		close(stopped)
	})
	ctx, cancel := context.WithCancel(fixtureCtx)
	defer cancel()
	type outcome struct {
		pass PassResult
		err  error
	}
	done := make(chan outcome, 1)
	go func() {
		pass, err := schedule.RunPass(ctx, []string{"infoq"})
		done <- outcome{pass, err}
	}()
	select {
	case <-entered:
	case <-fixtureCtx.Done():
		t.Fatal("scheduled request did not reach the local server")
	}
	cancel()
	result := <-done
	if !errors.Is(result.err, context.Canceled) || result.pass != (PassResult{Claimed: 1, Failed: 1}) {
		t.Fatal(result)
	}
	select {
	case <-stopped:
	case <-fixtureCtx.Done():
		t.Fatal("local transport did not observe cancellation")
	}
	health := scheduledHealth(t, schedule, fixtureCtx)
	var articleCount int
	if err := schedule.pool.QueryRow(fixtureCtx, "SELECT count(*) FROM articles").Scan(&articleCount); err != nil ||
		articleCount != 0 || health.LastSuccess != nil || health.LastFailure != "canceled" {
		t.Fatal(articleCount, health, err)
	}
}

func TestScheduledWorkerPastLocalDeadlineDoesNotStartTransport(t *testing.T) {
	var requests atomic.Int32
	schedule, ctx := scheduleFixture(t, func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		_, _ = w.Write([]byte(rssFixture))
	})
	source, _ := schedule.find("infoq")
	claim, err := schedule.claim(ctx, source)
	if err != nil || claim.owner == "" {
		t.Fatal(claim, err)
	}
	claim.sendBy = time.Now().Add(-time.Second)
	response, err := schedule.collectClaimed(ctx, claim)
	if err != nil || response.failure != "fetch_failed" || requests.Load() != 0 {
		t.Fatal(response, err, requests.Load())
	}
}

func TestFailedScheduledCommitDoesNotAdvanceValidatorsOrHealth(t *testing.T) {
	schedule, ctx := scheduleFixture(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("ETag", `"synthetic-v1"`)
		_, _ = w.Write([]byte(rssFixture))
	})
	if _, err := schedule.pool.Exec(ctx, `CREATE FUNCTION reject_scheduled_commit() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN RAISE EXCEPTION 'synthetic commit refusal'; END $$;
		CREATE CONSTRAINT TRIGGER reject_scheduled_commit AFTER INSERT ON collection_runs
			DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION reject_scheduled_commit()`); err != nil {
		t.Fatal(err)
	}
	result, err := schedule.RunPass(ctx, []string{"infoq"})
	if !errors.Is(err, ErrScheduleUnavailable) || result != (PassResult{Claimed: 1}) {
		t.Fatal(result, err)
	}
	var articles, runs int
	var etag string
	if err := schedule.pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM articles), (SELECT count(*) FROM collection_runs), etag
		FROM collection_schedule WHERE source_id='infoq'`).Scan(&articles, &runs, &etag); err != nil ||
		articles != 0 || runs != 0 || etag != "" || scheduledHealth(t, schedule, ctx).LastSuccess != nil {
		t.Fatal(articles, runs, etag, err)
	}
}

func TestScheduledStorageTimeoutAndCancellationPreserveOutcome(t *testing.T) {
	schedule, ctx := scheduleFixture(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(rssFixture))
	})
	source, _ := schedule.find("infoq")
	claim, err := schedule.claim(ctx, source)
	if err != nil || claim.owner == "" {
		t.Fatal(claim, err)
	}
	lock, err := schedule.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Rollback(ctx)
	if _, err := lock.Exec(ctx, "SELECT source_id FROM collection_schedule WHERE source_id='infoq' FOR UPDATE"); err != nil {
		t.Fatal(err)
	}

	canceled, cancel := context.WithCancel(ctx)
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- schedule.complete(canceled, claim, feedResponse{notModified: true}) }()
	poll := time.NewTicker(10 * time.Millisecond)
	defer poll.Stop()
	for {
		var blocked bool
		if err := schedule.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM pg_stat_activity
			WHERE $1::integer=ANY(pg_blocking_pids(pid)))`, lock.Conn().PgConn().PID()).Scan(&blocked); err != nil {
			t.Fatal(err)
		}
		if blocked {
			break
		}
		select {
		case err := <-done:
			t.Fatal("completion returned before the lock wait", err)
		case <-poll.C:
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}
	cancel()
	err = <-done
	if !errors.Is(err, context.Canceled) || !errors.Is(err, ErrScheduleUnavailable) {
		t.Fatal("canceled storage operation lost its classification", err)
	}

	var logs bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })
	// The outer context remains active. The completion's own five-second DB
	// deadline must appear as timeout while the schedule row is still locked.
	_, err = schedule.collectClaimed(ctx, claim)
	if ctx.Err() != nil || !errors.Is(err, context.DeadlineExceeded) || !errors.Is(err, ErrScheduleUnavailable) ||
		!strings.Contains(logs.String(), `"stage":"collection","outcome":"timeout"`) {
		t.Fatalf("storage deadline was not reported as timeout: %v, %s", err, logs.String())
	}
	var runs, articles int
	if err := schedule.pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM collection_runs),(SELECT count(*) FROM articles)`).
		Scan(&runs, &articles); err != nil || runs != 0 || articles != 0 {
		t.Fatal(runs, articles, err)
	}
}

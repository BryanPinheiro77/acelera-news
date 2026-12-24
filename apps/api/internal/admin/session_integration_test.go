package admin

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/articles"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/collection"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/platform/database"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/sources"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func fixture(t *testing.T) (*pgxpool.Pool, context.Context) {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set TEST_DATABASE_URL for isolated PostgreSQL admin tests")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	t.Cleanup(cancel)
	root, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal("invalid integration database configuration")
	}
	var value [8]byte
	rand.Read(value[:])
	name := pgx.Identifier{"acelera_admin_test_" + hex.EncodeToString(value[:])}.Sanitize()
	if _, err := root.Exec(ctx, "CREATE SCHEMA "+name); err != nil {
		root.Close()
		t.Fatal("admin test schema creation failed")
	}
	cfg, _ := pgxpool.ParseConfig(dsn)
	cfg.ConnConfig.RuntimeParams["search_path"] = strings.Trim(name, `"`)
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	t.Cleanup(func() {
		if pool != nil {
			pool.Close()
		}
		cleanup, stop := context.WithTimeout(context.Background(), 5*time.Second)
		defer stop()
		_, _ = root.Exec(cleanup, "DROP SCHEMA "+name+" CASCADE")
		root.Close()
	})
	if err != nil {
		t.Fatal("admin test pool creation failed")
	}
	if err := database.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	return pool, ctx
}

func configured(t *testing.T, pool *pgxpool.Pool, password string) Auth {
	t.Helper()
	encoded, err := HashPassword(password)
	if err != nil {
		t.Fatal(err)
	}
	auth, err := NewAuth(pool, encoded)
	if err != nil {
		t.Fatal(err)
	}
	return auth
}

func TestSessionLifecycle(t *testing.T) {
	pool, ctx := fixture(t)
	auth := configured(t, pool, testPassword)
	if _, err := auth.Login(ctx, "203.0.113.1", "wrong synthetic passphrase"); !errors.Is(err, ErrInvalid) {
		t.Fatalf("wrong password: %v", err)
	}
	token, err := auth.Login(ctx, "203.0.113.1", testPassword)
	if err != nil {
		t.Fatal(err)
	}
	var failures int
	must(t, pool.QueryRow(ctx, `SELECT count(*) FROM admin_login_failures`).Scan(&failures))
	if failures != 0 {
		t.Fatal("a successful login keeps the client's failures")
	}
	var stored []byte
	must(t, pool.QueryRow(ctx, `SELECT token_hash FROM admin_sessions`).Scan(&stored))
	if strings.Contains(string(stored), token) {
		t.Fatal("the raw token was stored")
	}
	must(t, auth.Authorize(ctx, token))
	for _, bad := range []string{"", "not-a-token", strings.Repeat("A", 43)} {
		if err := auth.Authorize(ctx, bad); !errors.Is(err, ErrUnauthorized) {
			t.Errorf("token %q: %v", bad, err)
		}
	}
	// A new password ends every session issued under the old one.
	if err := configured(t, pool, "another synthetic passphrase").Authorize(ctx, token); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("old-password session: %v", err)
	}
	must(t, auth.Logout(ctx, token))
	if err := auth.Authorize(ctx, token); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("after logout: %v", err)
	}
}

func TestSessionsExpire(t *testing.T) {
	pool, ctx := fixture(t)
	auth := configured(t, pool, testPassword)
	for _, age := range []string{
		`UPDATE admin_sessions SET created_at=now()-interval '13 hours', expires_at=now()-interval '1 hour', last_seen_at=now()`,
		`UPDATE admin_sessions SET last_seen_at=now()-interval '3 hours'`,
	} {
		token, err := auth.Login(ctx, "203.0.113.2", testPassword)
		must(t, err)
		_, err = pool.Exec(ctx, age)
		must(t, err)
		if err := auth.Authorize(ctx, token); !errors.Is(err, ErrUnauthorized) {
			t.Errorf("%s: %v", age, err)
		}
	}
	// Activity after the refresh interval moves the idle clock.
	token, err := auth.Login(ctx, "203.0.113.2", testPassword)
	must(t, err)
	_, err = pool.Exec(ctx, `UPDATE admin_sessions SET last_seen_at=now()-interval '10 minutes'`)
	must(t, err)
	must(t, auth.Authorize(ctx, token))
	var idle time.Duration
	must(t, pool.QueryRow(ctx, `SELECT extract(epoch FROM now()-last_seen_at)::bigint * 1000000000 FROM admin_sessions`).Scan(&idle))
	if idle > time.Minute {
		t.Fatalf("idle clock not refreshed: %s", idle)
	}
}

func TestFailedLoginsAreThrottled(t *testing.T) {
	pool, ctx := fixture(t)
	auth := configured(t, pool, testPassword)
	for range clientFailures {
		if _, err := auth.Login(ctx, "203.0.113.3", "wrong synthetic passphrase"); !errors.Is(err, ErrInvalid) {
			t.Fatal(err)
		}
	}
	if _, err := auth.Login(ctx, "203.0.113.3", testPassword); !errors.Is(err, ErrLimited) {
		t.Fatalf("throttled client got %v", err)
	}
	if _, err := auth.Login(ctx, "203.0.113.4", testPassword); err != nil {
		t.Fatalf("another client: %v", err)
	}
	// Guesses spread over many addresses meet the overall ceiling.
	_, err := pool.Exec(ctx, `INSERT INTO admin_login_failures(client) SELECT '198.51.100.' || g FROM generate_series(1, $1) g`, totalFailures)
	must(t, err)
	if _, err := auth.Login(ctx, "203.0.113.5", testPassword); !errors.Is(err, ErrLimited) {
		t.Fatalf("overall ceiling: %v", err)
	}
	_, err = pool.Exec(ctx, `UPDATE admin_login_failures SET failed_at=now()-interval '16 minutes'`)
	must(t, err)
	if _, err := auth.Login(ctx, "203.0.113.3", testPassword); err != nil {
		t.Fatalf("after the window: %v", err)
	}
}

func TestOverviewListsCurrentSubscribers(t *testing.T) {
	pool, ctx := fixture(t)
	_, err := pool.Exec(ctx, `INSERT INTO newsletter_subscriptions(id, recipient_key, email, state, consent_version, pending_since, confirmed_at, confirmation_hash, confirmation_expires_at) VALUES
		(repeat('a',32), decode(repeat('01',32),'hex'), 'active@example.test', 'active', 'v1', NULL, now(), NULL, NULL),
		(repeat('b',32), decode(repeat('02',32),'hex'), 'pending@example.test', 'pending', 'v1', now(), NULL, decode(repeat('03',32),'hex'), now()+interval '1 day'),
		(repeat('c',32), decode(repeat('04',32),'hex'), NULL, 'canceled', 'v1', NULL, NULL, NULL, NULL)`)
	must(t, err)
	view, err := ReadOverview(ctx, pool)
	must(t, err)
	n := view.Newsletter
	if n.Active != 1 || n.Pending != 1 || n.Canceled != 1 || len(n.Subscribers) != 2 {
		t.Fatalf("newsletter %+v", n)
	}
	for _, s := range n.Subscribers {
		if s.Email == "" || (s.State == "active") != (s.ConfirmedAt != nil) {
			t.Errorf("subscriber %+v", s)
		}
	}
}

// Attribution and primary-source publication are audited as state_changed,
// checking as assessment_applied; the 24-hour breakdown counts every entry
// into published by its path, and nothing else.
func TestOverviewCountsEveryPublicationPath(t *testing.T) {
	pool, ctx := fixture(t)
	store := articles.Store{Pool: pool}
	source, err := sources.Find("infoq")
	must(t, err)
	must(t, store.AdmitSource(ctx, source))
	var candidates []articles.Candidate
	for i := range 3 {
		candidates = append(candidates, articles.Candidate{ExternalID: fmt.Sprintf("synthetic-admin-%d", i),
			URL: fmt.Sprintf("https://www.infoq.com/news/synthetic-admin-%d/", i), Title: "Synthetic story.", Summary: "Synthetic summary.", Language: "en"})
	}
	_, err = store.Save(ctx, source.ID, candidates, time.Now().UTC(), 0, 0)
	must(t, err)
	publish := func(entry, reason, key string) {
		_, err := pool.Exec(ctx, `UPDATE articles SET publication_status='published', evidence_status='passed', withheld_reason=$2,
			publication_action_key=$3, display_summary=summary WHERE source_entry_id=$1`, entry, reason, key)
		must(t, err)
	}
	publish("synthetic-admin-0", "source_attributed", "attributed:synthetic-0")
	publish("synthetic-admin-1", "primary_source", "primary:synthetic-1")
	// A later state change of a published story is not a new publication.
	publish("synthetic-admin-1", "primary_source", "primary:synthetic-1-again")
	view, err := ReadOverview(ctx, pool)
	must(t, err)
	got := view.Articles.Published24h
	if len(got) != 2 || got["source_attributed"] != 1 || got["primary_source"] != 1 || view.Articles.Published != 2 {
		t.Fatalf("published %d, by reason %v", view.Articles.Published, got)
	}
}

func TestHandlerRequiresASession(t *testing.T) {
	pool, ctx := fixture(t)
	auth := configured(t, pool, testPassword)
	calls := 0
	handler := Handler(auth, func(ctx context.Context) (Overview, error) {
		calls++
		return ReadOverview(ctx, pool)
	})
	serve := func(method, path, body, token string) *httptest.ResponseRecorder {
		request := httptest.NewRequestWithContext(ctx, method, path, strings.NewReader(body))
		if token != "" {
			request.Header.Set("Authorization", "Bearer "+token)
		}
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, request)
		return recorder
	}
	if code := serve("GET", "/v1/admin/overview", "", "").Code; code != http.StatusUnauthorized || calls != 0 {
		t.Fatalf("anonymous overview: %d", code)
	}
	for _, body := range []string{"", "{}", `{"password":"x","extra":1}`, `{"password":` + strings.Repeat("a", 3000) + `}`} {
		if code := serve("POST", "/v1/admin/login", body, "").Code; code != http.StatusBadRequest {
			t.Errorf("body %.40q: %d", body, code)
		}
	}
	if code := serve("POST", "/v1/admin/login", `{"password":"wrong synthetic passphrase"}`, "").Code; code != http.StatusUnauthorized {
		t.Fatalf("wrong password: %d", code)
	}
	login := serve("POST", "/v1/admin/login", `{"password":"`+testPassword+`"}`, "")
	token := strings.TrimSuffix(strings.TrimPrefix(strings.TrimSpace(login.Body.String()), `{"token":"`), `"}`)
	if login.Code != http.StatusOK || len(token) != 43 || login.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("login %d %s", login.Code, login.Body)
	}
	if code := serve("GET", "/v1/admin/overview", "", token).Code; code != http.StatusOK || calls != 1 {
		t.Fatalf("overview: %d", code)
	}
	// Only the Bearer scheme carries the token; rejections neither read the
	// overview nor refresh the session's idle clock.
	_, err := pool.Exec(ctx, `UPDATE admin_sessions SET last_seen_at=now()-interval '10 minutes'`)
	must(t, err)
	for _, header := range []string{token, "bearer " + token, "Basic " + token, "Bearer  " + token, "Token " + token} {
		request := httptest.NewRequestWithContext(ctx, "GET", "/v1/admin/overview", nil)
		request.Header.Set("Authorization", header)
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, request)
		if recorder.Code != http.StatusUnauthorized || calls != 1 {
			t.Errorf("header %.12q: %d, %d overview reads", header, recorder.Code, calls)
		}
	}
	var refreshed bool
	must(t, pool.QueryRow(ctx, `SELECT last_seen_at > now()-interval '1 minute' FROM admin_sessions`).Scan(&refreshed))
	if refreshed {
		t.Fatal("a rejected request refreshed the session")
	}
	if code := serve("POST", "/v1/admin/logout", "", token).Code; code != http.StatusNoContent {
		t.Fatalf("logout: %d", code)
	}
	if code := serve("GET", "/v1/admin/overview", "", token).Code; code != http.StatusUnauthorized {
		t.Fatalf("after logout: %d", code)
	}
	disabled := Handler(Auth{}, nil)
	recorder := httptest.NewRecorder()
	disabled.ServeHTTP(recorder, httptest.NewRequest("POST", "/v1/admin/login", strings.NewReader(`{"password":"x"}`)))
	if recorder.Code != http.StatusNotFound {
		t.Fatalf("disabled panel: %d", recorder.Code)
	}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// Issue #203: only checked items kept off the site in the last 7 days are
// listed, newest first, with the source name and reason.
func TestOverviewListsRecentlyWithheldItems(t *testing.T) {
	pool, ctx := fixture(t)
	store := articles.Store{Pool: pool}
	source, err := sources.Find("infoq")
	must(t, err)
	must(t, store.AdmitSource(ctx, source))
	var candidates []articles.Candidate
	for i := range 5 {
		candidates = append(candidates, articles.Candidate{ExternalID: fmt.Sprintf("synthetic-withheld-%d", i),
			URL: fmt.Sprintf("https://www.infoq.com/news/synthetic-withheld-%d/", i), Title: fmt.Sprintf("Synthetic story %d.", i), Summary: "Synthetic summary.", Language: "en"})
	}
	_, err = store.Save(ctx, source.ID, candidates, time.Now().UTC(), 0, 0)
	must(t, err)
	set := func(entry, status, evidence, reason, age string) {
		_, err := pool.Exec(ctx, `UPDATE articles SET publication_status=$2, evidence_status=$3, withheld_reason=$4,
			collected_at=now()-$5::interval, display_summary=CASE WHEN $2='published' THEN summary END WHERE source_entry_id=$1`, entry, status, evidence, reason, age)
		must(t, err)
	}
	set("synthetic-withheld-0", "withheld", "inconclusive", "out_of_scope", "2 hours")
	set("synthetic-withheld-1", "withheld", "not_checked", "evidence_policy_pending", "1 hour") // Not checked yet.
	set("synthetic-withheld-2", "withheld", "inconclusive", "retrieval_failure", "8 days")      // Too old.
	set("synthetic-withheld-3", "published", "passed", "", "1 hour")
	set("synthetic-withheld-4", "withheld", "failed", "contradictory_evidence", "1 hour")
	view, err := ReadOverview(ctx, pool)
	must(t, err)
	if len(view.Withheld) != 2 || view.Withheld[0].Title != "Synthetic story 4." || view.Withheld[0].Reason != "contradictory_evidence" ||
		view.Withheld[1].Reason != "out_of_scope" || view.Withheld[0].Source != source.Name ||
		view.Withheld[0].URL != "https://www.infoq.com/news/synthetic-withheld-4/" || view.Withheld[0].CheckedAt != nil {
		t.Fatalf("%+v", view.Withheld)
	}
}

func TestOverviewBoundsWithheldListBytes(t *testing.T) {
	pool, ctx := fixture(t)
	store := articles.Store{Pool: pool}
	source, err := sources.Find("infoq")
	must(t, err)
	must(t, store.AdmitSource(ctx, source))
	// Admitted long titles and URLs full of '&', which JSON escapes to \u0026.
	var feed strings.Builder
	feed.WriteString(`<?xml version="1.0"?><rss version="2.0"><channel><title>Synthetic</title>`)
	for i := range 100 {
		fmt.Fprintf(&feed, `<item><guid>synthetic-long-%d</guid><title>%s</title><link>https://www.infoq.com/news/synthetic-long-%d/?q=%s</link><description>Synthetic.</description></item>`,
			i, strings.Repeat("&amp;", 490), i, strings.Repeat("&amp;a", 1900))
	}
	feed.WriteString(`</channel></rss>`)
	now := time.Now().UTC()
	batch, err := collection.Parse([]byte(feed.String()), source, now)
	must(t, err)
	if len(batch.Items) != 100 {
		t.Fatalf("parsed %d items, rejected %d", len(batch.Items), batch.Rejected)
	}
	_, err = store.Save(ctx, source.ID, batch.Items, now, 0, 0)
	must(t, err)
	_, err = pool.Exec(ctx, `UPDATE articles SET publication_status='withheld', evidence_status='inconclusive', withheld_reason='out_of_scope'`)
	must(t, err)
	view, err := ReadOverview(ctx, pool)
	must(t, err)
	list, err := json.Marshal(view.Withheld)
	must(t, err)
	whole, err := json.Marshal(view)
	must(t, err)
	if !view.WithheldPartial || len(view.Withheld) == 0 || len(view.Withheld) >= 100 || len(list) > MaxWithheldBytes || len(whole) > 1<<20 {
		t.Fatalf("partial=%v items=%d list=%d whole=%d", view.WithheldPartial, len(view.Withheld), len(list), len(whole))
	}
}

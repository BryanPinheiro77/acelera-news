package accounts

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/platform/database"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	email    = "reader@example.test"
	password = "synthetic password for tests"
)

// fakeSender is the synthetic transport: it records the code each email
// carries, as the reader would read it from the link.
type fakeSender struct {
	token      string
	calls      int
	err        error
	rejected   bool
	resetToken string
	resetCalls int
	mails      []Mail
}

func (f *fakeSender) SendAccountMail(_ context.Context, m Mail) (bool, error) {
	f.mails = append(f.mails, m)
	if _, code, ok := strings.Cut(m.Text, "/account/reset-password#reset="); ok {
		f.resetToken, _, _ = strings.Cut(code, "\n")
		f.resetCalls++
	} else if _, code, ok := strings.Cut(m.Text, "/account/confirm#verify="); ok {
		f.token, _, _ = strings.Cut(code, "\n")
		f.calls++
	}
	return f.rejected, f.err
}

var testMailSecret = []byte(strings.Repeat("synthetic-mail-secret", 2))

func mailerFor(f *fakeSender) *Mailer {
	return NewMailer(f, testMailSecret, "https://site.example.test")
}

// flush runs one delivery pass, as the background mailer would.
func flush(t *testing.T, ctx context.Context, s *Service) {
	t.Helper()
	if _, err := s.deliverDue(ctx); err != nil {
		t.Fatal(err)
	}
}

func isolatedPool(t *testing.T) (*pgxpool.Pool, context.Context) {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set TEST_DATABASE_URL for isolated account tests")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	t.Cleanup(cancel)
	admin, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(admin.Close)
	schema := pgx.Identifier{"accounts_" + rand.Text()}.Sanitize()
	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cleanup, stop := context.WithTimeout(context.Background(), 5*time.Second)
		defer stop()
		if _, err := admin.Exec(cleanup, "DROP SCHEMA "+schema+" CASCADE"); err != nil {
			t.Error(err)
		}
	})
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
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

func accountRequest(handler http.Handler, method, path string, input map[string]string, token string) *httptest.ResponseRecorder {
	body, _ := json.Marshal(input)
	request := httptest.NewRequest(method, "/v1/accounts/"+path, bytes.NewReader(body))
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response
}

func TestRegistrationDisabledInRuntimeComposition(t *testing.T) {
	handler := New(nil, nil).Handler()
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		response := accountRequest(handler, method, "register", map[string]string{"email": email}, "")
		if response.Code != http.StatusNotFound {
			t.Fatalf("registration status = %d", response.Code)
		}
	}
	response := accountRequest(handler, http.MethodPost, "verify", map[string]string{"token": "ignored", "password": password}, "")
	if response.Code != http.StatusNotFound {
		t.Fatalf("verification status = %d", response.Code)
	}
}

func TestAccountFlow(t *testing.T) {
	const flowPassword = "long-enough!"
	pool, ctx := isolatedPool(t)
	sender := &fakeSender{}
	service := New(pool, mailerFor(sender))
	handler := service.Handler()
	run := func(method, path string, input map[string]string, token string, status int) *httptest.ResponseRecorder {
		t.Helper()
		response := accountRequest(handler, method, path, input, token)
		if response.Code != status || response.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("%s %s: status %d, want %d with no-store", method, path, response.Code, status)
		}
		return response
	}
	registration := map[string]string{"email": " Reader@Example.TEST "}
	credentials := map[string]string{"email": email, "password": flowPassword}
	accepted := run("POST", "register", registration, "", 202)
	run("POST", "login", credentials, "", 401)
	run("POST", "register", registration, "", 202)
	flush(t, ctx, service)
	if sender.calls != 1 || strings.Contains(accepted.Body.String(), sender.token) {
		t.Fatal("duplicate delivery or verification token returned in HTTP response")
	}

	var storedTokenHash []byte
	if err := pool.QueryRow(ctx, "SELECT token_hash FROM account_email_verifications WHERE email = $1", email).Scan(&storedTokenHash); err != nil {
		t.Fatal(err)
	}
	hash, _ := tokenHash(sender.token)
	if !bytes.Equal(hash, storedTokenHash) {
		t.Fatal("stored verification token hash mismatch")
	}

	fakeToken, _ := newToken()
	run("POST", "verify", map[string]string{"token": fakeToken, "password": flowPassword}, "", 401)
	run("GET", "verify", nil, "", 405)
	run("POST", "verify", map[string]string{"token": sender.token, "password": strings.Repeat("x", 11)}, "", 400)

	verification := map[string]string{"token": sender.token, "password": flowPassword}
	statuses := make(chan int, 2)
	var workers sync.WaitGroup
	for range 2 {
		workers.Go(func() {
			statuses <- accountRequest(handler, "POST", "verify", verification, "").Code
		})
	}
	workers.Wait()
	first, second := <-statuses, <-statuses
	if !((first == 204 && second == 401) || (first == 401 && second == 204)) {
		t.Fatalf("concurrent verification statuses %d and %d", first, second)
	}
	repeated := run("POST", "register", registration, "", 202)
	flush(t, ctx, service)
	if sender.calls != 1 || repeated.Body.String() != accepted.Body.String() {
		t.Fatal("existing account returned a different registration response or sent email")
	}

	var encoded string
	if err := pool.QueryRow(ctx, "SELECT password_hash FROM account_passwords").Scan(&encoded); err != nil {
		t.Fatal(err)
	}
	if _, valid := verifyPassword(flowPassword, encoded); encoded == flowPassword || !valid || encoded == hashPassword(flowPassword) {
		t.Fatal("stored passwords must be salted and verifiable")
	}
	run("POST", "login", map[string]string{"email": email, "password": "wrong"}, "", 401)

	signIn := func() string {
		t.Helper()
		response := run("POST", "login", credentials, "", 200)
		if response.Header().Get("Set-Cookie") != "" {
			t.Fatal("Go must not set the browser cookie")
		}
		var body struct{ Token string }
		if json.NewDecoder(response.Body).Decode(&body) != nil || body.Token == "" {
			t.Fatal("missing server-to-server session token")
		}
		return body.Token
	}
	token := signIn()
	another := signIn()
	if token == another {
		t.Fatal("each login must issue a new token")
	}
	run("GET", "session", nil, "", 401)
	request := httptest.NewRequest("GET", "/v1/accounts/session", nil)
	request.AddCookie(&http.Cookie{Name: "acelera-session", Value: token})
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != 401 {
		t.Fatal("Go should ignore browser cookies")
	}
	run("GET", "session", nil, token, 200)
	run("GET", "logout", nil, token, 405)
	run("POST", "logout", nil, token, 204)
	run("POST", "logout", nil, token, 204)
	run("GET", "session", nil, token, 401)
	// Refreshing a revoked or unknown session is denied, not a silent success.
	run("POST", "session", nil, token, 401)
	unknown, _ := newToken()
	run("POST", "session", nil, unknown, 401)
	run("GET", "session", nil, another, 200)

	anotherHash, _ := tokenHash(another)
	setSeen := func(age time.Duration) time.Time {
		t.Helper()
		var seen time.Time
		err := pool.QueryRow(ctx, `UPDATE account_sessions SET last_seen_at = statement_timestamp() - $2::interval
			WHERE token_hash = $1 RETURNING last_seen_at`, anotherHash, age.String()).Scan(&seen)
		if err != nil {
			t.Fatal(err)
		}
		return seen
	}
	previous := setSeen(6 * time.Minute)
	run("GET", "session", nil, another, 200)
	var seen time.Time
	if err := pool.QueryRow(ctx, "SELECT last_seen_at FROM account_sessions WHERE token_hash = $1", anotherHash).Scan(&seen); err != nil || !seen.Equal(previous) {
		t.Fatalf("GET modified last_seen_at or lookup failed: %v", err)
	}
	run("POST", "session", nil, another, 204)
	if err := pool.QueryRow(ctx, "SELECT last_seen_at FROM account_sessions WHERE token_hash = $1", anotherHash).Scan(&seen); err != nil || !seen.After(previous) {
		t.Fatalf("POST did not refresh idle expiry: %v", err)
	}
	run("POST", "session", nil, another, 204)
	var repeatedSeen time.Time
	if err := pool.QueryRow(ctx, "SELECT last_seen_at FROM account_sessions WHERE token_hash = $1", anotherHash).Scan(&repeatedSeen); err != nil || !seen.Equal(repeatedSeen) {
		t.Fatalf("POST wrote before the refresh interval: %v", err)
	}
	setSeen(25 * time.Hour)
	// An idle-expired session is not refreshed and is reported as signed out.
	run("POST", "session", nil, another, 401)
	run("GET", "session", nil, another, 401)
	// At the absolute edge, the last activity still falls inside the idle window.
	if _, err := pool.Exec(ctx, `UPDATE account_sessions
		SET last_seen_at = statement_timestamp() - interval '2 hours',
		expires_at = statement_timestamp() - interval '1 hour' WHERE token_hash = $1`, anotherHash); err != nil {
		t.Fatal(err)
	}
	run("GET", "session", nil, another, 401)
}

func TestVerificationExpiryAndDeliveryLimit(t *testing.T) {
	pool, ctx := isolatedPool(t)
	sender := &fakeSender{err: errors.New("synthetic delivery error")}
	service := New(pool, mailerFor(sender))
	if err := service.register(ctx, email, ""); err != nil {
		t.Fatal("delivery errors must preserve the generic registration response")
	}
	flush(t, ctx, service)
	if _, err := pool.Exec(ctx, `UPDATE account_email_verifications
		SET requested_at = statement_timestamp() - interval '31 minutes',
		expires_at = statement_timestamp() - interval '1 minute'`); err != nil {
		t.Fatal(err)
	}
	if err := service.verifyEmail(ctx, sender.token, password); !errors.Is(err, errDenied) {
		t.Fatal("expired verification token was not rejected")
	}
	if err := service.register(ctx, email, ""); err != nil {
		t.Fatal(err)
	}
	flush(t, ctx, service)
	if sender.calls != 2 {
		t.Fatal("verification must be retryable after the cooldown")
	}
	if _, err := pool.Exec(ctx, `UPDATE account_request_limits SET attempts = 20
		WHERE operation = 'register'`); err != nil {
		t.Fatal(err)
	}
	response := accountRequest(service.Handler(), "POST", "register", map[string]string{"email": "other@example.test"}, "")
	flush(t, ctx, service)
	if response.Code != 429 || sender.calls != 2 {
		t.Fatal("request beyond the email budget must have no delivery")
	}
}

func BenchmarkPasswordHash(b *testing.B) {
	for b.Loop() {
		hashPassword(password)
	}
}

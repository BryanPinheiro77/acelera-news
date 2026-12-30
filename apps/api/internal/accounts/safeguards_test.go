package accounts

import (
	"bytes"
	"context"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/platform/clientlimit"
)

func fromClient(handler http.Handler, path, client string, input map[string]string) *httptest.ResponseRecorder {
	body, _ := json.Marshal(input)
	request := httptest.NewRequest(http.MethodPost, "/v1/accounts/"+path, bytes.NewReader(body))
	request.Header.Set(clientlimit.Header, client)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response
}

func TestEmailRequestsAreLimitedPerClient(t *testing.T) {
	pool, _ := isolatedPool(t)
	handler := New(pool, mailerFor(&fakeSender{})).Handler()
	for i := range emailRequestBurst {
		if code := fromClient(handler, "register", "203.0.113.7", map[string]string{"email": fmt.Sprintf("r%d@example.test", i)}).Code; code != http.StatusAccepted {
			t.Fatalf("request %d of the burst: %d", i+1, code)
		}
	}
	limited := fromClient(handler, "password/request-reset", "203.0.113.7", map[string]string{"email": email})
	if limited.Code != http.StatusTooManyRequests || limited.Header().Get("Retry-After") != "600" || limited.Body.Len() != 0 {
		t.Fatalf("over the burst: %d, Retry-After %q", limited.Code, limited.Header().Get("Retry-After"))
	}
	if code := fromClient(handler, "register", "198.51.100.9", map[string]string{"email": email}).Code; code != http.StatusAccepted {
		t.Fatalf("another client was limited: %d", code)
	}
	// One IPv6 /64 is one client.
	for i := range emailRequestBurst {
		fromClient(handler, "register", fmt.Sprintf("2001:db8:1:2::%x", i+1), map[string]string{"email": fmt.Sprintf("v%d@example.test", i)})
	}
	if code := fromClient(handler, "register", "2001:db8:1:2:ffff::1", map[string]string{"email": email}).Code; code != http.StatusTooManyRequests {
		t.Fatalf("a /64 escaped its shared bucket: %d", code)
	}
}

func TestCredentialRequestsAreLimitedPerClientWithoutLockingTheAccount(t *testing.T) {
	pool, ctx := isolatedPool(t)
	seedAccount(t, ctx, pool, email)
	s := New(pool, nil)
	// A frozen clock: ten Argon2id hashes can outlast the six-second refill.
	frozen := time.Now()
	s.clients = newClientLimits(func() time.Time { return frozen })
	handler := s.Handler()
	wrong := map[string]string{"email": email, "password": "wrong"}
	for i := range credentialRequestBurst {
		if code := fromClient(handler, "login", "203.0.113.7", wrong).Code; code != http.StatusUnauthorized {
			t.Fatalf("attempt %d: %d", i+1, code)
		}
	}
	if code := fromClient(handler, "login", "203.0.113.7", map[string]string{"email": email, "password": password}).Code; code != http.StatusTooManyRequests {
		t.Fatalf("over the burst: %d", code)
	}
	// The account itself stays usable from elsewhere.
	if code := fromClient(handler, "login", "198.51.100.9", map[string]string{"email": email, "password": password}).Code; code != http.StatusOK {
		t.Fatalf("owner locked out by another client's failures: %d", code)
	}
	// Session reads are never limited per client.
	for range 3 * credentialRequestBurst {
		request := httptest.NewRequest(http.MethodGet, "/v1/accounts/session", nil)
		request.Header.Set(clientlimit.Header, "203.0.113.7")
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code == http.StatusTooManyRequests {
			t.Fatal("session read was limited")
		}
	}
}

type fixedBreach struct {
	breached bool
	err      error
	seen     []string
}

func (f *fixedBreach) Breached(_ context.Context, password string) (bool, error) {
	f.seen = append(f.seen, password)
	return f.breached, f.err
}

func TestBreachedPasswordsAreRefusedAndTheCheckFailsOpen(t *testing.T) {
	pool, ctx := isolatedPool(t)
	sender := &fakeSender{}
	checker := &fixedBreach{breached: true}
	s := New(pool, mailerFor(sender)).WithBreachCheck(checker)
	handler := s.Handler()
	if err := s.register(ctx, email, ""); err != nil {
		t.Fatal(err)
	}
	flush(t, ctx, s)
	response := accountRequest(handler, "POST", "verify", map[string]string{"token": sender.token, "password": password}, "")
	if response.Code != http.StatusUnprocessableEntity || response.Body.Len() != 0 {
		t.Fatalf("breached password at sign-up: %d", response.Code)
	}
	// The refusal does not consume the code.
	checker.breached = false
	if err := s.verifyEmail(ctx, sender.token, password); err != nil {
		t.Fatal("code was consumed by the refused attempt:", err)
	}
	token, err := s.login(ctx, email, password)
	if err != nil {
		t.Fatal(err)
	}
	checker.breached = true
	if _, err := s.changePassword(ctx, token, password, changedPassword); !errors.Is(err, errBreached) {
		t.Fatal("breached password accepted on change:", err)
	}
	if err := s.requestPasswordReset(ctx, email, ""); err != nil {
		t.Fatal(err)
	}
	flush(t, ctx, s)
	if err := s.resetPassword(ctx, sender.resetToken, changedPassword); !errors.Is(err, errBreached) {
		t.Fatal("breached password accepted on reset:", err)
	}
	// An unavailable checker never blocks the change.
	checker.breached, checker.err = true, errors.New("synthetic outage")
	if _, err := s.changePassword(ctx, token, password, changedPassword); err != nil {
		t.Fatal("checker outage blocked a password change:", err)
	}
}

func TestPwnedPasswordsSendsOnlyTheHashPrefix(t *testing.T) {
	const candidate = "correct horse battery staple"
	sum := sha1.Sum([]byte(candidate))
	digest := strings.ToUpper(hex.EncodeToString(sum[:]))
	var path, padding string
	body := "0018A45C4D1DEF81644B54AB7F969B88D65:1\r\n" + digest[5:] + ":0\r\n"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path, padding = r.URL.Path, r.Header.Get("Add-Padding")
		fmt.Fprint(w, body)
	}))
	defer server.Close()
	checker := &PwnedPasswords{endpoint: server.URL + "/range/", client: server.Client()}
	breached, err := checker.Breached(context.Background(), candidate)
	if err != nil || breached {
		t.Fatalf("a padding entry (count 0) counted as a breach: %v %v", breached, err)
	}
	if path != "/range/"+digest[:5] || padding != "true" || strings.Contains(path, candidate) {
		t.Fatalf("request path %q, padding %q", path, padding)
	}
	body = strings.ToLower(digest[5:]) + ":42\r\n"
	if breached, err := checker.Breached(context.Background(), candidate); err != nil || !breached {
		t.Fatalf("a listed suffix was not found: %v %v", breached, err)
	}
	server.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusServiceUnavailable) })
	if _, err := checker.Breached(context.Background(), candidate); err == nil {
		t.Fatal("an unavailable range was treated as an answer")
	}
}

func TestCleanupDeletesOnlyExpiredRecords(t *testing.T) {
	pool, ctx := isolatedPool(t)
	id, _ := seedAccount(t, ctx, pool, email)
	otherID, _ := seedAccount(t, ctx, pool, otherEmail)
	s := New(pool, nil)
	for i, row := range []struct {
		query string
		args  []any
	}{
		{`INSERT INTO account_email_verifications VALUES ('old@example.test', $1, statement_timestamp() - interval '2 hours', statement_timestamp() - interval '1 hour')`, nil},
		{`INSERT INTO account_email_verifications VALUES ('new@example.test', $1, statement_timestamp(), statement_timestamp() + interval '30 minutes')`, nil},
		{`INSERT INTO account_password_resets VALUES ($2, $1, statement_timestamp() - interval '1 hour', statement_timestamp() - interval '1 minute')`, []any{id}},
		{`INSERT INTO account_password_resets VALUES ($2, $1, statement_timestamp(), statement_timestamp() + interval '15 minutes')`, []any{otherID}},
		{`INSERT INTO account_sessions VALUES ($1, $2, statement_timestamp() - interval '8 days', statement_timestamp() - interval '1 day')`, []any{id}},
		{`INSERT INTO account_sessions VALUES ($1, $2, statement_timestamp() - interval '25 hours', statement_timestamp() + interval '3 days')`, []any{id}},
		{`INSERT INTO account_sessions VALUES ($1, $2, statement_timestamp(), statement_timestamp() + interval '7 days')`, []any{otherID}},
		{`INSERT INTO account_email_outbox (kind, email, locale, nonce, expires_at) VALUES ('verification', 'old@example.test', 'pt-BR', $1, statement_timestamp() - interval '1 minute')`, nil},
		{`INSERT INTO account_email_outbox (kind, email, locale, nonce, expires_at) VALUES ('verification', 'new@example.test', 'pt-BR', $1, statement_timestamp() + interval '30 minutes')`, nil},
	} {
		_, hash := newToken()
		if _, err := pool.Exec(ctx, row.query, append([]any{hash}, row.args...)...); err != nil {
			t.Fatalf("row %d: %v", i, err)
		}
	}
	removed, err := s.cleanup(ctx)
	if err != nil || removed != 5 {
		t.Fatalf("removed %d rows: %v", removed, err)
	}
	for table, want := range map[string]int{"account_email_verifications": 1, "account_password_resets": 1, "account_sessions": 1, "account_email_outbox": 1} {
		if got := countRows(t, ctx, pool, `SELECT count(*) FROM `+table); got != want {
			t.Fatalf("%s keeps %d rows, want %d", table, got, want)
		}
	}
}

// Hashes stored with the earlier 19 MiB cost still verify and move to the
// current cost on the next sign-in (#235).
func TestEarlierPasswordCostUpgradesOnSignIn(t *testing.T) {
	pool, ctx := isolatedPool(t)
	id, _ := seedAccount(t, ctx, pool, email)
	earlier := passwordCost{memory: 19 * 1024, iterations: 2, threads: 1}
	if _, err := pool.Exec(ctx, `UPDATE account_passwords SET password_hash = $2 WHERE account_id = $1`, id, earlier.hash(password)); err != nil {
		t.Fatal(err)
	}
	if _, err := New(pool, nil).login(ctx, email, password); err != nil {
		t.Fatal("earlier hash no longer verifies:", err)
	}
	var stored string
	if err := pool.QueryRow(ctx, `SELECT password_hash FROM account_passwords WHERE account_id = $1`, id).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if cost, ok := verifyPassword(password, stored); !ok || cost != currentPasswordCost {
		t.Fatalf("stored cost after sign-in: %v", cost)
	}
}

// Requests that fail authentication never reach the breach checker and change
// nothing (#235 review).
func TestUnauthorizedRequestsSkipTheBreachCheck(t *testing.T) {
	pool, ctx := isolatedPool(t)
	id, stored := seedAccount(t, ctx, pool, email)
	checker := &fixedBreach{breached: true}
	s := New(pool, mailerFor(&fakeSender{})).WithBreachCheck(checker)
	handler := s.Handler()
	session, err := s.login(ctx, email, password)
	if err != nil {
		t.Fatal(err)
	}
	revoked, revokedHash := newToken()
	expired, expiredHash := newToken()
	missing, _ := newToken()
	for _, query := range []struct {
		sql  string
		hash []byte
	}{
		{`INSERT INTO account_sessions VALUES ($1, $2, statement_timestamp(), statement_timestamp() + interval '7 days')`, revokedHash},
		{`INSERT INTO account_sessions VALUES ($1, $2, statement_timestamp() - interval '8 days', statement_timestamp() - interval '1 day')`, expiredHash},
	} {
		if _, err := pool.Exec(ctx, query.sql, query.hash, id); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := pool.Exec(ctx, `DELETE FROM account_sessions WHERE token_hash = $1`, revokedHash); err != nil {
		t.Fatal(err)
	}
	sessionsBefore := countRows(t, ctx, pool, `SELECT count(*) FROM account_sessions`)
	for name, request := range map[string]struct {
		path, token string
		input       map[string]string
	}{
		"verify with an unknown code":    {"verify", "", map[string]string{"token": missing, "password": changedPassword}},
		"reset with an unknown code":     {"password/reset", "", map[string]string{"token": missing, "password": changedPassword}},
		"change without a session":       {"password/change", missing, map[string]string{"currentPassword": password, "password": changedPassword}},
		"change with a revoked session":  {"password/change", revoked, map[string]string{"currentPassword": password, "password": changedPassword}},
		"change with an expired session": {"password/change", expired, map[string]string{"currentPassword": password, "password": changedPassword}},
		"change with a wrong password":   {"password/change", session, map[string]string{"currentPassword": "wrong password!", "password": changedPassword}},
	} {
		if code := accountRequest(handler, "POST", request.path, request.input, request.token).Code; code != http.StatusUnauthorized {
			t.Errorf("%s: %d, want 401", name, code)
		}
	}
	if len(checker.seen) != 0 {
		t.Fatalf("breach checker called %d times before authentication", len(checker.seen))
	}
	var hash string
	if err := pool.QueryRow(ctx, `SELECT password_hash FROM account_passwords WHERE account_id = $1`, id).Scan(&hash); err != nil || hash != stored {
		t.Fatalf("credential changed: %v", err)
	}
	if got := countRows(t, ctx, pool, `SELECT count(*) FROM account_sessions`); got != sessionsBefore {
		t.Fatalf("sessions changed: %d, want %d", got, sessionsBefore)
	}
}

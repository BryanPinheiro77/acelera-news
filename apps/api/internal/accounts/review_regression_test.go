package accounts

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPasswordMinimum(t *testing.T) {
	for _, example := range []struct {
		password string
		want     bool
	}{
		{"12345678901", false},
		{"123456789012", true},
		{strings.Repeat("á", 11), false},
		{strings.Repeat("á", 12), true},
		{strings.Repeat("á", 512), true},
		{strings.Repeat("á", 513), false},
	} {
		if got := validPassword(example.password); got != example.want {
			t.Errorf("validPassword disagreed with the expected character or byte boundary")
		}
	}
}

func TestAccountRejectsInvalidAuthorizationAndDoesNotEnableCORS(t *testing.T) {
	pool, ctx := isolatedPool(t)
	seedAccount(t, ctx, pool, email)
	s := New(pool, nil)
	h := s.Handler()
	token, err := s.login(ctx, email, password)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		method, authorization string
		status                int
	}{
		{"GET", "Bearer " + token, 200},
		{"GET", "bearer " + token, 200},
		{"GET", token, 401},
		{"GET", "Basic " + token, 401},
		{"GET", "", 401},
		{"OPTIONS", "", 405},
	} {
		r := httptest.NewRequest(tc.method, "/v1/accounts/session", nil)
		r.Header.Set("Origin", "https://app.example.test")
		r.Header.Set("Access-Control-Request-Method", "POST")
		r.Header.Set("X-User-Id", "1")
		r.Header.Set("X-User-Email", email)
		if tc.authorization != "" {
			r.Header.Set("Authorization", tc.authorization)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != tc.status {
			t.Errorf("%s session returned %d, want %d", tc.method, w.Code, tc.status)
		}
		for name := range w.Header() {
			if strings.HasPrefix(strings.ToLower(name), "access-control-allow-") {
				t.Errorf("unexpected CORS response header %q", name)
			}
		}
	}
}

func TestAccountConcurrencyLimitReturns429(t *testing.T) {
	s := New(nil, nil)
	h := s.Handler()
	for range cap(s.work) {
		s.work <- struct{}{}
	}
	checkAccountLimited(t, accountRequest(h, "GET", "register", nil, ""))
	<-s.work
	if response := accountRequest(h, "GET", "register", nil, ""); response.Code != 404 {
		t.Fatalf("account request did not resume after a slot was freed: %d", response.Code)
	}
}

func TestLoginAndVerificationLimitsReturn429(t *testing.T) {
	pool, ctx := isolatedPool(t)
	_, err := pool.Exec(ctx, `INSERT INTO account_request_limits (operation, window_start, attempts)
		VALUES ('login', date_trunc('minute', statement_timestamp()) + interval '1 minute', 60),
			('verify', date_trunc('minute', statement_timestamp()) + interval '1 minute', 30)`)
	if err != nil {
		t.Fatal(err)
	}
	h := New(pool, mailerFor(&fakeSender{})).Handler()
	token, _ := newToken()
	checkAccountLimited(t, accountRequest(h, "POST", "login", map[string]string{"email": email, "password": password}, ""))
	checkAccountLimited(t, accountRequest(h, "POST", "verify", map[string]string{"token": token, "password": password}, ""))
}

func checkAccountLimited(t *testing.T, w *httptest.ResponseRecorder) {
	t.Helper()
	if w.Code != http.StatusTooManyRequests || w.Header().Get("Retry-After") != "60" || w.Body.Len() != 0 {
		t.Fatalf("expected a generic 429 with Retry-After, got %d", w.Code)
	}
}

func TestPasswordParametersAreParsedAndBounded(t *testing.T) {
	current := hashPassword(password)
	cost, ok := verifyPassword(password, current)
	if !ok || cost != currentPasswordCost {
		t.Fatal("current password hashes must stay compatible")
	}
	upgradedCost := cost
	upgradedCost.iterations++
	upgradedHash := upgradedCost.upgradeHash(password, cost)
	if got, ok := verifyPassword(password, upgradedHash); !ok || got != upgradedCost {
		t.Fatal("stored parameters must drive verification")
	}
	if currentPasswordCost.upgradeHash(password, upgradedCost) != "" ||
		currentPasswordCost.upgradeHash(password, cost) != "" {
		t.Fatal("do not downgrade or rehash identical costs")
	}
	for _, params := range []string{"m=999999999,t=2,p=1", "m=19456,t=100,p=1", "m=19456,t=2,p=0", "m=19456,t=2,p=1,extra=1"} {
		encoded := strings.Replace(current, cost.String(), params, 1)
		if _, _, _, ok := parsePasswordHash(encoded); ok {
			t.Errorf("accepted malformed or out-of-bounds costs %q", params)
		}
	}
}

func TestPasswordHashUpgradeSharesSessionTransaction(t *testing.T) {
	pool, ctx := isolatedPool(t)
	id, stored := seedAccount(t, ctx, pool, email)
	s := New(pool, nil)
	next := currentPasswordCost
	next.iterations++
	replacement := next.upgradeHash(password, currentPasswordCost)

	if _, err := pool.Exec(ctx, `CREATE FUNCTION fail_account_session_insert() RETURNS trigger
		LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'synthetic rollback'; END; $$;
		CREATE TRIGGER fail_account_session_insert BEFORE INSERT ON account_sessions
		FOR EACH ROW EXECUTE FUNCTION fail_account_session_insert()`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.issueSession(ctx, id, stored, replacement); err == nil {
		t.Fatal("session insert failure should abort credential upgrade")
	}
	var persisted string
	if err := pool.QueryRow(ctx, "SELECT password_hash FROM account_passwords WHERE account_id = $1", id).
		Scan(&persisted); err != nil || persisted != stored {
		t.Fatal("credential upgrade was not rolled back", err)
	}
	if _, err := pool.Exec(ctx, "DROP TRIGGER fail_account_session_insert ON account_sessions"); err != nil {
		t.Fatal(err)
	}
	token, err := s.issueSession(ctx, id, stored, replacement)
	if err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, "SELECT password_hash FROM account_passwords WHERE account_id = $1", id).
		Scan(&persisted); err != nil || persisted != replacement {
		t.Fatal("upgraded hash was not persisted", err)
	}
	if reader, err := s.session(ctx, token); err != nil || reader != email {
		t.Fatal("upgraded hash did not issue a session", err)
	}
	if _, err := s.issueSession(ctx, id, stored, ""); !errors.Is(err, errDenied) {
		t.Fatal("previously verified hash was not fenced", err)
	}
	if _, err := s.login(ctx, email, password); err != nil {
		t.Fatal("login did not accept a stronger stored hash", err)
	}
}

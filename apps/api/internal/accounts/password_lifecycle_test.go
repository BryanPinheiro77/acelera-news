package accounts

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

const changedPassword = "synthetic replacement password"

func seedAccount(t *testing.T, ctx context.Context, pool *pgxpool.Pool, address string) (int64, string) {
	t.Helper()
	var id int64
	hash := hashPassword(password)
	err := pool.QueryRow(ctx, `
		WITH created AS (INSERT INTO accounts (email) VALUES ($1) RETURNING id)
		INSERT INTO account_passwords (account_id, password_hash)
		SELECT id, $2 FROM created RETURNING account_id`, address, hash).Scan(&id)
	if err != nil {
		t.Fatal(err)
	}
	return id, hash
}

func TestPasswordResetDeliveryDisabled(t *testing.T) {
	h := New(nil, nil).Handler()
	request := accountRequest(h, "POST", "password/request-reset", map[string]string{"email": email}, "")
	complete := accountRequest(h, "POST", "password/reset", map[string]string{"token": "ignored", "password": password}, "")
	if request.Code != 404 || complete.Code != 404 {
		t.Fatalf("reset availability: request %d, completion %d", request.Code, complete.Code)
	}
}

func TestPasswordResetRevokesSessionsAndConsumesToken(t *testing.T) {
	pool, ctx := isolatedPool(t)
	id, oldHash := seedAccount(t, ctx, pool, email)
	const otherEmail = "other@example.test"
	seedAccount(t, ctx, pool, otherEmail)
	sender := &fakeSender{}
	s := New(pool, mailerFor(sender))
	handler := s.Handler()
	signIn := func(address string) string {
		t.Helper()
		token, err := s.login(ctx, address, password)
		if err != nil {
			t.Fatal(err)
		}
		return token
	}
	first, second, other := signIn(email), signIn(email), signIn(otherEmail)
	request := func(address string) int {
		t.Helper()
		response := accountRequest(handler, "POST", "password/request-reset", map[string]string{"email": address}, "")
		if response.Body.Len() != 0 || response.Header().Get("Cache-Control") != "no-store" {
			t.Fatal("reset request disclosed data or allowed caching")
		}
		return response.Code
	}
	if request(" Reader@Example.TEST ") != 202 || request("missing@example.test") != 202 ||
		request(email) != 202 {
		t.Fatal("unexpected response")
	}
	flush(t, ctx, s)
	if sender.resetCalls != 1 {
		t.Fatal("unexpected response, duplicate delivery or delivery to unknown address")
	}
	token := sender.resetToken
	var storedHash []byte
	if err := pool.QueryRow(ctx, "SELECT token_hash FROM account_password_resets WHERE account_id = $1", id).Scan(&storedHash); err != nil {
		t.Fatal(err)
	}
	hash, _ := tokenHash(token)
	if !bytes.Equal(storedHash, hash) {
		t.Fatal("reset token hash not stored")
	}
	unrelated, _ := newToken()
	response := accountRequest(handler, "POST", "password/reset", map[string]string{"token": unrelated, "password": changedPassword}, "")
	if response.Code != 401 {
		t.Fatalf("unissued reset token returned %d", response.Code)
	}

	input := map[string]string{"token": token, "password": changedPassword}
	if _, err := pool.Exec(ctx, `CREATE FUNCTION fail_account_session_delete() RETURNS trigger
		LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'synthetic rollback'; END; $$;
		CREATE TRIGGER fail_account_session_delete BEFORE DELETE ON account_sessions
		FOR EACH ROW EXECUTE FUNCTION fail_account_session_delete()`); err != nil {
		t.Fatal(err)
	}
	if response := accountRequest(handler, "POST", "password/reset", input, ""); response.Code != 503 {
		t.Fatalf("synthetic failure returned %d", response.Code)
	}
	if _, err := s.session(ctx, first); err != nil {
		t.Fatal("failed reset revoked a session:", err)
	}
	var hashAfterFailure string
	if err := pool.QueryRow(ctx, "SELECT password_hash FROM account_passwords WHERE account_id = $1", id).Scan(&hashAfterFailure); err != nil || hashAfterFailure != oldHash {
		t.Fatal("failed reset changed the password:", err)
	}
	if _, err := pool.Exec(ctx, "DROP TRIGGER fail_account_session_delete ON account_sessions"); err != nil {
		t.Fatal(err)
	}

	statuses := make(chan int, 2)
	var workers sync.WaitGroup
	for range 2 {
		workers.Go(func() { statuses <- accountRequest(handler, "POST", "password/reset", input, "").Code })
	}
	workers.Wait()
	a, b := <-statuses, <-statuses
	if !((a == 204 && b == 401) || (a == 401 && b == 204)) {
		t.Fatalf("concurrent reset statuses: %d and %d", a, b)
	}
	for _, revoked := range []string{first, second} {
		if _, err := s.session(ctx, revoked); !errors.Is(err, errDenied) {
			t.Fatal("pre-reset session still usable:", err)
		}
	}
	if owner, err := s.session(ctx, other); err != nil || owner != otherEmail {
		t.Fatal("reset affected a different account:", err)
	}
	if _, err := s.issueSession(ctx, id, oldHash, ""); !errors.Is(err, errDenied) {
		t.Fatal("login with a previously verified credential was not fenced:", err)
	}
	if _, err := s.login(ctx, email, password); !errors.Is(err, errDenied) {
		t.Fatal("old password remains valid:", err)
	}
	if _, err := s.login(ctx, email, changedPassword); err != nil {
		t.Fatal("new password rejected:", err)
	}
}

func TestPasswordResetExpiryResendAndQuota(t *testing.T) {
	pool, ctx := isolatedPool(t)
	seedAccount(t, ctx, pool, email)
	sender := &fakeSender{err: errors.New("synthetic sender failure")}
	s := New(pool, mailerFor(sender))
	if err := s.requestPasswordReset(ctx, email, ""); err != nil {
		t.Fatal(err)
	}
	flush(t, ctx, s)
	if sender.resetCalls != 1 {
		t.Fatal("sender failure did not preserve generic acceptance")
	}
	expired := sender.resetToken
	if _, err := pool.Exec(ctx, `UPDATE account_password_resets
		SET requested_at = statement_timestamp() - interval '16 minutes',
			expires_at = statement_timestamp() - interval '1 minute'`); err != nil {
		t.Fatal(err)
	}
	if err := s.resetPassword(ctx, expired, changedPassword); !errors.Is(err, errDenied) {
		t.Fatal("expired code was not rejected:", err)
	}
	if err := s.requestPasswordReset(ctx, email, ""); err != nil {
		t.Fatal(err)
	}
	flush(t, ctx, s)
	if sender.resetCalls != 2 || sender.resetToken == expired {
		t.Fatal("reset request was not retryable")
	}
	if _, err := pool.Exec(ctx, `UPDATE account_password_resets
		SET requested_at = statement_timestamp() - interval '6 minutes'`); err != nil {
		t.Fatal(err)
	}
	replaced := sender.resetToken
	if err := s.requestPasswordReset(ctx, email, ""); err != nil {
		t.Fatal(err)
	}
	flush(t, ctx, s)
	if sender.resetCalls != 3 {
		t.Fatal("reset code was not replaced")
	}
	if err := s.resetPassword(ctx, replaced, changedPassword); !errors.Is(err, errDenied) {
		t.Fatal("superseded code was not rejected:", err)
	}

	if _, err := pool.Exec(ctx, `UPDATE account_request_limits
		SET attempts = 20, window_start = date_trunc('minute', statement_timestamp()) + interval '1 minute'
		WHERE operation = 'password-reset-request'`); err != nil {
		t.Fatal(err)
	}
	if err := s.requestPasswordReset(ctx, email, ""); !errors.Is(err, errLimited) || sender.resetCalls != 3 {
		t.Fatal("request quota did not prevent email work:", err)
	}
}

func TestPasswordChangeRotatesCurrentSessionAndInvalidatesReset(t *testing.T) {
	pool, ctx := isolatedPool(t)
	seedAccount(t, ctx, pool, email)
	sender := &fakeSender{}
	s := New(pool, mailerFor(sender))
	current, err := s.login(ctx, email, password)
	if err != nil {
		t.Fatal(err)
	}
	another, err := s.login(ctx, email, password)
	if err != nil {
		t.Fatal(err)
	}
	tokenDigest, _ := tokenHash(current)
	var expiry time.Time
	if err := pool.QueryRow(ctx, `UPDATE account_sessions SET expires_at = statement_timestamp() + interval '1 day'
		WHERE token_hash = $1 RETURNING expires_at`, tokenDigest).Scan(&expiry); err != nil {
		t.Fatal(err)
	}
	if err := s.requestPasswordReset(ctx, email, ""); err != nil {
		t.Fatal(err)
	}
	flush(t, ctx, s)

	// The runtime can change a password even without the email sender.
	handler := New(pool, nil).Handler()
	input := map[string]string{"currentPassword": password, "password": changedPassword}
	for _, token := range []string{"", sender.resetToken} {
		if response := accountRequest(handler, "POST", "password/change", input, token); response.Code != 401 {
			t.Fatalf("change without an authenticated session returned %d", response.Code)
		}
	}
	wrong := map[string]string{"currentPassword": "wrong", "password": changedPassword}
	if response := accountRequest(handler, "POST", "password/change", wrong, current); response.Code != 401 {
		t.Fatalf("wrong password returned %d", response.Code)
	}
	if _, err := s.session(ctx, current); err != nil {
		t.Fatal("failed change affected the session:", err)
	}
	response := accountRequest(handler, "POST", "password/change", input, current)
	var payload struct{ Token string }
	if response.Code != http.StatusOK || json.NewDecoder(response.Body).Decode(&payload) != nil ||
		payload.Token == "" || payload.Token == current || response.Header().Get("Cache-Control") != "no-store" ||
		response.Header().Get("Set-Cookie") != "" {
		t.Fatalf("password change failed to rotate via private response: %d", response.Code)
	}
	for _, revoked := range []string{current, another} {
		if _, err := s.session(ctx, revoked); !errors.Is(err, errDenied) {
			t.Fatal("old session survived change:", err)
		}
	}
	if owner, err := s.session(ctx, payload.Token); err != nil || owner != email {
		t.Fatal("replacement session invalid:", err)
	}
	replacementDigest, _ := tokenHash(payload.Token)
	var replacementExpiry time.Time
	if err := pool.QueryRow(ctx, "SELECT expires_at FROM account_sessions WHERE token_hash = $1", replacementDigest).
		Scan(&replacementExpiry); err != nil || !expiry.Equal(replacementExpiry) {
		t.Fatal("session rotation extended absolute expiry:", err)
	}
	if err := s.resetPassword(ctx, sender.resetToken, password); !errors.Is(err, errDenied) {
		t.Fatal("code issued before password change remains valid:", err)
	}
}

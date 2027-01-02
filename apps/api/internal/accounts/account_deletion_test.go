package accounts

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/platform/erasure"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const otherEmail = "other@example.test"

type fakeEraser struct {
	available bool
	err       error
	erased    []string
	// record writes the erasure in the deletion transaction, so a test can see
	// whether it was committed or rolled back with the account.
	record bool
}

func (f *fakeEraser) CanErase() bool { return f.available }

func (f *fakeEraser) EraseSubscriptionIn(ctx context.Context, tx pgx.Tx, address string) ([]erasure.Entry, error) {
	f.erased = append(f.erased, address)
	if f.err == nil && f.record {
		if _, err := tx.Exec(ctx, `INSERT INTO synthetic_erasures(email) VALUES ($1)`, address); err != nil {
			return nil, err
		}
	}
	if f.err != nil {
		return nil, f.err
	}
	return []erasure.Entry{{Kind: erasure.Newsletter, Email: address, ID: "0123456789abcdef0123456789abcdef", Generation: 2}}, nil
}

// deletion sends a raw JSON body because accountRequest only carries strings.
func deletion(handler http.Handler, token string, body map[string]any) *httptest.ResponseRecorder {
	payload, _ := json.Marshal(body)
	request := httptest.NewRequest("POST", "/v1/accounts/delete", bytes.NewReader(payload))
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response
}

func countRows(t *testing.T, ctx context.Context, pool *pgxpool.Pool, query string, args ...any) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(ctx, query, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func accountExists(t *testing.T, ctx context.Context, pool *pgxpool.Pool, address string) bool {
	t.Helper()
	return countRows(t, ctx, pool, `SELECT count(*) FROM accounts WHERE email = $1`, address) == 1
}

func TestAccountDeletionRequiresSessionPasswordAndConfirmation(t *testing.T) {
	pool, ctx := isolatedPool(t)
	seedAccount(t, ctx, pool, email)
	otherID, _ := seedAccount(t, ctx, pool, otherEmail)
	s := New(pool, nil)
	token, err := s.login(ctx, email, password)
	if err != nil {
		t.Fatal(err)
	}
	unknown, _ := newToken()
	handler := s.Handler()

	cases := []struct {
		name  string
		token string
		body  map[string]any
		want  int
	}{
		{"no session", "", map[string]any{"currentPassword": password, "confirm": true}, 401},
		{"malformed token", "not-a-token", map[string]any{"currentPassword": password, "confirm": true}, 401},
		{"unknown session", unknown, map[string]any{"currentPassword": password, "confirm": true}, 401},
		{"wrong password", token, map[string]any{"currentPassword": "wrong", "confirm": true}, 401},
		{"confirmation missing", token, map[string]any{"currentPassword": password}, 400},
		{"confirmation false", token, map[string]any{"currentPassword": password, "confirm": false}, 400},
		{"confirmation as text", token, map[string]any{"currentPassword": password, "confirm": "true"}, 400},
		{"empty password", token, map[string]any{"currentPassword": "", "confirm": true}, 400},
		{"another account id", token, map[string]any{"currentPassword": password, "confirm": true, "accountId": otherID}, 400},
		{"another account email", token, map[string]any{"currentPassword": password, "confirm": true, "email": otherEmail}, 400},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if response := deletion(handler, c.token, c.body); response.Code != c.want {
				t.Fatalf("returned %d, want %d", response.Code, c.want)
			}
			if !accountExists(t, ctx, pool, email) || !accountExists(t, ctx, pool, otherEmail) {
				t.Fatal("a rejected deletion removed an account")
			}
			if _, err := s.session(ctx, token); err != nil {
				t.Fatal("a rejected deletion affected the session:", err)
			}
		})
	}
}

func TestAccountDeletionErasesOnlyTheSignedInAccount(t *testing.T) {
	pool, ctx := isolatedPool(t)
	sender := &fakeSender{}
	s := New(pool, mailerFor(sender))
	id, _ := seedAccount(t, ctx, pool, email)
	otherID, _ := seedAccount(t, ctx, pool, otherEmail)
	first, err := s.login(ctx, email, password)
	if err != nil {
		t.Fatal(err)
	}
	second, err := s.login(ctx, email, password)
	if err != nil {
		t.Fatal(err)
	}
	theirs, err := s.login(ctx, otherEmail, password)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.requestPasswordReset(ctx, email, ""); err != nil {
		t.Fatal(err)
	}
	_, pendingHash := newToken()
	if _, err := pool.Exec(ctx, `INSERT INTO account_email_verifications (email, token_hash, requested_at, expires_at)
		VALUES ($1, $2, statement_timestamp(), statement_timestamp() + interval '30 minutes')`, email, pendingHash); err != nil {
		t.Fatal(err)
	}

	handler := s.Handler()
	response := deletion(handler, first, map[string]any{"currentPassword": password, "confirm": true})
	if response.Code != http.StatusNoContent || response.Header().Get("Cache-Control") != "no-store" ||
		response.Header().Get("Set-Cookie") != "" {
		t.Fatalf("deletion returned %d", response.Code)
	}
	for table, column := range map[string]string{
		"accounts": "id", "account_passwords": "account_id", "account_sessions": "account_id",
		"account_password_resets": "account_id",
	} {
		if countRows(t, ctx, pool, `SELECT count(*) FROM `+table+` WHERE `+column+` = $1`, id) != 0 {
			t.Fatalf("%s kept data of the deleted account", table)
		}
	}
	if countRows(t, ctx, pool, `SELECT count(*) FROM account_email_verifications WHERE email = $1`, email) != 0 {
		t.Fatal("a pending verification outlived its account")
	}
	for _, revoked := range []string{first, second} {
		if _, err := s.session(ctx, revoked); !errors.Is(err, errDenied) {
			t.Fatal("a session survived deletion:", err)
		}
	}
	if owner, err := s.session(ctx, theirs); err != nil || owner != otherEmail {
		t.Fatal("deletion affected another account's session:", err)
	}
	if countRows(t, ctx, pool, `SELECT count(*) FROM account_passwords WHERE account_id = $1`, otherID) != 1 {
		t.Fatal("deletion affected another account's credential")
	}
	if replay := deletion(handler, first, map[string]any{"currentPassword": password, "confirm": true}); replay.Code != 401 {
		t.Fatalf("replayed deletion returned %d", replay.Code)
	}

	// The same address can register again, as a new account that owns none of the old state.
	if err := s.register(ctx, email, ""); err != nil {
		t.Fatal(err)
	}
	flush(t, ctx, s)
	if err := s.verifyEmail(ctx, sender.token, password); err != nil {
		t.Fatal(err)
	}
	var reborn int64
	if err := pool.QueryRow(ctx, `SELECT id FROM accounts WHERE email = $1`, email).Scan(&reborn); err != nil || reborn == id {
		t.Fatal("registration after deletion reused the deleted account:", err)
	}
	if _, err := s.session(ctx, first); !errors.Is(err, errDenied) {
		t.Fatal("an old token works for the new account:", err)
	}
}

func TestAccountDeletionNewsletterChoice(t *testing.T) {
	pool, ctx := isolatedPool(t)
	setup := func(t *testing.T, address string, eraser *fakeEraser) (*Service, string) {
		t.Helper()
		seedAccount(t, ctx, pool, address)
		s := New(pool, nil)
		if eraser != nil {
			s.WithNewsletter(eraser)
		}
		token, err := s.login(ctx, address, password)
		if err != nil {
			t.Fatal(err)
		}
		return s, token
	}

	t.Run("keeping the subscription is the default", func(t *testing.T) {
		eraser := &fakeEraser{available: true}
		s, token := setup(t, "keep@example.test", eraser)
		if response := deletion(s.Handler(), token, map[string]any{"currentPassword": password, "confirm": true}); response.Code != 204 {
			t.Fatalf("returned %d", response.Code)
		}
		if len(eraser.erased) != 0 || accountExists(t, ctx, pool, "keep@example.test") {
			t.Fatalf("erased %v, account kept %v", eraser.erased, accountExists(t, ctx, pool, "keep@example.test"))
		}
	})
	t.Run("unsubscribing erases the account address once", func(t *testing.T) {
		eraser := &fakeEraser{available: true}
		s, token := setup(t, "leave@example.test", eraser)
		body := map[string]any{"currentPassword": password, "confirm": true, "unsubscribeNewsletter": true}
		if response := deletion(s.Handler(), token, body); response.Code != 204 {
			t.Fatalf("returned %d", response.Code)
		}
		if len(eraser.erased) != 1 || eraser.erased[0] != "leave@example.test" || accountExists(t, ctx, pool, "leave@example.test") {
			t.Fatalf("erased %v", eraser.erased)
		}
	})
	t.Run("a wrong password never erases anything", func(t *testing.T) {
		eraser := &fakeEraser{available: true}
		s, token := setup(t, "wrong@example.test", eraser)
		body := map[string]any{"currentPassword": "wrong", "confirm": true, "unsubscribeNewsletter": true}
		if response := deletion(s.Handler(), token, body); response.Code != 401 || len(eraser.erased) != 0 {
			t.Fatalf("returned %d, erased %v", response.Code, eraser.erased)
		}
	})
	t.Run("unavailable erasure deletes nothing", func(t *testing.T) {
		eraser := &fakeEraser{available: false}
		s, token := setup(t, "off@example.test", eraser)
		body := map[string]any{"currentPassword": password, "confirm": true, "unsubscribeNewsletter": true}
		if response := deletion(s.Handler(), token, body); response.Code != 503 || len(eraser.erased) != 0 {
			t.Fatalf("returned %d, erased %v", response.Code, eraser.erased)
		}
		if _, err := s.session(ctx, token); err != nil || !accountExists(t, ctx, pool, "off@example.test") {
			t.Fatal("a refused deletion changed the account:", err)
		}
	})
	t.Run("a failed erasure deletes nothing and can be retried", func(t *testing.T) {
		eraser := &fakeEraser{available: true, err: errors.New("synthetic storage failure")}
		s, token := setup(t, "retry@example.test", eraser)
		body := map[string]any{"currentPassword": password, "confirm": true, "unsubscribeNewsletter": true}
		if response := deletion(s.Handler(), token, body); response.Code != 503 {
			t.Fatalf("returned %d", response.Code)
		}
		if _, err := s.session(ctx, token); err != nil || !accountExists(t, ctx, pool, "retry@example.test") {
			t.Fatal("a failed erasure changed the account:", err)
		}
		eraser.err = nil
		if response := deletion(s.Handler(), token, body); response.Code != 204 || accountExists(t, ctx, pool, "retry@example.test") {
			t.Fatalf("retry returned %d", response.Code)
		}
	})
	// PR Reviewer (#69): a deletion that fails after the erasure must not leave
	// the reader unsubscribed with the account intact.
	t.Run("a failed deletion rolls the erasure back", func(t *testing.T) {
		if _, err := pool.Exec(ctx, `CREATE TABLE synthetic_erasures(email text NOT NULL)`); err != nil {
			t.Fatal(err)
		}
		eraser := &fakeEraser{available: true, record: true}
		s, token := setup(t, "atomic@example.test", eraser)
		if _, err := pool.Exec(ctx, `CREATE FUNCTION reject_account_delete() RETURNS trigger AS $$
			BEGIN RAISE EXCEPTION 'synthetic account delete failure'; END; $$ LANGUAGE plpgsql;
			CREATE TRIGGER reject_account_delete BEFORE DELETE ON accounts
			FOR EACH ROW EXECUTE FUNCTION reject_account_delete();`); err != nil {
			t.Fatal(err)
		}
		body := map[string]any{"currentPassword": password, "confirm": true, "unsubscribeNewsletter": true}
		if response := deletion(s.Handler(), token, body); response.Code < 500 {
			t.Fatalf("returned %d", response.Code)
		}
		if len(eraser.erased) != 1 || countRows(t, ctx, pool, `SELECT count(*) FROM synthetic_erasures`) != 0 ||
			!accountExists(t, ctx, pool, "atomic@example.test") {
			t.Fatal("a failed deletion kept the erasure or lost the account")
		}
		if _, err := pool.Exec(ctx, `DROP TRIGGER reject_account_delete ON accounts`); err != nil {
			t.Fatal(err)
		}
		if response := deletion(s.Handler(), token, body); response.Code != 204 ||
			countRows(t, ctx, pool, `SELECT count(*) FROM synthetic_erasures WHERE email = 'atomic@example.test'`) != 1 ||
			accountExists(t, ctx, pool, "atomic@example.test") {
			t.Fatalf("retry returned %d", response.Code)
		}
	})
	t.Run("without a newsletter the choice is refused but deletion still works", func(t *testing.T) {
		s, token := setup(t, "none@example.test", nil)
		body := map[string]any{"currentPassword": password, "confirm": true, "unsubscribeNewsletter": true}
		if response := deletion(s.Handler(), token, body); response.Code != 503 || !accountExists(t, ctx, pool, "none@example.test") {
			t.Fatalf("returned %d", response.Code)
		}
		delete(body, "unsubscribeNewsletter")
		if response := deletion(s.Handler(), token, body); response.Code != 204 {
			t.Fatalf("returned %d", response.Code)
		}
	})
}

func TestSessionReportsNewsletterErasureOnlyWhenAvailable(t *testing.T) {
	pool, ctx := isolatedPool(t)
	seedAccount(t, ctx, pool, email)
	for _, available := range []bool{true, false} {
		s := New(pool, nil).WithNewsletter(&fakeEraser{available: available})
		token, err := s.login(ctx, email, password)
		if err != nil {
			t.Fatal(err)
		}
		request := httptest.NewRequest("GET", "/v1/accounts/session", nil)
		request.Header.Set("Authorization", "Bearer "+token)
		response := httptest.NewRecorder()
		s.Handler().ServeHTTP(response, request)
		var payload map[string]string
		if err := json.NewDecoder(response.Body).Decode(&payload); err != nil || payload["email"] != email ||
			(payload["newsletterErasure"] == "available") != available {
			t.Fatalf("available=%v produced %v (%v)", available, payload, err)
		}
	}
}

func TestAccountDeletionIsRateLimited(t *testing.T) {
	pool, ctx := isolatedPool(t)
	seedAccount(t, ctx, pool, email)
	s := New(pool, nil)
	token, err := s.login(ctx, email, password)
	if err != nil {
		t.Fatal(err)
	}
	handler := s.Handler()
	if response := deletion(handler, token, map[string]any{"currentPassword": "wrong", "confirm": true}); response.Code != 401 {
		t.Fatalf("setup request returned %d", response.Code)
	}
	if _, err := pool.Exec(ctx, `UPDATE account_request_limits SET attempts = 10 WHERE operation = 'account-delete'`); err != nil {
		t.Fatal(err)
	}
	response := deletion(handler, token, map[string]any{"currentPassword": password, "confirm": true})
	if response.Code != http.StatusTooManyRequests || response.Header().Get("Retry-After") == "" || !accountExists(t, ctx, pool, email) {
		t.Fatalf("limited deletion returned %d", response.Code)
	}
}

func TestConcurrentAccountDeletionSucceedsOnce(t *testing.T) {
	pool, ctx := isolatedPool(t)
	seedAccount(t, ctx, pool, email)
	s := New(pool, nil)
	token, err := s.login(ctx, email, password)
	if err != nil {
		t.Fatal(err)
	}
	handler := s.Handler()
	codes := make(chan int, 2)
	var wg sync.WaitGroup
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			codes <- deletion(handler, token, map[string]any{"currentPassword": password, "confirm": true}).Code
		}()
	}
	wg.Wait()
	close(codes)
	var deleted, denied int
	for code := range codes {
		switch code {
		case 204:
			deleted++
		case 401:
			denied++
		}
	}
	if deleted != 1 || denied != 1 || accountExists(t, ctx, pool, email) {
		t.Fatalf("deleted %d, denied %d", deleted, denied)
	}
}

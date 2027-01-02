package accounts

import (
	"bytes"
	"crypto/rand"
	"log/slog"
	"strings"
	"testing"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/platform/erasure"
)

// A deletion recorded after a dump is redone once the dump is restored; an
// account the dump holds that was created after a deletion of the same
// address is kept; the log never holds the address (#229).
func TestReplayDeletesOnlyAccountsErasedAfterADump(t *testing.T) {
	pool, ctx := isolatedPool(t)
	recorder := erasure.NewRecorder("synthetic erasure secret, 32+ bytes long")
	s := New(pool, nil).WithNewsletter(&fakeEraser{available: true}).WithErasureLog(recorder)
	var log bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&log, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })

	const returned = "returned@example.test"
	readerID, stored := seedAccount(t, ctx, pool, email)
	seedAccount(t, ctx, pool, otherEmail)
	seedAccount(t, ctx, pool, returned)
	remove := func(address string, body map[string]any) int {
		t.Helper()
		token, err := s.login(ctx, address, password)
		if err != nil {
			t.Fatal(err)
		}
		return deletion(s.Handler(), token, body).Code
	}
	if code := remove(email, map[string]any{"currentPassword": "wrong", "confirm": true}); code != 401 {
		t.Fatalf("wrong password: %d", code)
	}
	if strings.Contains(log.String(), "erasure recorded") {
		t.Fatal("a refused deletion was recorded")
	}
	if code := remove(email, map[string]any{"currentPassword": password, "confirm": true, "unsubscribeNewsletter": true}); code != 204 {
		t.Fatalf("deletion: %d", code)
	}
	if code := remove(returned, map[string]any{"currentPassword": password, "confirm": true}); code != 204 {
		t.Fatalf("deletion: %d", code)
	}
	if strings.Contains(log.String(), "example.test") {
		t.Fatal("the log holds an address")
	}
	records, err := erasure.ReadRecords(&log)
	if err != nil || records.Count(erasure.Account) != 2 || records.Count(erasure.Newsletter) != 1 {
		t.Fatalf("records %v: %v", records, err)
	}

	// The restored dump: the reader's account as it was, with a pending
	// registration and queued email, and "returned" registered again later.
	if _, err := pool.Exec(ctx, `
		WITH account AS (INSERT INTO accounts (id, email) OVERRIDING SYSTEM VALUE VALUES ($1, $2) RETURNING id)
		INSERT INTO account_passwords SELECT id, $3 FROM account`, readerID, email, stored); err != nil {
		t.Fatal(err)
	}
	seedAccount(t, ctx, pool, returned)
	_, hash := newToken()
	nonce := make([]byte, 32)
	rand.Read(nonce)
	if _, err := pool.Exec(ctx, `INSERT INTO account_email_verifications VALUES ($1, $2, statement_timestamp(), statement_timestamp() + interval '30 minutes')`, email, hash); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO account_email_outbox (kind, email, locale, nonce, expires_at) VALUES ('verification', $1, 'pt-BR', $2, statement_timestamp() + interval '30 minutes')`, email, nonce); err != nil {
		t.Fatal(err)
	}

	if accounts, pending, err := ReplayErasures(ctx, pool, recorder, records, false); err != nil || accounts != 1 || pending != 1 || !accountExists(t, ctx, pool, email) {
		t.Fatalf("dry run matched %d accounts, %d pending: %v", accounts, pending, err)
	}
	if accounts, pending, err := ReplayErasures(ctx, pool, recorder, records, true); err != nil || accounts != 1 || pending != 1 {
		t.Fatalf("replay deleted %d accounts, %d pending: %v", accounts, pending, err)
	}
	for _, table := range []string{"accounts", "account_email_verifications", "account_email_outbox"} {
		if got := countRows(t, ctx, pool, `SELECT count(*) FROM `+table+` WHERE email = $1`, email); got != 0 {
			t.Fatalf("%s keeps the erased address", table)
		}
	}
	if !accountExists(t, ctx, pool, otherEmail) || !accountExists(t, ctx, pool, returned) {
		t.Fatal("replay deleted an account that was not erased after the dump")
	}
	if accounts, pending, err := ReplayErasures(ctx, pool, recorder, records, true); err != nil || accounts != 0 || pending != 0 {
		t.Fatalf("second replay matched %d accounts, %d pending: %v", accounts, pending, err)
	}
}

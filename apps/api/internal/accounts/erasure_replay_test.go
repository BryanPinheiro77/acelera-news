package accounts

import (
	"bytes"
	"crypto/rand"
	"log/slog"
	"strings"
	"testing"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/platform/erasure"
)

// A deletion recorded after a dump is redone once the dump is restored, and
// the log never holds the address (#229).
func TestReplayDeletesAccountsErasedAfterADump(t *testing.T) {
	pool, ctx := isolatedPool(t)
	recorder := erasure.NewRecorder("synthetic erasure secret, 32+ bytes long")
	s := New(pool, nil).WithNewsletter(&fakeEraser{available: true}).WithErasureLog(recorder)
	var log bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&log, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })

	seedAccount(t, ctx, pool, email)
	seedAccount(t, ctx, pool, otherEmail)
	token, err := s.login(ctx, email, password)
	if err != nil {
		t.Fatal(err)
	}
	if code := deletion(s.Handler(), token, map[string]any{"currentPassword": "wrong", "confirm": true}).Code; code != 401 {
		t.Fatalf("wrong password: %d", code)
	}
	if strings.Contains(log.String(), "erasure recorded") {
		t.Fatal("a refused deletion was recorded")
	}
	if code := deletion(s.Handler(), token, map[string]any{"currentPassword": password, "confirm": true, "unsubscribeNewsletter": true}).Code; code != 204 {
		t.Fatalf("deletion: %d", code)
	}
	if strings.Contains(log.String(), "example.test") {
		t.Fatal("the log holds an address")
	}

	// Restoring a dump taken before the deletion brings the account back,
	// with a pending registration and queued email for the same address.
	seedAccount(t, ctx, pool, email)
	_, hash := newToken()
	nonce := make([]byte, 32)
	rand.Read(nonce)
	if _, err := pool.Exec(ctx, `INSERT INTO account_email_verifications VALUES ($1, $2, statement_timestamp(), statement_timestamp() + interval '30 minutes')`, email, hash); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO account_email_outbox (kind, email, locale, nonce, expires_at) VALUES ('verification', $1, 'pt-BR', $2, statement_timestamp() + interval '30 minutes')`, email, nonce); err != nil {
		t.Fatal(err)
	}
	records, err := erasure.ReadRecords(&log)
	if err != nil || len(records[erasure.Account]) != 1 || len(records[erasure.Newsletter]) != 1 {
		t.Fatalf("records %v: %v", records, err)
	}
	if n, err := ReplayErasures(ctx, pool, recorder, records, false); err != nil || n != 1 || !accountExists(t, ctx, pool, email) {
		t.Fatalf("dry run matched %d: %v", n, err)
	}
	if n, err := ReplayErasures(ctx, pool, recorder, records, true); err != nil || n != 1 {
		t.Fatalf("replay deleted %d: %v", n, err)
	}
	for _, table := range []string{"accounts", "account_email_verifications", "account_email_outbox"} {
		if got := countRows(t, ctx, pool, `SELECT count(*) FROM `+table+` WHERE email = $1`, email); got != 0 {
			t.Fatalf("%s keeps the erased address", table)
		}
	}
	if !accountExists(t, ctx, pool, otherEmail) {
		t.Fatal("replay deleted another account")
	}
	if n, err := ReplayErasures(ctx, pool, recorder, records, true); err != nil || n != 0 {
		t.Fatalf("second replay matched %d: %v", n, err)
	}
}

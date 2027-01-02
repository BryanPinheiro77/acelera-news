package accounts

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"testing"
)

func outboxRows(t *testing.T, ctx context.Context, s *Service) int {
	t.Helper()
	return countRows(t, ctx, s.pool, `SELECT count(*) FROM account_email_outbox`)
}

// The request only queues: nothing reaches the transport until the mailer
// runs, for a new address and for one that already has an account alike.
func TestRegistrationAndResetRequestsNeverWaitOnTheTransport(t *testing.T) {
	pool, ctx := isolatedPool(t)
	seedAccount(t, ctx, pool, otherEmail)
	sender := &fakeSender{}
	s := New(pool, mailerFor(sender))
	for _, address := range []string{email, otherEmail} {
		if err := s.register(ctx, address, "en"); err != nil {
			t.Fatal(err)
		}
		if err := s.requestPasswordReset(ctx, address, "en"); err != nil {
			t.Fatal(err)
		}
	}
	if len(sender.mails) != 0 {
		t.Fatal("a request called the transport")
	}
	// One verification for the new address, one reset for the existing one.
	if outboxRows(t, ctx, s) != 2 {
		t.Fatalf("outbox holds %d messages", outboxRows(t, ctx, s))
	}
	flush(t, ctx, s)
	if sender.calls != 1 || sender.resetCalls != 1 || outboxRows(t, ctx, s) != 0 {
		t.Fatal("the mailer did not deliver exactly the two queued messages")
	}
	for _, m := range sender.mails {
		if !strings.HasPrefix(m.Subject, "Confirm") && !strings.HasPrefix(m.Subject, "Reset") {
			t.Fatalf("locale not applied: %q", m.Subject)
		}
	}
}

// A queued message survives the process: another Service with the same secret
// sends it, and the code it carries redeems the stored hash.
func TestQueuedVerificationSurvivesARestart(t *testing.T) {
	pool, ctx := isolatedPool(t)
	if err := New(pool, mailerFor(&fakeSender{})).register(ctx, email, ""); err != nil {
		t.Fatal(err)
	}
	var stored []byte
	if err := pool.QueryRow(ctx, `SELECT nonce FROM account_email_outbox`).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	sender := &fakeSender{}
	restarted := New(pool, mailerFor(sender))
	flush(t, ctx, restarted)
	if sender.calls != 1 || sender.token == base64.RawURLEncoding.EncodeToString(stored) {
		t.Fatal("restarted mailer did not send a code derived from the stored nonce")
	}
	if err := restarted.verifyEmail(ctx, sender.token, password); err != nil {
		t.Fatal("delivered code did not redeem:", err)
	}
	// A different secret cannot produce a code that redeems anything.
	other := NewMailer(&fakeSender{}, []byte(strings.Repeat("another-secret-", 3)), "https://site.example.test")
	if code, _ := other.code(stored); code == sender.token {
		t.Fatal("code does not depend on the secret")
	}
}

func TestUnknownOutcomeRetriesWithTheSameKeyAndCode(t *testing.T) {
	pool, ctx := isolatedPool(t)
	sender := &fakeSender{err: errors.New("synthetic timeout")}
	s := New(pool, mailerFor(sender))
	if err := s.register(ctx, email, ""); err != nil {
		t.Fatal(err)
	}
	flush(t, ctx, s)
	flush(t, ctx, s) // backoff: not due yet
	if sender.calls != 1 || outboxRows(t, ctx, s) != 1 {
		t.Fatal("an unknown outcome was dropped or retried before its backoff")
	}
	if _, err := pool.Exec(ctx, `UPDATE account_email_outbox SET next_attempt_at = statement_timestamp()`); err != nil {
		t.Fatal(err)
	}
	sender.err = nil
	flush(t, ctx, s)
	if sender.calls != 2 || outboxRows(t, ctx, s) != 0 {
		t.Fatal("retry did not complete")
	}
	first, second := sender.mails[0], sender.mails[1]
	if first.Key == "" || first.Key != second.Key || first.Text != second.Text {
		t.Fatal("a retry changed the idempotency key or the code")
	}
}

func TestRejectedExpiredAndExhaustedMessagesAreDropped(t *testing.T) {
	pool, ctx := isolatedPool(t)
	sender := &fakeSender{rejected: true}
	s := New(pool, mailerFor(sender))
	if err := s.register(ctx, email, ""); err != nil {
		t.Fatal(err)
	}
	flush(t, ctx, s)
	flush(t, ctx, s)
	if sender.calls != 1 || outboxRows(t, ctx, s) != 0 {
		t.Fatal("a rejected message was kept or retried")
	}

	sender.rejected = false
	for _, address := range []string{"expired@example.test", "exhausted@example.test"} {
		if err := s.register(ctx, address, ""); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := pool.Exec(ctx, `UPDATE account_email_outbox SET expires_at = statement_timestamp() - interval '1 second'
		WHERE email = 'expired@example.test'`); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE account_email_outbox SET attempts = $1
		WHERE email = 'exhausted@example.test'`, maxMailAttempts); err != nil {
		t.Fatal(err)
	}
	flush(t, ctx, s)
	if sender.calls != 1 || outboxRows(t, ctx, s) != 0 {
		t.Fatal("an expired or exhausted message was sent or kept")
	}
}

// A newer code queued while an older one is being sent must not be deleted
// with the older one; the same pass then sends it.
func TestNewerCodeQueuedDuringDeliveryIsKept(t *testing.T) {
	pool, ctx := isolatedPool(t)
	sender := &requeueSender{}
	s := New(pool, NewMailer(sender, testMailSecret, "https://site.example.test"))
	sender.during = func() {
		if _, err := pool.Exec(ctx, `UPDATE account_email_verifications
			SET requested_at = statement_timestamp() - interval '6 minutes'`); err != nil {
			t.Error(err)
		}
		if err := s.register(ctx, email, ""); err != nil {
			t.Error(err)
		}
	}
	if err := s.register(ctx, email, ""); err != nil {
		t.Fatal(err)
	}
	flush(t, ctx, s)
	if sender.sent != 2 || outboxRows(t, ctx, s) != 0 || sender.keys[0] == sender.keys[1] {
		t.Fatalf("sent %d, outbox %d: the newer code was lost or resent as the old one", sender.sent, outboxRows(t, ctx, s))
	}
}

type requeueSender struct {
	sent   int
	keys   []string
	during func()
}

func (r *requeueSender) SendAccountMail(_ context.Context, m Mail) (bool, error) {
	r.sent++
	r.keys = append(r.keys, m.Key)
	if r.sent == 1 && r.during != nil {
		r.during()
	}
	return false, nil
}

func TestDeletionAndPasswordChangeDropPendingMail(t *testing.T) {
	pool, ctx := isolatedPool(t)
	seedAccount(t, ctx, pool, email)
	seedAccount(t, ctx, pool, otherEmail)
	sender := &fakeSender{}
	s := New(pool, mailerFor(sender))
	for _, address := range []string{email, otherEmail} {
		if err := s.requestPasswordReset(ctx, address, ""); err != nil {
			t.Fatal(err)
		}
	}
	token, err := s.login(ctx, email, password)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.deleteAccount(ctx, token, password, true, false); err != nil {
		t.Fatal(err)
	}
	theirs, err := s.login(ctx, otherEmail, password)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.changePassword(ctx, theirs, password, changedPassword); err != nil {
		t.Fatal(err)
	}
	if outboxRows(t, ctx, s) != 0 {
		t.Fatal("mail for a deleted account or a superseded reset code was kept")
	}
	flush(t, ctx, s)
	if len(sender.mails) != 0 {
		t.Fatal("mail was sent after deletion or password change")
	}
}

func TestRenderedMailKeepsTheCodeOutOfTheRequestURL(t *testing.T) {
	code := strings.Repeat("A", 43)
	for _, locale := range []string{"pt-BR", "en", "es", "fr"} {
		for kind, field := range map[string]string{mailVerification: "/confirm#verify=", mailPasswordReset: "/reset-password#reset="} {
			m := renderMail(kind, locale, email, code, "https://site.example.test")
			link := "https://site.example.test/account" + field + code
			if m.To != email || m.Subject == "" || !strings.Contains(m.Text, link) || !strings.Contains(m.HTML, `href="`+link+`"`) {
				t.Fatalf("%s/%s: link or recipient missing", kind, locale)
			}
		}
	}
	if renderMail(mailVerification, "fr", email, code, "https://x.test").Subject != mailTexts[mailVerification]["pt-BR"].subject {
		t.Fatal("unknown locale did not fall back to pt-BR")
	}
}

func TestMailConfigurationIsAllOrNothing(t *testing.T) {
	secret := strings.Repeat("s", MinMailSecretBytes)
	full := map[string]string{"ACCOUNT_EMAIL_SECRET": secret, "ACCOUNT_EMAIL_FROM": "Acelera <contas@example.test>", "RESEND_API_KEY": "re_synthetic", "SITE_URL": "https://site.example.test"}
	load := func(env map[string]string) MailConfig {
		return LoadMailConfig(func(name string) (string, bool) { v, ok := env[name]; return v, ok })
	}
	if cfg := load(full); !cfg.Enabled || cfg.Warning != "" {
		t.Fatal("complete configuration was not enabled")
	}
	if cfg := load(map[string]string{"RESEND_API_KEY": "re_synthetic"}); cfg.Enabled || cfg.Warning != "" {
		t.Fatal("absent account email should be off without a warning")
	}
	for name, bad := range map[string]string{"ACCOUNT_EMAIL_SECRET": "short", "ACCOUNT_EMAIL_FROM": "not an address", "RESEND_API_KEY": "", "SITE_URL": "http://site.example.test"} {
		env := map[string]string{}
		for k, v := range full {
			env[k] = v
		}
		env[name] = bad
		cfg := load(env)
		if cfg.Enabled || cfg.Warning == "" || strings.Contains(cfg.Warning, bad) && bad != "" {
			t.Fatalf("%s=%q: enabled %v, warning %q", name, bad, cfg.Enabled, cfg.Warning)
		}
	}
	if NewMailer(&fakeSender{}, []byte("short"), "https://site.example.test") != nil || NewMailer(nil, []byte(secret), "https://site.example.test") != nil {
		t.Fatal("incomplete mailer was created")
	}
}

// hookSender runs during(n) inside its n-th send, then records the message.
type hookSender struct {
	mails  []Mail
	during func(n int)
}

func (h *hookSender) SendAccountMail(_ context.Context, m Mail) (bool, error) {
	h.mails = append(h.mails, m)
	if h.during != nil {
		h.during(len(h.mails))
	}
	return false, nil
}

// Changes made while an earlier message of the same pass is sending apply to
// the later ones: they are claimed only right before their own send.
func TestBatchHonoursDeletionReplacementAndExpiryDuringAPass(t *testing.T) {
	pool, ctx := isolatedPool(t)
	seedAccount(t, ctx, pool, otherEmail)
	sender := &hookSender{}
	s := New(pool, NewMailer(sender, testMailSecret, "https://site.example.test"))
	for _, address := range []string{"first@example.test", "replaced@example.test", "expiring@example.test"} {
		if err := s.register(ctx, address, ""); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.requestPasswordReset(ctx, otherEmail, ""); err != nil {
		t.Fatal(err)
	}
	sender.during = func(n int) {
		if n != 1 {
			return
		}
		token, err := s.login(ctx, otherEmail, password)
		if err != nil {
			t.Error(err)
			return
		}
		if err := s.deleteAccount(ctx, token, password, true, false); err != nil {
			t.Error(err)
		}
		if _, err := pool.Exec(ctx, `UPDATE account_email_verifications SET requested_at = statement_timestamp() - interval '6 minutes'
			WHERE email = 'replaced@example.test'`); err != nil {
			t.Error(err)
		}
		if err := s.register(ctx, "replaced@example.test", "en"); err != nil {
			t.Error(err)
		}
		if _, err := pool.Exec(ctx, `UPDATE account_email_outbox SET expires_at = statement_timestamp() - interval '1 second'
			WHERE email = 'expiring@example.test'`); err != nil {
			t.Error(err)
		}
	}
	flush(t, ctx, s)
	recipients := map[string]Mail{}
	for _, m := range sender.mails {
		recipients[m.To] = m
	}
	if len(sender.mails) != 2 || recipients[otherEmail].To != "" || recipients["expiring@example.test"].To != "" {
		t.Fatalf("sent to %v: deleted or expired mail went out", recipients)
	}
	replaced, ok := recipients["replaced@example.test"]
	if !ok || !strings.HasPrefix(replaced.Subject, "Confirm") {
		t.Fatal("the replacement code was not the one sent")
	}
	_, code, _ := strings.Cut(replaced.Text, "/account/confirm#verify=")
	code, _, _ = strings.Cut(code, "\n")
	if err := s.verifyEmail(ctx, code, password); err != nil {
		t.Fatal("the sent replacement code does not redeem:", err)
	}
	// The expired message is purged at the start of the next pass.
	flush(t, ctx, s)
	if len(sender.mails) != 2 || outboxRows(t, ctx, s) != 0 {
		t.Fatal("expired mail was sent or kept")
	}
}

// A message claimed by one replica is not sent by another until the claim
// lapses, which only happens if the first replica stopped before finishing.
func TestTwoReplicasSendEachMessageOnce(t *testing.T) {
	pool, ctx := isolatedPool(t)
	first, second := &hookSender{}, &hookSender{}
	a := New(pool, NewMailer(first, testMailSecret, "https://site.example.test"))
	b := New(pool, NewMailer(second, testMailSecret, "https://site.example.test"))
	for i := range 6 {
		if err := a.register(ctx, fmt.Sprintf("reader%d@example.test", i), ""); err != nil {
			t.Fatal(err)
		}
	}
	errs := make(chan error, 2)
	for _, s := range []*Service{a, b} {
		go func() {
			_, err := s.deliverDue(ctx)
			errs <- err
		}()
	}
	for range 2 {
		if err := <-errs; err != nil {
			t.Fatal(err)
		}
	}
	seen := map[string]int{}
	for _, m := range append(first.mails, second.mails...) {
		seen[m.To]++
	}
	if len(seen) != 6 {
		t.Fatalf("delivered to %d of 6 addresses", len(seen))
	}
	for address, n := range seen {
		if n != 1 {
			t.Fatalf("%s received %d messages", address, n)
		}
	}

	// A live claim blocks the other replica; a lapsed one hands the message over.
	if err := a.register(ctx, "stalled@example.test", ""); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := a.claimMail(ctx); !ok || err != nil {
		t.Fatal("claim failed:", err)
	}
	before := len(second.mails)
	flush(t, ctx, b)
	if len(second.mails) != before {
		t.Fatal("another replica sent a message under a live claim")
	}
	if _, err := pool.Exec(ctx, `UPDATE account_email_outbox SET claimed_until = statement_timestamp() - interval '1 second'`); err != nil {
		t.Fatal(err)
	}
	flush(t, ctx, b)
	if len(second.mails) != before+1 {
		t.Fatal("a lapsed claim was not taken over")
	}
}

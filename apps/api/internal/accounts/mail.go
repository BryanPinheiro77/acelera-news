package accounts

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"log/slog"
	"net/mail"
	"net/url"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// MinMailSecretBytes is the shortest accepted ACCOUNT_EMAIL_SECRET. It turns
// stored nonces into codes, so changing it voids every pending email.
const MinMailSecretBytes = 32

const (
	mailVerification  = "verification"
	mailPasswordReset = "password_reset"
	// A message is tried at most this many times before it is dropped.
	maxMailAttempts = 5
	// One pass sends at most this many messages.
	mailBatch = 10
)

// Mail is one rendered account email. Key is stable across retries of the
// same message, so the provider can drop duplicates.
type Mail struct {
	Key, To, Subject, Text, HTML string
}

// Transport delivers one Mail. rejected reports a permanent refusal; an error
// means the outcome is unknown and the message is retried with the same Key.
type Transport interface {
	SendAccountMail(ctx context.Context, m Mail) (rejected bool, err error)
}

// Mailer renders and sends the codes queued in account_email_outbox.
type Mailer struct {
	transport Transport
	secret    []byte
	site      string
	kick      chan struct{}
}

// NewMailer returns nil when anything is missing, which keeps registration and
// password recovery disabled (ADR 0023).
func NewMailer(transport Transport, secret []byte, site string) *Mailer {
	origin, err := mailOrigin(site)
	if transport == nil || len(secret) < MinMailSecretBytes || err != nil {
		return nil
	}
	return &Mailer{transport: transport, secret: secret, site: origin, kick: make(chan struct{}, 1)}
}

// MailConfig is the server configuration for account email. Values never
// appear in warnings.
type MailConfig struct {
	Enabled         bool
	Secret          []byte
	From, Key, Site string
	Warning         string
}

// LoadMailConfig reads ACCOUNT_EMAIL_SECRET, ACCOUNT_EMAIL_FROM, RESEND_API_KEY
// and SITE_URL. With no secret and no sender address account email is simply
// off; a partial configuration is off with a warning.
func LoadMailConfig(lookup func(string) (string, bool)) MailConfig {
	value := func(name string) string {
		raw, _ := lookup(name)
		return strings.TrimSpace(raw)
	}
	cfg := MailConfig{Secret: []byte(value("ACCOUNT_EMAIL_SECRET")), From: value("ACCOUNT_EMAIL_FROM"), Key: value("RESEND_API_KEY"), Site: value("SITE_URL")}
	if len(cfg.Secret) == 0 && cfg.From == "" {
		return MailConfig{}
	}
	_, fromErr := mail.ParseAddress(cfg.From)
	_, siteErr := mailOrigin(cfg.Site)
	switch {
	case len(cfg.Secret) < MinMailSecretBytes:
		return MailConfig{Warning: "account email disabled: ACCOUNT_EMAIL_SECRET must have at least 32 characters"}
	case fromErr != nil:
		return MailConfig{Warning: "account email disabled: ACCOUNT_EMAIL_FROM is not a mail address"}
	case cfg.Key == "":
		return MailConfig{Warning: "account email disabled: RESEND_API_KEY is not set"}
	case siteErr != nil:
		return MailConfig{Warning: "account email disabled: SITE_URL must be the site's https origin"}
	}
	cfg.Enabled = true
	return cfg
}

// mailOrigin accepts an https origin, or http for a loopback host in development.
func mailOrigin(raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.User != nil || (u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.Fragment != "" {
		return "", errors.New("invalid site origin")
	}
	host := u.Hostname()
	if u.Scheme != "https" && (u.Scheme != "http" || (host != "localhost" && host != "127.0.0.1")) {
		return "", errors.New("invalid site origin")
	}
	return u.Scheme + "://" + u.Host, nil
}

func newNonce() []byte {
	nonce := make([]byte, 32)
	rand.Read(nonce)
	return nonce
}

// code derives the emailed code from a stored nonce; the code tables keep
// sha256(code), so a database copy without the secret cannot redeem anything.
func (m *Mailer) code(nonce []byte) (string, []byte) {
	mac := hmac.New(sha256.New, m.secret)
	mac.Write(nonce)
	code := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	hash := sha256.Sum256([]byte(code))
	return code, hash[:]
}

func mailKey(nonce []byte) string {
	sum := sha256.Sum256(append([]byte("account-mail:"), nonce...))
	return hex.EncodeToString(sum[:16])
}

func mailLocale(raw string) string {
	switch raw {
	case "en", "es":
		return raw
	default:
		return "pt-BR"
	}
}

// wake asks the mailer to look at the outbox now instead of at its next tick.
func (m *Mailer) wake() {
	if m == nil {
		return
	}
	select {
	case m.kick <- struct{}{}:
	default:
	}
}

// RunMailer delivers queued account email until ctx ends. Every replica may
// run it: rows are claimed with SKIP LOCKED.
func (s *Service) RunMailer(ctx context.Context) {
	if s.mailer == nil {
		return
	}
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	for {
		if _, err := s.deliverDue(ctx); err != nil && ctx.Err() == nil {
			slog.Warn("account email delivery pass failed")
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		case <-s.mailer.kick:
		}
	}
}

type pendingMail struct {
	kind, email, locale string
	nonce               []byte
	attempts            int
}

// deliverDue drops expired or exhausted messages, then sends up to one batch.
// Each message is claimed just before its own send, never ahead of it: a
// message deleted, replaced or expired while an earlier one was sending is
// simply not claimed. The one-minute claim outlasts the 10-second send, so no
// other replica can take a message this one is sending. It returns how many
// messages reached a final state.
func (s *Service) deliverDue(ctx context.Context) (int, error) {
	if _, err := s.pool.Exec(ctx, `DELETE FROM account_email_outbox
		WHERE expires_at <= statement_timestamp()
			OR (attempts >= $1 AND (claimed_until IS NULL OR claimed_until <= statement_timestamp()))`, maxMailAttempts); err != nil {
		return 0, err
	}
	done := 0
	for range mailBatch {
		if ctx.Err() != nil {
			return done, ctx.Err()
		}
		p, ok, err := s.claimMail(ctx)
		if err != nil || !ok {
			return done, err
		}
		finished, err := s.deliver(ctx, p)
		if err != nil {
			return done, err
		}
		if finished {
			done++
		}
	}
	return done, nil
}

func (s *Service) claimMail(ctx context.Context) (pendingMail, bool, error) {
	var p pendingMail
	err := s.pool.QueryRow(ctx, `
		UPDATE account_email_outbox o
		SET claimed_until = statement_timestamp() + interval '1 minute', attempts = o.attempts + 1
		FROM (
			SELECT kind, email FROM account_email_outbox
			WHERE next_attempt_at <= statement_timestamp() AND expires_at > statement_timestamp()
				AND attempts < $1 AND (claimed_until IS NULL OR claimed_until <= statement_timestamp())
			ORDER BY next_attempt_at LIMIT 1 FOR UPDATE SKIP LOCKED
		) due
		WHERE o.kind = due.kind AND o.email = due.email
		RETURNING o.kind, o.email, o.locale, o.nonce, o.attempts`, maxMailAttempts).
		Scan(&p.kind, &p.email, &p.locale, &p.nonce, &p.attempts)
	if errors.Is(err, pgx.ErrNoRows) {
		return p, false, nil
	}
	return p, err == nil, err
}

func (s *Service) deliver(ctx context.Context, p pendingMail) (bool, error) {
	code, _ := s.mailer.code(p.nonce)
	message := renderMail(p.kind, p.locale, p.email, code, s.mailer.site)
	message.Key = mailKey(p.nonce)
	sendCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	rejected, err := s.mailer.transport.SendAccountMail(sendCtx, message)
	cancel()
	if err == nil {
		if rejected {
			slog.Warn("account email rejected by the provider", "kind", p.kind)
		}
		// The nonce guard keeps a newer code queued after this one was claimed.
		_, err := s.pool.Exec(ctx, `DELETE FROM account_email_outbox WHERE kind = $1 AND email = $2 AND nonce = $3`, p.kind, p.email, p.nonce)
		return err == nil, err
	}
	slog.Warn("account email delivery outcome unknown; will retry", "kind", p.kind, "attempt", p.attempts)
	// 30 s, 1 min, 2 min, 4 min: within the 15-minute reset code lifetime.
	backoff := 30 << min(p.attempts-1, 3)
	_, err = s.pool.Exec(ctx, `UPDATE account_email_outbox
		SET claimed_until = NULL, next_attempt_at = statement_timestamp() + make_interval(secs => $4)
		WHERE kind = $1 AND email = $2 AND nonce = $3`, p.kind, p.email, p.nonce, backoff)
	return false, err
}

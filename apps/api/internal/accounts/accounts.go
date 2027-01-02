package accounts

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"net/mail"
	"strings"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/platform/erasure"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	errInvalid  = errors.New("invalid account request")
	errDenied   = errors.New("invalid account credentials")
	errLimited  = errors.New("account request limit reached")
	errDisabled = errors.New("account email delivery unavailable")
)

type Service struct {
	pool       *pgxpool.Pool
	mailer     *Mailer
	newsletter NewsletterEraser
	breach     BreachChecker
	erasures   *erasure.Recorder
	clients    *clientLimits
	work       chan struct{}
}

// A nil mailer disables registration and password recovery; sign-in, password
// change and deletion work without it.
func New(pool *pgxpool.Pool, mailer *Mailer) *Service {
	return &Service{pool: pool, mailer: mailer, clients: newClientLimits(time.Now), work: make(chan struct{}, 4)}
}

func normalizedEmail(email string) (string, bool) {
	email = strings.TrimSpace(email)
	if len(email) > 254 || strings.ContainsAny(email, "\r\n") {
		return "", false
	}
	address, err := mail.ParseAddress(email)
	if err != nil || address.Address != email || address.Name != "" {
		return "", false
	}
	for _, char := range email {
		if char < 33 || char > 126 {
			return "", false
		}
	}
	return strings.ToLower(email), true
}

func newToken() (string, []byte) {
	var entropy [32]byte
	rand.Read(entropy[:])
	token := base64.RawURLEncoding.EncodeToString(entropy[:])
	hash, _ := tokenHash(token)
	return token, hash
}

func tokenHash(token string) ([]byte, bool) {
	if len(token) != base64.RawURLEncoding.EncodedLen(32) || strings.ContainsAny(token, "\r\n") {
		return nil, false
	}
	if _, err := base64.RawURLEncoding.Strict().DecodeString(token); err != nil {
		return nil, false
	}
	hash := sha256.Sum256([]byte(token))
	return hash[:], true
}

// Per-operation global ceilings bound work across replicas without trusting
// proxy headers or locking out a single address based on failed login attempts.
func (s *Service) takeRequest(ctx context.Context, operation string, limit int) error {
	var attempts int
	err := s.pool.QueryRow(ctx, `
		INSERT INTO account_request_limits (operation, window_start, attempts)
		VALUES ($1, date_trunc('minute', statement_timestamp()), 1)
		ON CONFLICT (operation) DO UPDATE
		SET window_start = greatest(account_request_limits.window_start, EXCLUDED.window_start),
			attempts = CASE WHEN account_request_limits.window_start < EXCLUDED.window_start
				THEN 1 ELSE account_request_limits.attempts + 1 END
		WHERE account_request_limits.window_start < EXCLUDED.window_start
			OR account_request_limits.attempts < $2
		RETURNING attempts`, operation, limit).Scan(&attempts)
	if errors.Is(err, pgx.ErrNoRows) {
		return errLimited
	}
	return err
}

// register queues a verification code for an address without an account and
// does nothing for one that has an account. Both answer the same way and
// neither waits on the mail provider; delivery happens later, from the outbox
// (#234). The database work still differs slightly, so equal timing is not
// guaranteed.
func (s *Service) register(ctx context.Context, email, locale string) error {
	if s.mailer == nil {
		return errDisabled
	}
	email, ok := normalizedEmail(email)
	if !ok {
		return errInvalid
	}
	if err := s.takeRequest(ctx, "register", 20); err != nil {
		return err
	}

	nonce := newNonce()
	_, hash := s.mailer.code(nonce)
	result, err := s.pool.Exec(ctx, `
		WITH code AS (
			INSERT INTO account_email_verifications (email, token_hash, requested_at, expires_at)
			SELECT $1, $2, statement_timestamp(), statement_timestamp() + interval '30 minutes'
			WHERE NOT EXISTS (SELECT FROM accounts WHERE email = $1)
			ON CONFLICT (email) DO UPDATE
			SET token_hash = EXCLUDED.token_hash, requested_at = EXCLUDED.requested_at, expires_at = EXCLUDED.expires_at
			WHERE account_email_verifications.requested_at <= statement_timestamp() - interval '5 minutes'
			RETURNING email, expires_at
		)
		`+queueMail, email, hash, mailVerification, mailLocale(locale), nonce)
	if err != nil {
		return err
	}
	if result.RowsAffected() == 1 {
		s.mailer.wake()
	}
	return nil
}

// queueMail follows a CTE named code that returns (email, expires_at). A
// newer code replaces a message still waiting for the same kind and address.
const queueMail = `INSERT INTO account_email_outbox (kind, email, locale, nonce, expires_at)
		SELECT $3, email, $4, $5, expires_at FROM code
		ON CONFLICT (kind, email) DO UPDATE
		SET locale = EXCLUDED.locale, nonce = EXCLUDED.nonce, expires_at = EXCLUDED.expires_at,
			attempts = 0, next_attempt_at = statement_timestamp(), claimed_until = NULL`

func (s *Service) verifyEmail(ctx context.Context, token, password string) error {
	if s.mailer == nil {
		return errDisabled
	}
	hash, ok := tokenHash(token)
	if !ok || !validPassword(password) {
		return errInvalid
	}
	if err := s.takeRequest(ctx, "verify", 30); err != nil {
		return err
	}
	// Only a live code reaches the breach check; the redemption below
	// rechecks it atomically.
	var live bool
	if err := s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM account_email_verifications
		WHERE token_hash = $1 AND expires_at > statement_timestamp())`, hash).Scan(&live); err != nil {
		return err
	}
	if !live {
		return errDenied
	}
	if err := s.checkNewPassword(ctx, password); err != nil {
		return err
	}
	result, err := s.pool.Exec(ctx, `
		WITH redeemed AS (
			DELETE FROM account_email_verifications
			WHERE token_hash = $1 AND expires_at > statement_timestamp()
			RETURNING email
		), created AS (
			INSERT INTO accounts (email) SELECT email FROM redeemed
			ON CONFLICT (email) DO NOTHING RETURNING id
		), unsent AS (
			DELETE FROM account_email_outbox o USING redeemed r
			WHERE o.kind = 'verification' AND o.email = r.email
		)
		INSERT INTO account_passwords (account_id, password_hash)
		SELECT id, $2 FROM created`, hash, hashPassword(password))
	if err != nil {
		return err
	}
	if result.RowsAffected() != 1 {
		return errDenied
	}
	return nil
}

func (s *Service) login(ctx context.Context, email, password string) (string, error) {
	email, ok := normalizedEmail(email)
	if !ok || len(password) == 0 || len(password) > 1024 {
		return "", errInvalid
	}
	if err := s.takeRequest(ctx, "login", 60); err != nil {
		return "", err
	}

	var id int64
	var encoded string
	err := s.pool.QueryRow(ctx, `SELECT a.id, p.password_hash
		FROM accounts a JOIN account_passwords p ON p.account_id = a.id WHERE a.email = $1`, email).Scan(&id, &encoded)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return "", err
	}
	storedCost, valid := verifyPassword(password, encoded)
	if !valid {
		return "", errDenied
	}
	return s.issueSession(ctx, id, encoded, currentPasswordCost.upgradeHash(password, storedCost))
}

// Lock the same credential row as password changes and resets, and recheck
// the verified credential after acquiring the lock. An in-flight login with
// the old password must not issue a session after revocation.
func (s *Service) issueSession(ctx context.Context, id int64, encoded, upgradedHash string) (string, error) {
	token, hash := newToken()
	result, err := s.pool.Exec(ctx, `
		WITH credential AS (
			SELECT account_id FROM account_passwords
			WHERE account_id = $1 AND password_hash = $2 FOR UPDATE
		), upgraded AS (
			UPDATE account_passwords p SET password_hash = $4
			FROM credential c WHERE p.account_id = c.account_id AND $4 <> ''
			RETURNING p.account_id
		)
		INSERT INTO account_sessions (account_id, token_hash, expires_at)
		SELECT account_id, $3, statement_timestamp() + interval '7 days'
		FROM credential WHERE $4 = '' OR EXISTS (SELECT 1 FROM upgraded)`, id, encoded, hash, upgradedHash)
	if err != nil {
		return "", err
	}
	if result.RowsAffected() != 1 {
		return "", errDenied
	}
	return token, nil
}

func (s *Service) session(ctx context.Context, token string) (string, error) {
	hash, ok := tokenHash(token)
	if !ok {
		return "", errDenied
	}
	var email string
	err := s.pool.QueryRow(ctx, `
		SELECT a.email FROM account_sessions s JOIN accounts a ON a.id = s.account_id
		WHERE s.token_hash = $1 AND s.expires_at > statement_timestamp()
			AND s.last_seen_at > statement_timestamp() - interval '24 hours'`, hash).Scan(&email)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", errDenied
	}
	return email, err
}

func (s *Service) refresh(ctx context.Context, token string) error {
	hash, ok := tokenHash(token)
	if !ok {
		return errDenied
	}
	// A live session answers 204 whether or not it needed a write (at most one
	// every five minutes); a missing, revoked or expired one is denied (ADR 0023).
	var live bool
	err := s.pool.QueryRow(ctx, `
		WITH live AS (
			SELECT token_hash, last_seen_at FROM account_sessions
			WHERE token_hash = $1 AND expires_at > statement_timestamp()
				AND last_seen_at > statement_timestamp() - interval '24 hours'
		), touched AS (
			UPDATE account_sessions s SET last_seen_at = statement_timestamp()
			FROM live WHERE s.token_hash = live.token_hash
				AND live.last_seen_at <= statement_timestamp() - interval '5 minutes'
			RETURNING 1
		)
		SELECT EXISTS (SELECT 1 FROM live)`, hash).Scan(&live)
	if err != nil {
		return err
	}
	if !live {
		return errDenied
	}
	return nil
}

func (s *Service) logout(ctx context.Context, token string) error {
	hash, ok := tokenHash(token)
	if !ok {
		return nil
	}
	_, err := s.pool.Exec(ctx, `DELETE FROM account_sessions WHERE token_hash = $1`, hash)
	return err
}

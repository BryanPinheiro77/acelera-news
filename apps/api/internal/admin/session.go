package admin

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"net/netip"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Session and throttle bounds (ADR 0060).
const (
	SessionLifetime = 12 * time.Hour
	SessionIdle     = 2 * time.Hour
	seenInterval    = 5 * time.Minute
	failureWindow   = 15 * time.Minute
	// A client gets five tries per window; all clients together get thirty,
	// which bounds a distributed guess rate without locking out at once.
	clientFailures = 5
	totalFailures  = 30
	// loginLock serializes logins so concurrent guesses cannot pass the
	// throttle together.
	loginLock = 6060
)

var (
	ErrDisabled     = errors.New("admin panel is not configured")
	ErrInvalid      = errors.New("invalid admin credentials")
	ErrLimited      = errors.New("too many failed admin logins")
	ErrUnauthorized = errors.New("admin session is missing or expired")
	ErrUnavailable  = errors.New("admin store unavailable")
)

// Auth holds the configured credential. A zero Auth is disabled.
type Auth struct {
	pool *pgxpool.Pool
	cred credential
	on   bool
}

// NewAuth returns a disabled Auth for an empty hash and an error for a
// malformed one, so a broken configuration is visible at startup.
func NewAuth(pool *pgxpool.Pool, encodedHash string) (Auth, error) {
	if encodedHash == "" {
		return Auth{}, nil
	}
	cred, ok := parseHash(encodedHash)
	if !ok {
		return Auth{}, errors.New("ADMIN_PASSWORD_HASH is malformed; generate it with cmd/admin-hash")
	}
	return Auth{pool: pool, cred: cred, on: true}, nil
}

func (a Auth) Enabled() bool { return a.on }

// ClientKey keeps only a plain IP address; anything else shares one bucket.
func ClientKey(value string) string {
	if address, err := netip.ParseAddr(value); err == nil {
		return address.Unmap().String()
	}
	return "unknown"
}

// Login verifies password and returns a new session token.
func (a Auth) Login(ctx context.Context, client, password string) (string, error) {
	if !a.on {
		return "", ErrDisabled
	}
	tx, err := a.pool.Begin(ctx)
	if err != nil {
		return "", ErrUnavailable
	}
	defer tx.Rollback(context.WithoutCancel(ctx))
	var mine, all int
	_, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, loginLock)
	if err == nil {
		_, err = tx.Exec(ctx, `DELETE FROM admin_login_failures WHERE failed_at < now() - interval '1 day'`)
	}
	if err == nil {
		err = tx.QueryRow(ctx, `SELECT count(*) FILTER (WHERE client=$1), count(*)
			FROM admin_login_failures WHERE failed_at > now() - make_interval(secs => $2)`, client, failureWindow.Seconds()).Scan(&mine, &all)
	}
	if err != nil {
		return "", ErrUnavailable
	}
	if mine >= clientFailures || all >= totalFailures {
		return "", ErrLimited
	}
	if !a.cred.matches(password) {
		if _, err := tx.Exec(ctx, `INSERT INTO admin_login_failures(client) VALUES ($1)`, client); err != nil {
			return "", ErrUnavailable
		}
		if tx.Commit(ctx) != nil {
			return "", ErrUnavailable
		}
		return "", ErrInvalid
	}
	raw := make([]byte, 32)
	rand.Read(raw)
	token := base64.RawURLEncoding.EncodeToString(raw)
	digest := sha256.Sum256([]byte(token))
	_, err = tx.Exec(ctx, `DELETE FROM admin_login_failures WHERE client=$1`, client)
	if err == nil {
		_, err = tx.Exec(ctx, `DELETE FROM admin_sessions WHERE expires_at <= now() OR last_seen_at <= now() - make_interval(secs => $1) OR credential <> $2`,
			SessionIdle.Seconds(), a.cred.digest[:])
	}
	if err == nil {
		_, err = tx.Exec(ctx, `INSERT INTO admin_sessions(token_hash, credential, expires_at) VALUES ($1, $2, now() + make_interval(secs => $3))`,
			digest[:], a.cred.digest[:], SessionLifetime.Seconds())
	}
	if err != nil || tx.Commit(ctx) != nil {
		return "", ErrUnavailable
	}
	return token, nil
}

func tokenDigest(token string) ([]byte, bool) {
	raw, err := base64.RawURLEncoding.Strict().DecodeString(token)
	if err != nil || len(raw) != 32 {
		return nil, false
	}
	digest := sha256.Sum256([]byte(token))
	return digest[:], true
}

// Authorize accepts a live session issued under the current password and
// refreshes its idle clock at a bounded rate.
func (a Auth) Authorize(ctx context.Context, token string) error {
	if !a.on {
		return ErrDisabled
	}
	digest, ok := tokenDigest(token)
	if !ok {
		return ErrUnauthorized
	}
	var stale bool
	err := a.pool.QueryRow(ctx, `SELECT last_seen_at < now() - make_interval(secs => $4) FROM admin_sessions WHERE token_hash=$1 AND credential=$2
		AND expires_at > now() AND last_seen_at > now() - make_interval(secs => $3)`, digest, a.cred.digest[:], SessionIdle.Seconds(), seenInterval.Seconds()).Scan(&stale)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrUnauthorized
	}
	if err != nil {
		return ErrUnavailable
	}
	if stale {
		if _, err := a.pool.Exec(ctx, `UPDATE admin_sessions SET last_seen_at=now() WHERE token_hash=$1`, digest); err != nil {
			return ErrUnavailable
		}
	}
	return nil
}

// Logout ends the session; an unknown token is already logged out.
func (a Auth) Logout(ctx context.Context, token string) error {
	if !a.on {
		return ErrDisabled
	}
	digest, ok := tokenDigest(token)
	if !ok {
		return nil
	}
	if _, err := a.pool.Exec(ctx, `DELETE FROM admin_sessions WHERE token_hash=$1`, digest); err != nil {
		return ErrUnavailable
	}
	return nil
}

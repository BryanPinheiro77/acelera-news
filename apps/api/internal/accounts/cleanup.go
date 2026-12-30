package accounts

import (
	"context"
	"log/slog"
	"time"
)

// RunCleanup deletes expired account records once an hour until ctx ends
// (#235). Every row it removes has already stopped working; this only bounds
// how long it is stored.
func (s *Service) RunCleanup(ctx context.Context) {
	ticker := time.NewTicker(time.Hour)
	defer ticker.Stop()
	for {
		if _, err := s.cleanup(ctx); err != nil && ctx.Err() == nil {
			slog.Warn("account cleanup failed")
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// cleanup removes expired verification and reset codes, account email whose
// code expired (also when account email is off and no mailer purges it), and
// sessions past their absolute or idle expiry. It reports how many rows it
// deleted.
func (s *Service) cleanup(ctx context.Context) (int64, error) {
	var removed int64
	err := s.pool.QueryRow(ctx, `
		WITH verifications AS (
			DELETE FROM account_email_verifications WHERE expires_at <= statement_timestamp() RETURNING 1
		), resets AS (
			DELETE FROM account_password_resets WHERE expires_at <= statement_timestamp() RETURNING 1
		), mail AS (
			DELETE FROM account_email_outbox WHERE expires_at <= statement_timestamp() RETURNING 1
		), sessions AS (
			DELETE FROM account_sessions
			WHERE expires_at <= statement_timestamp() OR last_seen_at <= statement_timestamp() - interval '24 hours'
			RETURNING 1
		)
		SELECT (SELECT count(*) FROM verifications) + (SELECT count(*) FROM resets) + (SELECT count(*) FROM mail) + (SELECT count(*) FROM sessions)`).Scan(&removed)
	return removed, err
}

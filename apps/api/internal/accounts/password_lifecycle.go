package accounts

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

func (s *Service) requestPasswordReset(ctx context.Context, email, locale string) error {
	if s.mailer == nil {
		return errDisabled
	}
	email, ok := normalizedEmail(email)
	if !ok {
		return errInvalid
	}
	if err := s.takeRequest(ctx, "password-reset-request", 20); err != nil {
		return err
	}

	nonce := newNonce()
	_, hash := s.mailer.code(nonce)
	result, err := s.pool.Exec(ctx, `
		WITH credential AS (
			SELECT p.account_id, a.email FROM accounts a JOIN account_passwords p ON p.account_id = a.id
			WHERE a.email = $1 FOR UPDATE OF p
		), stored AS (
			INSERT INTO account_password_resets (account_id, token_hash, requested_at, expires_at)
			SELECT account_id, $2, statement_timestamp(), statement_timestamp() + interval '15 minutes'
			FROM credential
			ON CONFLICT (account_id) DO UPDATE
			SET token_hash = EXCLUDED.token_hash, requested_at = EXCLUDED.requested_at, expires_at = EXCLUDED.expires_at
			WHERE account_password_resets.requested_at <= statement_timestamp() - interval '5 minutes'
			RETURNING account_id, expires_at
		), code AS (
			SELECT c.email, stored.expires_at FROM stored JOIN credential c USING (account_id)
		)
		`+queueMail, email, hash, mailPasswordReset, mailLocale(locale), nonce)
	if err != nil {
		return err
	}
	if result.RowsAffected() == 1 {
		s.mailer.wake()
	}
	return nil
}

func (s *Service) resetPassword(ctx context.Context, token, next string) error {
	if s.mailer == nil {
		return errDisabled
	}
	hash, ok := tokenHash(token)
	if !ok || !validPassword(next) {
		return errInvalid
	}
	if err := s.takeRequest(ctx, "password-reset", 30); err != nil {
		return err
	}

	var id int64
	if err := s.pool.QueryRow(ctx, `SELECT account_id FROM account_password_resets
		WHERE token_hash = $1 AND expires_at > statement_timestamp()`, hash).Scan(&id); err != nil {
		return denyMissing(err)
	}
	if err := s.checkNewPassword(ctx, next); err != nil {
		return err
	}
	encoded := hashPassword(next)
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var accountID int64
		if err := tx.QueryRow(ctx, `SELECT account_id FROM account_passwords
			WHERE account_id = $1 FOR UPDATE`, id).Scan(&accountID); err != nil {
			return denyMissing(err)
		}
		// Recheck the token under the credential lock, after any change, reset
		// or resend that could have removed or replaced it.
		if err := tx.QueryRow(ctx, `SELECT account_id FROM account_password_resets
			WHERE account_id = $1 AND token_hash = $2 AND expires_at > statement_timestamp()`, accountID, hash).Scan(&accountID); err != nil {
			return denyMissing(err)
		}
		return replacePassword(ctx, tx, accountID, encoded)
	})
}

func (s *Service) changePassword(ctx context.Context, token, current, next string) (string, error) {
	hash, ok := tokenHash(token)
	if !ok {
		return "", errDenied
	}
	if len(current) == 0 || len(current) > 1024 || !validPassword(next) {
		return "", errInvalid
	}
	if err := s.takeRequest(ctx, "password-change", 30); err != nil {
		return "", err
	}

	var id int64
	var encoded string
	err := s.pool.QueryRow(ctx, `
		SELECT p.account_id, p.password_hash FROM account_passwords p
		JOIN account_sessions s ON s.account_id = p.account_id
		WHERE s.token_hash = $1 AND s.expires_at > statement_timestamp()
			AND s.last_seen_at > statement_timestamp() - interval '24 hours'`, hash).Scan(&id, &encoded)
	if err != nil {
		return "", denyMissing(err)
	}
	if _, valid := verifyPassword(current, encoded); !valid {
		return "", errDenied
	}
	if err := s.checkNewPassword(ctx, next); err != nil {
		return "", err
	}
	updated := hashPassword(next)
	replacement, replacementHash := newToken()
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var accountID int64
		if err := tx.QueryRow(ctx, `SELECT account_id FROM account_passwords
			WHERE account_id = $1 AND password_hash = $2 FOR UPDATE`, id, encoded).Scan(&accountID); err != nil {
			return denyMissing(err)
		}
		var expiresAt time.Time
		if err := tx.QueryRow(ctx, `SELECT expires_at FROM account_sessions
			WHERE token_hash = $1 AND account_id = $2 AND expires_at > statement_timestamp()
				AND last_seen_at > statement_timestamp() - interval '24 hours' FOR UPDATE`, hash, accountID).Scan(&expiresAt); err != nil {
			return denyMissing(err)
		}
		if err := replacePassword(ctx, tx, accountID, updated); err != nil {
			return err
		}
		result, err := tx.Exec(ctx, `INSERT INTO account_sessions (token_hash, account_id, expires_at)
			SELECT $1, $2, $3::timestamptz WHERE $3 > statement_timestamp()`, replacementHash, accountID, expiresAt)
		if err != nil {
			return err
		}
		if result.RowsAffected() != 1 {
			return errDenied
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	return replacement, nil
}

// Call with the credential row already locked. All prior sessions and reset
// codes are invalidated in the same transaction as the password update.
func replacePassword(ctx context.Context, tx pgx.Tx, accountID int64, encoded string) error {
	if _, err := tx.Exec(ctx, "UPDATE account_passwords SET password_hash = $2 WHERE account_id = $1", accountID, encoded); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, "DELETE FROM account_sessions WHERE account_id = $1", accountID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, "DELETE FROM account_password_resets WHERE account_id = $1", accountID); err != nil {
		return err
	}
	// A reset email still waiting would carry a code that no longer exists.
	_, err := tx.Exec(ctx, `DELETE FROM account_email_outbox
		WHERE kind = 'password_reset' AND email = (SELECT email FROM accounts WHERE id = $1)`, accountID)
	return err
}

func denyMissing(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return errDenied
	}
	return err
}

package accounts

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
)

var errNewsletter = errors.New("newsletter subscription erasure unavailable")

// NewsletterEraser cancels a newsletter subscription by address. The newsletter
// delivery service satisfies it, so accounts never import that module.
type NewsletterEraser interface {
	CanErase() bool
	EraseSubscription(ctx context.Context, email string) error
}

// WithNewsletter lets account deletion also erase the newsletter subscription of
// the account email when the reader asks. Without it that choice is unavailable
// and deletion refuses it instead of silently ignoring it.
func (s *Service) WithNewsletter(newsletter NewsletterEraser) *Service {
	s.newsletter = newsletter
	return s
}

func (s *Service) canEraseNewsletter() bool {
	return s.newsletter != nil && s.newsletter.CanErase()
}

// deleteAccount permanently erases the account of a signed-in reader. It needs the
// current password and an explicit confirmation. Credentials, sessions and reset
// codes go with the account through ON DELETE CASCADE.
//
// When the reader chose to unsubscribe, the newsletter subscription is erased first,
// in its own transaction, and only after the session and password were verified.
// A failure afterwards can leave the reader unsubscribed with the account intact,
// which is the direction they asked for. A failed erasure deletes nothing.
func (s *Service) deleteAccount(ctx context.Context, token, current string, confirmed, unsubscribe bool) error {
	hash, ok := tokenHash(token)
	if !ok {
		return errDenied
	}
	if !confirmed || len(current) == 0 || len(current) > 1024 {
		return errInvalid
	}
	if err := s.takeRequest(ctx, "account-delete", 10); err != nil {
		return err
	}

	var id int64
	var email, encoded string
	err := s.pool.QueryRow(ctx, `
		SELECT a.id, a.email, p.password_hash FROM accounts a
		JOIN account_passwords p ON p.account_id = a.id
		JOIN account_sessions s ON s.account_id = a.id
		WHERE s.token_hash = $1 AND s.expires_at > statement_timestamp()
			AND s.last_seen_at > statement_timestamp() - interval '24 hours'`, hash).Scan(&id, &email, &encoded)
	if err != nil {
		return denyMissing(err)
	}
	if _, valid := verifyPassword(current, encoded); !valid {
		return errDenied
	}
	if unsubscribe {
		if !s.canEraseNewsletter() || s.newsletter.EraseSubscription(ctx, email) != nil {
			return errNewsletter
		}
	}

	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		// Lock the credential and the session again so a concurrent password change,
		// logout or second deletion cannot race this one.
		var accountID int64
		if err := tx.QueryRow(ctx, `SELECT account_id FROM account_passwords
			WHERE account_id = $1 AND password_hash = $2 FOR UPDATE`, id, encoded).Scan(&accountID); err != nil {
			return denyMissing(err)
		}
		var live int
		if err := tx.QueryRow(ctx, `SELECT 1 FROM account_sessions
			WHERE token_hash = $1 AND account_id = $2 AND expires_at > statement_timestamp()
				AND last_seen_at > statement_timestamp() - interval '24 hours' FOR UPDATE`, hash, accountID).Scan(&live); err != nil {
			return denyMissing(err)
		}
		// A pending verification is keyed by address, not by account.
		if _, err := tx.Exec(ctx, `DELETE FROM account_email_verifications WHERE email = $1`, email); err != nil {
			return err
		}
		result, err := tx.Exec(ctx, `DELETE FROM accounts WHERE id = $1`, accountID)
		if err != nil {
			return err
		}
		if result.RowsAffected() != 1 {
			return errDenied
		}
		return nil
	})
}

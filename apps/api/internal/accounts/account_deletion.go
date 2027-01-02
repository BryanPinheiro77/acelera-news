package accounts

import (
	"context"
	"errors"
	"slices"
	"strconv"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/platform/erasure"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var errNewsletter = errors.New("newsletter subscription erasure unavailable")

// NewsletterEraser cancels a newsletter subscription by address inside the
// account-deletion transaction. The newsletter delivery service satisfies it,
// so accounts never import that module and its policy stays there.
type NewsletterEraser interface {
	CanErase() bool
	EraseSubscriptionIn(ctx context.Context, tx pgx.Tx, email string) ([]erasure.Entry, error)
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
// When the reader chose to unsubscribe, the newsletter subscription is erased in
// the same transaction, after the session and password were verified and locked:
// the erasure and the deletion commit together or not at all (ADR 0023).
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
	if unsubscribe && !s.canEraseNewsletter() {
		return errNewsletter
	}

	var erased []erasure.Entry
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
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
		if unsubscribe {
			subscriptions, err := s.newsletter.EraseSubscriptionIn(ctx, tx, email)
			if err != nil {
				return errNewsletter
			}
			erased = append(erased, subscriptions...)
		}
		// A pending verification is keyed by address, not by account.
		if _, err := tx.Exec(ctx, `DELETE FROM account_email_verifications WHERE email = $1`, email); err != nil {
			return err
		}
		// So is any account email still waiting to be sent to it.
		if _, err := tx.Exec(ctx, `DELETE FROM account_email_outbox WHERE email = $1`, email); err != nil {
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
	if err != nil {
		return err
	}
	// Recorded after the commit, so a restored dump can redo it (#229).
	s.erasures.Record(append([]erasure.Entry{{Kind: erasure.Account, Email: email, ID: strconv.FormatInt(id, 10)}}, erased...)...)
	return nil
}

// WithErasureLog records each account deletion in the log (#229).
func (s *Service) WithErasureLog(recorder *erasure.Recorder) *Service {
	s.erasures = recorder
	return s
}

// ReplayErasures deletes, again, each restored account that an account record
// names by id, after a dump is restored (#229). Ids are never reused, so an
// account created later for the same address is kept. Pending registrations
// and queued account email for a recorded address are deleted too: they are
// short-lived codes, and the reader can ask for a new one. Without apply it
// only counts them; with apply each deletion is confirmed or the replay fails.
// The recorder must use the ERASURE_SECRET that wrote the records.
func ReplayErasures(ctx context.Context, pool *pgxpool.Pool, recorder *erasure.Recorder, records erasure.Records, apply bool) (accounts, pending int, err error) {
	type restored struct {
		id    int64
		email string
	}
	rows, err := pool.Query(ctx, `SELECT id, email FROM accounts`)
	if err != nil {
		return 0, 0, err
	}
	stored, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (restored, error) {
		var r restored
		return r, row.Scan(&r.id, &r.email)
	})
	if err != nil {
		return 0, 0, err
	}
	for _, account := range stored {
		id := strconv.FormatInt(account.id, 10)
		if !slices.ContainsFunc(recorder.Lookup(records, erasure.Account, account.email), func(identity erasure.Identity) bool {
			return identity.ID == id
		}) {
			continue
		}
		if apply {
			// Credentials, sessions and reset codes go with the account (ON DELETE CASCADE).
			tag, err := pool.Exec(ctx, `DELETE FROM accounts WHERE id = $1 AND email = $2`, account.id, account.email)
			if err != nil {
				return accounts, pending, err
			}
			if tag.RowsAffected() != 1 {
				return accounts, pending, errors.New("restored account changed during the replay")
			}
		}
		accounts++
	}
	rows, err = pool.Query(ctx, `SELECT email FROM account_email_verifications UNION SELECT email FROM account_email_outbox`)
	if err != nil {
		return accounts, pending, err
	}
	addresses, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return accounts, pending, err
	}
	for _, email := range addresses {
		if recorder.Lookup(records, erasure.Account, email) == nil {
			continue
		}
		if apply {
			err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
				if _, err := tx.Exec(ctx, `DELETE FROM account_email_verifications WHERE email = $1`, email); err != nil {
					return err
				}
				_, err := tx.Exec(ctx, `DELETE FROM account_email_outbox WHERE email = $1`, email)
				return err
			})
			if err != nil {
				return accounts, pending, err
			}
		}
		pending++
	}
	return accounts, pending, nil
}

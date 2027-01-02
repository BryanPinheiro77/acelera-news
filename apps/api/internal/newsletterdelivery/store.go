package newsletterdelivery

import (
	"context"
	"errors"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/platform/database"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/platform/erasure"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type store struct {
	pool   *pgxpool.Pool
	secret []byte
}

// Policy transactions serialize consent, reservations and erasure, never network
// calls. A reservation is already unknown before crossing the mail boundary.
// storeLock serializes every newsletter write, including erasures that run in
// an account-deletion transaction.
const storeLock = `SELECT pg_advisory_xact_lock(7192046170)`

func (s *store) transaction(ctx context.Context, fn func(context.Context, pgx.Tx) error) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if s == nil || s.pool == nil {
		return ErrDisabled
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return database.WithContextCause(ctx, ErrUnavailable)
	}
	defer func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = tx.Rollback(cleanup)
	}()
	if _, err = tx.Exec(ctx, storeLock); err != nil {
		return database.WithContextCause(ctx, ErrUnavailable)
	}
	if err = fn(ctx, tx); err != nil {
		return database.WithContextCause(ctx, err)
	}
	if err = tx.Commit(ctx); err != nil {
		return database.WithContextCause(ctx, ErrUnavailable)
	}
	return nil
}

func reserveDay(ctx context.Context, tx pgx.Tx) error {
	var attempts int
	err := tx.QueryRow(ctx, `INSERT INTO newsletter_send_days(day,attempts) VALUES ((now() AT TIME ZONE 'UTC')::date,1)
 ON CONFLICT(day) DO UPDATE SET attempts=newsletter_send_days.attempts+1 WHERE newsletter_send_days.attempts<100 RETURNING attempts`).Scan(&attempts)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrLimit
	}
	if err != nil {
		return ErrUnavailable
	}
	return nil
}

type dispatch struct{ id, email, token string }

func (s *store) subscribe(ctx context.Context, raw string, consent bool) (dispatch, error) {
	if s == nil || len(s.secret) < 32 {
		return dispatch{}, ErrDisabled
	}
	email, err := NormalizeEmail(raw)
	if err != nil || !consent {
		return dispatch{}, ErrInvalid
	}
	token, hash, err := newToken()
	if err != nil {
		return dispatch{}, err
	}
	id, delivery := newID(), newID()
	if id == "" || delivery == "" {
		return dispatch{}, ErrUnavailable
	}
	key := recipientKey(s.secret, email)
	var out dispatch
	err = s.transaction(ctx, func(ctx context.Context, tx pgx.Tx) error {
		// A repeated request cannot extend retention of an expired pending address.
		if _, err := tx.Exec(ctx, `DELETE FROM newsletter_subscriptions WHERE recipient_key=$1 AND state='pending' AND pending_since<=now()-interval '7 days'`, key); err != nil {
			return ErrUnavailable
		}
		var state, existing string
		var generation int64
		var recent bool
		err := tx.QueryRow(ctx, `SELECT id,state,generation FROM newsletter_subscriptions WHERE recipient_key=$1 FOR UPDATE`, key).Scan(&existing, &state, &generation)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return ErrUnavailable
		}
		if state == "active" {
			return nil
		}
		if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM newsletter_deliveries WHERE recipient_key=$1 AND kind='confirmation' AND created_at>now()-interval '15 minutes')`, key).Scan(&recent); err != nil {
			return ErrUnavailable
		}
		if recent {
			return nil
		}
		var count int
		if err = tx.QueryRow(ctx, `SELECT count(*) FROM newsletter_deliveries WHERE recipient_key=$1 AND kind='confirmation' AND created_at>now()-interval '24 hours'`, key).Scan(&count); err != nil {
			return ErrUnavailable
		}
		if count >= 3 {
			return nil
		}
		if existing == "" || state == "canceled" {
			if err = tx.QueryRow(ctx, `SELECT count(*) FROM newsletter_subscriptions WHERE state<>'canceled'`).Scan(&count); err != nil {
				return ErrUnavailable
			}
			if count >= MaxRecipients {
				return ErrLimit
			}
		}
		if existing == "" {
			generation = 1
			_, err = tx.Exec(ctx, `INSERT INTO newsletter_subscriptions(id,recipient_key,email,state,consent_version,pending_since,confirmation_hash,confirmation_expires_at) VALUES($1,$2,$3,'pending',$4,now(),$5,now()+interval '24 hours')`, id, key, email, ConsentVersion, hash[:])
		} else {
			id = existing
			generation++
			_, err = tx.Exec(ctx, `UPDATE newsletter_subscriptions SET email=$2,state='pending',generation=$3,consent_version=$4,updated_at=now(),confirmed_at=NULL,pending_since=CASE WHEN state='pending' THEN pending_since ELSE now() END,confirmation_hash=$5,confirmation_expires_at=LEAST(now()+interval '24 hours',CASE WHEN state='pending' THEN pending_since+interval '7 days' ELSE now()+interval '7 days' END) WHERE id=$1`, id, email, generation, ConsentVersion, hash[:])
		}
		if err != nil {
			return ErrUnavailable
		}
		if err = reserveDay(ctx, tx); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO newsletter_deliveries(id,kind,subscription_id,recipient_key,generation,state) VALUES($1,'confirmation',$2,$3,$4,'unknown')`, delivery, id, key, generation)
		if err != nil {
			return ErrUnavailable
		}
		out = dispatch{delivery, email, token}
		return nil
	})
	if err != nil {
		return dispatch{}, err
	}
	return out, nil
}

func (s *store) confirm(ctx context.Context, token string) error {
	hash, err := tokenHash(token)
	if err != nil {
		return err
	}
	return s.transaction(ctx, func(ctx context.Context, tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE newsletter_subscriptions SET state='active',confirmed_at=now(),updated_at=now(),confirmation_hash=NULL,confirmation_expires_at=NULL WHERE confirmation_hash=$1 AND state='pending' AND confirmation_expires_at>now() AND pending_since>now()-interval '7 days'`, hash[:])
		if err != nil {
			return ErrUnavailable
		}
		if tag.RowsAffected() != 1 {
			return ErrToken
		}
		return nil
	})
}

// unsubscribe returns the erasure it committed, or none when the link was
// valid but the subscription was no longer active.
func (s *store) unsubscribe(ctx context.Context, token string) ([]erasure.Entry, error) {
	hash, err := tokenHash(token)
	if err != nil {
		return nil, err
	}
	var erased []erasure.Entry
	err = s.transaction(ctx, func(ctx context.Context, tx pgx.Tx) error {
		// A link from a previous consent generation cannot erase a later opt-in.
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM newsletter_deliveries WHERE unsubscribe_hash=$1 AND created_at>now()-interval '90 days')`, hash[:]).Scan(&exists); err != nil {
			return ErrUnavailable
		}
		if !exists {
			return ErrToken
		}
		// The CTE reads the address before the update erases it (#229).
		entry := erasure.Entry{Kind: erasure.Newsletter}
		err := tx.QueryRow(ctx, `WITH target AS (SELECT s.id, s.email FROM newsletter_subscriptions s JOIN newsletter_deliveries d ON d.subscription_id=s.id AND d.generation=s.generation WHERE d.unsubscribe_hash=$1 AND d.created_at>now()-interval '90 days' AND s.state='active' LIMIT 1)
			UPDATE newsletter_subscriptions s SET email=NULL,state='canceled',generation=s.generation+1,confirmation_hash=NULL,confirmation_expires_at=NULL,updated_at=now() FROM target WHERE s.id=target.id RETURNING COALESCE(target.email, ''), s.id, s.generation`, hash[:]).Scan(&entry.Email, &entry.ID, &entry.Generation)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return ErrUnavailable
		}
		erased = append(erased, entry)
		return nil
	})
	return erased, err
}

// erase cancels the subscription of an address, pending or active, and erases its
// mailbox and confirmation credential. It runs in the same serialized transaction
// as every other consent change. An address that never subscribed is not an error.
func (s *store) erase(ctx context.Context, raw string) ([]erasure.Entry, error) {
	if s == nil || s.pool == nil || len(s.secret) < 32 {
		return nil, ErrDisabled
	}
	email, err := NormalizeEmail(raw)
	if err != nil {
		// An address that cannot pass subscription validation never subscribed.
		return nil, nil
	}
	var erased []erasure.Entry
	err = s.transaction(ctx, func(ctx context.Context, tx pgx.Tx) error {
		erased, err = s.eraseIn(ctx, tx, email)
		return err
	})
	return erased, err
}

// eraseIn cancels the subscription for a normalized address inside tx and
// returns what it erased. A caller's transaction must take the store lock
// first, as transaction does.
func (s *store) eraseIn(ctx context.Context, tx pgx.Tx, email string) ([]erasure.Entry, error) {
	rows, err := tx.Query(ctx, `UPDATE newsletter_subscriptions SET email=NULL,state='canceled',generation=generation+1,confirmation_hash=NULL,confirmation_expires_at=NULL,updated_at=now() WHERE recipient_key=$1 AND state IN ('pending','active') RETURNING id, generation`, recipientKey(s.secret, email))
	if err != nil {
		return nil, ErrUnavailable
	}
	erased, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (erasure.Entry, error) {
		entry := erasure.Entry{Kind: erasure.Newsletter, Email: email}
		return entry, row.Scan(&entry.ID, &entry.Generation)
	})
	if err != nil {
		return nil, ErrUnavailable
	}
	return erased, nil
}

// eraseRestored cancels one restored subscription by id, only while it still
// has the generation the replay saw, and fails if nothing changed (#229).
func (s *store) eraseRestored(ctx context.Context, id string, generation int64) error {
	return s.transaction(ctx, func(ctx context.Context, tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE newsletter_subscriptions SET email=NULL,state='canceled',generation=generation+1,confirmation_hash=NULL,confirmation_expires_at=NULL,updated_at=now() WHERE id=$1 AND generation=$2 AND state IN ('pending','active')`, id, generation)
		if err != nil {
			return ErrUnavailable
		}
		if tag.RowsAffected() != 1 {
			return errors.New("restored subscription changed during the replay")
		}
		return nil
	})
}

// complete is compare-and-set and deliberately cannot requeue uncertain sends.
func (s *store) complete(ctx context.Context, id, state, provider string) error {
	if state != "accepted" && state != "rejected" || provider != "" && !validProviderID(provider) || state == "accepted" && provider == "" {
		return ErrInvalid
	}
	return s.transaction(ctx, func(ctx context.Context, tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE newsletter_deliveries SET state=$2,provider_id=NULLIF($3,''),completed_at=now() WHERE id=$1 AND state='unknown'`, id, state, provider)
		if err != nil {
			return ErrUnavailable
		}
		if tag.RowsAffected() != 1 {
			return ErrConflict
		}
		return nil
	})
}

// Cleanup erases expired addresses and bounded batches of technical records.
// Run repeatedly until no rows remain; nothing starts a background schedule.
func (s *store) cleanup(ctx context.Context) (int64, error) {
	var total int64
	err := s.transaction(ctx, func(ctx context.Context, tx pgx.Tx) error {
		queries := []string{
			`DELETE FROM newsletter_subscriptions WHERE id IN (SELECT id FROM newsletter_subscriptions WHERE state='pending' AND pending_since<=now()-interval '7 days' ORDER BY pending_since LIMIT 100)`,
			`DELETE FROM newsletter_deliveries WHERE id IN (SELECT id FROM newsletter_deliveries WHERE created_at<=now()-interval '90 days' ORDER BY created_at LIMIT 100)`,
			`DELETE FROM newsletter_subscriptions WHERE id IN (SELECT id FROM newsletter_subscriptions WHERE state='canceled' AND updated_at<=now()-interval '90 days' ORDER BY updated_at LIMIT 100)`,
			`DELETE FROM newsletter_send_days WHERE day<(now() AT TIME ZONE 'UTC')::date-90`,
			`DELETE FROM newsletter_rankings WHERE cutoff<=now()-interval '90 days'`,
		}
		for _, q := range queries {
			tag, err := tx.Exec(ctx, q)
			if err != nil {
				return ErrUnavailable
			}
			total += tag.RowsAffected()
		}
		return nil
	})
	return total, err
}

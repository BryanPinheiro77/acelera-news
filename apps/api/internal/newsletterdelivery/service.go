package newsletterdelivery

import (
	"bytes"
	"context"
	"encoding/json"
	"slices"
	"strings"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/articles"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/newsletter"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/platform/database"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/platform/erasure"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/reading"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/readinglanguage"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/sources"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/translationstorage"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Receipt means provider acceptance, never delivery to an inbox. A transport
// error leaves the pre-existing unknown reservation untouched, even on timeout.
type Receipt struct {
	ID       string
	Rejected bool
}

// Transport sends one message once (platform/resend).
type Transport interface {
	Send(context.Context, Message) (Receipt, error)
}

type Service struct {
	store    *store
	origin   string
	sender   Transport
	enabled  bool
	erasures *erasure.Recorder
}

// WithErasureLog records each unsubscribe and erasure in the log, so one made
// after a dump can be redone once the dump is restored (#229).
func (s *Service) WithErasureLog(recorder *erasure.Recorder) *Service {
	s.erasures = recorder
	return s
}

// New prepares the domain boundary without mail: opt-out and cleanup work,
// subscription and sending report ErrDisabled.
func New(pool *pgxpool.Pool, secret []byte, origin string) *Service {
	return &Service{store: &store{pool, bytes.Clone(secret)}, origin: origin}
}

// NewProduction enables mail for a configuration LoadConfig accepted (ADR 0053).
func NewProduction(pool *pgxpool.Pool, cfg Config, sender Transport) *Service {
	s := New(pool, cfg.Secret, cfg.Origin)
	s.sender, s.enabled = sender, cfg.Enabled
	return s
}
func (s *Service) Enabled() bool {
	return s != nil && s.enabled && s.sender != nil && s.store != nil && s.store.pool != nil && len(s.store.secret) >= 32
}

func (s *Service) Subscribe(ctx context.Context, email string, consent bool) error {
	if !s.Enabled() {
		return ErrDisabled
	}
	if _, err := siteOrigin(s.origin); err != nil {
		return err
	}
	d, err := s.store.subscribe(ctx, email, consent)
	if err != nil {
		return err
	}
	if d.id == "" {
		return nil
	}
	message, err := confirmationMessage(s.origin, d.email, d.id, d.token)
	if err != nil {
		return err
	}
	return s.send(ctx, message)
}
func (s *Service) Confirm(ctx context.Context, token string) error {
	if !s.Enabled() {
		return ErrDisabled
	}
	return s.store.confirm(ctx, token)
}
func (s *Service) Unsubscribe(ctx context.Context, token string) error {
	// Opt-out remains possible if sending is disabled later.
	if s == nil || s.store == nil {
		return ErrDisabled
	}
	erased, err := s.store.unsubscribe(ctx, token)
	if err == nil {
		s.erasures.Record(erased...)
	}
	return err
}

// CanErase reports whether a subscription can be found by address. Erasure needs the
// recipient secret but never an enabled sender: opt-out outlives sending.
func (s *Service) CanErase() bool {
	return s != nil && s.store != nil && s.store.pool != nil && len(s.store.secret) >= 32
}

// EraseSubscription cancels the subscription for an address and erases its mailbox.
func (s *Service) EraseSubscription(ctx context.Context, email string) error {
	if !s.CanErase() {
		return ErrDisabled
	}
	erased, err := s.store.erase(ctx, email)
	if err != nil {
		return err
	}
	s.erasures.Record(erased...)
	return nil
}

// ReplayErasures cancels, again, each restored subscription that a newsletter
// record names, after a dump is restored (#229): same address, same row, and a
// generation older than the one the erasure produced. A newer consent for the
// address (a later generation or another row) is kept. Without apply it only
// counts them; with apply each cancellation is confirmed or the replay fails.
// The recorder must use the ERASURE_SECRET that wrote the records.
func (s *Service) ReplayErasures(ctx context.Context, recorder *erasure.Recorder, records erasure.Records, apply bool) (int, error) {
	if s == nil || s.store == nil || s.store.pool == nil {
		return 0, ErrDisabled
	}
	type restored struct {
		id, email  string
		generation int64
	}
	rows, err := s.store.pool.Query(ctx, `SELECT id, generation, email FROM newsletter_subscriptions WHERE email IS NOT NULL AND state IN ('pending','active')`)
	if err != nil {
		return 0, ErrUnavailable
	}
	subscriptions, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (restored, error) {
		var r restored
		return r, row.Scan(&r.id, &r.generation, &r.email)
	})
	if err != nil {
		return 0, ErrUnavailable
	}
	count := 0
	for _, subscription := range subscriptions {
		if !slices.ContainsFunc(recorder.Lookup(records, erasure.Newsletter, subscription.email), func(identity erasure.Identity) bool {
			return identity.ID == subscription.id && subscription.generation < identity.Generation
		}) {
			continue
		}
		if apply {
			if err := s.store.eraseRestored(ctx, subscription.id, subscription.generation); err != nil {
				return count, err
			}
		}
		count++
	}
	return count, nil
}

// EraseSubscriptionIn cancels the subscription for an address inside the
// caller's transaction, so account deletion and the erasure commit or roll
// back together (PR #69 review). It takes the newsletter lock in tx and
// returns what it erased, for the caller to record after its commit.
func (s *Service) EraseSubscriptionIn(ctx context.Context, tx pgx.Tx, raw string) ([]erasure.Entry, error) {
	if !s.CanErase() {
		return nil, ErrDisabled
	}
	email, err := NormalizeEmail(raw)
	if err != nil {
		// An address that cannot pass subscription validation never subscribed.
		return nil, nil
	}
	if _, err := tx.Exec(ctx, storeLock); err != nil {
		return nil, ErrUnavailable
	}
	return s.store.eraseIn(ctx, tx, email)
}

func (s *Service) Cleanup(ctx context.Context) (int64, error) {
	if s == nil || s.store == nil {
		return 0, ErrDisabled
	}
	return s.store.cleanup(ctx)
}

// CleanupAll applies retention in bounded batches until nothing is left,
// returning how many rows it removed.
func CleanupAll(ctx context.Context, s *Service) (int64, error) {
	total := int64(0)
	for range 100 {
		n, err := s.Cleanup(ctx)
		if err != nil || n == 0 {
			return total, err
		}
		total += n
	}
	return total, nil
}

// ReconcileAccepted records an acceptance established by an operator through
// independent provider evidence. It performs no provider lookup and can never
// requeue a delivery. It is intentionally absent from the public HTTP API.
func (s *Service) ReconcileAccepted(ctx context.Context, delivery, provider string) error {
	if s == nil || s.store == nil {
		return ErrDisabled
	}
	if len(delivery) != 32 || !validProviderID(provider) {
		return ErrInvalid
	}
	return s.store.complete(ctx, delivery, "accepted", provider)
}

func (s *Service) send(ctx context.Context, message Message) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	receipt, err := s.sender.Send(ctx, message)
	if err != nil {
		return err
	}
	state := "accepted"
	if receipt.Rejected {
		state = "rejected"
	}
	// Cancellation after dispatch cannot safely undo or retry the side effect.
	// Use a separate bounded completion context; a lost commit stays unknown.
	completion, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := s.store.complete(completion, message.Key, state, receipt.ID); err != nil {
		return err
	}
	return ctx.Err()
}

func (s *Service) stories(ctx context.Context, selection newsletter.Selection) ([]Story, error) {
	if err := newsletter.Revalidate(ctx, s.store.pool, selection); err != nil {
		return nil, err
	}
	repository := articles.Store{Pool: s.store.pool}
	translations := translationstorage.New(s.store.pool)
	reader := reading.Service{Load: repository.ReadPublished, Admit: sources.ReadingPermissions, LookupTranslation: translations.Lookup}
	result := make([]Story, 0, len(selection.Highlights))
	for _, h := range selection.Highlights {
		c := h.Candidate
		doc, err := reader.Read(ctx, c.ID, "pt-BR", "pt-BR")
		if err != nil {
			return nil, database.WithContextCause(ctx, ErrUnavailable)
		}
		if doc.Content == nil || doc.Scope != readinglanguage.TitleSummary || doc.ContentVersion != int64(c.Version) || !strings.HasPrefix(strings.ToLower(doc.DisplayLanguage), "pt") || (doc.Status != readinglanguage.Original && doc.Status != readinglanguage.Translated) {
			return nil, ErrUnavailable
		}
		story := Story{ID: c.ID, Version: int(c.Version), Hash: c.Hash, Title: doc.Content.Title, Summary: doc.Content.Summary, SourceName: doc.SourceName, OriginalURL: doc.OriginalURL, Translated: doc.Status == readinglanguage.Translated}
		if !validStory(story) {
			return nil, ErrInvalid
		}
		result = append(result, story)
	}
	if err := newsletter.Revalidate(ctx, s.store.pool, selection); err != nil {
		return nil, err
	}
	return result, nil
}

// Prepare stores one immutable common edition for a Monday cutoff. Its caller
// supplies an assessment already prepared by the existing offline ranking flow.
// No model call, translation generation or recipient send happens here.
func (s *Service) Prepare(ctx context.Context, selection newsletter.Selection) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	if s == nil || s.store == nil {
		return "", ErrDisabled
	}
	cutoff, err := ScheduledCutoff(selection.Cutoff)
	if err != nil || !cutoff.Equal(selection.Cutoff) {
		return "", ErrInvalid
	}
	stories, err := s.stories(ctx, selection)
	if err != nil {
		return "", err
	}
	selected, err := json.Marshal(selection)
	if err != nil || len(selected) > 1<<20 {
		return "", ErrInvalid
	}
	body, err := json.Marshal(stories)
	if err != nil || len(body) > 128<<10 {
		return "", ErrInvalid
	}
	id := newID()
	if id == "" {
		return "", ErrUnavailable
	}
	err = s.store.transaction(ctx, func(ctx context.Context, tx pgx.Tx) error {
		var existing string
		var same bool
		err := tx.QueryRow(ctx, `SELECT id,selection=$2::jsonb AND stories=$3::jsonb FROM newsletter_editions WHERE cutoff=$1`, cutoff, selected, body).Scan(&existing, &same)
		if err == nil {
			if !same {
				return ErrConflict
			}
			id = existing
			return nil
		}
		if err != pgx.ErrNoRows {
			return ErrUnavailable
		}
		_, err = tx.Exec(ctx, `INSERT INTO newsletter_editions(id,cutoff,selection,stories) VALUES($1,$2,$3,$4)`, id, cutoff, selected, body)
		if err != nil {
			return ErrUnavailable
		}
		return nil
	})
	return id, err
}

// DeliverPass performs at most MaxRecipients single attempts. Subsequent passes
// skip every existing reservation, including rejected and uncertain outcomes.
// The latest Monday only can be sent; purged 90-day history cannot replay old mail.
// The count is completed provider responses (including refusals), not inbox deliveries.
func (s *Service) DeliverPass(ctx context.Context, edition string, now time.Time) (int, error) {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	if !s.Enabled() {
		return 0, ErrDisabled
	}
	cutoff, err := ScheduledCutoff(now)
	if err != nil {
		return 0, err
	}
	var storedCutoff time.Time
	var selected, body []byte
	err = s.store.pool.QueryRow(ctx, `SELECT cutoff,selection,stories FROM newsletter_editions WHERE id=$1`, edition).Scan(&storedCutoff, &selected, &body)
	if err != nil {
		return 0, database.WithContextCause(ctx, ErrUnavailable)
	}
	if !cutoff.Equal(storedCutoff) {
		return 0, ErrInvalid
	}
	var selection newsletter.Selection
	var stories []Story
	if json.Unmarshal(selected, &selection) != nil || json.Unmarshal(body, &stories) != nil || !selection.Cutoff.Equal(storedCutoff) {
		return 0, ErrInvalid
	}
	if len(stories) == 0 {
		return 0, nil
	}
	sent := 0
	for range MaxRecipients {
		current, err := s.stories(ctx, selection)
		if err != nil {
			return sent, err
		}
		fresh, _ := json.Marshal(current)
		frozen, _ := json.Marshal(stories)
		if !bytes.Equal(fresh, frozen) {
			return sent, ErrConflict
		}
		d, err := s.claim(ctx, edition)
		if err != nil {
			return sent, err
		}
		if d.id == "" {
			return sent, nil
		}
		// Reservations may wait for another policy transaction. Check the catalog
		// and consent again after that wait, immediately before the side effect.
		current, err = s.stories(ctx, selection)
		if err != nil {
			return sent, err
		}
		fresh, _ = json.Marshal(current)
		if !bytes.Equal(fresh, frozen) {
			return sent, ErrConflict
		}
		var authorized bool
		err = s.store.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM newsletter_deliveries d JOIN newsletter_subscriptions s ON s.id=d.subscription_id WHERE d.id=$1 AND d.state='unknown' AND s.state='active' AND s.generation=d.generation AND s.email=$2)`, d.id, d.email).Scan(&authorized)
		if err != nil {
			return sent, database.WithContextCause(ctx, ErrUnavailable)
		}
		if !authorized {
			return sent, ErrConflict
		}
		message, err := editionMessage(s.origin, d.email, d.id, d.token, cutoff, stories)
		if err != nil {
			return sent, err
		}
		if err = s.send(ctx, message); err != nil {
			return sent, err
		}
		sent++
	}
	return sent, nil
}

func (s *Service) claim(ctx context.Context, edition string) (dispatch, error) {
	var out dispatch
	token, hash, err := newToken()
	if err != nil {
		return out, err
	}
	delivery := newID()
	if delivery == "" {
		return out, ErrUnavailable
	}
	err = s.store.transaction(ctx, func(ctx context.Context, tx pgx.Tx) error {
		var databaseNow, editionCutoff time.Time
		if err := tx.QueryRow(ctx, `SELECT clock_timestamp(),cutoff FROM newsletter_editions WHERE id=$1`, edition).Scan(&databaseNow, &editionCutoff); err != nil {
			return ErrUnavailable
		}
		latest, err := ScheduledCutoff(databaseNow)
		if err != nil || !latest.Equal(editionCutoff) {
			return ErrInvalid
		}
		var id, email string
		var key []byte
		var generation int64
		err = tx.QueryRow(ctx, `SELECT s.id,s.email,s.recipient_key,s.generation FROM newsletter_subscriptions s JOIN newsletter_editions e ON e.id=$1 WHERE s.state='active' AND s.confirmed_at<=e.cutoff AND s.consent_version=$2 AND NOT EXISTS(SELECT 1 FROM newsletter_deliveries d WHERE d.edition_id=$1 AND d.recipient_key=s.recipient_key) ORDER BY s.id LIMIT 1 FOR UPDATE OF s`, edition, ConsentVersion).Scan(&id, &email, &key, &generation)
		if err == pgx.ErrNoRows {
			return nil
		}
		if err != nil {
			return ErrUnavailable
		}
		if err = reserveDay(ctx, tx); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO newsletter_deliveries(id,kind,subscription_id,recipient_key,generation,edition_id,state,unsubscribe_hash) VALUES($1,'edition',$2,$3,$4,$5,'unknown',$6)`, delivery, id, key, generation, edition, hash[:])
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

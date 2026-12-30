package newsletterdelivery

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/newsletter"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/platform/database"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func isolated(t *testing.T) (*Service, context.Context) {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set TEST_DATABASE_URL for isolated newsletter delivery tests")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	t.Cleanup(cancel)
	admin, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(admin.Close)
	schema := pgx.Identifier{"newsletter_delivery_" + rand.Text()}.Sanitize()
	if _, err = admin.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		c, stop := context.WithTimeout(context.Background(), 5*time.Second)
		defer stop()
		_, _ = admin.Exec(c, "DROP SCHEMA "+schema+" CASCADE")
	})
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err = database.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	s := New(pool, []byte(strings.Repeat("synthetic-only-key", 3)), "https://newsletter.fixture.invalid")
	s.enabled = true
	s.sender = sendFunc(func(context.Context, Message) (Receipt, error) {
		return Receipt{ID: "00000000-0000-4000-8000-000000000001"}, nil
	})
	return s, ctx
}

type sendFunc func(context.Context, Message) (Receipt, error)
type assessFunc func(context.Context, newsletter.Request) (newsletter.Response, error)

func (f assessFunc) AssessNewsletter(ctx context.Context, r newsletter.Request) (newsletter.Response, error) {
	return f(ctx, r)
}

func (f sendFunc) Send(ctx context.Context, m Message) (Receipt, error) { return f(ctx, m) }
func check(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
func scalar(t *testing.T, s *Service, ctx context.Context, q string, args ...any) int {
	t.Helper()
	var n int
	check(t, s.store.pool.QueryRow(ctx, q, args...).Scan(&n))
	return n
}

func active(t *testing.T, s *Service, ctx context.Context, email string) dispatch {
	t.Helper()
	d, err := s.store.subscribe(ctx, email, true)
	check(t, err)
	if d.id == "" {
		t.Fatal("confirmation not reserved")
	}
	check(t, s.Confirm(ctx, d.token))
	cutoff, err := ScheduledCutoff(time.Now())
	check(t, err)
	_, err = s.store.pool.Exec(ctx, `UPDATE newsletter_subscriptions SET confirmed_at=$1 WHERE recipient_key=$2`, cutoff.Add(-time.Second), recipientKey(s.store.secret, email))
	check(t, err)
	return d
}

func syntheticEdition(t *testing.T, s *Service, ctx context.Context) string {
	t.Helper()
	cutoff, err := ScheduledCutoff(time.Now())
	check(t, err)
	id := newID()
	_, err = s.store.pool.Exec(ctx, `INSERT INTO newsletter_editions(id,cutoff,selection,stories) VALUES($1,$2,'{}','[]')`, id, cutoff)
	check(t, err)
	return id
}

func TestConsentConfirmationErasureAndRetention(t *testing.T) {
	s, ctx := isolated(t)
	if _, err := s.store.subscribe(ctx, "reader@fixture.invalid", false); !errors.Is(err, ErrInvalid) {
		t.Fatal(err)
	}
	d, err := s.store.subscribe(ctx, "reader@fixture.invalid", true)
	check(t, err)
	if scalar(t, s, ctx, `SELECT count(*) FROM newsletter_subscriptions WHERE state='active'`) != 0 {
		t.Fatal("unverified subscription active")
	}
	again, err := s.store.subscribe(ctx, "reader@fixture.invalid", true)
	check(t, err)
	if again.id != "" {
		t.Fatal("cooldown failed")
	}
	check(t, s.Confirm(ctx, d.token))
	if !errors.Is(s.Confirm(ctx, d.token), ErrToken) {
		t.Fatal("confirmation replay")
	}
	// A synthetic immutable edition isolates the consent and dispatch claim tests.
	edition := syntheticEdition(t, s, ctx)
	cutoff, _ := ScheduledCutoff(time.Now())
	_, err = s.store.pool.Exec(ctx, `UPDATE newsletter_subscriptions SET confirmed_at=$1`, cutoff.Add(-time.Second))
	check(t, err)
	claim, err := s.claim(ctx, edition)
	check(t, err)
	if claim.email != "reader@fixture.invalid" {
		t.Fatal("active recipient missing")
	}
	check(t, s.Unsubscribe(ctx, claim.token))
	if scalar(t, s, ctx, `SELECT count(*) FROM newsletter_subscriptions WHERE email IS NOT NULL OR confirmation_hash IS NOT NULL`) != 0 {
		t.Fatal("cancel retained address/confirmation")
	}
	if scalar(t, s, ctx, `SELECT count(*) FROM newsletter_deliveries`) != 2 {
		t.Fatal("technical dedup records lost")
	}
	// A fresh opt-in is another generation; its old cancellation link is harmless.
	_, err = s.store.pool.Exec(ctx, `UPDATE newsletter_deliveries SET created_at=now()-interval '1 day'`)
	check(t, err)
	fresh := active(t, s, ctx, "reader@fixture.invalid")
	check(t, s.Unsubscribe(ctx, claim.token))
	if scalar(t, s, ctx, `SELECT count(*) FROM newsletter_subscriptions WHERE state='active'`) != 1 {
		t.Fatal("old opt-out canceled new consent")
	}
	if duplicate, err := s.claim(ctx, edition); err != nil || duplicate.id != "" {
		t.Fatal("same edition resent after fresh opt-in", err)
	}
	if fresh.id == d.id {
		t.Fatal("confirmation delivery reused")
	}
	_, err = s.store.subscribe(ctx, "unconfirmed@fixture.invalid", true)
	check(t, err)
	_, err = s.store.pool.Exec(ctx, `UPDATE newsletter_subscriptions SET pending_since=now()-interval '7 days' WHERE state='pending'; UPDATE newsletter_deliveries SET created_at=now()-interval '90 days'`)
	check(t, err)
	n, err := s.Cleanup(ctx)
	check(t, err)
	if n < 4 {
		t.Fatal("cleanup missed expired rows", n)
	}
	if scalar(t, s, ctx, `SELECT count(*) FROM newsletter_subscriptions WHERE state='pending'`) != 0 || scalar(t, s, ctx, `SELECT count(*) FROM newsletter_deliveries`) != 0 {
		t.Fatal("retention failed")
	}
}

func TestConcurrentClaimsReserveOnceAndUnknownCannotResend(t *testing.T) {
	s, ctx := isolated(t)
	active(t, s, ctx, "reader@fixture.invalid")
	edition := syntheticEdition(t, s, ctx)
	var err error
	var wg sync.WaitGroup
	claims := make(chan dispatch, 12)
	errs := make(chan error, 12)
	for range 12 {
		wg.Go(func() { d, err := s.claim(ctx, edition); claims <- d; errs <- err })
	}
	wg.Wait()
	close(claims)
	close(errs)
	for err := range errs {
		check(t, err)
	}
	count := 0
	var d dispatch
	for item := range claims {
		if item.id != "" {
			count++
			d = item
		}
	}
	if count != 1 {
		t.Fatal("duplicate claims", count)
	}
	s.sender = sendFunc(func(context.Context, Message) (Receipt, error) { return Receipt{}, context.DeadlineExceeded })
	if err = s.send(ctx, Message{Key: d.id}); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(err)
	}
	if scalar(t, s, ctx, `SELECT count(*) FROM newsletter_deliveries WHERE id=$1 AND state='unknown'`, d.id) != 1 {
		t.Fatal("uncertain outcome lost")
	}
	next, err := s.claim(ctx, edition)
	check(t, err)
	if next.id != "" {
		t.Fatal("uncertain attempt retried")
	}
	check(t, s.ReconcileAccepted(ctx, d.id, "00000000-0000-4000-8000-000000000002"))
	if !errors.Is(s.store.complete(ctx, d.id, "rejected", ""), ErrConflict) {
		t.Fatal("completion overwritten")
	}
}

func TestReservationLimitRollsBackConsentAndContext(t *testing.T) {
	s, ctx := isolated(t)
	_, err := s.store.pool.Exec(ctx, `INSERT INTO newsletter_send_days VALUES((now() AT TIME ZONE 'UTC')::date,100)`)
	check(t, err)
	_, err = s.store.subscribe(ctx, "reader@fixture.invalid", true)
	if !errors.Is(err, ErrLimit) {
		t.Fatal(err)
	}
	if scalar(t, s, ctx, `SELECT count(*) FROM newsletter_subscriptions`) != 0 {
		t.Fatal("failed reservation committed PII")
	}
	tx, err := s.store.pool.Begin(ctx)
	check(t, err)
	defer tx.Rollback(context.Background())
	_, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(7192046170)`)
	check(t, err)
	short, cancel := context.WithTimeout(ctx, 40*time.Millisecond)
	defer cancel()
	_, err = s.store.subscribe(short, "reader@fixture.invalid", true)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal("context cause lost", err)
	}
}

func seedSelection(t *testing.T, s *Service, ctx context.Context, cutoff time.Time, languages ...string) newsletter.Selection {
	t.Helper()
	language := "pt-BR"
	if len(languages) > 0 {
		language = languages[0]
	}
	_, err := s.store.pool.Exec(ctx, `INSERT INTO sources(id,name,feed_url,website_url,permission_url,content_scope) VALUES('infoq','Synthetic publisher','https://fixture.invalid/feed','https://fixture.invalid','https://fixture.invalid/terms','metadata_and_summary');
 INSERT INTO articles(id,source_id,source_entry_id,original_url,title,summary,display_summary,author,original_language,collected_at,last_seen_at,content_hash,publication_status,evidence_status) OVERRIDING SYSTEM VALUE
 VALUES(1,'infoq','synthetic','https://fixture.invalid/story','Notícia inteiramente fictícia','Resumo original fictício','Resumo permitido inteiramente fictício','',$2,$1,$1,decode(repeat('01',32),'hex'),'published','passed');
 INSERT INTO article_discovery(article_id,content_version,content_hash,content_type,topics) VALUES(1,1,decode(repeat('01',32),'hex'),'news',ARRAY['ai']);
 INSERT INTO publication_events(article_id,kind,reason,from_version,to_version,from_hash,to_hash,from_status,to_status,from_evidence,to_evidence,occurred_at) VALUES(1,'state_changed','synthetic',1,1,decode(repeat('01',32),'hex'),decode(repeat('01',32),'hex'),'withheld','published','not_checked','passed',$1)`, pgx.QueryExecModeSimpleProtocol, cutoff.Add(-time.Hour), language)
	check(t, err)
	selected, err := newsletter.PrepareRanking(ctx, s.store.pool, cutoff, assessFunc(func(_ context.Context, r newsletter.Request) (newsletter.Response, error) {
		c := r.Candidates[0]
		return newsletter.Response{Version: r.Version, InputID: r.InputID, Items: []newsletter.Assessment{{ID: c.ID, Impact: 4, Reach: 4, Consequence: 4, Reason: "Synthetic assessment", Quote: c.Title, Event: &newsletter.Event{Subject: "synthetic", Action: "announced", Object: fmt.Sprint(c.ID), Quote: c.Title}}}}, nil
	}))
	check(t, err)
	return selected
}

func TestRankToEditionToVerifiedRecipientAndWithdrawal(t *testing.T) {
	s, ctx := isolated(t)
	cutoff, err := ScheduledCutoff(time.Now())
	check(t, err)
	selection := seedSelection(t, s, ctx, cutoff)
	edition, err := s.Prepare(ctx, selection)
	check(t, err)
	same, err := s.Prepare(ctx, selection)
	check(t, err)
	if same != edition {
		t.Fatal("edition recreated")
	}
	active(t, s, ctx, "verified@fixture.invalid")
	_, err = s.store.subscribe(ctx, "unconfirmed@fixture.invalid", true)
	check(t, err)
	_, err = s.store.pool.Exec(ctx, `UPDATE newsletter_subscriptions SET confirmed_at=$1 WHERE state='active'`, cutoff.Add(-time.Second))
	check(t, err)
	calls := 0
	var unsubscribe string
	s.sender = sendFunc(func(_ context.Context, m Message) (Receipt, error) {
		calls++
		if m.To != "verified@fixture.invalid" || !strings.Contains(m.Text, "Resumo permitido") || !strings.Contains(m.Text, "Fonte original:") {
			t.Fatal("invalid edition")
		}
		parts := strings.Split(m.Text, "#token=")
		unsubscribe = strings.TrimSpace(parts[len(parts)-1])
		return Receipt{ID: "00000000-0000-4000-8000-000000000003"}, nil
	})
	n, err := s.DeliverPass(ctx, edition, cutoff)
	check(t, err)
	if n != 1 || calls != 1 {
		t.Fatal(n, calls)
	}
	n, err = s.RunWeekly(ctx, cutoff, nil)
	check(t, err)
	if n != 0 || calls != 1 {
		t.Fatal("repeat pass duplicated mail")
	}
	check(t, s.Unsubscribe(ctx, unsubscribe))
	if scalar(t, s, ctx, `SELECT count(*) FROM newsletter_subscriptions WHERE state='canceled' AND email IS NULL`) != 1 {
		t.Fatal("unsubscribe not applied")
	}
	_, err = s.store.pool.Exec(ctx, `UPDATE articles SET publication_status='withdrawn' WHERE id=1`)
	check(t, err)
	if _, err = s.DeliverPass(ctx, edition, cutoff); !errors.Is(err, newsletter.ErrStale) {
		t.Fatal("withdrawn story sent", err)
	}
	if _, err = s.DeliverPass(ctx, edition, cutoff.AddDate(0, 0, 7)); !errors.Is(err, ErrInvalid) {
		t.Fatal("old edition replayed", err)
	}
}

func TestDisabledServiceNeverCollectsOrSends(t *testing.T) {
	s, ctx := isolated(t)
	s.enabled = false
	if !errors.Is(s.Subscribe(ctx, "reader@fixture.invalid", true), ErrDisabled) {
		t.Fatal("disabled subscription accepted")
	}
	if scalar(t, s, ctx, `SELECT count(*) FROM newsletter_subscriptions`) != 0 {
		t.Fatal("disabled service stored email")
	}
}

// After a restore the dump can hold subscriptions erased since it was taken.
// The runbook sets NEWSLETTER_ENABLED=false for the API and worker until those
// erasures are redone (ADR 0068); then nothing may reach the transport.
func TestDisabledServiceSendsNothingForRestoredSubscriptions(t *testing.T) {
	s, ctx := isolated(t)
	if _, err := s.store.subscribe(ctx, "pending@fixture.invalid", true); err != nil {
		t.Fatal(err)
	}
	sent := 0
	s.sender = sendFunc(func(context.Context, Message) (Receipt, error) {
		sent++
		return Receipt{ID: "00000000-0000-4000-8000-000000000002"}, nil
	})
	s.enabled = false
	if !errors.Is(s.Subscribe(ctx, "pending@fixture.invalid", true), ErrDisabled) {
		t.Fatal("restored pending subscription got a new confirmation")
	}
	if _, err := s.DeliverPass(ctx, "00000000-0000-4000-8000-000000000003", time.Now()); !errors.Is(err, ErrDisabled) {
		t.Fatal("disabled service ran a delivery pass", err)
	}
	if sent != 0 {
		t.Fatalf("disabled service sent %d messages", sent)
	}
}

func TestAcknowledgementAfterCancellationIsRecordedWithoutRetry(t *testing.T) {
	s, ctx := isolated(t)
	d, err := s.store.subscribe(ctx, "reader@fixture.invalid", true)
	check(t, err)
	canceled, cancel := context.WithCancel(ctx)
	defer cancel()
	s.sender = sendFunc(func(context.Context, Message) (Receipt, error) {
		cancel()
		return Receipt{ID: "00000000-0000-4000-8000-000000000001"}, nil
	})
	if err = s.send(canceled, Message{Key: d.id}); !errors.Is(err, context.Canceled) {
		t.Fatal("cancellation lost", err)
	}
	if scalar(t, s, ctx, `SELECT count(*) FROM newsletter_deliveries WHERE id=$1 AND state='accepted'`, d.id) != 1 {
		t.Fatal("acknowledged acceptance lost")
	}
}

func TestCapacityRefusesNewAddressWithoutChangingExistingConsent(t *testing.T) {
	s, ctx := isolated(t)
	rows := make([][]any, 0, MaxRecipients)
	for i := range MaxRecipients {
		email := fmt.Sprintf("synthetic-%d@fixture.invalid", i)
		rows = append(rows, []any{newID(), recipientKey(s.store.secret, email), email, "active", ConsentVersion, time.Now()})
	}
	_, err := s.store.pool.CopyFrom(ctx, pgx.Identifier{"newsletter_subscriptions"}, []string{"id", "recipient_key", "email", "state", "consent_version", "confirmed_at"}, pgx.CopyFromRows(rows))
	check(t, err)
	if _, err = s.store.subscribe(ctx, "overflow@fixture.invalid", true); !errors.Is(err, ErrLimit) {
		t.Fatal("capacity exceeded", err)
	}
	if scalar(t, s, ctx, `SELECT count(*) FROM newsletter_subscriptions`) != MaxRecipients {
		t.Fatal("overflow retained email")
	}
	d, err := s.store.subscribe(ctx, "synthetic-0@fixture.invalid", true)
	check(t, err)
	if d.id != "" {
		t.Fatal("existing active consent sent confirmation")
	}
	_, err = s.store.pool.Exec(ctx, `INSERT INTO newsletter_subscriptions(id,recipient_key,state,consent_version) VALUES($1,$2,'canceled',$3)`, newID(), recipientKey(s.store.secret, "returning@fixture.invalid"), ConsentVersion)
	check(t, err)
	d, err = s.store.subscribe(ctx, "returning@fixture.invalid", true)
	if !errors.Is(err, ErrLimit) || d.id != "" {
		t.Fatalf("canceled recipient bypassed capacity: dispatch=%t err=%v", d.id != "", err)
	}
	if scalar(t, s, ctx, `SELECT count(*) FROM newsletter_subscriptions WHERE state<>'canceled'`) != MaxRecipients {
		t.Fatal("reactivation exceeded capacity")
	}
	if scalar(t, s, ctx, `SELECT count(*) FROM newsletter_subscriptions WHERE state='canceled' AND email IS NULL`) != 1 {
		t.Fatal("refused reactivation retained an address")
	}
	if scalar(t, s, ctx, `SELECT count(*) FROM newsletter_deliveries`) != 0 || scalar(t, s, ctx, `SELECT count(*) FROM newsletter_send_days`) != 0 {
		t.Fatal("refused reactivation reserved a send")
	}
	// Retrying an existing pending row consumes no new capacity; reactivating
	// the canceled recipient is allowed only once a slot has actually opened.
	_, hash, err := newToken()
	check(t, err)
	_, err = s.store.pool.Exec(ctx, `UPDATE newsletter_subscriptions SET state='pending',confirmed_at=NULL,pending_since=now(),confirmation_hash=$1,confirmation_expires_at=now()+interval '24 hours' WHERE email='synthetic-0@fixture.invalid'`, hash[:])
	check(t, err)
	d, err = s.store.subscribe(ctx, "synthetic-0@fixture.invalid", true)
	check(t, err)
	if d.id == "" {
		t.Fatal("pending retry refused at capacity")
	}
	_, err = s.store.pool.Exec(ctx, `UPDATE newsletter_subscriptions SET state='canceled',email=NULL,confirmation_hash=NULL,confirmation_expires_at=NULL,generation=generation+1 WHERE email='synthetic-0@fixture.invalid'`)
	check(t, err)
	d, err = s.store.subscribe(ctx, "returning@fixture.invalid", true)
	check(t, err)
	if d.id == "" {
		t.Fatal("reactivation refused despite free slot")
	}
	if scalar(t, s, ctx, `SELECT count(*) FROM newsletter_subscriptions WHERE state<>'canceled'`) != MaxRecipients {
		t.Fatal("reactivation slot accounting changed")
	}
}

func TestSubscriptionHTTPDoesNotRevealExistingAddressAtQuota(t *testing.T) {
	s, ctx := isolated(t)
	active(t, s, ctx, "active@fixture.invalid")
	_, err := s.store.pool.Exec(ctx, `UPDATE newsletter_send_days SET attempts=100`)
	check(t, err)
	handler := Handler(s, "https://fixture.invalid")
	post := func(email string) *httptest.ResponseRecorder {
		request := httptest.NewRequest("POST", "/v1/newsletter/subscribe", strings.NewReader(fmt.Sprintf(`{"email":%q,"consent":true}`, email)))
		request.Header.Set("Origin", "https://fixture.invalid")
		request.Header.Set("Content-Type", "application/json")
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		return response
	}
	existing, newAddress := post("active@fixture.invalid"), post("new@fixture.invalid")
	if existing.Code != 202 || newAddress.Code != 202 || existing.Body.String() != newAddress.Body.String() || existing.Header().Get("Retry-After") != newAddress.Header().Get("Retry-After") {
		t.Fatalf("subscription existence leaked: existing=%d new=%d", existing.Code, newAddress.Code)
	}
	if scalar(t, s, ctx, `SELECT count(*) FROM newsletter_subscriptions`) != 1 {
		t.Fatal("quota refusal retained address")
	}
	_, err = s.store.pool.Exec(ctx, `UPDATE newsletter_send_days SET attempts=1`)
	check(t, err)
	s.sender = sendFunc(func(context.Context, Message) (Receipt, error) { return Receipt{}, context.DeadlineExceeded })
	uncertain := post("uncertain@fixture.invalid")
	if uncertain.Code != existing.Code || uncertain.Body.String() != existing.Body.String() {
		t.Fatal("transport outcome revealed recipient state")
	}
	if scalar(t, s, ctx, `SELECT count(*) FROM newsletter_deliveries WHERE state='unknown'`) != 2 {
		t.Fatal("uncertain outcome erased from internal history")
	}
}

func TestBoundedHundredRecipientPass(t *testing.T) {
	s, ctx := isolated(t)
	cutoff, err := ScheduledCutoff(time.Now())
	check(t, err)
	selection := seedSelection(t, s, ctx, cutoff)
	edition, err := s.Prepare(ctx, selection)
	check(t, err)
	rows := make([][]any, 0, MaxRecipients)
	for i := range MaxRecipients {
		email := fmt.Sprintf("synthetic-%d@fixture.invalid", i)
		rows = append(rows, []any{newID(), recipientKey(s.store.secret, email), email, "active", ConsentVersion, cutoff.Add(-time.Second)})
	}
	_, err = s.store.pool.CopyFrom(ctx, pgx.Identifier{"newsletter_subscriptions"}, []string{"id", "recipient_key", "email", "state", "consent_version", "confirmed_at"}, pgx.CopyFromRows(rows))
	check(t, err)
	started := time.Now()
	n, err := s.DeliverPass(ctx, edition, cutoff)
	check(t, err)
	t.Logf("Synthetic local 100-recipient/one-story pass, no network: %s", time.Since(started))
	if n != MaxRecipients || scalar(t, s, ctx, `SELECT count(*) FROM newsletter_deliveries WHERE state='accepted'`) != MaxRecipients {
		t.Fatal("bounded pass incomplete", n)
	}
	repeated, err := s.DeliverPass(ctx, edition, cutoff)
	check(t, err)
	if repeated != 0 {
		t.Fatal("pass replayed", repeated)
	}
}

func TestExpiredConfirmationRotationAndConcurrentSubscription(t *testing.T) {
	s, ctx := isolated(t)
	var wg sync.WaitGroup
	results := make(chan dispatch, 8)
	errs := make(chan error, 8)
	for range 8 {
		wg.Go(func() { d, err := s.store.subscribe(ctx, "reader@fixture.invalid", true); results <- d; errs <- err })
	}
	wg.Wait()
	close(results)
	close(errs)
	for err := range errs {
		check(t, err)
	}
	var first dispatch
	count := 0
	for d := range results {
		if d.id != "" {
			first = d
			count++
		}
	}
	if count != 1 {
		t.Fatal("duplicate confirmation attempts", count)
	}
	_, err := s.store.pool.Exec(ctx, `UPDATE newsletter_subscriptions SET confirmation_expires_at=now()-interval '1 second'; UPDATE newsletter_deliveries SET created_at=now()-interval '16 minutes'`)
	check(t, err)
	if !errors.Is(s.Confirm(ctx, first.token), ErrToken) {
		t.Fatal("expired confirmation accepted")
	}
	rotated, err := s.store.subscribe(ctx, "reader@fixture.invalid", true)
	check(t, err)
	if rotated.id == "" || rotated.token == first.token {
		t.Fatal("token rotation missing")
	}
	if !errors.Is(s.Confirm(ctx, first.token), ErrToken) {
		t.Fatal("old confirmation survived rotation")
	}
	check(t, s.Confirm(ctx, rotated.token))
}

func TestEditionWaitsForPortugueseAndConsentStopsClaims(t *testing.T) {
	s, ctx := isolated(t)
	cutoff, err := ScheduledCutoff(time.Now())
	check(t, err)
	selection := seedSelection(t, s, ctx, cutoff)
	// The reader's original language is part of the ranking fingerprint. A fresh
	// English selection has no ready Portuguese translation and must not persist.
	englishService, englishCtx := isolated(t)
	rejected := seedSelection(t, englishService, englishCtx, cutoff, "en")
	if len(rejected.Highlights) != 1 {
		t.Fatal("missing eligible English fixture")
	}
	if _, err = englishService.Prepare(englishCtx, rejected); !errors.Is(err, ErrUnavailable) {
		t.Fatal("English fallback used for Portuguese edition", err)
	}
	if scalar(t, englishService, englishCtx, `SELECT count(*) FROM newsletter_editions`) != 0 {
		t.Fatal("untranslated edition persisted")
	}
	edition, err := s.Prepare(ctx, selection)
	check(t, err)
	active(t, s, ctx, "reader@fixture.invalid")
	d, err := s.claim(ctx, edition)
	check(t, err)
	check(t, s.Unsubscribe(ctx, d.token))
	next, err := s.claim(ctx, edition)
	check(t, err)
	if next.id != "" {
		t.Fatal("canceled subscription claimed")
	}
	if _, err = s.RunWeekly(ctx, cutoff.Add(-time.Second), nil); err != nil {
		t.Fatal("outside schedule touched ranking", err)
	}
}

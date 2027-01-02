package newsletterdelivery

import (
	"errors"
	"testing"
)

func TestEraseSubscriptionCancelsOnlyThatAddress(t *testing.T) {
	s, ctx := isolated(t)
	active(t, s, ctx, "reader@fixture.invalid")
	active(t, s, ctx, "other@fixture.invalid")
	_, err := s.store.subscribe(ctx, "waiting@fixture.invalid", true)
	check(t, err)

	erased := func(address string) int {
		return scalar(t, s, ctx, `SELECT count(*) FROM newsletter_subscriptions WHERE recipient_key=$1 AND state='canceled' AND email IS NULL AND confirmation_hash IS NULL AND confirmation_expires_at IS NULL`, recipientKey(s.store.secret, address))
	}
	check(t, s.EraseSubscription(ctx, "Reader@Fixture.Invalid"))
	check(t, s.EraseSubscription(ctx, "waiting@fixture.invalid"))
	if erased("reader@fixture.invalid") != 1 || erased("waiting@fixture.invalid") != 1 {
		t.Fatal("an active or pending subscription kept its address or credential")
	}
	if scalar(t, s, ctx, `SELECT count(*) FROM newsletter_subscriptions WHERE state='active' AND email='other@fixture.invalid'`) != 1 {
		t.Fatal("erasing one address changed another subscription")
	}

	// Erasing twice, or an address that never subscribed, is harmless.
	for _, address := range []string{"reader@fixture.invalid", "never@fixture.invalid", "not an address"} {
		check(t, s.EraseSubscription(ctx, address))
	}
	if scalar(t, s, ctx, `SELECT count(*) FROM newsletter_subscriptions WHERE email IS NOT NULL`) != 1 {
		t.Fatal("a repeated erasure changed other subscriptions")
	}
}

// Account deletion erases inside its own transaction: a rollback keeps the
// subscription and a commit cancels it (PR #69 review).
func TestEraseSubscriptionInFollowsTheCallerTransaction(t *testing.T) {
	s, ctx := isolated(t)
	active(t, s, ctx, "reader@fixture.invalid")
	kept := func() int {
		return scalar(t, s, ctx, `SELECT count(*) FROM newsletter_subscriptions WHERE state='active' AND email='reader@fixture.invalid'`)
	}
	tx, err := s.store.pool.Begin(ctx)
	check(t, err)
	_, err = s.EraseSubscriptionIn(ctx, tx, "Reader@Fixture.Invalid")
	check(t, err)
	check(t, tx.Rollback(ctx))
	if kept() != 1 {
		t.Fatal("a rolled-back erasure canceled the subscription")
	}
	tx, err = s.store.pool.Begin(ctx)
	check(t, err)
	_, err = s.EraseSubscriptionIn(ctx, tx, "reader@fixture.invalid")
	check(t, err)
	check(t, tx.Commit(ctx))
	if kept() != 0 {
		t.Fatal("a committed erasure kept the subscription")
	}
	tx, err = s.store.pool.Begin(ctx)
	check(t, err)
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := New(s.store.pool, nil, "").EraseSubscriptionIn(ctx, tx, "reader@fixture.invalid"); !errors.Is(err, ErrDisabled) {
		t.Fatal("erasure must fail closed without the recipient secret")
	}
}

func TestEraseSubscriptionNeedsTheRecipientSecretButNotASender(t *testing.T) {
	s, ctx := isolated(t)
	active(t, s, ctx, "reader@fixture.invalid")
	s.enabled, s.sender = false, nil
	if !s.CanErase() {
		t.Fatal("opt-out should survive disabled sending")
	}
	check(t, s.EraseSubscription(ctx, "reader@fixture.invalid"))
	if scalar(t, s, ctx, `SELECT count(*) FROM newsletter_subscriptions WHERE email IS NOT NULL`) != 0 {
		t.Fatal("erasure kept the address")
	}

	withoutSecret := New(s.store.pool, nil, "")
	var missing *Service
	for _, service := range []*Service{withoutSecret, missing} {
		if service.CanErase() || !errors.Is(service.EraseSubscription(ctx, "reader@fixture.invalid"), ErrDisabled) {
			t.Fatal("erasure must fail closed without the recipient secret")
		}
	}
}

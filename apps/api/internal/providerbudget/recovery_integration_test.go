package providerbudget_test

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/providerbudget"
)

func expire(t *testing.T, s providerbudget.Store, ctx context.Context, id string) {
	t.Helper()
	_, err := s.Pool.Exec(ctx, `UPDATE provider_attempts SET recover_after=clock_timestamp()-interval '1 second' WHERE id=$1`, id)
	must(t, err)
}

func TestRecoveryFencesExpiredOwnerAndRefundsOnlyUnsent(t *testing.T) {
	s, ctx := isolatedStore(t)
	r, err := s.Reserve(ctx, "run", "expired-reservation", "search", fixtureQuote(t, "search"))
	must(t, err)
	want(t, s.Dispatch(ctx, r.ID, "wrong-owner"), providerbudget.ErrState)
	expire(t, s, ctx, r.ID)
	want(t, s.Dispatch(ctx, r.ID, r.Owner), providerbudget.ErrState)
	must(t, s.Recover(ctx))
	must(t, s.Recover(ctx))
	runs, days, _ := counts(t, s, ctx)
	if runs != 0 || days != 0 {
		t.Fatal("unsent expired reservation was not refunded once")
	}
	var experimentCharge int64
	must(t, s.Pool.QueryRow(ctx, `SELECT usd_nanos FROM provider_budget_experiment`).Scan(&experimentCharge))
	if experimentCharge != 0 {
		t.Fatal("expired unsent reservation retained its dollar charge")
	}
	_, err = s.Reserve(ctx, "run", r.ID, "search", fixtureQuote(t, "search"))
	want(t, err, providerbudget.ErrDuplicate)
	want(t, s.Dispatch(ctx, r.ID, r.Owner), providerbudget.ErrState)
	r, err = s.Reserve(ctx, "run", "sent", "extract", fixtureQuote(t, "extract"))
	must(t, err)
	must(t, s.Dispatch(ctx, r.ID, r.Owner))
	expire(t, s, ctx, r.ID)
	// A fresh reservation triggers recovery without needing a running timer.
	next, err := s.Reserve(ctx, "run", "next", "fetch", fixtureQuote(t, "fetch"))
	must(t, err)
	usage := &providerbudget.Usage{Prompt: 100, Completion: 20, Total: 120}
	want(t, s.Finish(ctx, r.ID, r.Owner, "succeeded", usage), providerbudget.ErrState)
	var state string
	var late bool
	must(t, s.Pool.QueryRow(ctx, `SELECT state,late_usage IS NOT NULL FROM provider_attempts WHERE id=$1`, r.ID).Scan(&state, &late))
	if state != "abandoned_unknown" || !late {
		t.Fatal("late result changed terminal outcome or lost audit usage")
	}
	want(t, s.Cancel(ctx, r.ID, r.Owner), providerbudget.ErrState)
	runs, days, _ = counts(t, s, ctx)
	if runs != 2 || days != 2 {
		t.Fatal("uncertain sent attempt was refunded")
	}
	must(t, s.Cancel(ctx, next.ID, next.Owner))
}

func TestRecoveryAndDispatchCannotBothWin(t *testing.T) {
	s, ctx := isolatedStore(t)
	r, err := s.Reserve(ctx, "run", "race", "assess", fixtureQuote(t, "assess"))
	must(t, err)
	expire(t, s, ctx, r.ID)
	results := make(chan error, 2)
	var wg sync.WaitGroup
	wg.Go(func() { results <- s.Recover(ctx) })
	wg.Go(func() { results <- s.Dispatch(ctx, r.ID, r.Owner) })
	wg.Wait()
	close(results)
	for err := range results {
		if err != nil && !errors.Is(err, providerbudget.ErrState) {
			t.Fatal(err)
		}
	}
	var state string
	must(t, s.Pool.QueryRow(ctx, `SELECT state FROM provider_attempts WHERE id=$1`, r.ID).Scan(&state))
	if state != "canceled" {
		t.Fatal("expired attempt was dispatched during recovery")
	}
}

func TestUnknownRecoveryRetainsCharge(t *testing.T) {
	s, ctx := isolatedStore(t)
	r, err := s.Reserve(ctx, "run", "unknown", "fetch", fixtureQuote(t, "fetch"))
	must(t, err)
	must(t, s.Dispatch(ctx, r.ID, r.Owner))
	must(t, s.Finish(ctx, r.ID, r.Owner, "unknown", nil))
	expire(t, s, ctx, r.ID)
	must(t, s.Recover(ctx))
	var state string
	must(t, s.Pool.QueryRow(ctx, `SELECT state FROM provider_attempts WHERE id=$1`, r.ID).Scan(&state))
	if state != "abandoned_unknown" {
		t.Fatal("unknown did not recover")
	}
	runs, days, _ := counts(t, s, ctx)
	if runs != 1 || days != 1 {
		t.Fatal("unknown charge was released")
	}
}

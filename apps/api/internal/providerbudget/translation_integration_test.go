package providerbudget_test

import (
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/providerbudget"
	"testing"
)

func TestTranslationSharesPersistentAllowanceAndAccounting(t *testing.T) {
	s, ctx := isolatedStore(t)
	// Simulate an existing run nearing its limit through another operation.
	r, err := s.Reserve(ctx, "shared-run", "synthetic-assessment", "assess", fixtureQuote(t, "assess"))
	must(t, err)
	must(t, s.Dispatch(ctx, r.ID, r.Owner))
	must(t, s.Finish(ctx, r.ID, r.Owner, "succeeded", &providerbudget.Usage{Prompt: 100, Completion: 20, Total: 120}))
	_, err = s.Pool.Exec(ctx, `UPDATE provider_budget_runs SET used=31 WHERE id='shared-run'`)
	must(t, err)
	r, err = s.Reserve(ctx, "shared-run", "synthetic-translation", "translate", fixtureQuote(t, "translate"))
	must(t, err)
	must(t, s.Dispatch(ctx, r.ID, r.Owner))
	must(t, s.Finish(ctx, r.ID, r.Owner, "succeeded", &providerbudget.Usage{Prompt: 100, Completion: 20, Total: 120}))
	var operation, state string
	var reserved, charged int64
	must(t, s.Pool.QueryRow(ctx, `SELECT operation,state,reserved_nanos,charged_nanos FROM provider_attempts WHERE id=$1`, r.ID).Scan(&operation, &state, &reserved, &charged))
	if operation != "translate" || state != "succeeded" || charged != 54_000 || reserved <= charged {
		t.Fatal("translation accounting mismatch", operation, state, reserved, charged)
	}
	_, err = s.Reserve(ctx, "shared-run", "synthetic-over-limit", "search", fixtureQuote(t, "search"))
	want(t, err, providerbudget.ErrRunLimit)
	_, err = s.Reserve(ctx, "other-run", r.ID, "translate", fixtureQuote(t, "translate"))
	want(t, err, providerbudget.ErrDuplicate)
}

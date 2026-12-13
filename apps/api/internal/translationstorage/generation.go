package translationstorage

import (
	"context"
	"errors"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/providerbudget"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/readinglanguage"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/translation"
)

// PrepareGeneration adapts trusted captured text to the offline executor. It is
// not called by GET or a runtime command; source translation rights still apply.
func (s *Store) PrepareGeneration(ctx context.Context, id string, key readinglanguage.TranslationKey) (translation.Work, error) {
	return s.prepareGeneration(ctx, id, key, "")
}

func (s *Store) prepareGeneration(ctx context.Context, id string, key readinglanguage.TranslationKey, owner string) (translation.Work, error) {
	begin, err := s.begin(ctx, id, key, owner)
	if errors.Is(err, ErrReady) {
		return translation.Work{Reused: true}, nil
	}
	if err != nil {
		return translation.Work{}, err
	}
	return translation.Work{Request: translation.Request{Key: begin.Attempt.Key, Original: begin.Original}, Created: begin.Created}, nil
}

func (s *Store) FinishGeneration(ctx context.Context, id string, outcome translation.Outcome) (translation.Saved, error) {
	return s.finishGeneration(ctx, id, outcome, "")
}

func (s *Store) finishGeneration(ctx context.Context, id string, outcome translation.Outcome, owner string) (translation.Saved, error) {
	completion := Completion{Outcome: outcome.Status, Reason: outcome.Reason, Text: outcome.Text,
		Provenance: Provenance{outcome.Provenance.Provider, outcome.Provenance.Model, outcome.Provenance.PromptVersion}}
	if outcome.Status == "ready" {
		completion.Kind = readinglanguage.Machine
	}
	result, err := s.complete(ctx, id, completion, owner)
	if err != nil {
		return translation.Saved{}, err
	}
	return translation.Saved{Status: result.Outcome, Reason: result.Reason, Replay: result.Replay}, nil
}

// ClaimedGenerator receives dispatch authorization bound to the current lease
// and the exact request captured by the executor. Synthetic generators that
// never use a provider can return a fixture without reserving a budget.
type ClaimedGenerator interface {
	GenerateClaimed(context.Context, translation.Request, func(context.Context, providerbudget.Reservation) error) (translation.Generated, error)
}

// ExecuteClaimed uses the same lease for attempt mutations and provider
// authorization. This path has only synthetic callers.
func (s *Store) ExecuteClaimed(ctx context.Context, lease JobLease, generator ClaimedGenerator, id string, key readinglanguage.TranslationKey) (translation.Execution, error) {
	if !token(lease.OwnerToken, false) {
		return translation.Execution{}, ErrJobLeaseLost
	}
	if generator == nil {
		return translation.Execution{}, translation.ErrExecutor
	}
	execution := leasedGeneration{store: s, lease: lease, generator: generator}
	return translation.Execute(ctx, execution, execution, id, key)
}

type leasedGeneration struct {
	store     *Store
	lease     JobLease
	generator ClaimedGenerator
}

func (r leasedGeneration) PrepareGeneration(ctx context.Context, id string, key readinglanguage.TranslationKey) (translation.Work, error) {
	return r.store.prepareGeneration(ctx, id, key, r.lease.OwnerToken)
}

func (r leasedGeneration) FinishGeneration(ctx context.Context, id string, outcome translation.Outcome) (translation.Saved, error) {
	return r.store.finishGeneration(ctx, id, outcome, r.lease.OwnerToken)
}

func (r leasedGeneration) Generate(ctx context.Context, request translation.Request) (translation.Generated, error) {
	return r.generator.GenerateClaimed(ctx, request, func(ctx context.Context, reservation providerbudget.Reservation) error {
		return r.store.dispatchClaimed(ctx, r.lease, request, reservation)
	})
}

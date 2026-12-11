package translationstorage

import (
	"context"
	"errors"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/readinglanguage"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/translation"
)

// PrepareGeneration adapts trusted captured text to the offline executor. It is
// not called by GET or a runtime command; source translation rights still apply.
func (s *Store) PrepareGeneration(ctx context.Context, id string, key readinglanguage.TranslationKey) (translation.Work, error) {
	begin, err := s.Begin(ctx, id, key)
	if errors.Is(err, ErrReady) {
		return translation.Work{Reused: true}, nil
	}
	if err != nil {
		return translation.Work{}, err
	}
	return translation.Work{Request: translation.Request{Key: begin.Attempt.Key, Original: begin.Original}, Created: begin.Created}, nil
}

func (s *Store) FinishGeneration(ctx context.Context, id string, outcome translation.Outcome) (translation.Saved, error) {
	completion := Completion{Outcome: outcome.Status, Reason: outcome.Reason, Text: outcome.Text,
		Provenance: Provenance{outcome.Provenance.Provider, outcome.Provenance.Model, outcome.Provenance.PromptVersion}}
	if outcome.Status == "ready" {
		completion.Kind = readinglanguage.Machine
	}
	result, err := s.Complete(ctx, id, completion)
	if err != nil {
		return translation.Saved{}, err
	}
	return translation.Saved{Status: result.Outcome, Reason: result.Reason, Replay: result.Replay}, nil
}

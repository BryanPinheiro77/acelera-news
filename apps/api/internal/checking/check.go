package checking

import (
	"context"
	"errors"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/evidenceretrieval"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/platform/deepseek"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/publication"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/sources"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/verification"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/verificationhistory"
)

// EvidenceMaxAge is how long fetched evidence stays valid before publication.
const EvidenceMaxAge = 30 * time.Minute

// Provider is the budgeted model client for one run.
type Provider interface {
	Enabled() bool
	Extract(context.Context, verification.ExtractionInput) (verification.Extraction, deepseek.Call, error)
	Assess(context.Context, verification.Request) (verification.Assessment, deepseek.Call, error)
	Search(context.Context, string, int) ([]deepseek.Result, error)
}

// Checker returns the Round.Check function. newProvider is called once per run
// ID so every managed call in a round shares one budget run. A closed
// publication gate or an exhausted budget stops the round.
func Checker(store *publication.Store, versions verificationhistory.Versions, newProvider func(runID string) Provider) func(context.Context, string, string, Candidate) error {
	providers := map[string]Provider{}
	return func(ctx context.Context, runID, attemptID string, c Candidate) error {
		provider, ok := providers[runID]
		if !ok {
			clear(providers)
			provider = newProvider(runID)
			providers[runID] = provider
		}
		// Stop before any capture when the provider gate is closed, so an
		// attempt is never spent on a call that cannot be made.
		if !provider.Enabled() {
			return ErrStopRound
		}
		policy := evidenceretrieval.Policy{RunID: runID, MaxAge: EvidenceMaxAge, AllowsExcerpt: evidenceretrieval.WebExcerptAllowed}
		retriever := evidenceretrieval.NewWebRetriever(func(ctx context.Context, query string, count int) ([]evidenceretrieval.SearchResult, error) {
			results, err := provider.Search(ctx, query, count)
			hits := make([]evidenceretrieval.SearchResult, 0, len(results))
			for _, r := range results {
				hits = append(hits, evidenceretrieval.SearchResult{URL: r.URL, Snippet: r.Snippet})
			}
			return hits, err
		})
		services := publication.CheckServices{
			AllowsArticle: AllowsArticle,
			Extract: func(ctx context.Context, input verification.ExtractionInput) (verification.Extraction, error) {
				extraction, _, err := provider.Extract(ctx, input)
				return extraction, err
			},
			Retrieve: publication.WebEvidence(retriever, policy),
			Assess: func(ctx context.Context, request verification.Request) (verification.Assessment, error) {
				assessment, _, err := provider.Assess(ctx, request)
				return assessment, err
			},
		}
		result, err := store.RunObservedCheck(ctx, attemptID, c.ArticleID, versions, policy, services)
		switch {
		case errors.Is(err, publication.ErrDisabled):
			return ErrStopRound
		case err == nil && result.Reason == "budget_exhausted":
			return ErrStopRound
		}
		return err
	}
}

// AllowsArticle permits submitting a capture when its source is still
// admitted; ADR 0035 lets displayable title and summary reach the provider.
func AllowsArticle(capture verificationhistory.Capture) bool {
	_, err := sources.Find(capture.SourceID)
	return err == nil
}

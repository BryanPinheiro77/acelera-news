package checking

import (
	"context"
	"errors"
	"testing"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/platform/deepseek"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/publication"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/verification"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/verificationhistory"
)

type forbiddenProvider struct {
	t       *testing.T
	enabled bool
}

func (p forbiddenProvider) Enabled() bool { return p.enabled }

func (p forbiddenProvider) Extract(context.Context, verification.ExtractionInput) (verification.Extraction, deepseek.Call, error) {
	p.t.Fatal("provider called while publication is disabled")
	return verification.Extraction{}, deepseek.Call{}, nil
}

func (p forbiddenProvider) Assess(context.Context, verification.Request) (verification.Assessment, deepseek.Call, error) {
	p.t.Fatal("provider called while publication is disabled")
	return verification.Assessment{}, deepseek.Call{}, nil
}

func (p forbiddenProvider) Search(context.Context, string, int) ([]deepseek.Result, error) {
	p.t.Fatal("provider called while publication is disabled")
	return nil, nil
}

// The publication store is disabled in code, so the stage stops each round
// before any capture or provider call until the reviewed activation in #82.
func TestCheckerStopsAtTheClosedPublicationGate(t *testing.T) {
	providers := 0
	check := Checker(publication.New(nil), verificationhistory.Versions{ExtractionPrompt: "e", AssessmentPrompt: "a", Model: "m"},
		func(string) Provider { providers++; return forbiddenProvider{t, true} })
	err := check(context.Background(), "check-run", "check-run-a1-v1", Candidate{ArticleID: 1, ContentVersion: 1})
	if !errors.Is(err, ErrStopRound) {
		t.Fatal(err)
	}
	_ = check(context.Background(), "check-run", "check-run-a2-v1", Candidate{ArticleID: 2, ContentVersion: 1})
	_ = check(context.Background(), "check-other", "check-other-a1-v1", Candidate{ArticleID: 1, ContentVersion: 1})
	if providers != 2 {
		t.Fatal("one provider per run expected, got", providers)
	}
}

// A closed provider gate stops the round before RunObservedCheck can capture,
// so enabling publication first never spends attempts on impossible calls.
func TestCheckerStopsAtTheClosedProviderGateBeforeCapture(t *testing.T) {
	check := Checker(nil, verificationhistory.Versions{}, func(string) Provider { return forbiddenProvider{t, false} })
	if err := check(context.Background(), "check-run", "check-run-a1-v1", Candidate{ArticleID: 1, ContentVersion: 1}); !errors.Is(err, ErrStopRound) {
		t.Fatal(err)
	}
}

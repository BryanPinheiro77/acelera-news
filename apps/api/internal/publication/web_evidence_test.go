package publication

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/evidenceretrieval"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/verification"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/verificationhistory"
)

func TestWebEvidencePropagatesRetrievalFailures(t *testing.T) {
	failure := errors.New("synthetic search failure")
	retriever := evidenceretrieval.NewWebRetriever(func(context.Context, string, int) ([]evidenceretrieval.SearchResult, error) {
		return nil, failure
	})
	policy := evidenceretrieval.Policy{RunID: "check-web", Now: time.Now(), MaxAge: time.Minute, AllowsExcerpt: evidenceretrieval.WebExcerptAllowed}
	capture := verificationhistory.Capture{Input: verification.ExtractionInput{Title: "Synthetic title"}}
	if _, err := WebEvidence(retriever, policy)(t.Context(), capture, nil); !errors.Is(err, failure) {
		t.Fatal(err)
	}
}

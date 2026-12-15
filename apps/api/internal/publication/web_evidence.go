package publication

import (
	"context"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/evidenceretrieval"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/verification"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/verificationhistory"
)

// WebEvidence adapts the registry-validated web retriever to CheckServices.
// policy must carry the same RunID later passed to RunObservedCheck, because
// each snapshot is revalidated against it before assessment and publication.
func WebEvidence(retriever evidenceretrieval.WebRetriever, policy evidenceretrieval.Policy) func(context.Context, verificationhistory.Capture, []verification.Claim) ([]CheckEvidence, error) {
	return func(ctx context.Context, capture verificationhistory.Capture, claims []verification.Claim) ([]CheckEvidence, error) {
		documents, err := retriever.Retrieve(ctx, policy, capture.Input.Title, capture.Input.Summary, capture.OriginalURL, claims)
		if err != nil {
			return nil, err
		}
		evidence := make([]CheckEvidence, 0, len(documents))
		for _, doc := range documents {
			evidence = append(evidence, CheckEvidence{ID: doc.ID, Tier: doc.Tier, Domain: doc.Domain, Subject: doc.Subject,
				Excerpt: verificationhistory.ObservedExcerpt{Snapshot: doc.Snapshot, Text: doc.Text}})
		}
		return evidence, nil
	}
}

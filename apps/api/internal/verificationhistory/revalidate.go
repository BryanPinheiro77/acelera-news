package verificationhistory

import (
	"encoding/hex"
	"encoding/json"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/evidenceretrieval"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/verification"
)

// ObservedExcerpt is transient evidence retained by the verification run.
// The history store never writes its text to the database.
type ObservedExcerpt struct {
	Snapshot evidenceretrieval.Snapshot
	Text     string
}

// RevalidateObservedEvidence requires the original observations and exact
// excerpts for the immutable manifest. The caller supplies the current clock
// and a local, bounded permission check. It returns the earliest deadline
// that must still hold when the state changes.
func RevalidateObservedEvidence(manifest []byte, policy evidenceretrieval.Policy, excerpts map[string]ObservedExcerpt) (time.Time, error) {
	if len(manifest) > 64<<10 || len(excerpts) == 0 || len(excerpts) > verification.MaxEvidenceDocuments {
		return time.Time{}, ErrInvalid
	}
	var stored struct {
		Version  string              `json:"version"`
		Evidence []evidenceReference `json:"evidence"`
	}
	if err := json.Unmarshal(manifest, &stored); err != nil ||
		stored.Version != ObservedReferencesVersion || len(stored.Evidence) != len(excerpts) {
		return time.Time{}, ErrInvalid
	}
	seen := make(map[string]bool, len(stored.Evidence))
	var deadline time.Time
	for _, entry := range stored.Evidence {
		excerpt, ok := excerpts[entry.ID]
		if !ok || seen[entry.ID] || entry.Provenance == nil {
			return time.Time{}, ErrInvalid
		}
		seen[entry.ID] = true
		ref := excerpt.Snapshot.Reference()
		if observationReference(ref) != *entry.Provenance || ref.Final.URL != entry.URL ||
			!ref.ObservedAt.Equal(entry.RetrievedAt) || hex.EncodeToString(ref.ExcerptSHA256[:]) != entry.TextHash {
			return time.Time{}, ErrInvalid
		}
		if err := excerpt.Snapshot.Revalidate(policy, excerpt.Text); err != nil {
			return time.Time{}, err
		}
		expires := ref.ExpiresAt
		if current := ref.ObservedAt.Add(policy.MaxAge); current.Before(expires) {
			expires = current
		}
		if deadline.IsZero() || expires.Before(deadline) {
			deadline = expires
		}
	}
	return deadline, nil
}

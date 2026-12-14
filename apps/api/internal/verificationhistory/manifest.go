package verificationhistory

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"time"
	"unicode/utf8"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/evidenceretrieval"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/verification"
)

const (
	LegacyReferencesVersion   = "history-references-v1"
	ObservedReferencesVersion = "history-references-v3" // v3 adds supplied tier, domain and subject
)

func hashText(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:])
}

// Bound typed untrusted assessment values before JSON allocation. Malformed
// shapes within these resource limits can still be audited as invalid_assessment.
func assessmentBody(a verification.Assessment) ([]byte, error) {
	if len(a.Claims) > 12 {
		return nil, ErrInvalid
	}
	size := 0
	check := func(s string) bool {
		if !utf8.ValidString(s) || len(s) > verification.MaxResponseBytes-size {
			return false
		}
		size += len(s)
		return true
	}
	if !check(a.ContractVersion) || !check(a.SnapshotID) {
		return nil, ErrInvalid
	}
	for _, claim := range a.Claims {
		if len(claim.Citations) > 8 || !check(claim.ClaimID) || !check(claim.Verdict) || !check(claim.Rationale) {
			return nil, ErrInvalid
		}
		for _, citation := range claim.Citations {
			if !check(citation.EvidenceID) || !check(citation.Relation) || !check(citation.Quote) {
				return nil, ErrInvalid
			}
		}
	}
	body, err := json.Marshal(a)
	if err != nil || len(body) > verification.MaxResponseBytes {
		return nil, ErrInvalid
	}
	return body, nil
}

type evidenceReference struct {
	ID               string             `json:"id"`
	URL              string             `json:"url"`
	TextHash         string             `json:"text_sha256"`
	RetrievedAt      time.Time          `json:"retrieved_at"`
	SuppliedAdmitted bool               `json:"supplied_admitted"`
	SuppliedPrimary  bool               `json:"supplied_primary"`
	SuppliedTier     string             `json:"supplied_tier"`
	SuppliedDomain   string             `json:"supplied_domain"`
	SuppliedSubject  string             `json:"supplied_subject"`
	Provenance       *observedReference `json:"provenance,omitempty"`
}

// The final URL, observed time and excerpt digest are already bound by the
// containing evidence reference. Optional source dates remain absent.
type observedReference struct {
	RunID           string    `json:"run_id"`
	PolicyVersion   string    `json:"policy_version"`
	RegistryVersion string    `json:"registry_version"`
	Project         string    `json:"project"`
	DocumentType    string    `json:"document_type"`
	RequestedURL    string    `json:"requested_url"`
	ExpiresAt       time.Time `json:"expires_at"`
	PublishedAt     time.Time `json:"published_at,omitzero"`
	ModifiedAt      time.Time `json:"modified_at,omitzero"`
}

func observationReference(ref evidenceretrieval.Reference) observedReference {
	return observedReference{
		RunID: ref.RunID, PolicyVersion: ref.PolicyVersion, RegistryVersion: ref.Final.RegistryVersion,
		Project: ref.Final.Project, DocumentType: ref.Final.DocumentType, RequestedURL: ref.Requested.URL,
		ExpiresAt: ref.ExpiresAt, PublishedAt: ref.PublishedAt, ModifiedAt: ref.ModifiedAt,
	}
}

type citationReference struct {
	EvidenceID string `json:"evidence_id"`
	QuoteHash  string `json:"quote_sha256"`
	Relation   string `json:"relation"`
}

type assessmentReference struct {
	ClaimID       string              `json:"claim_id"`
	Verdict       string              `json:"verdict"`
	RationaleHash string              `json:"rationale_sha256"`
	Citations     []citationReference `json:"citations"`
}

// manifest preserves reference identity, not fetched text or model prose. Flags
// describe the supplied offline request; they are not new source-admission proof.
func manifest(r verification.Request, a verification.Assessment, decision verification.Decision, observations map[string]evidenceretrieval.Snapshot) ([]byte, error) {
	data := struct {
		Version            string                `json:"version"`
		Claims             []verification.Claim  `json:"claims"`
		Evidence           []evidenceReference   `json:"evidence"`
		AssessmentSnapshot string                `json:"assessment_snapshot"`
		Assessments        []assessmentReference `json:"assessments"`
	}{Version: LegacyReferencesVersion, Claims: r.Claims, Evidence: []evidenceReference{}, Assessments: []assessmentReference{}}
	if observations != nil {
		if len(observations) == 0 || len(observations) != len(r.Evidence) {
			return nil, ErrInvalid
		}
		data.Version = ObservedReferencesVersion
	}
	var runID string
	for _, e := range r.Evidence {
		// URLs are stored as reference metadata, but cannot carry unbounded text.
		if len(e.URL) > 4096 {
			return nil, ErrInvalid
		}
		entry := evidenceReference{ID: e.ID, URL: e.URL, TextHash: hashText(e.Text),
			RetrievedAt: e.RetrievedAt, SuppliedAdmitted: e.Admitted, SuppliedPrimary: e.Primary,
			SuppliedTier: e.Tier, SuppliedDomain: e.Domain, SuppliedSubject: e.Subject}
		if observations != nil {
			ref := observations[e.ID].Reference()
			if ref.PolicyVersion != evidenceretrieval.PolicyVersion || !token(ref.RunID, false) || ref.Final.URL != e.URL ||
				!ref.ObservedAt.Equal(e.RetrievedAt) || ref.ExcerptSHA256 != sha256.Sum256([]byte(e.Text)) ||
				(runID != "" && runID != ref.RunID) {
				return nil, ErrInvalid
			}
			runID = ref.RunID
			provenance := observationReference(ref)
			entry.Provenance = &provenance
		}
		data.Evidence = append(data.Evidence, entry)
	}
	// Invalid assessment content is fingerprinted for idempotency, not archived.
	// Only structurally valid, fully referenced assessments enter the manifest.
	if decision.Reason == "offline_policy_satisfied" || decision.Reason == "insufficient_evidence" || decision.Reason == "contradictory_evidence" {
		data.AssessmentSnapshot = a.SnapshotID
		for _, claim := range a.Claims {
			item := assessmentReference{ClaimID: claim.ClaimID, Verdict: claim.Verdict, RationaleHash: hashText(claim.Rationale), Citations: []citationReference{}}
			for _, c := range claim.Citations {
				item.Citations = append(item.Citations, citationReference{c.EvidenceID, hashText(c.Quote), c.Relation})
			}
			data.Assessments = append(data.Assessments, item)
		}
	}
	body, err := json.Marshal(data)
	if err != nil || len(body) > 60<<10 {
		return nil, ErrInvalid
	}
	return body, nil
}

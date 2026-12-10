package verification

import "strings"

const PolicyVersion = "offline-primary-evidence-v1"

// Decision is an offline eligibility result, never permission to write to the
// publication table. Retrieval provenance and model quality are not yet evaluated.
type Decision struct {
	PolicyVersion string `json:"policy_version"`
	SnapshotID    string `json:"snapshot_id"`
	Outcome       string `json:"outcome"`
	Reason        string `json:"reason"`
}

// Evaluate requires complete claim assessments and actual quotes from supplied
// documents. The offline baseline requires admitted primary support per claim.
// Quote existence proves traceability, not that the quote entails the claim.
func Evaluate(request Request, assessment Assessment) Decision {
	decision := Decision{PolicyVersion: PolicyVersion, Outcome: "withheld", Reason: "invalid_request"}
	snapshot, err := SnapshotID(request)
	if err != nil {
		return decision
	}
	decision.SnapshotID = snapshot
	if err := assessment.validateShape(); err != nil {
		decision.Reason = "invalid_assessment"
		return decision
	}
	if assessment.SnapshotID != snapshot {
		decision.Reason = "snapshot_mismatch"
		return decision
	}
	if len(assessment.Claims) != len(request.Claims) {
		decision.Reason = "incomplete_claims"
		return decision
	}
	claims := map[string]bool{}
	for _, claim := range request.Claims {
		claims[claim.ID] = true
	}
	evidence := map[string]Evidence{}
	for _, item := range request.Evidence {
		evidence[item.ID] = item
	}
	seen := map[string]bool{}
	contradiction, insufficient := false, false
	for _, claim := range assessment.Claims {
		if !claims[claim.ClaimID] || seen[claim.ClaimID] {
			decision.Reason = "invalid_claim_reference"
			return decision
		}
		seen[claim.ClaimID] = true
		primarySupport, hasContradiction := false, false
		for _, citation := range claim.Citations {
			document, ok := evidence[citation.EvidenceID]
			if !ok || !strings.Contains(document.Text, citation.Quote) {
				decision.Reason = "invalid_evidence_reference"
				return decision
			}
			if citation.Relation == "contradicts" {
				hasContradiction = true
			}
			if citation.Relation == "supports" && document.Admitted && document.Primary {
				primarySupport = true
			}
		}
		if claim.Verdict == "contradicted" || hasContradiction {
			contradiction = true
		}
		if claim.Verdict != "supported" || !primarySupport {
			insufficient = true
		}
	}
	switch {
	case contradiction:
		decision.Reason = "contradictory_evidence"
	case insufficient:
		decision.Reason = "insufficient_evidence"
	default:
		decision.Outcome = "eligible"
		decision.Reason = "offline_policy_satisfied"
	}
	return decision
}

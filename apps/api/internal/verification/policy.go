package verification

import "strings"

// PolicyVersion is the broad technology policy from ADR 0036. The eligible
// reason keeps its historical name, offline_policy_satisfied, because stored
// results, publication events and database checks already use it.
const PolicyVersion = "broad-tech-evidence-v1"

// Decision is an offline eligibility result, never permission to write to the
// publication table. Retrieval provenance and model quality are not yet evaluated.
type Decision struct {
	PolicyVersion string `json:"policy_version"`
	SnapshotID    string `json:"snapshot_id"`
	Outcome       string `json:"outcome"`
	Reason        string `json:"reason"`
}

// Evaluate requires complete claim assessments and actual quotes from supplied
// documents, then applies the evidence rule for each claim kind. Quote
// existence proves traceability, not that the quote entails the claim.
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
	kinds := map[string]Claim{}
	for _, claim := range request.Claims {
		claims[claim.ID] = true
		kinds[claim.ID] = claim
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
		var support []Evidence
		hasContradiction := false
		for _, citation := range claim.Citations {
			document, ok := evidence[citation.EvidenceID]
			if !ok || !strings.Contains(document.Text, citation.Quote) {
				decision.Reason = "invalid_evidence_reference"
				return decision
			}
			if citation.Relation == "contradicts" {
				hasContradiction = true
			}
			if citation.Relation == "supports" && document.Admitted {
				support = append(support, document)
			}
		}
		if claim.Verdict == "contradicted" || hasContradiction {
			contradiction = true
		}
		if claim.Verdict != "supported" || !satisfied(kinds[claim.ClaimID], claimText(request, kinds[claim.ClaimID]), support) {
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

// Kind-specific authorities only count when the claim text itself is about
// research or security. A model-chosen kind cannot relabel an ordinary claim to
// reach a weaker rule (ADR 0036).
var (
	researchCues = []string{"study", "studies", "paper", "research", "preprint", "arxiv", "scientist",
		"estudo", "pesquisa", "artigo científico", "cientista", "estudio", "investigación", "investigador"}
	securityCues = []string{"vulnerab", "cve-", "exploit", "security", "flaw", "patch", "advisory", "breach",
		"malware", "ransomware", "zero-day", "attack", "hacker", "cyber", "segurança", "falha", "ataque",
		"vazamento", "invasão", "invasao", "ciber", "seguridad", "brecha"}
)

// satisfied applies the ADR 0036 rule for one claim to the admitted documents
// whose citations support it. Repeated citations of one document count once,
// and identical text on several outlets counts as one report.
func satisfied(claim Claim, text string, support []Evidence) bool {
	subjectPrimary := false
	tiers := map[string]bool{}
	outletDomains := map[string]bool{}
	outletTexts := map[string]bool{}
	for _, document := range support {
		if document.Primary && claim.Subject != "" && SameSubject(document.Subject, claim.Subject) {
			subjectPrimary = true
		}
		tiers[document.Tier] = true
		if document.Tier == TierTrustedOutlet {
			outletDomains[document.Domain] = true
			outletTexts[strings.ToLower(strings.Join(strings.Fields(document.Text), " "))] = true
		}
	}
	switch claim.Kind {
	case KindSubjectFact:
		// Company news (funding, layoffs, deals) often appears in the press
		// before the company comments; two independent outlets also count.
		return subjectPrimary || (len(outletDomains) >= 2 && len(outletTexts) >= 2)
	case KindAttributed:
		return subjectPrimary
	case KindSecurity:
		// Incidents are often reported before the company confirms them, so two
		// independent outlets also count (ADR 0039), still gated on the cue.
		return subjectPrimary || (cue(text, securityCues) &&
			(tiers[TierSecurityAuthority] || (len(outletDomains) >= 2 && len(outletTexts) >= 2)))
	case KindResearch:
		return tiers[TierResearch] && cue(text, researchCues)
	case KindGeneralFact:
		return subjectPrimary || (len(outletDomains) >= 2 && len(outletTexts) >= 2)
	default:
		return false
	}
}

func cue(text string, cues []string) bool {
	text = strings.ToLower(text)
	for _, c := range cues {
		if strings.Contains(text, c) {
			return true
		}
	}
	return false
}

func claimText(request Request, claim Claim) string {
	if claim.Field == "summary" {
		return request.Summary[claim.Start:claim.End]
	}
	return request.Title[claim.Start:claim.End]
}

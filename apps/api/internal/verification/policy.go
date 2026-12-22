package verification

import "strings"

// PolicyVersion is the broad technology policy from ADR 0036. The eligible
// reason keeps its historical name, offline_policy_satisfied, because stored
// results, publication events and database checks already use it.
const PolicyVersion = "broad-tech-evidence-v2"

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
	decision, _ := evaluateClaims(request, assessment)
	return decision
}

// evaluateClaims applies the policy and also reports, per claim ID, whether
// that claim is supported under its kind's rule.
func evaluateClaims(request Request, assessment Assessment) (Decision, map[string]bool) {
	decision := Decision{PolicyVersion: PolicyVersion, Outcome: "withheld", Reason: "invalid_request"}
	snapshot, err := SnapshotID(request)
	if err != nil {
		return decision, nil
	}
	decision.SnapshotID = snapshot
	if err := assessment.validateShape(); err != nil {
		decision.Reason = "invalid_assessment"
		return decision, nil
	}
	if assessment.SnapshotID != snapshot {
		decision.Reason = "snapshot_mismatch"
		return decision, nil
	}
	if len(assessment.Claims) != len(request.Claims) {
		decision.Reason = "incomplete_claims"
		return decision, nil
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
	supported := map[string]bool{}
	contradiction, insufficient := false, false
	for _, claim := range assessment.Claims {
		if !claims[claim.ClaimID] {
			decision.Reason = "invalid_claim_reference"
			return decision, nil
		}
		if _, dup := supported[claim.ClaimID]; dup {
			decision.Reason = "invalid_claim_reference"
			return decision, nil
		}
		var support []Evidence
		hasContradiction := false
		for _, citation := range claim.Citations {
			document, ok := evidence[citation.EvidenceID]
			if !ok || !strings.Contains(document.Text, citation.Quote) {
				decision.Reason = "invalid_evidence_reference"
				return decision, nil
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
		ok := claim.Verdict == "supported" && !hasContradiction && satisfied(kinds[claim.ClaimID], claimText(request, kinds[claim.ClaimID]), support)
		supported[claim.ClaimID] = ok
		if !ok {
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
	return decision, supported
}

// VerifiedSummary implements partial publication: the title is published
// with only the summary sentences whose every letter and digit belongs to
// supported claims. It refuses (ok=false) when any title claim is unsupported,
// when anything is contradicted, or when the assessment is invalid; a
// contradiction suggests the story itself is unreliable.
func VerifiedSummary(request Request, assessment Assessment) (summary string, ok bool) {
	decision, supported := evaluateClaims(request, assessment)
	if supported == nil || decision.Reason == "contradictory_evidence" {
		return "", false
	}
	covered := make([]bool, len(request.Summary))
	tainted := make([]bool, len(request.Summary)) // Touched by an unsupported claim.
	for _, claim := range request.Claims {
		if claim.Field == "title" && !supported[claim.ID] {
			return "", false
		}
		if claim.Field != "summary" {
			continue
		}
		for i := claim.Start; i < claim.End; i++ {
			if supported[claim.ID] {
				covered[i] = true
			} else {
				tainted[i] = true
			}
		}
	}
	var kept []string
	for _, sentence := range sentenceSpans(request.Summary, request.Claims) {
		complete := true
		for offset, char := range request.Summary[sentence[0]:sentence[1]] {
			at := sentence[0] + offset
			if tainted[at] || (meaningful(char) && !covered[at]) {
				complete = false
				break
			}
		}
		if complete {
			kept = append(kept, strings.TrimSpace(request.Summary[sentence[0]:sentence[1]]))
		}
	}
	return strings.Join(kept, " "), true
}

// KeepsSentences reports whether every sentence of previous also appears in
// current. A newer check that still supports all previously displayed
// sentences may keep the displayed text unchanged (ADR 0042).
func KeepsSentences(current, previous string) bool {
	for _, span := range sentenceSpans(previous, nil) {
		if sentence := strings.TrimSpace(previous[span[0]:span[1]]); sentence != "" && !strings.Contains(current, sentence) {
			return false
		}
	}
	return true
}

// sentenceSpans splits the summary after ". ", "! " or "? " (and at the end),
// but never inside a claim span, so abbreviations such as "U.S." or "e.g."
// cannot isolate part of a claim.
func sentenceSpans(text string, claims []Claim) [][2]int {
	inside := func(boundary int) bool {
		for _, c := range claims {
			if c.Field == "summary" && c.Start < boundary && boundary < c.End {
				return true
			}
		}
		return false
	}
	var spans [][2]int
	start := 0
	for i := 0; i < len(text); i++ {
		if (text[i] == '.' || text[i] == '!' || text[i] == '?') && (i+1 == len(text) || text[i+1] == ' ') && !inside(i+1) {
			spans = append(spans, [2]int{start, i + 1})
			start = i + 1
		}
	}
	if strings.TrimSpace(text[start:]) != "" {
		spans = append(spans, [2]int{start, len(text)})
	}
	return spans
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

// MinIndependentOutlets is how many trusted outlets, other than the story's
// own publisher, support a claim without a primary source. broad-tech-evidence-v2
// lowers it from two to one (ADR 0055): two independent reports were rarely
// both found by search, so almost nothing was published.
const MinIndependentOutlets = 1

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
		// before the company comments; an independent outlet also counts.
		return subjectPrimary || (len(outletDomains) >= MinIndependentOutlets && len(outletTexts) >= MinIndependentOutlets)
	case KindAttributed:
		return subjectPrimary
	case KindSecurity:
		// Incidents are often reported before the company confirms them, so an
		// independent outlet also counts (ADR 0039, 0055), still gated on the cue.
		return subjectPrimary || (cue(text, securityCues) &&
			(tiers[TierSecurityAuthority] || (len(outletDomains) >= MinIndependentOutlets && len(outletTexts) >= MinIndependentOutlets)))
	case KindResearch:
		return tiers[TierResearch] && cue(text, researchCues)
	case KindGeneralFact:
		return subjectPrimary || (len(outletDomains) >= MinIndependentOutlets && len(outletTexts) >= MinIndependentOutlets)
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

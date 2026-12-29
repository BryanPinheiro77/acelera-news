package verification

import (
	"strings"
	"testing"
	"time"
)

func TestOfflinePolicyCases(t *testing.T) {
	cases := []struct {
		name   string
		change func(*Request, *Assessment)
		reason string
	}{
		{"supported announcement", func(*Request, *Assessment) {}, "offline_policy_satisfied"},
		{"missing claim", func(_ *Request, a *Assessment) { a.Claims = a.Claims[:1] }, "incomplete_claims"},
		{"duplicate claim", func(_ *Request, a *Assessment) { a.Claims[1].ClaimID = a.Claims[0].ClaimID }, "invalid_claim_reference"},
		{"unknown claim", func(_ *Request, a *Assessment) { a.Claims[0].ClaimID = "invented" }, "invalid_claim_reference"},
		{"invented evidence", func(_ *Request, a *Assessment) { a.Claims[0].Citations[0].EvidenceID = "invented" }, "invalid_evidence_reference"},
		{"invented quote", func(_ *Request, a *Assessment) { a.Claims[0].Citations[0].Quote = "Synthetic fabricated quote." }, "invalid_evidence_reference"},
		{"no citations", func(_ *Request, a *Assessment) { a.Claims[0].Citations = []Citation{} }, "insufficient_evidence"},
		{"uncertain verdict", func(_ *Request, a *Assessment) { a.Claims[0].Verdict = "insufficient" }, "insufficient_evidence"},
		{"contradicted verdict", func(_ *Request, a *Assessment) { a.Claims[0].Verdict = "contradicted" }, "contradictory_evidence"},
		{"contradiction overrides supported verdict", func(_ *Request, a *Assessment) { a.Claims[0].Citations[0].Relation = "contradicts" }, "contradictory_evidence"},
		{"stale content version", func(r *Request, _ *Assessment) { r.ContentVersion++ }, "snapshot_mismatch"},
		{"different article", func(r *Request, _ *Assessment) { r.ArticleID++ }, "snapshot_mismatch"},
		{"changed evidence", func(r *Request, _ *Assessment) { r.Evidence[0].Text += " Synthetic correction." }, "snapshot_mismatch"},
		{"unknown verdict", func(_ *Request, a *Assessment) { a.Claims[0].Verdict = "definitely_true" }, "invalid_assessment"},
		{"unknown contract", func(_ *Request, a *Assessment) { a.ContractVersion = "future" }, "invalid_assessment"},
		{"uncovered summary", func(r *Request, _ *Assessment) { r.Claims = r.Claims[:1] }, "invalid_request"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r, a := fixture(t)
			tc.change(&r, &a)
			got := Evaluate(r, a)
			if got.Reason != tc.reason {
				t.Fatalf("got %+v, want %s", got, tc.reason)
			}
			if (got.Outcome == "eligible") != (tc.reason == "offline_policy_satisfied") {
				t.Fatalf("unexpected eligibility: %+v", got)
			}
		})
	}
}

func TestUnadmittedOtherSubjectAndOneOutletEvidence(t *testing.T) {
	// broad-tech-evidence-v2 (ADR 0055): one trusted outlet is enough, repeated
	// citations of it still count once.
	for _, mode := range []string{"unadmitted", "secondary", "repeated-secondary", "other-subject"} {
		t.Run(mode, func(t *testing.T) {
			r, a := fixture(t)
			switch mode {
			case "unadmitted":
				r.Evidence[0] = unadmitted(r.Evidence[0])
			case "other-subject":
				r.Evidence[0].Subject = "Another Vendor"
			default:
				r.Evidence[0] = outlet(r.Evidence[0], "outlet.invalid")
			}
			if mode == "repeated-secondary" {
				a.Claims[0].Citations = append(a.Claims[0].Citations, a.Claims[0].Citations[0])
			}
			a.SnapshotID, _ = SnapshotID(r)
			got := Evaluate(r, a)
			if mode == "secondary" || mode == "repeated-secondary" {
				if got.Outcome != "eligible" {
					t.Fatalf("one trusted outlet: got %+v", got)
				}
				return
			}
			if got.Outcome != "withheld" || got.Reason != "insufficient_evidence" {
				t.Fatalf("got %+v", got)
			}
		})
	}
}

func TestEvidenceRulesByClaimKind(t *testing.T) {
	cases := []struct {
		name     string
		kind     string
		subject  string
		title    string
		evidence func(Evidence) []Evidence
		eligible bool
	}{
		{"subject fact from its primary source", KindSubjectFact, "synthetic  VENDOR", "", func(e Evidence) []Evidence { return []Evidence{e} }, true},
		{"subject fact from two independent outlets", KindSubjectFact, "Synthetic vendor", "", twoOutlets, true},
		{"subject fact from one outlet", KindSubjectFact, "Synthetic vendor", "", func(e Evidence) []Evidence { return []Evidence{outlet(e, "outlet.invalid")} }, true},
		{"attributed statement from the party", KindAttributed, "Synthetic vendor", "", func(e Evidence) []Evidence { return []Evidence{e} }, true},
		{"attributed statement from outlets", KindAttributed, "Synthetic vendor", "", twoOutlets, false},
		{"security advisory", KindSecurity, "", "Synthetic vendor fixes a vulnerability in version 2.", func(e Evidence) []Evidence { return []Evidence{tier(e, TierSecurityAuthority, "advisories.invalid")} }, true},
		{"security from one outlet", KindSecurity, "", "Synthetic vendor fixes a vulnerability in version 2.", func(e Evidence) []Evidence { return []Evidence{outlet(e, "outlet.invalid")} }, true},
		{"security incident from two outlets", KindSecurity, "", "Synthetic vendor confirms a breach of customer data.", twoOutlets, true},
		{"security incident from two outlets without a security term", KindSecurity, "", "", twoOutlets, false},
		{"security from the vendor", KindSecurity, "Synthetic vendor", "", func(e Evidence) []Evidence { return []Evidence{e} }, true},
		{"research from the paper", KindResearch, "", "A synthetic study reports a faster export.", func(e Evidence) []Evidence { return []Evidence{tier(e, TierResearch, "papers.invalid")} }, true},
		{"research relabels an ordinary claim", KindResearch, "", "", func(e Evidence) []Evidence { return []Evidence{tier(e, TierResearch, "papers.invalid")} }, false},
		{"security relabels an ordinary claim", KindSecurity, "", "", func(e Evidence) []Evidence { return []Evidence{tier(e, TierSecurityAuthority, "advisories.invalid")} }, false},
		{"general fact from security and research tiers", KindGeneralFact, "", "", func(e Evidence) []Evidence {
			second := tier(e, TierResearch, "papers.invalid")
			second.ID, second.Text = "second", e.Text+" Independent wording."
			return []Evidence{tier(e, TierSecurityAuthority, "advisories.invalid"), second}
		}, false},
		{"general fact from two subdomains", KindGeneralFact, "", "", func(e Evidence) []Evidence {
			second := outlet(e, "outlet.invalid")
			second.ID, second.Text, second.URL = "second", e.Text+" Independent wording.", "https://news.outlet.invalid/document"
			return []Evidence{outlet(e, "outlet.invalid"), second}
		}, true},
		{"general fact from one syndicated text", KindGeneralFact, "", "", func(e Evidence) []Evidence {
			second := outlet(e, "second-outlet.invalid")
			second.ID = "second"
			return []Evidence{outlet(e, "outlet.invalid"), second}
		}, true},
		{"research from a vendor", KindResearch, "Synthetic vendor", "", func(e Evidence) []Evidence { return []Evidence{e} }, false},
		{"general fact from two outlets", KindGeneralFact, "", "", twoOutlets, true},
		{"general fact from one outlet", KindGeneralFact, "", "", func(e Evidence) []Evidence { return []Evidence{outlet(e, "outlet.invalid")} }, true},
		{"general fact from two pages of one outlet", KindGeneralFact, "", "", func(e Evidence) []Evidence {
			second := outlet(e, "outlet.invalid")
			second.ID, second.URL = "copy", "https://outlet.invalid/copy"
			return []Evidence{outlet(e, "outlet.invalid"), second}
		}, true},
		{"general fact from the subject", KindGeneralFact, "Synthetic vendor", "", func(e Evidence) []Evidence { return []Evidence{e} }, true},
		{"general fact from an unadmitted page and one outlet", KindGeneralFact, "", "", func(e Evidence) []Evidence {
			second := unadmitted(e)
			second.ID, second.URL = "copy", "https://unlisted.invalid/copy"
			return []Evidence{outlet(e, "outlet.invalid"), second}
		}, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r, a := fixture(t)
			if tc.title != "" {
				r.Title, r.Summary = tc.title, ""
				r.Claims[0].End = len(r.Title)
				r.Claims, a.Claims = r.Claims[:1], a.Claims[:1]
			}
			for i := range r.Claims {
				r.Claims[i].Kind, r.Claims[i].Subject = tc.kind, tc.subject
			}
			r.Evidence = tc.evidence(r.Evidence[0])
			for i := range a.Claims {
				a.Claims[i].Citations = nil
				for _, document := range r.Evidence {
					a.Claims[i].Citations = append(a.Claims[i].Citations, Citation{EvidenceID: document.ID, Quote: document.Text[:10], Relation: "supports"})
				}
			}
			var err error
			if a.SnapshotID, err = SnapshotID(r); err != nil {
				t.Fatal(err)
			}
			if got := Evaluate(r, a); (got.Outcome == "eligible") != tc.eligible {
				t.Fatalf("got %+v", got)
			}
		})
	}
}

func TestRequestRejectsInconsistentKindsAndTiers(t *testing.T) {
	changes := map[string]func(*Request){
		"unknown kind":             func(r *Request) { r.Claims[0].Kind = "rumor" },
		"subject fact without who": func(r *Request) { r.Claims[0].Subject = "" },
		"padded subject":           func(r *Request) { r.Claims[0].Subject = " Synthetic Labs" },
		"primary without subject":  func(r *Request) { r.Evidence[0].Subject = "" },
		"primary flag mismatch":    func(r *Request) { r.Evidence[0].Primary = false },
		"unknown tier":             func(r *Request) { r.Evidence[0].Tier = "blog" },
		"tier without domain":      func(r *Request) { r.Evidence[0].Domain = "" },
		"uppercase domain":         func(r *Request) { r.Evidence[0].Domain = "Vendor.invalid" },
		"admitted without tier":    func(r *Request) { r.Evidence[0].Tier = "" },
		"outlet with subject":      func(r *Request) { r.Evidence[0] = outlet(r.Evidence[0], "outlet.invalid"); r.Evidence[0].Subject = "X" },
	}
	for name, change := range changes {
		t.Run(name, func(t *testing.T) {
			r, _ := fixture(t)
			change(&r)
			if r.Validate() == nil {
				t.Fatal("accepted inconsistent request")
			}
		})
	}
}

func tier(e Evidence, value, domain string) Evidence {
	e.Tier, e.Domain, e.Primary, e.Subject = value, domain, false, ""
	e.URL = "https://" + domain + "/document"
	return e
}

func outlet(e Evidence, domain string) Evidence { return tier(e, TierTrustedOutlet, domain) }

func unadmitted(e Evidence) Evidence {
	e.Admitted, e.Primary, e.Tier, e.Domain, e.Subject = false, false, "", "", ""
	return e
}

func twoOutlets(e Evidence) []Evidence {
	second := outlet(e, "second-outlet.invalid")
	second.ID, second.Text = "second", e.Text+" Independent wording."
	return []Evidence{outlet(e, "outlet.invalid"), second}
}

func TestSubjectMustAppearAsWholeWords(t *testing.T) {
	for _, tc := range []struct {
		text, subject string
		ok            bool
	}{
		{"Arm launches a new core.", "Arm", true},
		{"An alarm system ships.", "Arm", false},
		{"Google ships Go 1.27.", "Go", true},
		{"Google ships a phone.", "Go", false},
		{"A  versão   sintética chega.", "versão sintética", true},
		{"Synthetic Labs, Inc. reports.", "Synthetic Labs", true},
	} {
		if mentions(tc.text, tc.subject) != tc.ok {
			t.Fatalf("mentions(%q, %q) != %v", tc.text, tc.subject, tc.ok)
		}
	}
}

func TestCoverageIgnoresPunctuationButNotWords(t *testing.T) {
	r, _ := fixture(t)
	// Leave the final period uncovered: still valid.
	r.Claims[0].End = len(r.Title) - 1
	if err := r.Validate(); err != nil {
		t.Fatal("trailing punctuation must not need a claim:", err)
	}
	// Leave a word uncovered: invalid.
	r.Claims[0].End = len(r.Title) - 4
	if r.Validate() == nil {
		t.Fatal("an uncovered word was accepted")
	}
}

func partialFixture(t *testing.T, verdicts map[string]string) (Request, Assessment) {
	t.Helper()
	title := "Synthetic vendor ships version 2."
	summary := "The release adds export. It also adds import. Pricing is unchanged."
	r := Request{ArticleID: 1, ContentVersion: 1, Title: title, Summary: summary,
		Claims: []Claim{
			{ID: "t", Field: "title", End: len(title), Kind: KindSubjectFact, Subject: "Synthetic vendor"},
			{ID: "s1", Field: "summary", End: 24, Kind: KindSubjectFact, Subject: "Synthetic vendor"},
			{ID: "s2", Field: "summary", Start: 25, End: 45, Kind: KindSubjectFact, Subject: "Synthetic vendor"},
			{ID: "s3", Field: "summary", Start: 46, End: len(summary), Kind: KindSubjectFact, Subject: "Synthetic vendor"},
		},
		Evidence: []Evidence{{ID: "e", URL: "https://vendor.invalid/release", Text: title + " " + summary, RetrievedAt: time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC),
			Admitted: true, Primary: true, Tier: TierPrimary, Domain: "vendor.invalid", Subject: "Synthetic vendor"}}}
	snapshot, err := SnapshotID(r)
	if err != nil {
		t.Fatal(err)
	}
	a := Assessment{ContractVersion: ContractVersion, SnapshotID: snapshot}
	for _, c := range r.Claims {
		verdict := verdicts[c.ID]
		if verdict == "" {
			verdict = "supported"
		}
		citations := []Citation{}
		if verdict == "supported" {
			citations = []Citation{{EvidenceID: "e", Quote: "Synthetic vendor ships version 2.", Relation: "supports"}}
		}
		if verdict == "contradicted" {
			citations = []Citation{{EvidenceID: "e", Quote: "Pricing is unchanged.", Relation: "contradicts"}}
		}
		a.Claims = append(a.Claims, ClaimAssessment{ClaimID: c.ID, Verdict: verdict, Rationale: "Synthetic.", Citations: citations})
	}
	return r, a
}

func TestVerifiedSummaryKeepsOnlySupportedSentences(t *testing.T) {
	r, a := partialFixture(t, map[string]string{"s2": "insufficient"})
	if Evaluate(r, a).Outcome == "eligible" {
		t.Fatal("strict policy must withhold a partially supported story")
	}
	summary, ok := VerifiedSummary(r, a)
	if !ok || summary != "The release adds export. Pricing is unchanged." {
		t.Fatalf("got %q %v", summary, ok)
	}
	if summary, ok := VerifiedSummary(partialFixture(t, nil)); !ok || summary != r.Summary {
		t.Fatalf("fully supported story lost text: %q %v", summary, ok)
	}
}

func TestVerifiedSummaryRefusesUnsupportedTitlesAndContradictions(t *testing.T) {
	if _, ok := VerifiedSummary(partialFixture(t, map[string]string{"t": "insufficient"})); ok {
		t.Fatal("an unsupported title must not be published")
	}
	if _, ok := VerifiedSummary(partialFixture(t, map[string]string{"s3": "contradicted"})); ok {
		t.Fatal("a contradiction anywhere must withhold the story")
	}
	r, a := partialFixture(t, nil)
	a.SnapshotID = strings.Repeat("0", 64)
	if _, ok := VerifiedSummary(r, a); ok {
		t.Fatal("an invalid assessment must not publish")
	}
}

func TestVerifiedSummaryDropsSentencesTouchedByUnsupportedClaims(t *testing.T) {
	r, a := partialFixture(t, map[string]string{"s2": "insufficient"})
	// s2 now overlaps the first sentence too: that sentence must go.
	r.Claims[2].Start = 10
	snapshot, _ := SnapshotID(r)
	a.SnapshotID = snapshot
	summary, ok := VerifiedSummary(r, a)
	if !ok || summary != "Pricing is unchanged." {
		t.Fatalf("got %q %v", summary, ok)
	}
}

func TestSentencesNeverSplitInsideAClaim(t *testing.T) {
	text := "U.S. regulators approved it. Other news."
	claims := []Claim{{ID: "a", Field: "summary", Start: 0, End: 28}, {ID: "b", Field: "summary", Start: 29, End: len(text)}}
	spans := sentenceSpans(text, claims)
	if len(spans) != 2 || text[spans[0][0]:spans[0][1]] != "U.S. regulators approved it." {
		t.Fatalf("%v", spans)
	}
}

func TestSymbolsMustBeCovered(t *testing.T) {
	r, _ := fixture(t)
	r.Title = "Revenue fell 50%."
	r.Claims[0].End = len("Revenue fell 50")
	if r.Validate() == nil {
		t.Fatal("an uncovered percent sign was accepted")
	}
}

func TestKeepsSentences(t *testing.T) {
	if !KeepsSentences("A ships. B is new. C costs more.", "A ships. C costs more.") {
		t.Fatal("superset rejected")
	}
	if KeepsSentences("A ships.", "A ships. C costs more.") || !KeepsSentences("anything", "") {
		t.Fatal("subset accepted or empty previous rejected")
	}
}

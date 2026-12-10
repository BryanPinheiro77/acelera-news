package verification

import "testing"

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

func TestUnadmittedSecondaryAndRepeatedEvidenceDoNotQualify(t *testing.T) {
	for _, mode := range []string{"unadmitted", "secondary", "repeated-secondary"} {
		t.Run(mode, func(t *testing.T) {
			r, a := fixture(t)
			if mode == "unadmitted" {
				r.Evidence[0].Admitted = false
			} else {
				r.Evidence[0].Primary = false
			}
			if mode == "repeated-secondary" {
				a.Claims[0].Citations = append(a.Claims[0].Citations, a.Claims[0].Citations[0])
			}
			a.SnapshotID, _ = SnapshotID(r)
			if got := Evaluate(r, a); got.Outcome != "withheld" || got.Reason != "insufficient_evidence" {
				t.Fatalf("got %+v", got)
			}
		})
	}
}

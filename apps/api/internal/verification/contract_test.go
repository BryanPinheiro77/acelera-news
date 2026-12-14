package verification

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// Synthetic fixtures only. No publisher data or network calls are used.
func fixture(t *testing.T) (Request, Assessment) {
	t.Helper()
	title := "Synthetic vendor announced version 2."
	summary := "The synthetic release adds a documented export command."
	r := Request{ArticleID: 1, ContentVersion: 1, Title: title, Summary: summary,
		Claims: []Claim{{ID: "title-1", Field: "title", Start: 0, End: len(title), Kind: KindSubjectFact, Subject: "Synthetic vendor"}, {ID: "summary-1", Field: "summary", Start: 0, End: len(summary), Kind: KindSubjectFact, Subject: "Synthetic vendor"}},
		Evidence: []Evidence{{ID: "release", URL: "https://vendor.invalid/releases/2", Text: title + " " + summary,
			RetrievedAt: time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC), Admitted: true, Primary: true,
			Tier: TierPrimary, Domain: "vendor.invalid", Subject: "Synthetic vendor"}}}
	snapshot, err := SnapshotID(r)
	if err != nil {
		t.Fatal(err)
	}
	a := Assessment{ContractVersion: ContractVersion, SnapshotID: snapshot, Claims: []ClaimAssessment{
		{ClaimID: "title-1", Verdict: "supported", Rationale: "Synthetic announcement matches the supplied release.", Citations: []Citation{{EvidenceID: "release", Quote: title, Relation: "supports"}}},
		{ClaimID: "summary-1", Verdict: "supported", Rationale: "Synthetic command is documented in the supplied release.", Citations: []Citation{{EvidenceID: "release", Quote: summary, Relation: "supports"}}},
	}}
	return r, a
}

func TestSnapshotBindsExactInputs(t *testing.T) {
	r, _ := fixture(t)
	first, err := SnapshotID(r)
	if err != nil {
		t.Fatal(err)
	}
	second, _ := SnapshotID(r)
	if first != second {
		t.Fatal("same input produced different identities")
	}
	r.Summary += " Extra text."
	if _, err := SnapshotID(r); err == nil {
		t.Fatal("new uncovered text was accepted")
	}
	r.Claims[1].End = len(r.Summary)
	changed, _ := SnapshotID(r)
	if changed == first {
		t.Fatal("changed input retained its identity")
	}
}

func TestRequestBoundsAndUTF8Spans(t *testing.T) {
	cases := []func(*Request){
		func(r *Request) { r.ArticleID = 0 }, func(r *Request) { r.ContentVersion = 0 },
		func(r *Request) { r.Claims[0].Start = -1 }, func(r *Request) { r.Claims[0].End = len(r.Title) + 1 },
		func(r *Request) { r.Claims[0].Field = "body" }, func(r *Request) { r.Claims[1].ID = r.Claims[0].ID },
		func(r *Request) { r.Evidence[0].URL = "https://user@vendor.invalid/" },
		func(r *Request) { r.Evidence[0].RetrievedAt = time.Time{} },
		func(r *Request) { r.Evidence = append(r.Evidence, r.Evidence[0]) },
		func(r *Request) { r.Title = "á"; r.Claims[0].Start = 1; r.Claims[0].End = 2 },
	}
	for i, change := range cases {
		r, _ := fixture(t)
		change(&r)
		if r.Validate() == nil {
			t.Fatalf("invalid request %d accepted", i)
		}
	}
	r, _ := fixture(t)
	r.Title = "Notícia sintética."
	r.Claims[0].End = len(r.Title)
	r.Claims[0].Kind, r.Claims[0].Subject = KindGeneralFact, ""
	r.Claims[1].Kind, r.Claims[1].Subject = KindGeneralFact, ""
	if err := r.Validate(); err != nil {
		t.Fatalf("valid Unicode span rejected: %v", err)
	}
}

func TestDecodeAssessmentStrictness(t *testing.T) {
	_, a := fixture(t)
	encoded, err := json.Marshal(a)
	if err != nil {
		t.Fatal(err)
	}
	valid := string(encoded)
	if _, err := DecodeAssessment(strings.NewReader(valid)); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{
		"malformed": "{", "null": "null", "markdown": "```json\n" + valid + "\n```",
		"trailing": valid + " {}", "unknown-field": strings.Replace(valid, `"contract_version":`, `"publish":true,"contract_version":`, 1),
		"duplicate-key":    strings.Replace(valid, `"contract_version":"v1"`, `"contract_version":"v1","contract_version":"v1"`, 1),
		"nested-duplicate": strings.Replace(valid, `"verdict":"supported"`, `"verdict":"supported","verdict":"insufficient"`, 1),
		"missing-field":    strings.Replace(valid, `"verdict":"supported",`, "", 1),
		"null-citations":   strings.Replace(valid, `"citations":[`, `"citations":null,"unused":[`, 1),
		"empty-object":     "{}", "oversized": strings.Repeat(" ", MaxResponseBytes+1),
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := DecodeAssessment(strings.NewReader(body)); err == nil {
				t.Fatal("invalid response accepted")
			}
		})
	}
}

func TestProviderOutputCannotDeclareTrustOrPublication(t *testing.T) {
	_, a := fixture(t)
	body, _ := json.Marshal(a)
	for _, field := range []string{`"primary":true,`, `"admitted":true,`, `"publication_status":"published",`} {
		injected := strings.Replace(string(body), `"claim_id":`, field+`"claim_id":`, 1)
		if _, err := DecodeAssessment(strings.NewReader(injected)); err == nil {
			t.Fatal("model-supplied authority accepted")
		}
	}
}

func TestNullCitationsAndExcessiveNestingAreRejected(t *testing.T) {
	_, a := fixture(t)
	a.Claims[0].Citations = nil
	body, err := json.Marshal(a)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := DecodeAssessment(strings.NewReader(string(body))); err == nil {
		t.Fatal("null citations accepted")
	}
	if _, err := DecodeAssessment(strings.NewReader(strings.Repeat("[", 20) + "0" + strings.Repeat("]", 20))); err == nil {
		t.Fatal("excessive nesting accepted")
	}
}

func FuzzDecodeAssessment(f *testing.F) {
	f.Add(`{}`)
	f.Add(`{"contract_version":"v1","claims":[]}`)
	f.Add(`null`)
	f.Fuzz(func(t *testing.T, body string) {
		assessment, err := DecodeAssessment(strings.NewReader(body))
		if err == nil {
			if err := assessment.validateShape(); err != nil {
				t.Fatal("decoder returned an invalid shape")
			}
		}
	})
}

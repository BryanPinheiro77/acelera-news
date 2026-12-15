package verification

import (
	"bytes"
	"encoding/json"
	"io"
	"net/url"
	"os"
	"strings"
	"testing"
)

type syntheticCase struct {
	ID          string            `json:"id"`
	Input       ExtractionInput   `json:"input"`
	Claims      []Claim           `json:"expected_claims"`
	Evidence    []Evidence        `json:"evidence"`
	Assessments []ClaimAssessment `json:"expected_assessments"`
	Outcome     string            `json:"expected_outcome"`
	Reason      string            `json:"expected_reason"`
	Explanation string            `json:"explanation"`
}

func syntheticCases(t *testing.T) []syntheticCase {
	t.Helper()
	body, err := os.ReadFile("testdata/synthetic_cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var dataset struct {
		Synthetic bool            `json:"synthetic"`
		Purpose   string          `json:"purpose"`
		Cases     []syntheticCase `json:"cases"`
	}
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&dataset); err != nil {
		t.Fatal(err)
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		t.Fatal("trailing fixture JSON")
	}
	if !dataset.Synthetic || dataset.Purpose == "" || len(dataset.Cases) < 22 {
		t.Fatal("reviewed fixture baseline must remain synthetic and retain its 22 cases")
	}
	return dataset.Cases
}

// This harness supplies expected model assessments itself. Passing it verifies
// fixture consistency and policy behavior, not model reasoning or fact accuracy.
func TestSyntheticEvaluationFixtures(t *testing.T) {
	cases := syntheticCases(t)
	seen := map[string]bool{}
	for _, example := range cases {
		if example.ID == "" || seen[example.ID] {
			t.Fatal("duplicate/missing fixture identifier")
		}
		seen[example.ID] = true
		t.Run(example.ID, func(t *testing.T) {
			for _, document := range example.Evidence {
				u, err := url.Parse(document.URL)
				if err != nil || !strings.HasSuffix(u.Hostname(), ".invalid") {
					t.Fatal("synthetic evidence must use reserved .invalid domains")
				}
			}
			if example.Explanation == "" || !oneOf(example.Outcome, "eligible", "withheld") {
				t.Fatal("missing semantic expectation")
			}
			snapshot, err := example.Input.SnapshotID()
			if err != nil {
				t.Fatal(err)
			}
			extraction := Extraction{ContractVersion: ExtractionVersion, ContentSnapshot: snapshot, Claims: example.Claims}
			encoded, err := EncodeExtraction(extraction, example.Input)
			if err != nil {
				t.Fatal(err)
			}
			manifest, err := DecodeExtraction(bytes.NewReader(encoded), example.Input)
			if err != nil {
				t.Fatal(err)
			}
			request := Request{ArticleID: example.Input.ArticleID, ContentVersion: example.Input.ContentVersion, Title: example.Input.Title, Summary: example.Input.Summary, Claims: manifest.Claims, Evidence: example.Evidence}
			requestSnapshot, err := SnapshotID(request)
			if err != nil {
				t.Fatal(err)
			}
			assessment := Assessment{ContractVersion: ContractVersion, SnapshotID: requestSnapshot, Claims: example.Assessments}
			encoded, err = json.Marshal(assessment)
			if err != nil {
				t.Fatal(err)
			}
			parsed, err := DecodeAssessment(bytes.NewReader(encoded))
			if err != nil {
				t.Fatal(err)
			}
			decision := Evaluate(request, parsed)
			if decision.Outcome != example.Outcome || decision.Reason != example.Reason {
				t.Fatalf("got %+v; expected %s (%s)", decision, example.Outcome, example.Explanation)
			}
		})
	}
}

// This is deliberately a passing control for a known limitation, not an
// endorsement of the collapsed extraction: byte coverage is not semantic recall.
func TestBroadCoverageDoesNotProveSemanticCompleteness(t *testing.T) {
	for _, example := range syntheticCases(t) {
		if example.ID != "compound_partial_support" {
			continue
		}
		if len(example.Claims) != 2 {
			t.Fatal("compound fixture lost a separately checkable proposition")
		}
		snapshot, err := example.Input.SnapshotID()
		if err != nil {
			t.Fatal(err)
		}
		broad := Extraction{ContractVersion: ExtractionVersion, ContentSnapshot: snapshot, Claims: []Claim{{ID: "broad", Field: "title", End: len(example.Input.Title), Kind: KindSubjectFact, Subject: example.Claims[0].Subject}}}
		encoded, err := EncodeExtraction(broad, example.Input)
		if err != nil {
			t.Fatal(err)
		}
		parsed, err := DecodeExtraction(bytes.NewReader(encoded), example.Input)
		if err != nil || len(parsed.Claims) != 1 {
			t.Fatal("control no longer demonstrates the structural coverage limitation")
		}
		return
	}
	t.Fatal("missing compound partial-support control")
}

func TestReviewCasesRetainSemanticDimensions(t *testing.T) {
	byID := map[string]syntheticCase{}
	for _, c := range syntheticCases(t) {
		byID[c.ID] = c
	}
	// Named regression anchors make it impossible to keep the count while
	// accidentally dropping every summary or compound-claim case.
	for _, id := range []string{"summary_preserves_conditions", "summary_overstates_release", "summary_unicode_negation"} {
		c, ok := byID[id]
		if !ok || c.Input.Summary == "" {
			t.Fatalf("missing summary coverage: %s", id)
		}
		found := false
		for _, claim := range c.Claims {
			found = found || claim.Field == "summary"
		}
		if !found {
			t.Fatalf("summary claims omitted in %s", id)
		}
	}
	for _, id := range []string{"compound_partial_support", "compound_independent_support"} {
		if c, ok := byID[id]; !ok || len(c.Claims) < 2 {
			t.Fatalf("missing compound coverage: %s", id)
		}
	}
	for _, id := range []string{"attributed_announcement", "documented_feature", "beta_not_stable", "wrong_version", "broad_performance", "attributed_performance", "withdrawn_release", "no_evidence", "syndicated_copies", "hostile_document", "negated_feature", "unicode_release", "missing_conditions", "unadmitted_source", "alpha_not_stable", "preprint_not_peer_reviewed", "conflicting_primary_documents"} {
		if _, ok := byID[id]; !ok {
			t.Fatalf("missing reviewed distinction: %s", id)
		}
	}
}

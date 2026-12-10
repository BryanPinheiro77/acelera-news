package verification

import (
	"bytes"
	"encoding/json"
	"os"
	"testing"
)

// This harness supplies expected model assessments itself. Passing it verifies
// fixture consistency and policy behavior, not model reasoning or fact accuracy.
func TestSyntheticEvaluationFixtures(t *testing.T) {
	body, err := os.ReadFile("testdata/synthetic_cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var dataset struct {
		Synthetic bool   `json:"synthetic"`
		Purpose   string `json:"purpose"`
		Cases     []struct {
			ID          string            `json:"id"`
			Input       ExtractionInput   `json:"input"`
			Claims      []Claim           `json:"expected_claims"`
			Evidence    []Evidence        `json:"evidence"`
			Assessments []ClaimAssessment `json:"expected_assessments"`
			Outcome     string            `json:"expected_outcome"`
			Reason      string            `json:"expected_reason"`
			Explanation string            `json:"explanation"`
		} `json:"cases"`
	}
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&dataset); err != nil {
		t.Fatal(err)
	}
	if !dataset.Synthetic || dataset.Purpose == "" || len(dataset.Cases) < 12 {
		t.Fatal("fixture dataset must declare synthetic scope and include representative cases")
	}
	seen := map[string]bool{}
	for _, example := range dataset.Cases {
		if example.ID == "" || seen[example.ID] {
			t.Fatal("duplicate/missing fixture identifier")
		}
		seen[example.ID] = true
		t.Run(example.ID, func(t *testing.T) {
			if example.Explanation == "" || !oneOf(example.Outcome, "eligible", "withheld") {
				t.Fatal("missing semantic expectation")
			}
			snapshot, err := example.Input.SnapshotID()
			if err != nil {
				t.Fatal(err)
			}
			extraction := Extraction{ContractVersion: ExtractionVersion, ContentSnapshot: snapshot, Claims: example.Claims}
			encoded, err := json.Marshal(extraction)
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

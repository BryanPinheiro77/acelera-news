package deepseek

import (
	"context"
	"encoding/json"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/verification"
	"net/http"
	"os"
	"sync/atomic"
	"testing"
)

// This is an adapter/wire test using authored expected responses. It does not
// invoke a model or measure whether a model can infer the fixture verdicts.
func TestSyntheticDatasetThroughModelAdapters(t *testing.T) {
	body, err := os.ReadFile("../../verification/testdata/synthetic_cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var dataset struct {
		Synthetic bool `json:"synthetic"`
		Cases     []struct {
			ID          string                         `json:"id"`
			Input       verification.ExtractionInput   `json:"input"`
			Claims      []verification.Claim           `json:"expected_claims"`
			Evidence    []verification.Evidence        `json:"evidence"`
			Assessments []verification.ClaimAssessment `json:"expected_assessments"`
			Outcome     string                         `json:"expected_outcome"`
			Reason      string                         `json:"expected_reason"`
		} `json:"cases"`
	}
	if err := json.Unmarshal(body, &dataset); err != nil || !dataset.Synthetic || len(dataset.Cases) < 12 {
		t.Fatal("invalid synthetic dataset")
	}
	for _, example := range dataset.Cases {
		t.Run(example.ID, func(t *testing.T) {
			extractionSnapshot, _ := example.Input.SnapshotID()
			manifest := verification.Extraction{ContractVersion: verification.ExtractionVersion, ContentSnapshot: extractionSnapshot, Claims: example.Claims}
			request := verification.Request{ArticleID: example.Input.ArticleID, ContentVersion: example.Input.ContentVersion, Title: example.Input.Title, Summary: example.Input.Summary, Claims: example.Claims, Evidence: example.Evidence}
			assessmentSnapshot, _ := verification.SnapshotID(request)
			assessment := verification.Assessment{ContractVersion: verification.ContractVersion, SnapshotID: assessmentSnapshot, Claims: example.Assessments}
			var calls atomic.Int32
			c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
				var encoded []byte
				if calls.Add(1) == 1 {
					encoded, _ = verification.EncodeExtraction(manifest, example.Input)
				} else {
					encoded, _ = json.Marshal(assessment)
				}
				_ = json.NewEncoder(w).Encode(completion(string(encoded)))
			})
			extracted, _, err := c.Extract(context.Background(), example.Input)
			if err != nil {
				t.Fatal(err)
			}
			request.Claims = extracted.Claims
			assessed, _, err := c.Assess(context.Background(), request)
			if err != nil {
				t.Fatal(err)
			}
			decision := verification.Evaluate(request, assessed)
			if decision.Outcome != example.Outcome || decision.Reason != example.Reason || calls.Load() != 2 {
				t.Fatalf("got %+v calls=%d", decision, calls.Load())
			}
		})
	}
}

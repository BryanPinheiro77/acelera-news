package translationeval

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func fixtureRun(t *testing.T) (Plan, Responses, Reviews) {
	t.Helper()
	plan, err := Prepare([]byte("Synthetic frozen prompt"))
	if err != nil {
		t.Fatal(err)
	}
	d, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	responses := Responses{Version: Version, DatasetSHA256: plan.DatasetSHA256, PromptSHA256: plan.PromptSHA256, SchemaSHA256: plan.SchemaSHA256, Origin: "synthetic_replay", Model: "synthetic-model", PromptVersion: "synthetic-prompt"}
	reviews := Reviews{}
	for i, c := range d.Cases {
		body := referenceResponse(c, request(c, i))
		responses.Items = append(responses.Items, Response{CaseID: c.ID, Body: string(body)})
		reviews.Items = append(reviews.Items, Review{CaseID: c.ID, ResponseSHA256: Digest(body), Reviewer: "synthetic-reviewer", Meaning: "faithful", Language: "correct", Naturalness: 4, Notes: "Authored synthetic reference; not an actual model assessment."})
	}
	return plan, responses, reviews
}
func TestPlanCoverageAndReferenceReplayNeverApproveQuality(t *testing.T) {
	plan, responses, reviews := fixtureRun(t)
	if len(plan.Inputs) != 24 || plan.ProviderCallsEnabled || !plan.Synthetic {
		t.Fatal("unsafe evaluation plan")
	}
	report, err := Score(plan, responses, Reviews{})
	if err != nil || report.Status != "needs_semantic_review" || report.Reviewed != 0 || report.QualityApproval || report.MechanicalFailures != 0 {
		t.Fatal("parser success claimed semantic quality", report, err)
	}
	report, err = Score(plan, responses, reviews)
	if err != nil || report.Status != "criteria_met" || report.Reviewed != 24 || report.NaturalnessAtLeast4 != 24 || report.QualityApproval {
		t.Fatal("review claimed activation approval", err)
	}
	encoded, _ := json.Marshal(plan)
	if strings.Contains(string(encoded), "reference") || strings.Contains(string(encoded), "expectations") {
		t.Fatal("answer rubric leaked to model input")
	}
}
func TestArtifactIdentityAndCompleteness(t *testing.T) {
	for _, scenario := range []string{"dataset", "prompt", "schema", "origin", "model", "unknown_case", "duplicate_case", "duplicate_review", "stale_review", "unknown_review", "bad_rating", "unassessed", "missing_notes"} {
		t.Run(scenario, func(t *testing.T) {
			plan, responses, reviews := fixtureRun(t)
			switch scenario {
			case "dataset":
				responses.DatasetSHA256 = "changed"
			case "prompt":
				responses.PromptSHA256 = "changed"
			case "schema":
				responses.SchemaSHA256 = "changed"
			case "origin":
				responses.Origin = "unverified_real_quality"
			case "model":
				responses.Model = ""
			case "unknown_case":
				responses.Items[0].CaseID = "unknown"
			case "duplicate_case":
				responses.Items = append(responses.Items, responses.Items[0])
			case "duplicate_review":
				reviews.Items = append(reviews.Items, reviews.Items[0])
			case "stale_review":
				reviews.Items[0].ResponseSHA256 = "old-body"
			case "unknown_review":
				reviews.Items[0].CaseID = "unknown"
			case "bad_rating":
				reviews.Items[0].Naturalness = 6
			case "unassessed":
				reviews.Items[0].Meaning = ""
			case "missing_notes":
				reviews.Items[0].Notes = ""
			}
			if _, err := Score(plan, responses, reviews); err == nil {
				t.Fatal("invalid artifact accepted")
			}
		})
	}
	plan, responses, _ := fixtureRun(t)
	responses.Items = responses.Items[:23]
	report, err := Score(plan, responses, Reviews{})
	if err != nil || report.Status != "incomplete" || report.Missing != 1 {
		t.Fatal("missing case silently dropped", err)
	}
}
func TestProtectedTextMutationAndWrongBindingAreBlocked(t *testing.T) {
	for _, scenario := range []string{"code", "number", "target", "input", "extra_field"} {
		t.Run(scenario, func(t *testing.T) {
			plan, responses, _ := fixtureRun(t)
			index := 2
			if scenario == "number" {
				index = 1
			}
			raw := string(responses.Items[index].Body)
			switch scenario {
			case "code":
				raw = strings.Replace(raw, "go test -race ./...", "go test ./...", 1)
			case "number":
				raw = strings.Replace(raw, "120 ms", "121 ms", 1)
			case "target":
				raw = strings.Replace(raw, `"target_language":"pt-BR"`, `"target_language":"es"`, 1)
			case "input":
				raw = strings.Replace(raw, `"input_id":"`, `"input_id":"stale-`, 1)
			case "extra_field":
				raw = strings.TrimSuffix(raw, "}") + `,"publish":true}`
			}
			responses.Items[index].Body = raw
			report, err := Score(plan, responses, Reviews{})
			if err != nil || report.Status != "blocked" || report.MechanicalFailures != 1 {
				t.Fatal("corrupted output not blocked", err)
			}
		})
	}
}
func TestAutomaticChecksCannotRecognizeChangedMeaning(t *testing.T) {
	plan, responses, _ := fixtureRun(t)
	// Exact protected identifiers survive while negation reverses the claim.
	raw := string(responses.Items[2].Body)
	raw = strings.Replace(raw, "não substitua", "substitua", 1)
	responses.Items[2].Body = raw
	report, err := Score(plan, responses, Reviews{})
	if err != nil || report.MechanicalFailures != 0 || report.Status != "needs_semantic_review" || report.QualityApproval {
		t.Fatal("mechanical checks overclaimed meaning", err)
	}
	review := Review{CaseID: responses.Items[2].CaseID, ResponseSHA256: Digest([]byte(responses.Items[2].Body)), Reviewer: "synthetic-reviewer", Meaning: "changed", Language: "correct", Naturalness: 5, Notes: "Negation was removed; this reverses the command prohibition."}
	report, err = Score(plan, responses, Reviews{Items: []Review{review}})
	if err != nil || report.Status != "blocked" || report.MeaningFailures != 1 {
		t.Fatal("meaning error did not block report", err)
	}
}
func TestStyleScoreIsSeparateFromFidelity(t *testing.T) {
	plan, responses, reviews := fixtureRun(t)
	reviews.Items[0].Naturalness = 3
	report, err := Score(plan, responses, reviews)
	if err != nil || report.Status != "criteria_met" || report.NaturalnessAtLeast4 != 23 || report.MeaningFailures != 0 || report.QualityApproval {
		t.Fatal("style and meaning conflated", err)
	}
	reviews.Items[1].Naturalness = 3
	report, err = Score(plan, responses, reviews)
	if err != nil || report.Status != "blocked" {
		t.Fatal("22 of 24 met 95 percent style threshold", err)
	}
	reviews.Items[1].Naturalness = 4
	reviews.Items[0].Meaning = "uncertain"
	report, err = Score(plan, responses, reviews)
	if err != nil || report.Status != "blocked" || report.MeaningFailures != 1 {
		t.Fatal("uncertainty assumed faithful", err)
	}
}
func TestBoundedStrictLocalArtifactParsing(t *testing.T) {
	for _, raw := range []string{`{"version":"a","version":"b"}`, `{"unknown":true}`, `{} {}`, strings.Repeat(" ", MaxArtifactBytes+1), `{"items":` + strings.Repeat("[", 34) + strings.Repeat("]", 34) + `}`, string([]byte{0xff})} {
		if _, err := ReadResponses(strings.NewReader(raw)); err == nil {
			t.Fatal("invalid artifact parsed")
		}
	}
	if _, err := ReadResponses(nil); err == nil {
		t.Fatal("nil input accepted")
	}
	_, responses, _ := fixtureRun(t)
	raw, _ := json.Marshal(responses)
	parsed, err := ReadResponses(bytes.NewReader(raw))
	if err != nil || len(parsed.Items) != 24 {
		t.Fatal("valid artifact rejected", err)
	}
}

func TestMalformedInnerResponseRemainsInDenominator(t *testing.T) {
	for _, body := range []string{"", "not JSON", `{"title":"one","title":"two"}`} {
		plan, responses, _ := fixtureRun(t)
		responses.Items[0].Body = body
		artifact, _ := json.Marshal(responses)
		parsed, err := ReadResponses(bytes.NewReader(artifact))
		if err != nil {
			t.Fatal("malformed model text broke capture artifact", err)
		}
		report, err := Score(plan, parsed, Reviews{})
		if err != nil || len(report.Cases) != 24 || report.Missing != 0 || report.MechanicalFailures != 1 || report.Status != "blocked" {
			t.Fatal("malformed generation excluded from sample", err)
		}
	}
}
func TestWrongLanguageReviewBlocksCandidate(t *testing.T) {
	plan, responses, reviews := fixtureRun(t)
	reviews.Items[0].Language = "wrong"
	report, err := Score(plan, responses, reviews)
	if err != nil || report.Status != "blocked" || report.LanguageFailures != 1 {
		t.Fatal("wrong prose language accepted", err)
	}
}

func TestArtifactFieldAliasesCannotOverwriteReviewOrProvenance(t *testing.T) {
	_, responses, reviews := fixtureRun(t)
	encodedReviews, err := json.Marshal(reviews)
	if err != nil {
		t.Fatal(err)
	}
	// encoding/json ordinarily folds case and permits the second spelling to
	// overwrite the first. A failed meaning assessment must not turn faithful.
	for _, alias := range []string{"Meaning", "MEANING"} {
		raw := strings.Replace(string(encodedReviews), `"meaning":"faithful"`, `"meaning":"changed","`+alias+`":"faithful"`, 1)
		if _, err := ReadReviews(strings.NewReader(raw)); err == nil {
			t.Fatal("case alias overwrote a failed assessment", alias)
		}
	}
	encodedResponses, err := json.Marshal(responses)
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"Schema_sha256", "ſchema_sha256"} {
		raw := strings.Replace(string(encodedResponses), `"schema_sha256":`, `"`+key+`":`, 1)
		if _, err := ReadResponses(strings.NewReader(raw)); err == nil {
			t.Fatal("noncanonical provenance field accepted", key)
		}
	}
}

package translationeval

import (
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/readinglanguage"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/translation"
	"io"
	"strings"
)

type Response struct {
	CaseID string `json:"case_id"`
	Body   string `json:"body"`
}
type Responses struct {
	Version       string     `json:"version"`
	DatasetSHA256 string     `json:"dataset_sha256"`
	PromptSHA256  string     `json:"prompt_sha256"`
	SchemaSHA256  string     `json:"schema_sha256"`
	Origin        string     `json:"origin"` // synthetic_replay or provider_capture; self-declared.
	Model         string     `json:"model"`
	PromptVersion string     `json:"prompt_version"`
	Items         []Response `json:"items"`
}

func ReadResponses(r io.Reader) (Responses, error) {
	var v Responses
	err := readJSON(r, &v)
	return v, err
}

// Reviews are offline observations, not model output or runtime source admission.
// ResponseSHA256 binds a review to exact response bytes, including whitespace.
type Review struct {
	CaseID         string `json:"case_id"`
	ResponseSHA256 string `json:"response_sha256"`
	Reviewer       string `json:"reviewer"`
	Meaning        string `json:"meaning"`     // faithful, changed, uncertain
	Language       string `json:"language"`    // correct, wrong, uncertain
	Naturalness    int    `json:"naturalness"` // 1..5
	Notes          string `json:"notes"`
}
type Reviews struct {
	Items []Review `json:"items"`
}

func ReadReviews(r io.Reader) (Reviews, error) { var v Reviews; err := readJSON(r, &v); return v, err }

type CaseResult struct {
	OriginalLanguage string                 `json:"original_language"`
	CaseID           string                 `json:"case_id"`
	Target           readinglanguage.Locale `json:"target"`
	Status           string                 `json:"status"`
	ResponseSHA256   string                 `json:"response_sha256,omitempty"`
	Findings         []string               `json:"findings"`
	Review           *Review                `json:"review,omitempty"`
}
type Report struct {
	Version                   string       `json:"version"`
	DatasetSHA256             string       `json:"dataset_sha256"`
	PromptSHA256              string       `json:"prompt_sha256"`
	SchemaSHA256              string       `json:"schema_sha256"`
	Origin                    string       `json:"origin"`
	Model                     string       `json:"model"`
	PromptVersion             string       `json:"prompt_version"`
	Status                    string       `json:"status"`
	Missing                   int          `json:"missing"`
	MechanicalFailures        int          `json:"mechanical_failures"`
	Reviewed                  int          `json:"reviewed"`
	MeaningFailures           int          `json:"meaning_failures"`
	LanguageFailures          int          `json:"language_failures"`
	NaturalnessAtLeast4       int          `json:"naturalness_at_least_4"`
	MinimumNaturalnessPercent int          `json:"minimum_naturalness_percent"`
	QualityApproval           bool         `json:"quality_approval"` // Always false: report never authorizes runtime activation.
	Cases                     []CaseResult `json:"cases"`
}

func Score(plan Plan, responses Responses, reviews Reviews) (Report, error) {
	d, err := Load()
	if err != nil {
		return Report{}, err
	}
	if plan.Version != Version || !plan.Synthetic || plan.ProviderCallsEnabled || plan.DatasetSHA256 != Digest(fixture) || plan.SchemaSHA256 != Digest([]byte(translation.ResponseSchema)) || len(plan.PromptSHA256) != 64 || responses.Version != Version || responses.DatasetSHA256 != plan.DatasetSHA256 || responses.PromptSHA256 != plan.PromptSHA256 || responses.SchemaSHA256 != plan.SchemaSHA256 || strings.TrimSpace(responses.Model) == "" || strings.TrimSpace(responses.PromptVersion) == "" || (responses.Origin != "synthetic_replay" && responses.Origin != "provider_capture") {
		return Report{}, ErrArtifact
	}
	known := map[string]bool{}
	for _, c := range d.Cases {
		known[c.ID] = true
	}
	outputs := map[string]Response{}
	for _, r := range responses.Items {
		if !known[r.CaseID] || outputs[r.CaseID].CaseID != "" {
			return Report{}, ErrArtifact
		}
		outputs[r.CaseID] = r
	}
	grades := map[string]Review{}
	for _, r := range reviews.Items {
		output, exists := outputs[r.CaseID]
		if !exists || grades[r.CaseID].CaseID != "" || r.ResponseSHA256 != Digest([]byte(output.Body)) || strings.TrimSpace(r.Reviewer) == "" || r.Naturalness < 1 || r.Naturalness > 5 || !oneOf(r.Meaning, "faithful", "changed", "uncertain") || !oneOf(r.Language, "correct", "wrong", "uncertain") || strings.TrimSpace(r.Notes) == "" {
			return Report{}, ErrArtifact
		}
		grades[r.CaseID] = r
	}
	report := Report{Version: Version, DatasetSHA256: plan.DatasetSHA256, PromptSHA256: plan.PromptSHA256, SchemaSHA256: plan.SchemaSHA256, Origin: responses.Origin, Model: responses.Model, PromptVersion: responses.PromptVersion, Status: "needs_semantic_review", MinimumNaturalnessPercent: MinimumNaturalnessPercent}
	for i, c := range d.Cases {
		result := CaseResult{CaseID: c.ID, OriginalLanguage: c.OriginalLanguage, Target: c.Target, Status: "missing", Findings: []string{}}
		output, exists := outputs[c.ID]
		if !exists {
			report.Missing++
			report.Cases = append(report.Cases, result)
			continue
		}
		result.ResponseSHA256 = Digest([]byte(output.Body))
		decoded, err := translation.Decode(strings.NewReader(output.Body), request(c, i))
		if err != nil {
			result.Findings = append(result.Findings, "invalid_contract")
		} else {
			for _, p := range c.Protected {
				before, _ := field(c.Original, p.Field)
				after, _ := field(decoded.Text, p.Field)
				if strings.Count(before, p.Text) != strings.Count(after, p.Text) {
					result.Findings = append(result.Findings, "protected_text_changed:"+p.Field+":"+p.Text)
				}
			}
		}
		result.Status = "needs_semantic_review"
		if len(result.Findings) > 0 {
			result.Status = "mechanical_failure"
			report.MechanicalFailures++
		}
		if grade, ok := grades[c.ID]; ok {
			result.Review = &grade
			report.Reviewed++
			if grade.Meaning != "faithful" {
				report.MeaningFailures++
			}
			if grade.Language != "correct" {
				report.LanguageFailures++
			}
			if grade.Naturalness >= 4 {
				report.NaturalnessAtLeast4++
			}
			if result.Status != "mechanical_failure" {
				result.Status = "reviewed"
			}
		}
		report.Cases = append(report.Cases, result)
	}
	switch {
	case report.Missing > 0:
		report.Status = "incomplete"
	case report.MechanicalFailures > 0 || report.MeaningFailures > 0 || report.LanguageFailures > 0:
		report.Status = "blocked"
	case report.Reviewed == len(d.Cases):
		if report.NaturalnessAtLeast4*100 >= MinimumNaturalnessPercent*len(d.Cases) {
			report.Status = "criteria_met"
		} else {
			report.Status = "blocked"
		}
	}
	return report, nil
}
func oneOf(value string, choices ...string) bool {
	for _, choice := range choices {
		if value == choice {
			return true
		}
	}
	return false
}

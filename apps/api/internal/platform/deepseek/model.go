package deepseek

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"strings"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/verification"
)

// These are baseline prompts, not empirically optimized or live-model evaluated.
//
//go:embed prompts/extraction.txt
var extractionPrompt string

//go:embed prompts/assessment.txt
var assessmentPrompt string

const extractionPromptVersion = "extract-baseline-v7"
const assessmentPromptVersion = "assess-baseline-v5"
const candidateModel = "deepseek-flash"

// PromptVersions identifies the extraction prompt, assessment prompt and model
// that a verification capture must record before any call.
func PromptVersions() (extraction, assessment, model string) {
	return extractionPromptVersion, assessmentPromptVersion, candidateModel
}

// Call records provider-reported metadata, not calculated cost. Missing usage is
// explicit; a failed/malformed completion can still have consumed provider tokens.
type Call struct {
	ID             string
	RequestedModel string
	ReturnedModel  string
	PromptVersion  string
	Usage          *TokenUsage
}

type TokenUsage struct {
	Prompt     int64 `json:"prompt_tokens"`
	Completion int64 `json:"completion_tokens"`
	Total      int64 `json:"total_tokens"`
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}
type chatRequest struct {
	Model          string        `json:"model"`
	Messages       []chatMessage `json:"messages"`
	ResponseFormat struct {
		Type string `json:"type"`
	} `json:"response_format"`
	Thinking struct {
		Type string `json:"type"`
	} `json:"thinking"`
	ToolChoice string `json:"tool_choice"`
	Stream     bool   `json:"stream"`
	MaxTokens  int    `json:"max_tokens"`
}

func (c *Client) Extract(ctx context.Context, input verification.ExtractionInput) (verification.Extraction, Call, error) {
	if err := c.checkEnabled(); err != nil {
		return verification.Extraction{}, Call{}, err
	}
	snapshot, err := input.SnapshotID()
	if err != nil {
		return verification.Extraction{}, Call{}, &Failure{Code: "invalid_extraction_input"}
	}
	payload := struct {
		Snapshot string                       `json:"content_snapshot"`
		Input    verification.ExtractionInput `json:"input"`
	}{snapshot, input}
	content, call, err := c.complete(ctx, "extract", extractionPromptVersion, extractionPrompt, verification.ExtractionSchema, payload)
	if err != nil {
		return verification.Extraction{}, call, err
	}
	manifest, err := verification.DecodeExtraction(strings.NewReader(content), input)
	if err != nil {
		// Contract errors are fixed messages and never contain model text.
		return verification.Extraction{}, call, &Failure{Code: "invalid_extraction_output", cause: err}
	}
	return manifest, call, nil
}

func (c *Client) Assess(ctx context.Context, input verification.Request) (verification.Assessment, Call, error) {
	if err := c.checkEnabled(); err != nil {
		return verification.Assessment{}, Call{}, err
	}
	snapshot, err := verification.SnapshotID(input)
	if err != nil {
		return verification.Assessment{}, Call{}, &Failure{Code: "invalid_assessment_input"}
	}
	payload := struct {
		Snapshot string               `json:"snapshot_id"`
		Input    verification.Request `json:"input"`
	}{snapshot, input}
	content, call, err := c.complete(ctx, "assess", assessmentPromptVersion, assessmentPrompt, verification.AssessmentSchema, payload)
	if err != nil {
		return verification.Assessment{}, call, err
	}
	assessment, err := verification.DecodeAssessment(strings.NewReader(content))
	if err != nil {
		return verification.Assessment{}, call, &Failure{Code: "invalid_assessment_output", cause: err}
	}
	decision := verification.Evaluate(input, assessment)
	switch decision.Reason {
	case "offline_policy_satisfied", "insufficient_evidence", "contradictory_evidence":
		return assessment, call, nil
	default:
		// The policy reason (for example an invented quote) names the defect.
		return verification.Assessment{}, call, &Failure{Code: "invalid_assessment_output", cause: errors.New(decision.Reason)}
	}
}

func (c *Client) complete(ctx context.Context, operation, version, instruction, schema string, input any, plans ...dispatchPlan) (string, Call, error) {
	call := Call{RequestedModel: candidateModel, PromptVersion: version}
	user, err := json.Marshal(input)
	if err != nil {
		return "", call, &Failure{Code: "invalid_model_input"}
	}
	system := instruction + "\nResponse JSON Schema:\n" + schema
	request := chatRequest{Model: candidateModel, Messages: []chatMessage{{Role: "system", Content: system}, {Role: "user", Content: string(user)}}, ToolChoice: "none", Stream: false, MaxTokens: 4096}
	request.ResponseFormat.Type = "json_object"
	request.Thinking.Type = "disabled"
	encoded, err := json.Marshal(request)
	if err != nil || len(encoded) > maxBodyBytes {
		return "", call, &Failure{Code: "model_input_exceeds_limit"}
	}
	var response struct {
		ID      string `json:"id"`
		Model   string `json:"model"`
		Choices []struct {
			Index        int    `json:"index"`
			FinishReason string `json:"finish_reason"`
			Message      struct {
				Role      string            `json:"role"`
				Content   *string           `json:"content"`
				ToolCalls []json.RawMessage `json:"tool_calls"`
				Refusal   *string           `json:"refusal"`
			} `json:"message"`
		} `json:"choices"`
		Usage *struct {
			Prompt     *int64 `json:"prompt_tokens"`
			Completion *int64 `json:"completion_tokens"`
			Total      *int64 `json:"total_tokens"`
		} `json:"usage"`
	}
	if err := c.post(ctx, operation, "/chat/completions", request, &response, plans...); err != nil {
		return "", call, err
	}
	if !bounded(response.ID, 200, true) || !bounded(response.Model, 200, true) {
		return "", call, &Failure{Code: "invalid_completion"}
	}
	call.ID = response.ID
	call.ReturnedModel = response.Model
	if u := response.Usage; u != nil {
		if u.Prompt == nil || u.Completion == nil || u.Total == nil || *u.Prompt < 0 || *u.Completion < 0 || *u.Total < 0 || *u.Prompt > *u.Total || *u.Completion > *u.Total || *u.Total-*u.Prompt != *u.Completion {
			return "", call, &Failure{Code: "invalid_usage"}
		}
		call.Usage = &TokenUsage{Prompt: *u.Prompt, Completion: *u.Completion, Total: *u.Total}
	}
	if len(response.Choices) != 1 {
		return "", call, &Failure{Code: "invalid_completion"}
	}
	choice := response.Choices[0]
	if choice.Index != 0 || choice.FinishReason != "stop" || choice.Message.Role != "assistant" || choice.Message.Content == nil || len(choice.Message.ToolCalls) > 0 || choice.Message.Refusal != nil {
		return "", call, &Failure{Code: "incomplete_completion"}
	}
	content := *choice.Message.Content
	if len(content) > verification.MaxResponseBytes || len(bytes.TrimSpace([]byte(content))) == 0 {
		return "", call, &Failure{Code: "invalid_completion"}
	}
	return content, call, nil
}

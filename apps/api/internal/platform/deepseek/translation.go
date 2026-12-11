package deepseek

import (
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"errors"
	"io"
	"strings"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/translation"
)

//go:embed prompts/translation.txt
var translationPrompt string

const translationPromptVersion = "translate-baseline-v1"

// executionFailure marks uncertain transport/dispatch/accounting, separately from
// a definitive refusal. Unwrap preserves existing adapter diagnostics and tests.
type executionFailure struct{ err error }

func (e *executionFailure) Error() string { return "DeepSeek execution could not be confirmed" }
func (e *executionFailure) Unwrap() error { return e.err }

// TranslationOperationID binds one domain request to one provider reservation.
// It is not a provider-side idempotency guarantee or permission to retry.
func TranslationOperationID(requestID string) (string, error) {
	if len(requestID) < 1 || len(requestID) > 128 {
		return "", translation.ErrInput
	}
	for _, r := range requestID {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_' || r == '-') {
			return "", translation.ErrInput
		}
	}
	hash := sha256.Sum256([]byte(requestID))
	return "translation-" + hex.EncodeToString(hash[:]), nil
}

// Generate satisfies translation.Generator but remains disabled in every public
// constructor. Only same-package tests activate local TLS. It accounts for the
// completed exchange before exposing text to the domain's strict decoder.
func (c *Client) Generate(ctx context.Context, request translation.Request) (translation.Generated, error) {
	if err := c.checkEnabled(); err != nil {
		return translation.Generated{}, errors.Join(err, &translation.Failure{Reason: "provider_failure"})
	}
	id, err := TranslationOperationID(request.RequestID)
	if err != nil {
		return translation.Generated{}, &translation.Failure{Reason: "provider_failure"}
	}
	payload, err := request.Payload()
	if err != nil {
		return translation.Generated{}, &translation.Failure{Reason: "provider_failure"}
	}
	content, call, err := c.complete(ctx, "translate", translationPromptVersion, translationPrompt, translation.ResponseSchema, payload, id)
	if err != nil {
		return translation.Generated{}, translationFailure(err)
	}
	// The offline quote covers only the requested candidate model. A different
	// reported model cannot yield a usable result under that billing contract.
	if call.ReturnedModel != candidateModel {
		return translation.Generated{}, &translation.Failure{Reason: "provider_failure"}
	}
	return translation.Generated{
		Body:       io.NopCloser(strings.NewReader(content)),
		Provenance: translation.Provenance{Provider: "deepseek", Model: call.ReturnedModel, PromptVersion: translationPromptVersion},
	}, nil
}

func translationFailure(err error) error {
	reason := "provider_failure"
	var uncertain *executionFailure
	var failure *Failure
	switch {
	case errors.As(err, &uncertain):
		reason = "uncertain_execution"
	case errors.As(err, &failure) && failure != nil && strings.HasPrefix(failure.Code, "budget_"):
		reason = "budget_denied"
	}
	return &translation.Failure{Reason: reason}
}

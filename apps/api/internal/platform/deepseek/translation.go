package deepseek

import (
	"context"
	_ "embed"
	"errors"
	"io"
	"strings"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/providerbudget"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/translation"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/translationstorage"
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
	return translation.OperationID(requestID)
}

// ForClaimedTranslation binds a generator to one job lease. The client remains
// disabled unless the caller is an authorized local test.
func (c *Client) ForClaimedTranslation(store *translationstorage.Store, lease translationstorage.JobLease) translation.Generator {
	return claimedTranslation{client: c, store: store, lease: lease}
}

type claimedTranslation struct {
	client *Client
	store  *translationstorage.Store
	lease  translationstorage.JobLease
}

func (g claimedTranslation) Generate(ctx context.Context, request translation.Request) (translation.Generated, error) {
	return g.client.generateTranslation(ctx, request, func(ctx context.Context, reservation providerbudget.Reservation) error {
		return g.store.DispatchClaimed(ctx, g.lease, request, reservation)
	})
}

// Generate satisfies translation.Generator but remains disabled in every public
// constructor. Only same-package tests activate local TLS. It accounts for the
// completed exchange before exposing text to the domain's strict decoder.
func (c *Client) Generate(ctx context.Context, request translation.Request) (translation.Generated, error) {
	return c.generateTranslation(ctx, request, nil)
}

func (c *Client) generateTranslation(ctx context.Context, request translation.Request, dispatch func(context.Context, providerbudget.Reservation) error) (translation.Generated, error) {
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
	content, call, err := c.complete(ctx, "translate", translationPromptVersion, translationPrompt, translation.ResponseSchema, payload, dispatchPlan{id: id, authorize: dispatch})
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

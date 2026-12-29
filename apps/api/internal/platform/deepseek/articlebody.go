package deepseek

import (
	"context"
	"errors"
	"strings"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/articlebody"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/providerbudget"
)

// WriteArticle is available only from NewArticleProduction, which the worker's
// article-body stage uses (ADR 0058). The material is untrusted page text sent
// for this one call; neither it nor the raw response is persisted here.
func (c *Client) WriteArticle(ctx context.Context, input articlebody.Request) (articlebody.Response, string, error) {
	// A closed gate (for example a price review that expired while the
	// worker runs) refuses before anything is sent.
	if c == nil || !c.articleWriting {
		return articlebody.Response{}, "", errors.Join(articlebody.ErrNotSent, ErrDisabled)
	}
	if err := c.checkEnabled(); err != nil {
		return articlebody.Response{}, "", errors.Join(articlebody.ErrNotSent, err)
	}
	if input.Validate() != nil {
		return articlebody.Response{}, "", &Failure{Code: "invalid_article_body_input"}
	}
	prompt, schema := input.Prompt()
	content, call, err := c.complete(ctx, "write", input.Version, prompt, schema, input)
	if err != nil {
		if refusedBeforeSending(err) {
			return articlebody.Response{}, "", errors.Join(articlebody.ErrNotSent, err)
		}
		return articlebody.Response{}, "", err
	}
	if call.ReturnedModel != candidateModel {
		return articlebody.Response{}, "", &Failure{Code: "unexpected_article_body_model"}
	}
	response, err := articlebody.DecodeFor(input.Version, strings.NewReader(content))
	if err != nil {
		return articlebody.Response{}, "", &Failure{Code: "invalid_article_body_output", cause: err}
	}
	return response, call.ReturnedModel, nil
}

// refusedBeforeSending is a budget refusal at reservation: nothing was sent.
// Uncertain dispatch or accounting (executionFailure) never qualifies.
func refusedBeforeSending(err error) bool {
	var uncertain *executionFailure
	var failure *Failure
	return !errors.As(err, &uncertain) && errors.As(err, &failure) && failure != nil && strings.HasPrefix(failure.Code, "budget_")
}

// WritingEnabled reports whether WriteArticle may reach the provider now.
func (c *Client) WritingEnabled() bool {
	return c != nil && c.articleWriting && c.checkEnabled() == nil
}

// NewArticleProduction returns a production client that may also write article
// bodies. Every call passes the same budget and price review as verification.
func NewArticleProduction(apiKey string, store providerbudget.Store, runID string, prices providerbudget.PriceBook) *Client {
	c := NewProduction(apiKey, store, runID, prices)
	c.articleWriting = true
	return c
}

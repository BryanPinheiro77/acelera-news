package deepseek

import (
	"context"
	"strings"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/newsletter"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/providerbudget"
)

// AssessNewsletter is available only from NewNewsletterProduction, which the
// worker's newsletter stage uses to rank a weekly edition: up to 16 requests,
// stored once ranked (ADR 0053). It reuses the shared ledger's assess operation as an editorial assessment,
// distinguished by newsletter.RankingVersion, never as factual verification.
func (c *Client) AssessNewsletter(ctx context.Context, input newsletter.Request) (newsletter.Response, error) {
	if c == nil || !c.newsletterRanking {
		return newsletter.Response{}, ErrDisabled
	}
	if err := c.checkEnabled(); err != nil {
		return newsletter.Response{}, err
	}
	if input.Validate() != nil {
		return newsletter.Response{}, &Failure{Code: "invalid_newsletter_input"}
	}
	content, call, err := c.complete(ctx, "assess", newsletter.RankingVersion, newsletter.AssessmentPrompt, newsletter.ResponseSchema, input)
	if err != nil {
		return newsletter.Response{}, err
	}
	if call.ReturnedModel != candidateModel {
		return newsletter.Response{}, &Failure{Code: "unexpected_newsletter_model"}
	}
	response, err := newsletter.Decode(strings.NewReader(content), input)
	if err != nil {
		return newsletter.Response{}, &Failure{Code: "invalid_newsletter_output", cause: err}
	}
	return response, nil
}

// NewNewsletterProduction returns a production client that may also rank the
// weekly newsletter. Every call passes the same budget and price review as
// verification and translation.
func NewNewsletterProduction(apiKey string, store providerbudget.Store, runID string, prices providerbudget.PriceBook) *Client {
	c := NewProduction(apiKey, store, runID, prices)
	c.newsletterRanking = true
	return c
}

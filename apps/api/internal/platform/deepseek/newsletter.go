package deepseek

import (
	"context"
	"strings"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/newsletter"
)

// AssessNewsletter is deliberately unavailable from EVERY public constructor.
// Only local TLS tests enable its private gate. Future activation needs a
// separate runtime/budget/quality decision; no newsletter worker invokes it.
// It reuses the shared ledger's assess operation as an editorial assessment,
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

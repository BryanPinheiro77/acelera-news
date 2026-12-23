package deepseek

import (
	"context"
	"strings"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/articlebody"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/providerbudget"
)

// WriteArticle is available only from NewArticleProduction, which the worker's
// article-body stage uses (ADR 0058). The material is untrusted page text sent
// for this one call; neither it nor the raw response is persisted here.
func (c *Client) WriteArticle(ctx context.Context, input articlebody.Request) (articlebody.Response, string, error) {
	if c == nil || !c.articleWriting {
		return articlebody.Response{}, "", ErrDisabled
	}
	if err := c.checkEnabled(); err != nil {
		return articlebody.Response{}, "", err
	}
	if input.Validate() != nil {
		return articlebody.Response{}, "", &Failure{Code: "invalid_article_body_input"}
	}
	content, call, err := c.complete(ctx, "write", articlebody.PromptVersion, articlebody.Prompt, articlebody.ResponseSchema, input)
	if err != nil {
		return articlebody.Response{}, "", err
	}
	if call.ReturnedModel != candidateModel {
		return articlebody.Response{}, "", &Failure{Code: "unexpected_article_body_model"}
	}
	response, err := articlebody.Decode(strings.NewReader(content))
	if err != nil {
		return articlebody.Response{}, "", &Failure{Code: "invalid_article_body_output", cause: err}
	}
	return response, call.ReturnedModel, nil
}

// NewArticleProduction returns a production client that may also write article
// bodies. Every call passes the same budget and price review as verification.
func NewArticleProduction(apiKey string, store providerbudget.Store, runID string, prices providerbudget.PriceBook) *Client {
	c := NewProduction(apiKey, store, runID, prices)
	c.articleWriting = true
	return c
}

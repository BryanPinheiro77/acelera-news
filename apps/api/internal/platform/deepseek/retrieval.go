// Package deepseek contains dormant retrieval and model adapters. Production execution
// is intentionally unavailable until a budget and retrieval policy are approved.
package deepseek

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/providerbudget"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/sources"
)

var ErrDisabled = errors.New("DeepSeek execution is disabled")
var ErrCallLimit = errors.New("DeepSeek request limit reached")

const maxBodyBytes = 256 << 10
const maxCalls = providerbudget.PerRun

// Failure exposes controlled diagnostics only, never provider bodies or credentials.
type Failure struct {
	Code      string
	Retryable bool
	cause     error // Controlled sentinel, such as a budget limit; never a provider body.
}

func (e *Failure) Error() string { return "DeepSeek request failed: " + e.Code }

// Unwrap exposes the controlled cause so callers can classify budget limits.
func (e *Failure) Unwrap() error { return e.cause }

type Client struct {
	mu      sync.Mutex
	used    int
	enabled bool
	// Newsletter ranking remains a separate private offline gate. Existing
	// qualification/production constructors do not activate this new use.
	newsletterRanking bool
	// Article writing (ADR 0058) is likewise a separate gate.
	articleWriting bool
	apiKey         string
	endpoint       string
	http           http.Client
	fetchTarget    func(string) bool
	prices         *providerbudget.PriceBook
	budget         attemptLedger
	runID          string
}

// New returns a disabled client. Supplying a key does not authorize spending.
// There is deliberately no exported activation method or environment switch yet.
func New(apiKey string) *Client {
	return &Client{apiKey: apiKey, endpoint: "https://api.deepseek.com", http: http.Client{Timeout: 15 * time.Second}, fetchTarget: func(raw string) bool {
		_, err := sources.FindEvidence(raw)
		return err == nil
	}}
}

type Result struct {
	Title   string `json:"title"`
	URL     string `json:"url"`
	Snippet string `json:"snippet"`
}

// Page is retrieved text, not an admitted primary source or a factual verdict.
// Fetch currently exposes no final-redirect URL; URL records the requested address.
type Page struct {
	RequestedURL string
	Title        string
	Text         string
	RetrievedAt  time.Time
}

func (c *Client) Search(ctx context.Context, query string, count int) ([]Result, error) {
	if err := c.checkEnabled(); err != nil {
		return nil, err
	}
	if !utf8.ValidString(query) || strings.TrimSpace(query) == "" || utf8.RuneCountInString(query) > 128 || count < 1 || count > 5 {
		return nil, &Failure{Code: "invalid_search"}
	}
	var response struct {
		Results *[]Result `json:"results"`
	}
	request := struct {
		Query       string `json:"query"`
		Count       int    `json:"count"`
		NeedContent bool   `json:"need_content"`
	}{query, count, false}
	if err := c.post(ctx, "search", "/v1/tools/search", request, &response); err != nil {
		return nil, err
	}
	if response.Results == nil {
		return nil, &Failure{Code: "invalid_response"}
	}
	// Results are untrusted web listings. One unusable entry (a plain-HTTP or
	// non-ASCII address, a missing title, an oversized snippet) is skipped
	// while others are usable, rather than failing the search: rejecting the whole response failed the
	// same query identically on every retry (issue #194). Only the first count
	// results are considered, whatever the provider returns.
	listed := *response.Results
	if len(listed) > count {
		listed = listed[:count]
	}
	results := make([]Result, 0, len(listed))
	seen := map[string]bool{}
	for _, result := range listed {
		canonical, ok := candidateURL(result.URL)
		if !ok || !bounded(result.Title, 500, true) || !bounded(result.Snippet, 2000, false) || seen[canonical] {
			continue
		}
		result.URL = canonical
		results = append(results, result)
		seen[canonical] = true
	}
	// Results that are all unusable are a broken response, not an empty
	// search: treating them as "nothing found" would let a story be credited
	// to its outlet while the search service misbehaves (ADR 0057).
	if len(listed) > 0 && len(results) == 0 {
		return nil, &Failure{Code: "invalid_response"}
	}
	return results, nil
}

func (c *Client) Fetch(ctx context.Context, rawURL string) (Page, error) {
	if err := c.checkEnabled(); err != nil {
		return Page{}, err
	}
	canonical, ok := candidateURL(rawURL)
	// Apply admission to the original spelling before generic normalization can
	// discard a custom port or an ambiguous path component.
	if !ok || c.fetchTarget == nil || !c.fetchTarget(rawURL) {
		return Page{}, &Failure{Code: "unadmitted_fetch_target"}
	}
	var response struct {
		Title   *string `json:"title"`
		Content *string `json:"content"`
	}
	if err := c.post(ctx, "fetch", "/v1/tools/fetch", struct {
		URL string `json:"url"`
	}{canonical}, &response); err != nil {
		return Page{}, err
	}
	if response.Title == nil || response.Content == nil || !bounded(*response.Title, 500, false) || !bounded(*response.Content, 12000, true) {
		return Page{}, &Failure{Code: "invalid_response"}
	}
	return Page{RequestedURL: canonical, Title: *response.Title, Text: *response.Content, RetrievedAt: time.Now().UTC()}, nil
}

// Enabled reports whether the reviewed activation allows provider calls.
func (c *Client) Enabled() bool { return c.checkEnabled() == nil }

func (c *Client) checkEnabled() error {
	if c == nil || !c.enabled {
		return ErrDisabled
	}
	// A production client is usable only inside its human price review
	// (ADR 0043), so the checker stops before capturing anything once the
	// review expires instead of failing article after article.
	if p := c.prices; p != nil && p.Production {
		if now := time.Now(); now.Before(p.ReviewedAt) || !now.Before(p.ValidUntil) {
			return ErrDisabled
		}
	}
	return nil
}

func (c *Client) post(ctx context.Context, operation, path string, input, output any, plans ...dispatchPlan) (resultErr error) {
	if err := c.checkEnabled(); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return &Failure{Code: "canceled"}
	}
	if strings.TrimSpace(c.apiKey) == "" {
		return &Failure{Code: "missing_key"}
	}
	body, err := json.Marshal(input)
	if err != nil {
		return &Failure{Code: "invalid_request"}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint+path, bytes.NewReader(body))
	if err != nil {
		return &Failure{Code: "invalid_request"}
	}
	req.Header.Set("Authorization", "Bearer "+c.apiKey)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	c.mu.Lock()
	if c.used >= maxCalls {
		c.mu.Unlock()
		return ErrCallLimit
	}
	c.used++
	c.mu.Unlock()
	reservation, err := c.reserveAttempt(ctx, operation, input, plans...)
	if err != nil {
		return err
	}
	outcome := "unknown"
	var usage *providerbudget.Usage
	defer func() {
		// The request context may already be canceled. Persist uncertainty using
		// an independent bounded context; storage failure leaves dispatch active.
		cleanup, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		if err := c.budget.Finish(cleanup, reservation.ID, reservation.Owner, outcome, usage); err != nil {
			resultErr = &executionFailure{err: budgetFailure(err)}
		}
		if resultErr != nil && outcome == "unknown" {
			resultErr = &executionFailure{err: resultErr}
		}
	}()
	dispatchContext, dispatchCancel := context.WithDeadline(ctx, reservation.Deadline)
	defer dispatchCancel()
	req = req.WithContext(dispatchContext)
	client := c.http
	client.Timeout = transportTimeout
	// Never forward authentication across a provider redirect, even same-origin.
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	response, err := client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return &Failure{Code: "canceled"}
		}
		return &Failure{Code: "transport", Retryable: true}
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		outcome = "failed"
		code := "provider_error"
		var cause error
		switch response.StatusCode {
		case 401:
			code, cause = "authentication", providerbudget.ErrAccount
		case 402:
			code, cause = "balance", providerbudget.ErrAccount
		case 403:
			code = "access_denied"
		case 404:
			code = "content_unavailable"
		case 429:
			code = "rate_limited"
		}
		return &Failure{Code: code, cause: cause, Retryable: response.StatusCode == 408 || response.StatusCode == 429 || response.StatusCode >= 500 && response.StatusCode <= 599}
	}
	payload, err := io.ReadAll(io.LimitReader(response.Body, maxBodyBytes+1))
	if err != nil {
		return &Failure{Code: "read_failed", Retryable: true}
	}
	if len(payload) > maxBodyBytes {
		return &Failure{Code: "invalid_response"}
	}
	outcome = "failed"
	usage = completionUsage(payload)
	if !utf8.Valid(payload) {
		return &Failure{Code: "invalid_response"}
	}
	decoder := json.NewDecoder(bytes.NewReader(payload))
	if err := decoder.Decode(output); err != nil {
		return &Failure{Code: "invalid_response"}
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return &Failure{Code: "invalid_response"}
	}
	outcome = "succeeded"
	return nil
}

func bounded(value string, max int, required bool) bool {
	return utf8.ValidString(value) && utf8.RuneCountInString(value) <= max && (!required || strings.TrimSpace(value) != "")
}

// This candidate filter does not resolve DNS or establish ownership/redirect
// provenance. Fetch requires a separate explicit host rule and never grants trust.
func candidateURL(raw string) (string, bool) {
	if len(raw) > 4096 {
		return "", false
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Port() != "" {
		return "", false
	}
	host := strings.ToLower(u.Hostname())
	if host == "" || !strings.Contains(host, ".") || strings.HasSuffix(host, ".") || net.ParseIP(host) != nil || strings.HasSuffix(host, ".localhost") || strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".internal") {
		return "", false
	}
	for _, char := range host {
		if !(char >= 'a' && char <= 'z' || char >= '0' && char <= '9' || char == '-' || char == '.') {
			return "", false
		}
	}
	u.Host = host
	u.Fragment = ""
	return u.String(), true
}

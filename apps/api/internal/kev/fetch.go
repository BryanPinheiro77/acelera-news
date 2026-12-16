package kev

import (
	"context"
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/articles"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/sources"
)

var ErrDisabled = errors.New("KEV source is not admitted; collection disabled")

const MinimumInterval = 15 * time.Minute

type Collector struct {
	enabled  bool
	endpoint string
	client   *http.Client
}

// New cannot activate live collection. Only same-package local HTTP tests set
// the private gate and endpoint. No command, environment switch or scheduler uses it.
func New() *Collector { return &Collector{endpoint: sources.KEVFeedURL} }

// NewProduction returns the enabled collector for the worker's advisories
// stage (ADR 0047).
func NewProduction() *Collector { return &Collector{endpoint: sources.KEVFeedURL, enabled: true} }

type Response struct {
	Catalog     articles.KEVCatalog
	Validators  articles.KEVValidators
	CheckedAt   time.Time
	NotModified bool
}

func (c *Collector) Fetch(ctx context.Context, previous articles.KEVState) (Response, error) {
	if c == nil || !c.enabled {
		return Response{}, ErrDisabled
	}
	if err := ctx.Err(); err != nil {
		return Response{}, err
	}
	if previous.Validators.Validate() != nil || previous.Validators != (articles.KEVValidators{}) && len(previous.Hash) != 32 {
		return Response{}, errors.New("invalid KEV conditional state")
	}
	client := http.Client{Timeout: 20 * time.Second}
	if c.client != nil {
		client = *c.client
	}
	client.Timeout = 20 * time.Second
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return errors.New("KEV redirects are not admitted") }
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.endpoint, nil)
	if err != nil {
		return Response{}, errors.New("invalid KEV request")
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "AceleraNews/0.1 (+https://github.com/BryanPinheiro77/acelera-news)")
	if previous.Validators.ETag != "" {
		req.Header.Set("If-None-Match", previous.Validators.ETag)
	}
	if previous.Validators.LastModified != "" {
		req.Header.Set("If-Modified-Since", previous.Validators.LastModified)
	}
	response, err := client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return Response{}, ctx.Err()
		}
		return Response{}, errors.New("KEV request failed")
	}
	defer response.Body.Close()
	if err := ctx.Err(); err != nil {
		return Response{}, err
	}
	validators := articles.KEVValidators{ETag: response.Header.Get("ETag"), LastModified: response.Header.Get("Last-Modified")}
	if validators.Validate() != nil {
		return Response{}, errors.New("invalid KEV response validators")
	}
	if response.StatusCode == http.StatusNotModified && previous.Validators != (articles.KEVValidators{}) {
		if validators.ETag == "" {
			validators.ETag = previous.Validators.ETag
		}
		if validators.LastModified == "" {
			validators.LastModified = previous.Validators.LastModified
		}
		return Response{NotModified: true, Validators: validators, CheckedAt: time.Now().UTC()}, nil
	}
	if response.StatusCode != http.StatusOK {
		return Response{}, errors.New("KEV response refused")
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, articles.MaxKEVBytes+1))
	if err != nil {
		if ctx.Err() != nil {
			return Response{}, ctx.Err()
		}
		return Response{}, errors.New("KEV body unavailable")
	}
	at := time.Now().UTC()
	catalog, err := Parse(body, at)
	if err != nil {
		return Response{}, err
	}
	if err := ctx.Err(); err != nil {
		return Response{}, err
	}
	return Response{Catalog: catalog, Validators: validators, CheckedAt: at}, nil
}

package arxiv

import (
	"context"
	"errors"
	"io"
	"net/http"
	"time"
)

var ErrDisabled = errors.New("arXiv source is not admitted; collection disabled")

type Collector struct {
	client  *http.Client
	gate    chan struct{}
	last    time.Time
	enabled bool
}

// New never enables source execution; local package tests use an explicit
// private transport gate.
func New() *Collector { return &Collector{gate: make(chan struct{}, 1)} }

// NewProduction returns the enabled collector for the worker's papers stage
// (ADR 0047). It keeps the one-request-per-three-seconds pacing.
func NewProduction() *Collector { return &Collector{gate: make(chan struct{}, 1), enabled: true} }

func (c *Collector) Fetch(ctx context.Context) (Batch, error) {
	if c == nil || !c.enabled {
		return Batch{}, ErrDisabled
	}
	select {
	case c.gate <- struct{}{}:
		defer func() { <-c.gate }()
	case <-ctx.Done():
		return Batch{}, ctx.Err()
	}
	if err := ctx.Err(); err != nil {
		return Batch{}, err
	}
	if delay := time.Until(c.last.Add(3 * time.Second)); delay > 0 {
		timer := time.NewTimer(delay)
		defer timer.Stop()
		select {
		case <-ctx.Done():
			return Batch{}, ctx.Err()
		case <-timer.C:
		}
	}
	c.last = time.Now()
	client := http.Client{Timeout: 20 * time.Second}
	if c.client != nil {
		client = *c.client
	}
	client.Timeout = 20 * time.Second
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return errors.New("arXiv redirects are not admitted") }
	request, err := http.NewRequestWithContext(ctx, "GET", FeedURL, nil)
	if err != nil {
		return Batch{}, errors.New("invalid feed request")
	}
	request.Header.Set("User-Agent", "AceleraNews/0.1 (+https://github.com/BryanPinheiro77/acelera-news)")
	request.Header.Set("Accept", "application/atom+xml")
	response, err := client.Do(request)
	if err != nil {
		return Batch{}, errors.New("arXiv feed unavailable")
	}
	defer response.Body.Close()
	if response.StatusCode != 200 {
		return Batch{}, errors.New("arXiv feed refused")
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, MaxFeedBytes+1))
	if err != nil || len(body) > MaxFeedBytes {
		return Batch{}, errors.New("arXiv feed exceeds read bounds")
	}
	return Parse(body, time.Now().UTC())
}

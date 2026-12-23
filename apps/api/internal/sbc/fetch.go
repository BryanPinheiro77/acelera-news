package sbc

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/articles"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/sources"
)

// MaxPages bounds one event's harvest; OJS pages hold 100 records, and an
// edition's proceedings fit well within it.
const MaxPages = 20

var ErrDisabled = errors.New("SBC OpenLib collection disabled")

// Batch is one event's harvest.
type Batch struct {
	Items      []articles.Candidate
	Rejected   int
	Duplicates int
	FetchedAt  time.Time
}

// Collector paces requests to SBC OpenLib at one every two seconds across
// all events.
type Collector struct {
	client  *http.Client
	last    time.Time
	enabled bool
}

// New never enables collection; package tests use an explicit transport.
func New() *Collector { return &Collector{} }

// NewProduction returns the enabled collector for the worker's proceedings stage.
func NewProduction() *Collector { return &Collector{enabled: true} }

// Fetch harvests the papers of source published on or after since. The OAI
// "from" filter uses the record datestamp, which is never earlier than the
// paper's publication, so no paper in the window is missed.
func (c *Collector) Fetch(ctx context.Context, sourceID string, since time.Time) (Batch, error) {
	if c == nil || !c.enabled {
		return Batch{}, ErrDisabled
	}
	source, err := sources.Find(sourceID)
	if err != nil || !sources.IsSBC(sourceID) {
		return Batch{}, errors.New("not an SBC OpenLib source")
	}
	event := sourceID[len("sbc-"):]
	now := time.Now().UTC()
	batch := Batch{Items: []articles.Candidate{}, FetchedAt: now}
	seen := map[string]bool{}
	query := url.Values{"verb": {"ListRecords"}, "metadataPrefix": {"oai_dc"}, "from": {since.UTC().Format(time.DateOnly)}}
	for range MaxPages {
		body, err := c.get(ctx, source.FeedURL+"?"+query.Encode())
		if err != nil {
			return Batch{}, err
		}
		page, err := Parse(body, event, since, now)
		if err != nil {
			return Batch{}, err
		}
		batch.Rejected += page.Rejected
		batch.Duplicates += page.Duplicates
		for _, item := range page.Items {
			if seen[item.ExternalID] {
				batch.Duplicates++
				continue
			}
			seen[item.ExternalID] = true
			batch.Items = append(batch.Items, item)
		}
		if page.Token == "" {
			return batch, nil
		}
		query = url.Values{"verb": {"ListRecords"}, "resumptionToken": {page.Token}}
	}
	return Batch{}, errors.New("SBC OpenLib harvest exceeds page bound")
}

func (c *Collector) get(ctx context.Context, target string) ([]byte, error) {
	if delay := time.Until(c.last.Add(2 * time.Second)); delay > 0 {
		timer := time.NewTimer(delay)
		defer timer.Stop()
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-timer.C:
		}
	}
	c.last = time.Now()
	client := http.Client{Timeout: 30 * time.Second}
	if c.client != nil {
		client = *c.client
	}
	client.Timeout = 30 * time.Second
	client.CheckRedirect = func(*http.Request, []*http.Request) error {
		return errors.New("SBC OpenLib redirects are not admitted")
	}
	request, err := http.NewRequestWithContext(ctx, "GET", target, nil)
	if err != nil {
		return nil, errors.New("invalid OAI-PMH request")
	}
	request.Header.Set("User-Agent", "AceleraNews/0.1 (+https://github.com/BryanPinheiro77/acelera-news)")
	request.Header.Set("Accept", "text/xml")
	response, err := client.Do(request)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, errors.New("SBC OpenLib unavailable")
	}
	defer response.Body.Close()
	if response.StatusCode != 200 {
		return nil, errors.New("SBC OpenLib refused the request")
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, MaxPageBytes+1))
	// A response can race a cancellation and arrive empty; the caller asked
	// to stop, so report that rather than parse a truncated page.
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil || len(body) > MaxPageBytes {
		return nil, errors.New("SBC OpenLib page exceeds read bounds")
	}
	return body, nil
}

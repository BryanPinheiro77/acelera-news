package newsletter

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/articles"
)

const (
	RankingVersion   = "newsletter-rank-v1"
	BatchSize        = 8
	MaxResponseBytes = 32 << 10
	MinScore         = 20
)

var (
	ErrAssessment = errors.New("invalid newsletter assessment")
	ErrStale      = errors.New("newsletter candidate pool changed")
)

// Request carries the whole displayed original text for one bounded batch.
// An InputID binds every field and the frozen weekly cutoff, not its truth.
type Request struct {
	Version    string      `json:"version"`
	InputID    string      `json:"input_id"`
	Cutoff     time.Time   `json:"cutoff"`
	Candidates []Candidate `json:"candidates"`
}

// Event is an edition-local model inference, never a trusted relation in the
// public catalog. Null means the event could not be identified conservatively.
type Event struct {
	Subject string `json:"subject"`
	Action  string `json:"action"`
	Object  string `json:"object"`
	Quote   string `json:"quote"`
}

type Assessment struct {
	ID          int64  `json:"id"`
	Impact      int    `json:"impact"`
	Reach       int    `json:"reach"`
	Consequence int    `json:"consequence"`
	Reason      string `json:"reason"`
	Quote       string `json:"quote"`
	Event       *Event `json:"event"`
}

type Response struct {
	Version string       `json:"version"`
	InputID string       `json:"input_id"`
	Items   []Assessment `json:"items"`
}

type Highlight struct {
	Candidate  Candidate  `json:"candidate"`
	Assessment Assessment `json:"assessment"`
	Score      int        `json:"score"`
}

type Selection struct {
	Version    string      `json:"version"`
	PoolID     string      `json:"pool_id"`
	Cutoff     time.Time   `json:"cutoff"`
	Evaluated  int         `json:"evaluated"`
	Highlights []Highlight `json:"highlights"`
}

func validText(s string, max int, required bool) bool {
	return utf8.ValidString(s) && !strings.ContainsRune(s, 0) && utf8.RuneCountInString(s) <= max && (!required || strings.TrimSpace(s) != "")
}

func canonicalPool(items []Candidate, cutoff time.Time) ([]Candidate, error) {
	if cutoff.IsZero() || len(items) > MaxCandidates {
		return nil, ErrInvalid
	}
	result := slices.Clone(items)
	seen := map[int64]bool{}
	for i := range result {
		c := &result[i]
		if c.ID < 1 || c.Version < 1 || c.Hash == ([32]byte{}) || seen[c.ID] || !validText(c.Title, 500, true) || !validText(c.Summary, 1000, true) ||
			!validText(c.SourceID, 128, true) || !validText(c.Language, 64, true) || !validText(c.URL, 4096, true) ||
			c.FirstPublishedAt.Before(cutoff.Add(-Week)) || !c.FirstPublishedAt.Before(cutoff) ||
			(c.SourcePublishedAt != nil && (c.SourcePublishedAt.Before(cutoff.Add(-Week)) || !c.SourcePublishedAt.Before(cutoff))) {
			return nil, ErrInvalid
		}
		seen[c.ID] = true
		u, err := url.Parse(c.URL)
		if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil {
			return nil, ErrInvalid
		}
		if c.Type != articles.ContentNews && c.Type != articles.ContentSecurityAdvisory {
			return nil, ErrInvalid
		}
		classification, err := articles.NormalizeClassification(articles.Classification{Type: c.Type, Topics: c.Topics})
		if err != nil {
			return nil, ErrInvalid
		}
		c.Topics = classification.Topics
		c.FirstPublishedAt = c.FirstPublishedAt.UTC()
		if c.SourcePublishedAt != nil {
			date := c.SourcePublishedAt.UTC()
			c.SourcePublishedAt = &date
		}
	}
	slices.SortFunc(result, func(a, b Candidate) int {
		if a.ID < b.ID {
			return -1
		}
		if a.ID > b.ID {
			return 1
		}
		return 0
	})
	return result, nil
}

func poolID(items []Candidate, cutoff time.Time) string {
	data, _ := json.Marshal(struct {
		Version string
		Cutoff  time.Time
		Items   []Candidate
	}{RankingVersion, cutoff.UTC(), items})
	hash := sha256.Sum256(data)
	return hex.EncodeToString(hash[:])
}

func Requests(items []Candidate, cutoff time.Time) ([]Request, error) {
	items, err := canonicalPool(items, cutoff)
	if err != nil {
		return nil, err
	}
	requests := []Request{}
	for start := 0; start < len(items); start += BatchSize {
		batch := items[start:min(start+BatchSize, len(items))]
		requests = append(requests, Request{RankingVersion, poolID(batch, cutoff), cutoff.UTC(), batch})
	}
	return requests, nil
}

// Validate validates a caller/provider-built request before transport.
func (r Request) Validate() error {
	if len(r.Candidates) < 1 || len(r.Candidates) > BatchSize || r.Version != RankingVersion {
		return ErrInvalid
	}
	items, err := canonicalPool(r.Candidates, r.Cutoff)
	if err != nil || r.InputID != poolID(items, r.Cutoff) {
		return ErrInvalid
	}
	return nil
}

// Decode rejects aliases, duplicate/unknown fields, missing/null required values,
// trailing JSON, oversized bodies, fractional scores and mismatched identities.
// Structural checks do not prove model judgments or inferred events correct.
func Decode(reader io.Reader, request Request) (Response, error) {
	if request.Validate() != nil {
		return Response{}, ErrInvalid
	}
	if reader == nil {
		return Response{}, ErrAssessment
	}
	body, err := io.ReadAll(io.LimitReader(reader, MaxResponseBytes+1))
	if err != nil || len(body) > MaxResponseBytes || !utf8.Valid(body) {
		return Response{}, ErrAssessment
	}
	fields, err := object(body, []string{"version", "input_id", "items"})
	if err != nil {
		return Response{}, err
	}
	var version, id string
	var raw []json.RawMessage
	if json.Unmarshal(fields["version"], &version) != nil || json.Unmarshal(fields["input_id"], &id) != nil ||
		version != request.Version || id != request.InputID || json.Unmarshal(fields["items"], &raw) != nil || len(raw) != len(request.Candidates) {
		return Response{}, ErrAssessment
	}
	result := Response{Version: version, InputID: id, Items: []Assessment{}}
	for _, item := range raw {
		f, err := object(item, []string{"id", "impact", "reach", "consequence", "reason", "quote", "event"})
		if err != nil {
			return Response{}, err
		}
		var a Assessment
		if json.Unmarshal(item, &a) != nil {
			return Response{}, ErrAssessment
		}
		if string(f["event"]) != "null" {
			if _, err := object(f["event"], []string{"subject", "action", "object", "quote"}); err != nil {
				return Response{}, err
			}
		}
		result.Items = append(result.Items, a)
	}
	if validateResponse(result, request) != nil {
		return Response{}, ErrAssessment
	}
	return result, nil
}

func validateResponse(response Response, r Request) error {
	if response.Version != r.Version || response.InputID != r.InputID || len(response.Items) != len(r.Candidates) {
		return ErrAssessment
	}
	byID := map[int64]Candidate{}
	for _, c := range r.Candidates {
		byID[c.ID] = c
	}
	for _, a := range response.Items {
		c, ok := byID[a.ID]
		if !ok {
			return ErrAssessment
		}
		delete(byID, a.ID)
		if a.Impact < 0 || a.Impact > 4 || a.Reach < 0 || a.Reach > 4 || a.Consequence < 0 || a.Consequence > 4 ||
			!validText(a.Reason, 400, true) || !validText(a.Quote, 500, true) || !quoteIn(c, a.Quote) {
			return ErrAssessment
		}
		if e := a.Event; e != nil {
			if !validText(e.Subject, 160, true) || !validText(e.Action, 64, true) || !validText(e.Object, 160, true) || !validText(e.Quote, 500, true) || !quoteIn(c, e.Quote) {
				return ErrAssessment
			}
		}
	}
	return nil
}

func quoteIn(c Candidate, quote string) bool {
	return strings.Contains(c.Title, quote) || strings.Contains(c.Summary, quote)
}
func normalized(s string) string { return strings.ToLower(strings.Join(strings.Fields(s), " ")) }
func eventKey(e Event) string {
	data, _ := json.Marshal([]string{normalized(e.Subject), normalized(e.Action), normalized(e.Object)})
	return string(data)
}

// Select is deterministic Go policy: 5*impact+3*reach+2*consequence, minimum20
// and impact>=2. Importance always precedes variety or recency. One model-inferred
// event and exact displayed text can occupy at most one slot. A URL alone
// cannot identify an event: KEV entries share a catalog URL.
// Topic novelty breaks equal-score ties, followed by recency and stable ID.
func Select(items []Candidate, cutoff time.Time, responses []Response) (Selection, error) {
	items, err := canonicalPool(items, cutoff)
	if err != nil {
		return Selection{}, err
	}
	requests, _ := Requests(items, cutoff)
	if len(responses) != len(requests) {
		return Selection{}, ErrAssessment
	}
	byInput := map[string]Response{}
	for _, response := range responses {
		if _, ok := byInput[response.InputID]; ok {
			return Selection{}, ErrAssessment
		}
		byInput[response.InputID] = response
	}
	var ranked []Highlight
	for _, request := range requests {
		response, ok := byInput[request.InputID]
		if !ok || validateResponse(response, request) != nil {
			return Selection{}, ErrAssessment
		}
		byID := map[int64]Candidate{}
		for _, c := range request.Candidates {
			byID[c.ID] = c
		}
		for _, a := range response.Items {
			score := 5*a.Impact + 3*a.Reach + 2*a.Consequence
			if a.Impact >= 2 && score >= MinScore && a.Event != nil {
				ranked = append(ranked, Highlight{byID[a.ID], a, score})
			}
		}
	}
	selected := Selection{Version: RankingVersion, PoolID: poolID(items, cutoff), Cutoff: cutoff.UTC(), Evaluated: len(items), Highlights: []Highlight{}}
	events, texts := map[string]bool{}, map[string]bool{}
	topics := map[articles.Topic]bool{}
	for len(ranked) > 0 && len(selected.Highlights) < EditionSize {
		slices.SortFunc(ranked, func(a, b Highlight) int {
			if a.Score != b.Score {
				return b.Score - a.Score
			}
			novel := func(c Candidate) int {
				n := 0
				for _, topic := range c.Topics {
					if !topics[topic] {
						n++
					}
				}
				return n
			}
			if n := novel(b.Candidate) - novel(a.Candidate); n != 0 {
				return n
			}
			if n := b.Candidate.FirstPublishedAt.Compare(a.Candidate.FirstPublishedAt); n != 0 {
				return n
			}
			if a.Candidate.ID < b.Candidate.ID {
				return -1
			}
			if a.Candidate.ID > b.Candidate.ID {
				return 1
			}
			return 0
		})
		best := ranked[0]
		ranked = ranked[1:]
		key := eventKey(*best.Assessment.Event)
		text := normalized(best.Candidate.Title) + "\x00" + normalized(best.Candidate.Summary)
		if events[key] || texts[text] {
			continue
		}
		events[key] = true
		texts[text] = true
		for _, topic := range best.Candidate.Topics {
			topics[topic] = true
		}
		selected.Highlights = append(selected.Highlights, best)
	}
	return selected, nil
}

// Assessor is an offline-test or explicitly gated provider boundary. It cannot
// dictate ordering, add stories, change rights or send an edition.
type Assessor interface {
	AssessNewsletter(context.Context, Request) (Response, error)
}

// Rank evaluates every candidate; failure stops without returning a partial
// top-five or silently falling back to newest. No automatic retry is performed.
func Rank(ctx context.Context, items []Candidate, cutoff time.Time, assessor Assessor) (Selection, error) {
	if err := ctx.Err(); err != nil {
		return Selection{}, err
	}
	requests, err := Requests(items, cutoff)
	if err != nil {
		return Selection{}, err
	}
	responses := make([]Response, 0, len(requests))
	if len(requests) > 0 && assessor == nil {
		return Selection{}, ErrInvalid
	}
	for _, request := range requests {
		if err := ctx.Err(); err != nil {
			return Selection{}, err
		}
		response, err := assessor.AssessNewsletter(ctx, request)
		if cause := ctx.Err(); cause != nil {
			return Selection{}, cause
		}
		if err != nil {
			return Selection{}, err
		}
		if validateResponse(response, request) != nil {
			return Selection{}, ErrAssessment
		}
		responses = append(responses, response)
	}
	if err := ctx.Err(); err != nil {
		return Selection{}, err
	}
	selection, err := Select(items, cutoff, responses)
	if cause := ctx.Err(); cause != nil {
		return Selection{}, cause
	}
	return selection, err
}

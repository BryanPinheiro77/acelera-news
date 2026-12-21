package newsletter

import (
	"bytes"
	"context"
	"encoding/json"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// PrepareRanking is read-only: load all eligible stories, assess every batch,
// apply Go ranking, then re-read eligibility and exact input before returning.
// There is no publication write, email send, scheduler or automatic provider retry.
func PrepareRanking(ctx context.Context, pool *pgxpool.Pool, cutoff time.Time, assessor Assessor) (Selection, error) {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	items, err := LoadCandidates(ctx, pool, cutoff)
	if err != nil {
		return Selection{}, err
	}
	selection, err := Rank(ctx, items, cutoff, assessor)
	if err != nil {
		return Selection{}, err
	}
	if err := Revalidate(ctx, pool, selection); err != nil {
		return Selection{}, err
	}
	return selection, nil
}

// Revalidate must also be called by a future delivery boundary immediately
// before sending. A valid preview never grants a durable right to email it.
// Failure invalidates the whole selection; do not patch it with unscored stories.
func Revalidate(ctx context.Context, pool *pgxpool.Pool, selection Selection) error {
	if selection.Version != RankingVersion || selection.Cutoff.IsZero() || len(selection.Highlights) > EditionSize {
		return ErrInvalid
	}
	items, err := LoadCandidates(ctx, pool, selection.Cutoff)
	if err != nil {
		return err
	}
	items, err = canonicalPool(items, selection.Cutoff)
	if err != nil {
		return err
	}
	if poolID(items, selection.Cutoff) != selection.PoolID {
		return ErrStale
	}
	byID := map[int64]Candidate{}
	for _, c := range items {
		byID[c.ID] = c
	}
	events, urls, texts := map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, highlight := range selection.Highlights {
		current, ok := byID[highlight.Candidate.ID]
		if !ok {
			return ErrStale
		}
		delete(byID, highlight.Candidate.ID)
		want, _ := json.Marshal(current)
		got, _ := json.Marshal(highlight.Candidate)
		if !bytes.Equal(want, got) {
			return ErrStale
		}
		requests, err := Requests([]Candidate{current}, selection.Cutoff)
		if err != nil {
			return err
		}
		r := requests[0]
		a := highlight.Assessment
		if validateResponse(Response{Version: r.Version, InputID: r.InputID, Items: []Assessment{a}}, r) != nil || a.Event == nil || a.Impact < 2 || highlight.Score != 5*a.Impact+3*a.Reach+2*a.Consequence || highlight.Score < MinScore {
			return ErrAssessment
		}
		event := eventKey(*a.Event)
		text := normalized(current.Title) + "\x00" + normalized(current.Summary)
		if events[event] || urls[current.URL] || texts[text] {
			return ErrAssessment
		}
		events[event] = true
		urls[current.URL] = true
		texts[text] = true
	}
	return nil
}

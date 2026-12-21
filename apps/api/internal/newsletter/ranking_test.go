package newsletter

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/articles"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/sources"
)

var rankingCutoff = time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)

func candidate(id int64) Candidate {
	return Candidate{ID: id, Version: 1, Hash: [32]byte{1}, Title: fmt.Sprintf("Synthetic project %d release", id), Summary: "A fictional substantive change for a defined community.", SourceID: "infoq", URL: fmt.Sprintf("https://fixture.invalid/%d", id), Language: "en", Type: articles.ContentNews, Topics: []articles.Topic{articles.TopicAI}, FirstPublishedAt: rankingCutoff.Add(-time.Duration(id) * time.Hour)}
}

func assessment(c Candidate, impact, reach, consequence int) Assessment {
	return Assessment{ID: c.ID, Impact: impact, Reach: reach, Consequence: consequence, Reason: "Mudança sintética com consequência definida no texto.", Quote: c.Title, Event: &Event{Subject: fmt.Sprintf("project %d", c.ID), Action: "stable-release", Object: "1.0", Quote: c.Title}}
}

type assessorFunc func(context.Context, Request) (Response, error)

func (f assessorFunc) AssessNewsletter(ctx context.Context, r Request) (Response, error) {
	return f(ctx, r)
}

func syntheticAssessor(scores map[int64]Assessment) Assessor {
	return assessorFunc(func(_ context.Context, r Request) (Response, error) {
		response := Response{Version: r.Version, InputID: r.InputID, Items: []Assessment{}}
		for _, c := range r.Candidates {
			response.Items = append(response.Items, scores[c.ID])
		}
		return response, nil
	})
}

func TestImportanceOutranksRecencyAndDiversity(t *testing.T) {
	var items []Candidate
	scores := map[int64]Assessment{}
	for id := int64(1); id <= 7; id++ {
		c := candidate(id)
		items = append(items, c)
		scores[id] = assessment(c, 3, 2, 2)
	}
	items[6].FirstPublishedAt = rankingCutoff.Add(-Week + time.Second)
	scores[7] = assessment(items[6], 4, 4, 4)
	scores[1] = assessment(items[0], 1, 1, 1)                  // newest is weak
	items[0].Topics = []articles.Topic{articles.TopicSecurity} // novelty cannot rescue it
	selection, err := Rank(context.Background(), items, rankingCutoff, syntheticAssessor(scores))
	if err != nil || len(selection.Highlights) != 5 || selection.Highlights[0].Candidate.ID != 7 {
		t.Fatalf("importance lost: %+v %v", selection, err)
	}
	for _, h := range selection.Highlights {
		if h.Candidate.ID == 1 {
			t.Fatal("newest weak story displaced an important story")
		}
	}
	before, _ := json.Marshal(selection)
	slices.Reverse(items)
	after, err := Rank(context.Background(), items, rankingCutoff, syntheticAssessor(scores))
	data, _ := json.Marshal(after)
	if err != nil || string(before) != string(data) {
		t.Fatal("input order changed the ranking", err)
	}
}

func TestNoRepeatedEventsAndNoWeakFiller(t *testing.T) {
	items := []Candidate{candidate(1), candidate(2), candidate(3), candidate(4), candidate(5), candidate(6)}
	scores := map[int64]Assessment{}
	for _, c := range items {
		scores[c.ID] = assessment(c, 1, 1, 1)
	}
	scores[1] = assessment(items[0], 4, 4, 4)
	second := assessment(items[1], 3, 3, 3)
	second.Event.Subject = "  PROJECT  1  "
	scores[2] = second
	third := assessment(items[2], 3, 3, 3)
	third.Event.Object = "2.0"
	scores[3] = third
	unknown := assessment(items[3], 4, 4, 4)
	unknown.Event = nil
	scores[4] = unknown
	selection, err := Rank(context.Background(), items, rankingCutoff, syntheticAssessor(scores))
	if err != nil || len(selection.Highlights) != 2 || selection.Highlights[0].Candidate.ID != 1 || selection.Highlights[1].Candidate.ID != 3 {
		t.Fatalf("events/filler: %+v %v", selection, err)
	}
}

func TestOnlyEqualScoresUseTopicNoveltyThenRecency(t *testing.T) {
	items := []Candidate{candidate(1), candidate(2), candidate(3)}
	items[2].Topics = []articles.Topic{articles.TopicSecurity}
	scores := map[int64]Assessment{1: assessment(items[0], 4, 4, 4), 2: assessment(items[1], 3, 3, 3), 3: assessment(items[2], 3, 3, 3)}
	selection, err := Rank(context.Background(), items, rankingCutoff, syntheticAssessor(scores))
	if err != nil || selection.Highlights[0].Candidate.ID != 1 || selection.Highlights[1].Candidate.ID != 3 || selection.Highlights[2].Candidate.ID != 2 {
		t.Fatal(selection, err)
	}
}

func TestEveryBatchMustSucceedWithoutFallbackOrRetry(t *testing.T) {
	items := []Candidate{}
	for id := int64(1); id <= BatchSize+1; id++ {
		items = append(items, candidate(id))
	}
	calls := 0
	sentinel := errors.New("synthetic assessment failed")
	a := assessorFunc(func(_ context.Context, r Request) (Response, error) {
		calls++
		if calls == 2 {
			return Response{}, sentinel
		}
		response := Response{Version: r.Version, InputID: r.InputID}
		for _, c := range r.Candidates {
			response.Items = append(response.Items, assessment(c, 4, 4, 4))
		}
		return response, nil
	})
	selection, err := Rank(context.Background(), items, rankingCutoff, a)
	if !errors.Is(err, sentinel) || len(selection.Highlights) != 0 || calls != 2 {
		t.Fatal(selection, err, calls)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err = Rank(ctx, items, rankingCutoff, a)
	if !errors.Is(err, context.Canceled) || calls != 2 {
		t.Fatal("cancellation dispatched", err, calls)
	}
}

func TestIdentityBindsTextDatesVersionsAndEdition(t *testing.T) {
	c := candidate(1)
	requests, _ := Requests([]Candidate{c}, rankingCutoff)
	r := requests[0]
	response := Response{Version: r.Version, InputID: r.InputID, Items: []Assessment{assessment(c, 4, 4, 4)}}
	for name, change := range map[string]func(*Candidate){
		"version":  func(c *Candidate) { c.Version++ },
		"hash":     func(c *Candidate) { c.Hash[1] = 2 },
		"summary":  func(c *Candidate) { c.Summary += " Correction." },
		"language": func(c *Candidate) { c.Language = "es" },
		"date":     func(c *Candidate) { c.FirstPublishedAt = c.FirstPublishedAt.Add(-time.Minute) },
	} {
		t.Run(name, func(t *testing.T) {
			changed := c
			change(&changed)
			if _, err := Select([]Candidate{changed}, rankingCutoff, []Response{response}); !errors.Is(err, ErrAssessment) {
				t.Fatal("reused stale assessment", err)
			}
		})
	}
	if _, err := Select([]Candidate{c}, rankingCutoff.Add(time.Minute), []Response{response}); !errors.Is(err, ErrAssessment) {
		t.Fatal("reused another edition", err)
	}
	if _, err := Requests([]Candidate{c, c}, rankingCutoff); !errors.Is(err, ErrInvalid) {
		t.Fatal("duplicate ID accepted")
	}
}

func TestStrictAssessmentDecoding(t *testing.T) {
	c := candidate(1)
	requests, _ := Requests([]Candidate{c}, rankingCutoff)
	r := requests[0]
	response := Response{Version: r.Version, InputID: r.InputID, Items: []Assessment{assessment(c, 4, 3, 2)}}
	data, _ := json.Marshal(response)
	valid := string(data)
	if _, err := Decode(strings.NewReader(valid), r); err != nil {
		t.Fatal(err)
	}
	for name, bad := range map[string]string{
		"duplicate":          strings.Replace(valid, `"impact":4`, `"impact":0,"impact":4`, 1),
		"alias":              strings.Replace(valid, `"impact":4`, `"Impact":4`, 1),
		"missing":            strings.Replace(valid, `"reach":3,`, "", 1),
		"null":               strings.Replace(valid, `"impact":4`, `"impact":null`, 1),
		"unknown":            strings.Replace(valid, `"impact":4`, `"score":40,"impact":4`, 1),
		"fraction":           strings.Replace(valid, `"impact":4`, `"impact":3.5`, 1),
		"range":              strings.Replace(valid, `"impact":4`, `"impact":5`, 1),
		"injected id":        strings.Replace(valid, `"id":1`, `"id":99`, 1),
		"invented quote":     strings.Replace(valid, `"quote":"`+c.Title+`"`, `"quote":"invented"`, 1),
		"duplicate event":    strings.Replace(valid, `"action":"stable-release"`, `"action":"patch","action":"stable-release"`, 1),
		"wrong event shape":  strings.Replace(valid, `"action":"stable-release"`, `"Action":"stable-release"`, 1),
		"trailing":           valid + "{}",
		"oversized":          strings.Repeat(" ", MaxResponseBytes) + valid,
		"unpaired surrogate": strings.Replace(valid, `"reason":"`, `"reason":"\ud800`, 1),
		"repaired utf8":      string([]byte{255}) + valid,
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := Decode(strings.NewReader(bad), r); !errors.Is(err, ErrAssessment) {
				t.Fatalf("accepted %s: %v", bad, err)
			}
		})
	}
	response.Items[0].Event = nil
	data, _ = json.Marshal(response)
	if _, err := Decode(strings.NewReader(string(data)), r); err != nil {
		t.Fatal("explicit unknown event rejected", err)
	}
}

func TestEmptyEditionDoesNotCallAssessor(t *testing.T) {
	selection, err := Rank(context.Background(), nil, rankingCutoff, nil)
	if err != nil || selection.Evaluated != 0 || selection.Highlights == nil || len(selection.Highlights) != 0 {
		t.Fatal(selection, err)
	}
}

func TestOfflineArtifactIsBoundToEveryRequest(t *testing.T) {
	c := candidate(1)
	requests, _ := Requests([]Candidate{c}, rankingCutoff)
	r := requests[0]
	response := Response{Version: r.Version, InputID: r.InputID, Items: []Assessment{assessment(c, 4, 3, 3)}}
	body, _ := json.Marshal([]Response{response})
	a, err := ReadAssessments(strings.NewReader(string(body)), requests)
	if err != nil {
		t.Fatal(err)
	}
	selection, err := Rank(context.Background(), []Candidate{c}, rankingCutoff, a)
	if err != nil || len(selection.Highlights) != 1 {
		t.Fatal(selection, err)
	}
	for _, bad := range []string{"null", "[]", string(body) + "{}", strings.Replace(string(body), r.InputID, strings.Repeat("0", 64), 1)} {
		if _, err := ReadAssessments(strings.NewReader(bad), requests); !errors.Is(err, ErrAssessment) {
			t.Fatal("invalid artifact accepted", err)
		}
	}
}

func TestUnicodeEscapesPreserveTextInsteadOfRepairingIt(t *testing.T) {
	for _, body := range []string{`{"x":"\ud834\udd1e"}`, `{"x":"�"}`, `{"x":"\\ud800"}`} {
		if !unicodeEscapes([]byte(body)) {
			t.Fatal("valid unicode rejected", body)
		}
	}
	for _, body := range []string{`{"x":"\ud800"}`, `{"x":"\udc00"}`} {
		if unicodeEscapes([]byte(body)) {
			t.Fatal("unpaired surrogate accepted", body)
		}
	}
}

func TestImportanceAndEventDeduplicationSpanAllBatches(t *testing.T) {
	items := []Candidate{}
	for id := int64(1); id <= 17; id++ {
		items = append(items, candidate(id))
	}
	calls := 0
	a := assessorFunc(func(_ context.Context, r Request) (Response, error) {
		calls++
		out := Response{Version: r.Version, InputID: r.InputID}
		for _, c := range r.Candidates {
			score := assessment(c, 1, 1, 1)
			if c.ID == 1 || c.ID == 9 {
				score = assessment(c, 3, 3, 3)
				score.Event.Subject = "shared project"
			}
			if c.ID == 17 {
				score = assessment(c, 4, 4, 4)
			}
			out.Items = append(out.Items, score)
		}
		return out, nil
	})
	selection, err := Rank(context.Background(), items, rankingCutoff, a)
	if err != nil || calls != 3 || selection.Evaluated != 17 || len(selection.Highlights) != 2 || selection.Highlights[0].Candidate.ID != 17 || selection.Highlights[1].Candidate.ID != 1 {
		t.Fatal(selection, err, calls)
	}
}

func TestIdenticalTextCannotUseMultipleSlots(t *testing.T) {
	items := []Candidate{candidate(1), candidate(2)}
	items[1].Title = items[0].Title
	items[1].Summary = items[0].Summary
	scores := map[int64]Assessment{1: assessment(items[0], 4, 4, 4), 2: assessment(items[1], 3, 3, 3)}
	selection, err := Rank(context.Background(), items, rankingCutoff, syntheticAssessor(scores))
	if err != nil || len(selection.Highlights) != 1 || selection.Highlights[0].Candidate.ID != 1 {
		t.Fatal(selection, err)
	}
}

func TestDistinctKEVEventsCanShareTheCatalogURL(t *testing.T) {
	items := []Candidate{candidate(1), candidate(2)}
	scores := map[int64]Assessment{}
	for i := range items {
		c := &items[i]
		c.SourceID = sources.KEVSourceID
		c.URL = sources.KEVWebsiteURL
		c.Type = articles.ContentSecurityAdvisory
		c.Topics = []articles.Topic{articles.TopicSecurity}
		c.Title = fmt.Sprintf("Synthetic CVE-2099-%04d advisory", i+1000)
		a := assessment(*c, 4, 4, 4)
		a.Event = &Event{Subject: "synthetic vendor", Action: "exploited-vulnerability", Object: fmt.Sprintf("CVE-2099-%04d", i+1000), Quote: c.Title}
		scores[c.ID] = a
	}
	selection, err := Rank(context.Background(), items, rankingCutoff, syntheticAssessor(scores))
	if err != nil || len(selection.Highlights) != 2 {
		t.Fatalf("shared catalog URL erased a distinct CVE: %+v %v", selection, err)
	}
}

func TestFinalAssessorCannotReturnSuccessAfterContextEnds(t *testing.T) {
	for _, deadline := range []bool{false, true} {
		name := "canceled"
		if deadline {
			name = "deadline"
		}
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			want := context.Canceled
			if deadline {
				cancel()
				ctx, cancel = context.WithTimeout(context.Background(), 100*time.Millisecond)
				want = context.DeadlineExceeded
			}
			defer cancel()
			calls := 0
			a := assessorFunc(func(_ context.Context, r Request) (Response, error) {
				calls++
				if deadline {
					<-ctx.Done()
				} else {
					cancel()
				}
				return Response{Version: r.Version, InputID: r.InputID, Items: []Assessment{assessment(r.Candidates[0], 4, 4, 4)}}, nil
			})
			selection, err := Rank(ctx, []Candidate{candidate(1)}, rankingCutoff, a)
			if !errors.Is(err, want) || len(selection.Highlights) != 0 || calls != 1 {
				t.Fatalf("ended context returned success/partial results: %+v %v calls=%d", selection, err, calls)
			}
		})
	}
}

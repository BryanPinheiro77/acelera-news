package articlebody

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/providerbudget"
)

type attemptRecord struct {
	article         int64
	language        string
	outcome, reason string
	saved           []string
	sources         []Source
}

type fakeStore struct {
	candidates []Candidate
	attempts   []*attemptRecord
	saveErr    error
	stored     map[string]*Body
	readErr    error
}

func (f *fakeStore) Read(_ context.Context, _ int64, _ int, language string) (*Body, error) {
	return f.stored[language], f.readErr
}

func (f *fakeStore) Candidates(context.Context, int, []string, []string) ([]Candidate, error) {
	return f.candidates, nil
}
func (f *fakeStore) Begin(_ context.Context, c Candidate, language string) (int64, error) {
	f.attempts = append(f.attempts, &attemptRecord{article: c.ArticleID, language: language})
	return int64(len(f.attempts)), nil
}
func (f *fakeStore) Finish(_ context.Context, id int64, outcome, reason string) error {
	a := f.attempts[id-1]
	if a.outcome == "" {
		a.outcome, a.reason = outcome, reason
	}
	return nil
}
func (f *fakeStore) Save(_ context.Context, id int64, _ Candidate, _ string, written Response, sources []Source, _ string) error {
	paragraphs := written.Paragraphs
	if f.saveErr != nil {
		return f.saveErr
	}
	a := f.attempts[id-1]
	a.outcome, a.saved, a.sources = "written", paragraphs, sources
	return nil
}

type fakeReader struct{ pages map[string]string }

func (f fakeReader) Story(_ context.Context, url, _ string) (string, error) { return f.page(url) }
func (f fakeReader) Evidence(_ context.Context, url string) (string, error) {
	return f.page(url)
}
func (f fakeReader) Paper(_ context.Context, url string) (string, error) { return f.page(url) }
func (f fakeReader) page(url string) (string, error) {
	if text, ok := f.pages[url]; ok {
		return text, nil
	}
	return "", errors.New("synthetic fetch failure")
}

type fakeWriter struct {
	requests []Request
	respond  func(Request) (Response, error)
	disabled bool
}

func (f *fakeWriter) WritingEnabled() bool { return !f.disabled }

func (f *fakeWriter) WriteArticle(_ context.Context, r Request) (Response, string, error) {
	f.requests = append(f.requests, r)
	response, err := f.respond(r)
	return response, "synthetic-model", err
}

// story is long enough to count as readable and shares no 12-word run with
// the synthetic bodies below.
func story(seed string) string {
	var b strings.Builder
	for i := 0; b.Len() < 1500; i++ {
		fmt.Fprintf(&b, "%s fact %d. ", seed, i)
	}
	return b.String()
}

func written(r Request) (Response, error) {
	return Response{Paragraphs: []string{r.Language + " one.", r.Language + " two.", r.Language + " three."}}, nil
}

func round(store *fakeStore, reader fakeReader, writer *fakeWriter, usage providerbudget.DayUsage) Round {
	return Round{Store: store, Read: reader, NewWriter: func(string) Writer { return writer },
		Today:   func(context.Context) (providerbudget.DayUsage, error) { return usage, nil },
		Sources: []string{"synthetic"}, Now: time.Now,
		Name: func(id string) (string, bool) { return "Synthetic Outlet", id == "synthetic" }}
}

func candidate(id int64, evidence ...string) Candidate {
	return Candidate{ArticleID: id, ContentVersion: 1, ContentHash: make([]byte, 32), SourceID: "synthetic", Title: "Synthetic",
		Summary: "Synthetic summary.", URL: fmt.Sprintf("https://outlet.invalid/%d", id), Evidence: evidence, Missing: Languages}
}

func TestRoundWritesEveryLanguageFromTheStoryPage(t *testing.T) {
	store := &fakeStore{candidates: []Candidate{candidate(1, "https://registry.invalid/a")}}
	writer := &fakeWriter{respond: written}
	reader := fakeReader{pages: map[string]string{"https://outlet.invalid/1": story("original"), "https://registry.invalid/a": story("other")}}
	result, err := round(store, reader, writer, providerbudget.DayUsage{}).Run(context.Background())
	if err != nil || result.Written != 3 || len(writer.requests) != 3 {
		t.Fatalf("%+v %v", result, err)
	}
	for i, language := range Languages {
		r := writer.requests[i]
		if r.Language != language || len(r.Materials) != 1 || r.Materials[0].Role != RoleOriginal || r.Validate() != nil {
			t.Fatalf("request %d: %+v", i, r)
		}
		if a := store.attempts[i]; a.outcome != "written" || len(a.sources) != 1 || a.sources[0].URL != "https://outlet.invalid/1" {
			t.Fatalf("attempt %d: %+v", i, a)
		}
	}
}

func TestRoundFallsBackToConfirmedPagesWhenTheStoryIsBlocked(t *testing.T) {
	c := candidate(2, "https://registry.invalid/a", "https://registry.invalid/blocked", "https://registry.invalid/b")
	store := &fakeStore{candidates: []Candidate{c}}
	writer := &fakeWriter{respond: written}
	reader := fakeReader{pages: map[string]string{
		"https://outlet.invalid/2":   "Subscribe to read.", // A paywall teaser.
		"https://registry.invalid/a": story("first"), "https://registry.invalid/b": story("second"),
	}}
	result, err := round(store, reader, writer, providerbudget.DayUsage{}).Run(context.Background())
	if err != nil || result.Written != 3 {
		t.Fatalf("%+v %v", result, err)
	}
	m := writer.requests[0].Materials
	if len(m) != 2 || m[0].Role != RoleCorroborating || m[0].URL != "https://registry.invalid/a" || m[1].URL != "https://registry.invalid/b" {
		t.Fatalf("materials: %+v", m)
	}
	if s := store.attempts[0].sources; len(s) != 2 || s[0].Role != RoleCorroborating {
		t.Fatalf("sources: %+v", s)
	}
}

func TestRoundRecordsUnreadableStoriesWithoutCalling(t *testing.T) {
	store := &fakeStore{candidates: []Candidate{candidate(3)}}
	writer := &fakeWriter{respond: written}
	result, err := round(store, fakeReader{}, writer, providerbudget.DayUsage{}).Run(context.Background())
	if err != nil || result.Unwritable != 1 || len(writer.requests) != 0 || len(store.attempts) != 3 {
		t.Fatalf("%+v %v", result, err)
	}
	for _, a := range store.attempts {
		if a.outcome != "unavailable" || a.reason != "no_readable_material" {
			t.Fatalf("%+v", a)
		}
	}
}

func TestRoundStopsAfterInsufficientMaterial(t *testing.T) {
	store := &fakeStore{candidates: []Candidate{candidate(4)}}
	writer := &fakeWriter{respond: func(Request) (Response, error) { return Response{Insufficient: true}, nil }}
	reader := fakeReader{pages: map[string]string{"https://outlet.invalid/4": story("teaser")}}
	result, err := round(store, reader, writer, providerbudget.DayUsage{}).Run(context.Background())
	if err != nil || len(writer.requests) != 1 || result.Unwritable != 1 || len(store.attempts) != 3 {
		t.Fatalf("%+v %v requests=%d", result, err, len(writer.requests))
	}
	for _, a := range store.attempts {
		if a.outcome != "insufficient" {
			t.Fatalf("%+v", a)
		}
	}
}

func TestRoundRejectsCopiedBodies(t *testing.T) {
	page := story("original")
	store := &fakeStore{candidates: []Candidate{candidate(5)}}
	writer := &fakeWriter{respond: func(Request) (Response, error) {
		return Response{Paragraphs: []string{page[:400], "two.", "three."}}, nil
	}}
	reader := fakeReader{pages: map[string]string{"https://outlet.invalid/5": page}}
	result, err := round(store, reader, writer, providerbudget.DayUsage{}).Run(context.Background())
	// Each language is asked once more, naming the copied passage, and still copies.
	if err != nil || result.Written != 0 || result.Rewritten != 3 || len(writer.requests) != 6 || len(store.attempts) != 3 {
		t.Fatalf("%+v %v requests=%d", result, err, len(writer.requests))
	}
	for i, r := range writer.requests {
		if (i%2 == 1) != (r.Avoid != "") || r.Validate() != nil {
			t.Fatalf("request %d avoid=%q", i, r.Avoid)
		}
	}
	for _, a := range store.attempts {
		if a.outcome != "failed" || a.reason != "copied_text" || a.saved != nil {
			t.Fatalf("%+v", a)
		}
	}
}

// Issue #175: a rewrite that no longer copies is saved in the same attempt.
func TestRoundRewritesACopiedBodyOnce(t *testing.T) {
	page := story("original")
	store := &fakeStore{candidates: []Candidate{candidate(9)}}
	writer := &fakeWriter{respond: func(r Request) (Response, error) {
		if r.Avoid == "" {
			return Response{Paragraphs: []string{page[:400], "two.", "three."}}, nil
		}
		return written(r)
	}}
	reader := fakeReader{pages: map[string]string{"https://outlet.invalid/9": page}}
	result, err := round(store, reader, writer, providerbudget.DayUsage{}).Run(context.Background())
	if err != nil || result.Written != 3 || result.Rewritten != 3 || len(writer.requests) != 6 || len(store.attempts) != 3 {
		t.Fatalf("%+v %v", result, err)
	}
	if avoid := writer.requests[1].Avoid; !strings.HasPrefix(avoid, "original fact 0 original fact 1") || len(strings.Fields(avoid)) != copyRun {
		t.Fatalf("avoid %q", avoid)
	}
	for _, a := range store.attempts {
		if a.outcome != "written" {
			t.Fatalf("%+v", a)
		}
	}
}

func TestRoundStopsOnBudgetRefusalAndYieldsToPaidPriorities(t *testing.T) {
	store := &fakeStore{candidates: []Candidate{candidate(6), candidate(7)}}
	writer := &fakeWriter{respond: func(Request) (Response, error) {
		return Response{}, fmt.Errorf("synthetic: %w", providerbudget.ErrDayLimit)
	}}
	reader := fakeReader{pages: map[string]string{"https://outlet.invalid/6": story("a"), "https://outlet.invalid/7": story("b")}}
	result, err := round(store, reader, writer, providerbudget.DayUsage{}).Run(context.Background())
	if err != nil || !result.Stopped || len(writer.requests) != 1 || store.attempts[0].outcome != "failed" {
		t.Fatalf("%+v %v requests=%d", result, err, len(writer.requests))
	}

	for _, usage := range []providerbudget.DayUsage{{Attempts: YieldAttempts}, {USDNanos: YieldUSDNanos}} {
		store := &fakeStore{candidates: []Candidate{candidate(8)}}
		writer := &fakeWriter{respond: written}
		result, err := round(store, reader, writer, usage).Run(context.Background())
		if err != nil || !result.Yielded || len(writer.requests) != 0 || len(store.attempts) != 0 {
			t.Fatalf("%+v: %+v %v", usage, result, err)
		}
	}
}

func TestRoundDiscardsABodyForAChangedStory(t *testing.T) {
	store := &fakeStore{candidates: []Candidate{candidate(9)}, saveErr: ErrConflict}
	writer := &fakeWriter{respond: written}
	reader := fakeReader{pages: map[string]string{"https://outlet.invalid/9": story("a")}}
	result, err := round(store, reader, writer, providerbudget.DayUsage{}).Run(context.Background())
	if err != nil || result.Written != 0 || len(writer.requests) != 1 || store.attempts[0].reason != "article_changed" {
		t.Fatalf("%+v %v", result, err)
	}
}

func TestFitBytesKeepsRuneBoundaries(t *testing.T) {
	if got := fitBytes("aé", 2); got != "a" {
		t.Fatalf("%q", got)
	}
	if got := fitBytes("abc", 5); got != "abc" {
		t.Fatalf("%q", got)
	}
}

func TestRoundDefersBudgetRefusalsBeforeSending(t *testing.T) {
	store := &fakeStore{candidates: []Candidate{candidate(10), candidate(11)}}
	writer := &fakeWriter{respond: func(Request) (Response, error) {
		return Response{}, errors.Join(ErrNotSent, providerbudget.ErrBusy)
	}}
	reader := fakeReader{pages: map[string]string{"https://outlet.invalid/10": story("a"), "https://outlet.invalid/11": story("b")}}
	result, err := round(store, reader, writer, providerbudget.DayUsage{}).Run(context.Background())
	if err != nil || !result.Stopped || len(writer.requests) != 1 || len(store.attempts) != 1 {
		t.Fatalf("%+v %v", result, err)
	}
	if a := store.attempts[0]; a.outcome != "deferred" || a.reason != "budget_refused" {
		t.Fatalf("%+v", a)
	}
}

// An exhausted balance or rejected key is refused by the provider without a
// charge: the round stops and the story keeps its tries (issue #224).
func TestRoundDefersProviderAccountRefusals(t *testing.T) {
	store := &fakeStore{candidates: []Candidate{candidate(10), candidate(11)}}
	writer := &fakeWriter{respond: func(Request) (Response, error) {
		return Response{}, fmt.Errorf("synthetic balance: %w", providerbudget.ErrAccount)
	}}
	reader := fakeReader{pages: map[string]string{"https://outlet.invalid/10": story("a"), "https://outlet.invalid/11": story("b")}}
	result, err := round(store, reader, writer, providerbudget.DayUsage{}).Run(context.Background())
	if err != nil || !result.Stopped || len(writer.requests) != 1 || len(store.attempts) != 1 {
		t.Fatalf("%+v %v", result, err)
	}
	if a := store.attempts[0]; a.outcome != "deferred" || a.reason != "account_refused" {
		t.Fatalf("%+v", a)
	}
}

// A closed provider gate (an expired price review) records nothing, so the
// stories stay eligible once prices are reviewed again.
func TestRoundRecordsNothingWhileTheProviderGateIsClosed(t *testing.T) {
	store := &fakeStore{candidates: []Candidate{candidate(12)}}
	writer := &fakeWriter{respond: written, disabled: true}
	reader := fakeReader{pages: map[string]string{"https://outlet.invalid/12": story("a")}}
	result, err := round(store, reader, writer, providerbudget.DayUsage{}).Run(context.Background())
	if err != nil || !result.Stopped || len(writer.requests) != 0 || len(store.attempts) != 0 {
		t.Fatalf("%+v %v", result, err)
	}
	// If the gate closes mid-round, the refusal is deferred, not a try.
	writer = &fakeWriter{respond: func(Request) (Response, error) {
		return Response{}, errors.Join(ErrNotSent, errors.New("synthetic disabled"))
	}}
	result, err = round(store, reader, writer, providerbudget.DayUsage{}).Run(context.Background())
	if err != nil || !result.Stopped || len(store.attempts) != 1 || store.attempts[0].outcome != "deferred" {
		t.Fatalf("%+v %v %+v", result, err, store.attempts)
	}
}

// ADR 0058: the story's own language is written last, translated from a body
// in another language, so the model never rewrites the page in its language.
func TestRoundTranslatesTheOwnLanguageFromAnotherBody(t *testing.T) {
	c := candidate(20)
	c.Language = "en"
	store := &fakeStore{candidates: []Candidate{c}}
	writer := &fakeWriter{respond: written}
	reader := fakeReader{pages: map[string]string{"https://outlet.invalid/20": story("original")}}
	result, err := round(store, reader, writer, providerbudget.DayUsage{}).Run(context.Background())
	if err != nil || result.Written != 3 || len(writer.requests) != 3 {
		t.Fatalf("%+v %v", result, err)
	}
	if writer.requests[0].Language != "pt-BR" || writer.requests[1].Language != "es" || writer.requests[2].Language != "en" {
		t.Fatalf("order: %s %s %s", writer.requests[0].Language, writer.requests[1].Language, writer.requests[2].Language)
	}
	own := writer.requests[2]
	if len(own.Materials) != 1 || own.Materials[0].Role != RoleRetelling || own.Materials[0].Text != "pt-BR one.\n\npt-BR two.\n\npt-BR three." || own.Validate() != nil {
		t.Fatalf("own-language request: %+v", own.Materials)
	}
	if a := store.attempts[2]; a.language != "en" || a.outcome != "written" || len(a.sources) != 1 || a.sources[0].URL != "https://outlet.invalid/20" {
		t.Fatalf("own-language attempt: %+v", a)
	}
}

func TestRoundTranslatesFromAStoredBodyAndKeepsItsCredits(t *testing.T) {
	c := candidate(21)
	c.Language, c.Missing = "pt-BR", []string{"pt-BR"}
	credits := []Source{{URL: "https://outlet.invalid/21", Role: RoleOriginal}}
	store := &fakeStore{candidates: []Candidate{c}, stored: map[string]*Body{"es": {Paragraphs: []string{"uno.", "dos.", "tres."}, Sources: credits}}}
	writer := &fakeWriter{respond: written}
	reader := fakeReader{pages: map[string]string{"https://outlet.invalid/21": story("original")}}
	if _, err := round(store, reader, writer, providerbudget.DayUsage{}).Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if m := writer.requests[0].Materials; len(m) != 1 || m[0].Role != RoleRetelling || m[0].Text != "uno.\n\ndos.\n\ntres." {
		t.Fatalf("materials: %+v", m)
	}
	if a := store.attempts[0]; a.outcome != "written" || len(a.sources) != 1 || a.sources[0] != credits[0] {
		t.Fatalf("attempt: %+v", a)
	}
}

func TestRoundUsesThePageWhenNoOtherBodyExistsAndStillGuardsCopies(t *testing.T) {
	c := candidate(22)
	c.Language, c.Missing = "en", []string{"en"}
	page := story("original")
	store := &fakeStore{candidates: []Candidate{c}}
	writer := &fakeWriter{respond: func(Request) (Response, error) {
		// A copied run of the page fails the guard whatever the input was.
		return Response{Paragraphs: []string{page[:200], "two.", "three."}}, nil
	}}
	reader := fakeReader{pages: map[string]string{"https://outlet.invalid/22": page}}
	if _, err := round(store, reader, writer, providerbudget.DayUsage{}).Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if m := writer.requests[0].Materials; len(m) != 1 || m[0].Role != RoleOriginal {
		t.Fatalf("materials: %+v", m)
	}
	if a := store.attempts[0]; a.outcome != "failed" || a.reason != "copied_text" {
		t.Fatalf("attempt: %+v", a)
	}
}

// The copy guard reads only the current pages, so a stored body written from
// pages not read now is not translated: the page is used instead.
func TestRoundSkipsAStoredBodyCreditedToPagesNotReadNow(t *testing.T) {
	c := candidate(23)
	c.Language, c.Missing = "en", []string{"en"}
	store := &fakeStore{candidates: []Candidate{c}, stored: map[string]*Body{"pt-BR": {Paragraphs: []string{"um.", "dois.", "três."},
		Sources: []Source{{URL: "https://registry.invalid/gone", Role: RoleCorroborating}}}}}
	writer := &fakeWriter{respond: written}
	reader := fakeReader{pages: map[string]string{"https://outlet.invalid/23": story("original")}}
	if _, err := round(store, reader, writer, providerbudget.DayUsage{}).Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if m := writer.requests[0].Materials; len(m) != 1 || m[0].Role != RoleOriginal {
		t.Fatalf("materials: %+v", m)
	}
}

// Insufficient pages stop the other page-written languages, but the own
// language translated from a stored body is different material and is tried.
func TestInsufficientPagesStillAllowAStoredRetelling(t *testing.T) {
	c := candidate(24)
	c.Language, c.Missing = "en", []string{"es", "en"}
	store := &fakeStore{candidates: []Candidate{c}, stored: map[string]*Body{"pt-BR": {Paragraphs: []string{"um.", "dois.", "três."},
		Sources: []Source{{URL: "https://outlet.invalid/24", Role: RoleOriginal}}}}}
	writer := &fakeWriter{respond: func(r Request) (Response, error) {
		if r.Materials[0].Role != RoleRetelling {
			return Response{Insufficient: true}, nil
		}
		return written(r)
	}}
	reader := fakeReader{pages: map[string]string{"https://outlet.invalid/24": story("original")}}
	result, err := round(store, reader, writer, providerbudget.DayUsage{}).Run(context.Background())
	if err != nil || result.Written != 1 || result.Unwritable != 1 || len(writer.requests) != 2 {
		t.Fatalf("%+v %v", result, err)
	}
	if store.attempts[0].outcome != "insufficient" || store.attempts[1].language != "en" || store.attempts[1].outcome != "written" {
		t.Fatalf("attempts: %+v %+v", store.attempts[0], store.attempts[1])
	}
}

// Two page-written languages share the insufficient answer without a call.
func TestInsufficientPagesMarkTheOtherPageLanguages(t *testing.T) {
	c := candidate(25)
	store := &fakeStore{candidates: []Candidate{c}}
	writer := &fakeWriter{respond: func(Request) (Response, error) { return Response{Insufficient: true}, nil }}
	reader := fakeReader{pages: map[string]string{"https://outlet.invalid/25": story("original")}}
	result, err := round(store, reader, writer, providerbudget.DayUsage{}).Run(context.Background())
	if err != nil || len(writer.requests) != 1 || result.Unwritable != 1 || len(store.attempts) != 3 {
		t.Fatalf("%+v %v requests=%d attempts=%d", result, err, len(writer.requests), len(store.attempts))
	}
	for _, a := range store.attempts {
		if a.outcome != "insufficient" {
			t.Fatalf("attempt: %+v", a)
		}
	}
}

// A failed body read waits for a later round instead of rewriting the page.
func TestAFailedBodyReadDefersTheOwnLanguage(t *testing.T) {
	c := candidate(26)
	c.Language, c.Missing = "en", []string{"en"}
	store := &fakeStore{candidates: []Candidate{c}, readErr: errors.New("synthetic read failure")}
	writer := &fakeWriter{respond: written}
	reader := fakeReader{pages: map[string]string{"https://outlet.invalid/26": story("original")}}
	if _, err := round(store, reader, writer, providerbudget.DayUsage{}).Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(writer.requests) != 0 || len(store.attempts) != 0 {
		t.Fatalf("requests=%d attempts=%d", len(writer.requests), len(store.attempts))
	}
}

// An insufficient retelling still counts the story as unwritable.
func TestAnInsufficientRetellingCountsAsUnwritable(t *testing.T) {
	c := candidate(27)
	c.Language, c.Missing = "en", []string{"en"}
	store := &fakeStore{candidates: []Candidate{c}, stored: map[string]*Body{"pt-BR": {Paragraphs: []string{"um.", "dois.", "três."},
		Sources: []Source{{URL: "https://outlet.invalid/27", Role: RoleOriginal}}}}}
	writer := &fakeWriter{respond: func(Request) (Response, error) { return Response{Insufficient: true}, nil }}
	reader := fakeReader{pages: map[string]string{"https://outlet.invalid/27": story("original")}}
	result, err := round(store, reader, writer, providerbudget.DayUsage{}).Run(context.Background())
	if err != nil || result.Unwritable != 1 || store.attempts[0].outcome != "insufficient" {
		t.Fatalf("%+v %v", result, err)
	}
}

// explained answers explanation requests in four parts; a retelling keeps them.
func explained(r Request) (Response, error) {
	if r.Version != ExplainerVersion {
		return written(r)
	}
	return Response{Paragraphs: []string{r.Language + " what.", r.Language + " details.", r.Language + " impact.", r.Language + " closing."},
		Sections: []int{1, 2, 3, 4}}, nil
}

func paperCandidate(id int64, kind string, metadata string) Candidate {
	c := candidate(id)
	c.SourceID, c.Kind, c.Metadata, c.Language = "primary", kind, []byte(metadata), "en"
	return c
}

func explainerRound(store *fakeStore, reader fakeReader, writer *fakeWriter) Round {
	r := round(store, reader, writer, providerbudget.DayUsage{})
	r.Sources, r.Primary = []string{"synthetic", "primary"}, []string{"primary"}
	r.Name = func(id string) (string, bool) { return "Synthetic Primary", true }
	r.PeerReviewed = func(string) bool { return false }
	return r
}

func TestRoundExplainsAPaperFromItsRecordAndHTML(t *testing.T) {
	c := paperCandidate(10, KindPaper, `{"id":"2612.19105","version":2,"abstract":"Synthetic abstract about a benchmark.","authors":["A. Author"]}`)
	store := &fakeStore{candidates: []Candidate{c}}
	writer := &fakeWriter{respond: explained}
	html := "https://arxiv.org/html/2612.19105v2"
	reader := fakeReader{pages: map[string]string{html: story("section")}}
	result, err := explainerRound(store, reader, writer).Run(context.Background())
	if err != nil || result.Written != 3 || len(writer.requests) != 3 {
		t.Fatalf("%+v %v", result, err)
	}
	// English is the paper's own language: written last, from another explanation.
	for i, r := range writer.requests[:2] {
		if r.Validate() != nil || r.Version != ExplainerVersion || r.Kind != KindPaper || r.Review != ReviewUnknown || r.Summary != "" ||
			len(r.Materials) != 2 || r.Materials[0].Role != RoleRecord || !strings.Contains(r.Materials[0].Text, "Abstract: Synthetic abstract") ||
			r.Materials[1].Role != RolePaper || r.Materials[1].URL != html {
			t.Fatalf("request %d: %+v", i, r)
		}
	}
	own := writer.requests[2]
	if own.Language != "en" || len(own.Materials) != 1 || own.Materials[0].Role != RoleRetelling ||
		!strings.HasPrefix(own.Materials[0].Text, "[what] pt-BR what.") || own.Validate() != nil {
		t.Fatalf("own-language request: %+v", own)
	}
	if a := store.attempts[0]; a.outcome != "written" || len(a.sources) != 2 || a.sources[0].Role != RoleRecord || a.sources[1].URL != html {
		t.Fatalf("credits: %+v", a)
	}
}

func TestRoundExplainsFromTheRecordAloneWhenThePaperIsUnreadable(t *testing.T) {
	c := paperCandidate(11, KindPaper, `{"id":"2612.19106","version":1,"abstract":"Synthetic abstract."}`)
	store := &fakeStore{candidates: []Candidate{c}}
	writer := &fakeWriter{respond: explained}
	if _, err := explainerRound(store, fakeReader{}, writer).Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if r := writer.requests[0]; len(r.Materials) != 1 || r.Materials[0].Role != RoleRecord || r.Validate() != nil {
		t.Fatalf("%+v", r)
	}
}

// An arXiv paper without an HTML page is read from its PDF (ADR 0065).
func TestRoundReadsAnArxivPDFWhenThereIsNoHTML(t *testing.T) {
	c := paperCandidate(14, KindPaper, `{"id":"2611.13217","version":3,"abstract":"Synthetic abstract."}`)
	store := &fakeStore{candidates: []Candidate{c}}
	writer := &fakeWriter{respond: explained}
	pdf := "https://arxiv.org/pdf/2611.13217v3"
	if _, err := explainerRound(store, fakeReader{pages: map[string]string{pdf: story("pdf")}}, writer).Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if r := writer.requests[0]; len(r.Materials) != 2 || r.Materials[1].Role != RolePaper || r.Materials[1].URL != pdf || r.Validate() != nil {
		t.Fatalf("%+v", r)
	}
}

// An SBC paper is read from its article page's PDF and marked peer reviewed.
func TestRoundReadsAnSBCPaper(t *testing.T) {
	c := paperCandidate(15, KindPaper, ``)
	c.URL, c.Summary = "https://sol.sbc.org.br/index.php/sbseg/article/view/44300", "Synthetic SBC abstract."
	store := &fakeStore{candidates: []Candidate{c}}
	writer := &fakeWriter{respond: explained}
	r := explainerRound(store, fakeReader{pages: map[string]string{c.URL: story("sbc")}}, writer)
	r.PeerReviewed = func(string) bool { return true }
	if _, err := r.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if req := writer.requests[0]; req.Review != ReviewPeerReviewed || len(req.Materials) != 2 || req.Materials[1].URL != c.URL || req.Validate() != nil {
		t.Fatalf("%+v", req)
	}
}

func TestRoundExplainsAnAdvisoryFromItsCatalogEntry(t *testing.T) {
	c := paperCandidate(12, KindAdvisory, `{"cveID":"CVE-2026-0001","vendorProject":"Synthetic vendor","product":"Synthetic product",`+
		`"shortDescription":"Synthetic flaw.","requiredAction":"Apply updates.","dueDate":"2027-01-04","knownRansomwareCampaignUse":"Unknown"}`)
	store := &fakeStore{candidates: []Candidate{c}}
	writer := &fakeWriter{respond: explained}
	if _, err := explainerRound(store, fakeReader{}, writer).Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	r := writer.requests[0]
	if r.Kind != KindAdvisory || r.Review != "" || len(r.Materials) != 1 || r.Validate() != nil ||
		!strings.Contains(r.Materials[0].Text, "Due date for US federal agencies: 2027-01-04") {
		t.Fatalf("%+v", r)
	}
}

func TestRoundRecordsAnAdvisoryWithoutAUsableRecord(t *testing.T) {
	store := &fakeStore{candidates: []Candidate{paperCandidate(13, KindAdvisory, `{"cveID":"CVE-2026-0002"}`)}}
	writer := &fakeWriter{respond: explained}
	if _, err := explainerRound(store, fakeReader{}, writer).Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(writer.requests) != 0 || len(store.attempts) != 3 || store.attempts[0].outcome != "unavailable" || store.attempts[0].reason != "no_record" {
		t.Fatalf("%+v %+v", writer.requests, store.attempts)
	}
}

// PR Reviewer (#175): a rewrite refused before sending still counts, because
// the first call was sent, and it stops the round like any budget refusal.
// A provider account refusal during the rewrite counts the same way (#224).
func TestRoundCountsAnAttemptWhoseRewriteWasRefused(t *testing.T) {
	for _, refusal := range []error{ErrNotSent, providerbudget.ErrAccount} {
		t.Run(refusal.Error(), func(t *testing.T) { rewriteRefused(t, refusal) })
	}
}

func rewriteRefused(t *testing.T, refusal error) {
	page := story("original")
	store := &fakeStore{candidates: []Candidate{candidate(30), candidate(31)}}
	writer := &fakeWriter{respond: func(r Request) (Response, error) {
		if r.Avoid != "" {
			return Response{}, fmt.Errorf("synthetic: %w", refusal)
		}
		return Response{Paragraphs: []string{page[:400], "two.", "three."}}, nil
	}}
	reader := fakeReader{pages: map[string]string{"https://outlet.invalid/30": page, "https://outlet.invalid/31": page}}
	result, err := round(store, reader, writer, providerbudget.DayUsage{}).Run(context.Background())
	if err != nil || !result.Stopped || len(writer.requests) != 2 || len(store.attempts) != 1 {
		t.Fatalf("%+v %v requests=%d attempts=%d", result, err, len(writer.requests), len(store.attempts))
	}
	if a := store.attempts[0]; a.outcome != "failed" || a.reason != "rewrite_refused" {
		t.Fatalf("%+v", a)
	}
}

// A copied run of long words is cut to the request bound before the rewrite.
func TestRoundBoundsTheAvoidedPassage(t *testing.T) {
	word := strings.Repeat("a", 41)
	var long strings.Builder
	for i := 0; i < 40; i++ {
		fmt.Fprintf(&long, "%s%d ", word, i)
	}
	page := long.String()
	store := &fakeStore{candidates: []Candidate{candidate(32)}}
	writer := &fakeWriter{respond: func(r Request) (Response, error) {
		if r.Avoid == "" {
			return Response{Paragraphs: []string{page[:1400], "two.", "three."}}, nil
		}
		return written(r)
	}}
	reader := fakeReader{pages: map[string]string{"https://outlet.invalid/32": page}}
	result, err := round(store, reader, writer, providerbudget.DayUsage{}).Run(context.Background())
	if err != nil || result.Written != 3 {
		t.Fatalf("%+v %v", result, err)
	}
	if r := writer.requests[1]; r.Avoid == "" || len([]rune(r.Avoid)) > maxAvoidRunes || r.Validate() != nil {
		t.Fatalf("avoid of %d runes, valid=%v", len([]rune(r.Avoid)), r.Validate())
	}
}

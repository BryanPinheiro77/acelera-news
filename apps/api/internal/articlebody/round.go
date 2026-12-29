package articlebody

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/providerbudget"
)

const (
	// PerRound bounds stories per five-minute round; each story needs up to
	// one provider call per language. Raised from 1 by Bryan on 2026-12-23.
	// Three one-story samples took 8 to 16 seconds, so three stories are
	// projected, not guaranteed, to finish in the 90 seconds before checking:
	// nothing bounds a round's duration, and an overrun only delays checking.
	PerRound = 3
	// Bodies are optional and yield to checking and translation: a round is
	// skipped once the day has used this share of its attempts or dollars.
	YieldAttempts = providerbudget.PerDay * 6 / 10
	YieldUSDNanos = providerbudget.DayUSDNanos * 6 / 10
	// maxCorroborating bounds fallback pages per story.
	maxCorroborating = 3
)

// Reader fetches readable page text. Errors only mean the page is unusable.
type Reader interface {
	Story(ctx context.Context, url, title string) (string, error)
	Evidence(ctx context.Context, url string) (string, error)
	// Paper returns the readable text of a paper's HTML page or PDF.
	Paper(ctx context.Context, url string) (string, error)
}

// Writer is the budgeted provider call. It returns the model that answered.
// WritingEnabled is false while the provider gate is closed, for example
// after the price review expires; the round then records nothing.
type Writer interface {
	WriteArticle(ctx context.Context, request Request) (Response, string, error)
	WritingEnabled() bool
}

type Round struct {
	Store interface {
		Candidates(context.Context, int, []string, []string) ([]Candidate, error)
		Begin(context.Context, Candidate, string) (int64, error)
		Finish(context.Context, int64, string, string) error
		Save(context.Context, int64, Candidate, string, Response, []Source, string) error
		Read(context.Context, int64, int, string) (*Body, error)
	}
	Read      Reader
	NewWriter func(runID string) Writer
	Today     func(context.Context) (providerbudget.DayUsage, error)
	// Sources lists the sources whose stories get written text; those also
	// in Primary get explanations (ADR 0064). Name names a source for the
	// request; PeerReviewed tells whether its papers passed peer review.
	Sources      []string
	Primary      []string
	Name         func(sourceID string) (string, bool)
	PeerReviewed func(sourceID string) bool
	Now          func() time.Time
}

type Result struct {
	Yielded, Stopped                         bool
	Selected, Written, Unwritable, Rewritten int
}

// budgetRefusal ends the round: later calls would meet the same limit.
func budgetRefusal(err error) bool {
	for _, limit := range []error{providerbudget.ErrBusy, providerbudget.ErrRunLimit, providerbudget.ErrDayLimit,
		providerbudget.ErrDollars, providerbudget.ErrHalted, providerbudget.ErrPricing, providerbudget.ErrUnavailable} {
		if errors.Is(err, limit) {
			return true
		}
	}
	return false
}

func (r Round) Run(ctx context.Context) (Result, error) {
	var result Result
	usage, err := r.Today(ctx)
	if err != nil {
		return result, err
	}
	if usage.Attempts >= YieldAttempts || usage.USDNanos >= YieldUSDNanos {
		result.Yielded = true
		return result, nil
	}
	candidates, err := r.Store.Candidates(ctx, PerRound, r.Sources, r.Primary)
	if err != nil {
		return result, err
	}
	result.Selected = len(candidates)
	if len(candidates) == 0 {
		return result, nil
	}
	writer := r.NewWriter(fmt.Sprintf("body-%s-%s", r.Now().UTC().Format("2006010215"), strings.ToLower(rand.Text()[:10])))
	if !writer.WritingEnabled() {
		result.Stopped = true
		return result, nil
	}
	for _, c := range candidates {
		if err := ctx.Err(); err != nil {
			return result, err
		}
		stop, err := r.story(ctx, writer, c, &result)
		if err != nil {
			return result, err
		}
		if stop {
			result.Stopped = true
			return result, nil
		}
	}
	return result, nil
}

// story writes every missing language for one candidate. It returns stop when
// the provider budget refuses further calls.
func (r Round) story(ctx context.Context, writer Writer, c Candidate, result *Result) (bool, error) {
	name, ok := r.Name(c.SourceID)
	if !ok {
		return false, nil
	}
	explainer := c.Kind == KindPaper || c.Kind == KindAdvisory
	var materials []Material
	var exp explanation
	reason := "no_readable_material"
	if explainer {
		exp = explain(c, r.PeerReviewed != nil && r.PeerReviewed(c.SourceID))
		materials, reason = r.explanationMaterials(ctx, c, exp), "no_record"
	} else {
		materials = r.materials(ctx, c)
	}
	if len(materials) == 0 {
		result.Unwritable++
		for _, language := range c.Missing {
			if err := r.record(ctx, c, language, "unavailable", reason); err != nil {
				return false, err
			}
		}
		return false, nil
	}
	sources := make([]Source, len(materials))
	for i, m := range materials {
		sources[i] = Source{URL: m.URL, Role: m.Role}
	}
	// Rewriting a page in its own language keeps tripping the copy guard, so
	// the story's own language comes last and is translated from a body
	// already written in another language when one exists.
	own := locale(c.Language)
	c.Missing = ownLast(c.Missing, own)
	var other *Response
	pageInsufficient, counted := false, false
	for _, language := range c.Missing {
		input, credit := materials, sources
		if language == own {
			retelling, from, err := r.retelling(ctx, c, own, other, sources, explainer)
			if err != nil {
				// A failed read is not a missing body: wait rather than pay
				// for the page rewrite this path exists to avoid.
				continue
			}
			if retelling != "" {
				input, credit = []Material{{Role: RoleRetelling, URL: c.URL, Text: retelling}}, from
			}
		}
		retold := input[0].Role == RoleRetelling
		if pageInsufficient && !retold {
			// The model already found these pages insufficient this round.
			if err := r.record(ctx, c, language, "insufficient", ""); err != nil {
				return false, err
			}
			continue
		}
		attempt, err := r.Store.Begin(ctx, c, language)
		if err != nil {
			return false, err
		}
		request := Request{Version: PromptVersion, Language: language, Title: c.Title, Summary: c.Summary, SourceName: name, Materials: input}
		if explainer {
			// The record carries the abstract or catalog entry.
			request.Version, request.Kind, request.Review, request.Summary = ExplainerVersion, c.Kind, exp.review, ""
		}
		response, model, err := writer.WriteArticle(ctx, request)
		rewriting := false
		if err == nil && !response.Insufficient {
			if passage := CopiedPassage(response.Paragraphs, materials); passage != "" {
				// One rewrite in the same attempt, naming the copied passage
				// (issue #175); a second copy fails as copied_text.
				request.Avoid, rewriting = fitRunes(passage, maxAvoidRunes), true
				response, model, err = writer.WriteArticle(ctx, request)
				result.Rewritten++
			}
		}
		switch {
		case err != nil && ctx.Err() != nil:
			_ = r.Store.Finish(ctx, attempt, "failed", "canceled")
			return false, ctx.Err()
		case rewriting && (errors.Is(err, ErrNotSent) || errors.Is(err, providerbudget.ErrAccount)):
			// The first call was sent and charged, so this attempt counts
			// toward MaxAttempts even though the rewrite was refused.
			if finishErr := r.Store.Finish(ctx, attempt, "failed", "rewrite_refused"); finishErr != nil {
				return false, finishErr
			}
			return true, nil
		case errors.Is(err, ErrNotSent):
			// Nothing reached the provider: retry later without using an attempt.
			if finishErr := r.Store.Finish(ctx, attempt, "deferred", "budget_refused"); finishErr != nil {
				return false, finishErr
			}
			return true, nil
		case errors.Is(err, providerbudget.ErrAccount):
			// The provider refused the account (exhausted balance, rejected
			// key) without charging: the story is not at fault (issue #224).
			if finishErr := r.Store.Finish(ctx, attempt, "deferred", "account_refused"); finishErr != nil {
				return false, finishErr
			}
			return true, nil
		case err != nil:
			if finishErr := r.Store.Finish(ctx, attempt, "failed", "provider_failure"); finishErr != nil {
				return false, finishErr
			}
			if budgetRefusal(err) {
				return true, nil
			}
			continue
		case response.Insufficient:
			// Later languages written from the same pages would get the same
			// answer; a retelling is different material and is still tried.
			if err := r.Store.Finish(ctx, attempt, "insufficient", ""); err != nil {
				return false, err
			}
			if !counted {
				counted = true
				result.Unwritable++
			}
			if !retold {
				pageInsufficient = true
			}
			continue
		case Copied(response.Paragraphs, materials):
			if err := r.Store.Finish(ctx, attempt, "failed", "copied_text"); err != nil {
				return false, err
			}
			continue
		}
		err = r.Store.Save(ctx, attempt, c, language, response, credit, model)
		if errors.Is(err, ErrConflict) {
			return false, r.Store.Finish(ctx, attempt, "failed", "article_changed")
		}
		if err != nil {
			_ = r.Store.Finish(ctx, attempt, "failed", "storage_failure")
			return false, err
		}
		result.Written++
		if language != own && other == nil {
			other = &response
		}
	}
	return false, nil
}

// retelling is a body in another language: one written this round from the
// current pages, else a stored one whose credited pages are all among the
// pages read now, so the copy guard covers everything it was written from.
// Empty means none qualifies and the pages are used instead.
func (r Round) retelling(ctx context.Context, c Candidate, own string, written *Response, current []Source, explainer bool) (string, []Source, error) {
	credits := current
	if written == nil {
		for _, language := range Languages {
			if language == own {
				continue
			}
			body, err := r.Store.Read(ctx, c.ArticleID, c.ContentVersion, language)
			if err != nil {
				return "", nil, err
			}
			if body != nil && len(body.Paragraphs) > 0 && (len(body.Sections) > 0) == explainer && covered(body.Sources, current) {
				written, credits = &Response{Paragraphs: body.Paragraphs, Sections: body.Sections}, body.Sources
				break
			}
		}
	}
	if written == nil {
		return "", nil, nil
	}
	text := strings.Join(written.Paragraphs, "\n\n")
	if explainer {
		// An explanation keeps its parts, so its translation keeps them too.
		text = partsText(written.Paragraphs, written.Sections)
	}
	if text == "" || len(text) > MaxMaterialBytes {
		return "", nil, nil
	}
	return text, credits, nil
}

// covered reports whether every credited page is among the pages read now.
func covered(credits, current []Source) bool {
	read := make(map[string]bool, len(current))
	for _, source := range current {
		read[source.URL] = true
	}
	for _, credit := range credits {
		if !read[credit.URL] {
			return false
		}
	}
	return len(credits) > 0
}

// locale maps a story language to the body locale written in it.
func locale(language string) string {
	switch lower := strings.ToLower(language); {
	case strings.HasPrefix(lower, "pt"):
		return "pt-BR"
	case lower == "en" || strings.HasPrefix(lower, "en-"):
		return "en"
	case lower == "es" || strings.HasPrefix(lower, "es-"):
		return "es"
	}
	return ""
}

// ownLast returns languages with own moved to the end.
func ownLast(languages []string, own string) []string {
	out := make([]string, 0, len(languages))
	found := false
	for _, language := range languages {
		if language == own {
			found = true
			continue
		}
		out = append(out, language)
	}
	if found {
		out = append(out, own)
	}
	return out
}

func (r Round) record(ctx context.Context, c Candidate, language, outcome, reason string) error {
	attempt, err := r.Store.Begin(ctx, c, language)
	if err != nil {
		return err
	}
	return r.Store.Finish(ctx, attempt, outcome, reason)
}

// materials prefers the story page. When it is unreadable (a paywall, a block
// or a teaser) the pages the check confirmed stand in, within the byte bound.
func (r Round) materials(ctx context.Context, c Candidate) []Material {
	if text, err := r.Read.Story(ctx, c.URL, c.Title); err == nil && utf8.RuneCountInString(text) >= minMaterialRunes {
		return []Material{{Role: RoleOriginal, URL: c.URL, Text: fitBytes(text, MaxMaterialBytes)}}
	}
	var out []Material
	budget := MaxMaterialBytes
	for _, url := range c.Evidence {
		if len(out) == maxCorroborating || budget < 2*minMaterialRunes {
			break
		}
		text, err := r.Read.Evidence(ctx, url)
		if err != nil || utf8.RuneCountInString(text) < minMaterialRunes {
			continue
		}
		text = fitBytes(text, min(budget, MaxMaterialBytes/maxCorroborating))
		budget -= len(text)
		out = append(out, Material{Role: RoleCorroborating, URL: url, Text: text})
	}
	return out
}

// explanationMaterials is the record and, when one of the paper's URLs
// reads, the paper's own text within the remaining byte bound. An unreadable
// paper leaves the record alone: the explanation then says it rests on the
// abstract.
func (r Round) explanationMaterials(ctx context.Context, c Candidate, exp explanation) []Material {
	if exp.record == "" {
		return nil
	}
	out := []Material{{Role: RoleRecord, URL: c.URL, Text: exp.record}}
	for _, url := range exp.paperURLs {
		if text, err := r.Read.Paper(ctx, url); err == nil && utf8.RuneCountInString(text) >= minMaterialRunes {
			return append(out, Material{Role: RolePaper, URL: url, Text: fitBytes(text, MaxMaterialBytes-len(exp.record))})
		}
		if ctx.Err() != nil {
			break
		}
	}
	return out
}

// maxAvoidRunes keeps a rewrite request within Request.Validate's bound.
const maxAvoidRunes = 1000

// fitRunes truncates text to at most limit runes.
func fitRunes(text string, limit int) string {
	if utf8.RuneCountInString(text) <= limit {
		return text
	}
	return string([]rune(text)[:limit])
}

// minMaterialRunes mirrors evidenceretrieval.MinMaterialRunes.
const minMaterialRunes = 1200

// fitBytes truncates text to at most limit bytes on a rune boundary.
func fitBytes(text string, limit int) string {
	if len(text) <= limit {
		return text
	}
	cut := limit
	for cut > 0 && !utf8.RuneStart(text[cut]) {
		cut--
	}
	return text[:cut]
}

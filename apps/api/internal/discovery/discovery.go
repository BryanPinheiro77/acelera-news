// Package discovery runs bounded candidate discovery without admitting sources,
// fetching documents or writing articles. Its first caller is an offline test.
package discovery

import (
	"context"
	"errors"
	"net"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	languagetag "golang.org/x/text/language"
)

const ResultsPerQuery = 5
const PlanVersion = "general-discovery-v1"

func Queries() []string {
	return []string{
		"inteligência artificial pesquisa", "artificial intelligence research",
		"segurança cibernética software", "cybersecurity software",
		"tecnologia empresas Brasil", "Brazil technology companies",
	}
}

// Result is untrusted search metadata. PublishedAt is a provider assertion,
// never the time of discovery or evidence that an event happened.
type Result struct {
	URL, Title, Snippet, Language string
	PublishedAt                   *time.Time
}

// Searcher is the external boundary, supplied only by local fixtures for now.
// A future live adapter must enforce the shared persistent provider budget.
type Searcher interface {
	Search(context.Context, string, int) ([]Result, error)
}

type Observation struct {
	QueryIndex, Position int
	Result               Result
}

type Candidate struct {
	URL          string
	Observations []Observation
}

type Report struct {
	PlanVersion                                                     string
	StartedAt                                                       time.Time
	QueriesAttempted, QueriesCompleted, ResultsSeen, InvalidResults int
	Candidates                                                      []Candidate
}

var ErrInvalidResults = errors.New("discovery result limit exceeded")

// Run stops on the first collaborator error and returns the partial report.
// It does not retry, expand queries, fetch candidates, or authorize publication.
func Run(ctx context.Context, searcher Searcher) (Report, error) {
	report := Report{PlanVersion: PlanVersion, StartedAt: time.Now().UTC()}
	if searcher == nil {
		return report, errors.New("missing discovery searcher")
	}
	seen := make(map[string]int)
	for qi, query := range Queries() {
		if err := ctx.Err(); err != nil {
			return report, err
		}
		report.QueriesAttempted++
		results, err := searcher.Search(ctx, query, ResultsPerQuery)
		if err != nil {
			return report, err
		}
		if err := ctx.Err(); err != nil {
			return report, err
		}
		if len(results) > ResultsPerQuery {
			return report, ErrInvalidResults
		}
		report.QueriesCompleted++
		for ri, result := range results {
			report.ResultsSeen++
			canonical, ok := candidateURL(result.URL)
			if !ok || !bounded(result.Title, 500, true) || !bounded(result.Snippet, 2000, false) || !bounded(result.Language, 35, false) {
				report.InvalidResults++
				continue
			}
			index, exists := seen[canonical]
			if !exists {
				index = len(report.Candidates)
				seen[canonical] = index
				report.Candidates = append(report.Candidates, Candidate{URL: canonical})
			}
			// Copy supplied pointers so a later fixture mutation cannot alter history.
			if result.PublishedAt != nil {
				published := *result.PublishedAt
				result.PublishedAt = &published
			}
			report.Candidates[index].Observations = append(report.Candidates[index].Observations, Observation{QueryIndex: qi, Position: ri + 1, Result: result})
		}
	}
	return report, nil
}

// Metrics retains integer denominators. Empty and unannotated samples are not
// perfect scores, and a missing RSS baseline is not a known empty catalog.
type Metrics struct {
	Unique, Annotated, Relevant, WithDate, WithLanguage int
	BaselineKnown                                       bool
	Novel                                               int
}

// Evaluate uses explicitly supplied relevance labels, never a search score.
// Metadata coverage means present and consistent, not independently verified.
// Old dates remain old; dates after the evaluation instant count as unknown.
func Evaluate(report Report, relevance map[string]bool, rssURLs []string, at time.Time) (Metrics, error) {
	m := Metrics{Unique: len(report.Candidates), BaselineKnown: rssURLs != nil}
	baseline := make(map[string]bool)
	for _, raw := range rssURLs {
		canonical, ok := candidateURL(raw)
		if !ok {
			return Metrics{}, errors.New("invalid RSS baseline URL")
		}
		baseline[canonical] = true
	}
	for _, candidate := range report.Candidates {
		if relevant, known := relevance[candidate.URL]; known {
			m.Annotated++
			if relevant {
				m.Relevant++
			}
		}
		if m.BaselineKnown && !baseline[candidate.URL] {
			m.Novel++
		}
		var date *time.Time
		var language string
		dateConflict, languageConflict := false, false
		for _, observation := range candidate.Observations {
			result := observation.Result
			if result.PublishedAt != nil && !result.PublishedAt.IsZero() {
				if result.PublishedAt.After(at) || date != nil && !date.Equal(*result.PublishedAt) {
					dateConflict = true
				}
				date = result.PublishedAt
			}
			if result.Language != "" {
				if language != "" && language != result.Language {
					languageConflict = true
				}
				language = result.Language
			}
		}
		if date != nil && !dateConflict {
			m.WithDate++
		}
		if language != "" && !languageConflict {
			tag, err := languagetag.Parse(language)
			base, _, _ := tag.Raw()
			if err == nil && base.String() != "und" {
				m.WithLanguage++
			}
		}
	}
	return m, nil
}

func bounded(value string, limit int, required bool) bool {
	return utf8.ValidString(value) && utf8.RuneCountInString(value) <= limit && (!required || strings.TrimSpace(value) != "")
}

// Syntax/deduplication only. This is not an SSRF or source admission check.
func candidateURL(raw string) (string, bool) {
	if len(raw) > 4096 || !utf8.ValidString(raw) || strings.TrimSpace(raw) != raw {
		return "", false
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || strings.Contains(u.Host, ":") || u.Opaque != "" {
		return "", false
	}
	host := strings.ToLower(u.Hostname())
	if !strings.Contains(host, ".") || strings.HasSuffix(host, ".") || net.ParseIP(host) != nil || strings.HasSuffix(host, ".localhost") || strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".internal") {
		return "", false
	}
	for _, char := range host {
		if !(char >= 'a' && char <= 'z' || char >= '0' && char <= '9' || char == '-' || char == '.') {
			return "", false
		}
	}
	u.Host = host
	u.Fragment, u.RawFragment = "", ""
	return u.String(), true
}

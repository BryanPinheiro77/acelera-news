package evidenceretrieval

import (
	"context"
	"errors"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/sources"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/trustedevidence"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/verification"
	"golang.org/x/net/html"
)

// Bounds from the evidence excerpt policy: at most three excerpts of 600 code
// points per document and 1,800 per document overall.
const (
	maxWebQueries      = 2
	maxWebResults      = 5
	maxWebFetches      = 6
	maxPassages        = 3
	passageRunes       = 596 // Three passages plus separators stay within 1,800.
	maxWebExcerptRunes = 1800
	passageLead        = 200
)

var ErrNoEvidence = errors.New("no admitted evidence found")

// SearchResult is a provider search hit. Only its URL and snippet are used, and
// neither is trusted: Go classifies the URL and fetches the page itself.
type SearchResult struct {
	URL     string
	Snippet string
}

// WebDocument is admitted evidence for one verification run. Tier, Domain and
// Subject come from the trusted registry; Text is a bounded excerpt of the page
// Go fetched, bound to Snapshot.
type WebDocument struct {
	ID       string
	Tier     string
	Domain   string
	Subject  string
	Snapshot Snapshot
	Text     string
}

// WebRetriever finds evidence with a provider search and validates it in Go.
// Search is a managed (budgeted) call; fetching is direct and unbilled.
type WebRetriever struct {
	Search  func(ctx context.Context, query string, count int) ([]SearchResult, error)
	fetcher directFetcher
}

func NewWebRetriever(search func(context.Context, string, int) ([]SearchResult, error)) WebRetriever {
	return WebRetriever{Search: search, fetcher: newDirectFetcher(10*time.Second, 2<<20,
		func(target sources.EvidenceTarget) bool { return target.Project == WebProject })}
}

// WebExcerptAllowed is the rights rule for registry documents (ADR 0035/0036):
// a bounded excerpt of an admitted page.
func WebExcerptAllowed(target sources.EvidenceTarget, excerpt string) bool {
	return target.Project == WebProject && target.RegistryVersion == trustedevidence.RegistryVersion &&
		utf8.RuneCountInString(excerpt) <= maxWebExcerptRunes
}

// Retrieve searches for the displayed title and summary, keeps only results in
// the trusted registry, fetches each page directly and selects excerpts around
// the claims' subjects, version numbers, CVE identifiers and the search snippet.
func (r WebRetriever) Retrieve(ctx context.Context, policy Policy, title, summary string, claims []verification.Claim) ([]WebDocument, error) {
	if r.Search == nil {
		return nil, ErrPolicy
	}
	type candidate struct {
		url, snippet string
		class        trustedevidence.Classification
	}
	var candidates []candidate
	seen := map[string]bool{}
	for _, query := range searchQueries(title, summary) {
		results, err := r.Search(ctx, query, maxWebResults)
		if err != nil {
			return nil, err
		}
		for _, result := range results {
			canonical, err := canonicalWebURL(result.URL)
			if err != nil || seen[canonical] {
				continue
			}
			class, ok := trustedevidence.Lookup(canonical)
			if !ok {
				continue
			}
			seen[canonical] = true
			candidates = append(candidates, candidate{canonical, result.Snippet, class})
		}
	}
	terms := passageTerms(title, summary, claims)
	var documents []WebDocument
	for _, c := range candidates {
		if len(documents) == verification.MaxEvidenceDocuments || len(documents) == maxWebFetches {
			break
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		doc, err := r.fetcher.fetch(ctx, WebProject, c.url)
		if err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			continue // One unreachable page does not fail the run.
		}
		text := pageText(doc.mediaType, doc.body)
		excerpt := selectPassages(text, append([]string{strings.Join(strings.Fields(c.snippet), " ")}, terms...))
		if excerpt == "" {
			continue
		}
		policy.Now = time.Now().UTC()
		snapshot, err := Capture(policy, WebProject, doc.observation, excerpt)
		if err != nil {
			continue
		}
		subject := ""
		if c.class.Tier == verification.TierPrimary {
			subject = c.class.Subject
			for _, claim := range claims {
				if claim.Subject != "" && verification.SameSubject(c.class.SubjectFor(claim.Subject), claim.Subject) {
					subject = c.class.SubjectFor(claim.Subject)
					break
				}
			}
		}
		documents = append(documents, WebDocument{ID: "web-" + strconv.Itoa(len(documents)+1), Tier: c.class.Tier,
			Domain: c.class.Domain, Subject: subject, Snapshot: snapshot, Text: excerpt})
	}
	if len(documents) == 0 {
		return nil, ErrNoEvidence
	}
	return documents, nil
}

// searchQueries uses the displayed text itself, so no extra model call is
// needed to plan the search. Queries are bounded to the provider's 128 runes.
func searchQueries(title, summary string) []string {
	var queries []string
	for _, text := range []string{title, firstSentence(summary)} {
		text = strings.Join(strings.Fields(text), " ")
		if text == "" {
			continue
		}
		if utf8.RuneCountInString(text) > 128 {
			text = string([]rune(text)[:128])
		}
		queries = append(queries, text)
		if len(queries) == maxWebQueries {
			break
		}
	}
	return queries
}

func firstSentence(text string) string {
	if i := strings.IndexAny(text, ".!?"); i > 0 {
		return text[:i+1]
	}
	return text
}

var (
	versionPattern = regexp.MustCompile(`\b\d+(?:\.\d+)+\b`)
	cvePattern     = regexp.MustCompile(`(?i)\bCVE-\d{4}-\d{4,}\b`)
)

func passageTerms(title, summary string, claims []verification.Claim) []string {
	text := title + " " + summary
	var terms []string
	for _, claim := range claims {
		if claim.Subject != "" {
			terms = append(terms, claim.Subject)
		}
	}
	terms = append(terms, cvePattern.FindAllString(text, -1)...)
	terms = append(terms, versionPattern.FindAllString(text, -1)...)
	return terms
}

var skippedElements = map[string]bool{"script": true, "style": true, "noscript": true, "nav": true, "header": true,
	"footer": true, "aside": true, "form": true, "svg": true, "template": true, "iframe": true}

// pageText returns visible prose with whitespace collapsed. Markup, scripts and
// navigation chrome never reach the excerpt or the model.
func pageText(mediaType, body string) string {
	if mediaType != "text/html" {
		return strings.Join(strings.Fields(body), " ")
	}
	tokenizer := html.NewTokenizer(strings.NewReader(body))
	var b strings.Builder
	skip := 0
	for {
		switch tokenizer.Next() {
		case html.ErrorToken:
			return strings.Join(strings.Fields(b.String()), " ")
		case html.StartTagToken:
			name, _ := tokenizer.TagName()
			if skippedElements[string(name)] {
				skip++
			}
		case html.EndTagToken:
			name, _ := tokenizer.TagName()
			if skippedElements[string(name)] && skip > 0 {
				skip--
			}
		case html.TextToken:
			if skip == 0 {
				b.Write(tokenizer.Text())
				b.WriteByte(' ')
			}
		}
	}
}

// selectPassages returns up to three 600-rune windows around the first match of
// each term, in priority order, joined by an ellipsis. It returns "" when no
// term occurs, so an unrelated page never becomes evidence.
func selectPassages(text string, terms []string) string {
	runes := []rune(text)
	type window struct{ start, end int }
	var windows []window
	for _, term := range terms {
		if len(windows) == maxPassages {
			break
		}
		if utf8.RuneCountInString(strings.TrimSpace(term)) < 2 {
			continue
		}
		loc := regexp.MustCompile(`(?i)` + regexp.QuoteMeta(term)).FindStringIndex(text)
		if loc == nil {
			continue
		}
		at := utf8.RuneCountInString(text[:loc[0]])
		start := max(0, at-passageLead)
		end := min(len(runes), start+passageRunes)
		overlaps := false
		for _, w := range windows {
			if start < w.end && w.start < end {
				overlaps = true
				break
			}
		}
		if !overlaps {
			windows = append(windows, window{start, end})
		}
	}
	sort.Slice(windows, func(i, j int) bool { return windows[i].start < windows[j].start })
	parts := make([]string, 0, len(windows))
	for _, w := range windows {
		parts = append(parts, strings.TrimSpace(string(runes[w.start:w.end])))
	}
	return strings.Join(parts, " … ")
}

package evidenceretrieval

import (
	"context"
	"errors"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/sources"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/trustedevidence"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/verification"
	"golang.org/x/net/html"
)

// Bounds from the evidence excerpt policy: at most three excerpts of 600 code
// points per document and 1,800 per document overall.
const (
	maxWebQueries      = 3
	maxWebResults      = 5
	maxWebFetches      = 6
	maxPassages        = 3
	passageRunes       = 596 // Three passages plus separators stay within 1,800.
	maxWebExcerptRunes = 1800
	passageStride      = 150
	maxSnippetRunes    = 300
	minSnippetRunes    = 20
	// Observations are backdated by this tolerance because the publication
	// decision revalidates them against the database clock, which may lag the
	// application clock. Backdating only shortens validity.
	clockSkewTolerance = 5 * time.Second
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
	story   directFetcher
}

func NewWebRetriever(search func(context.Context, string, int) ([]SearchResult, error)) WebRetriever {
	return WebRetriever{Search: search,
		fetcher: newDirectFetcher(10*time.Second, 2<<20, func(target sources.EvidenceTarget) bool { return target.Project == WebProject }),
		story:   newDirectFetcher(10*time.Second, 2<<20, func(target sources.EvidenceTarget) bool { return target.Project == StoryProject })}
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
// originalURL is the candidate article's own link: its domain never counts as
// evidence, because a story cannot confirm itself.
func (r WebRetriever) Retrieve(ctx context.Context, policy Policy, title, summary, originalURL string, claims []verification.Claim) ([]WebDocument, error) {
	// The publisher's own domains, including those its story pages redirect
	// to, never confirm the story.
	own := publisherDomains(originalURL)
	if r.Search == nil {
		return nil, ErrPolicy
	}
	type candidate struct {
		url, snippet string
		class        trustedevidence.Classification
	}
	var candidates []candidate
	seen := map[string]bool{}
	// A story usually links the official sources it reports on. Those links
	// are the strongest candidates; the article text itself is never evidence.
	for _, link := range r.storyLinks(ctx, originalURL, title) {
		canonical, err := canonicalWebURL(link)
		if err != nil || seen[strings.TrimSuffix(canonical, "/")] {
			continue
		}
		class, ok := trustedevidence.Lookup(canonical)
		if !ok || own[class.Domain] {
			continue
		}
		seen[strings.TrimSuffix(canonical, "/")] = true
		candidates = append(candidates, candidate{canonical, "", class})
	}
	linked := len(candidates)
	for _, query := range searchQueries(title, summary, claims) {
		results, err := r.Search(ctx, query, maxWebResults)
		if err != nil {
			return nil, err
		}
		for _, result := range results {
			canonical, err := canonicalWebURL(result.URL)
			if err != nil || seen[strings.TrimSuffix(canonical, "/")] {
				continue
			}
			class, ok := trustedevidence.Lookup(canonical)
			if !ok || own[class.Domain] {
				continue
			}
			seen[strings.TrimSuffix(canonical, "/")] = true
			candidates = append(candidates, candidate{canonical, result.Snippet, class})
		}
	}
	anchors, _ := passageTerms(title, summary, claims)
	words := keywords(title, summary)
	// Prefer article pages whose address names the story; drop tag, author,
	// category and section listings, which only carry teasers.
	scored := candidates[:0]
	scores := map[string]int{}
	keptLinks := 0
	for i, c := range candidates {
		score, listing := articleScore(c.url, words)
		if listing {
			continue
		}
		if i < linked {
			keptLinks++
		}
		scores[c.url] = score
		scored = append(scored, c)
	}
	candidates, linked = scored, keptLinks
	// Linked sources keep their lead; search results follow, best slugs first.
	rest := candidates[linked:]
	sort.SliceStable(rest, func(i, j int) bool { return scores[rest[i].url] > scores[rest[j].url] })
	var documents []WebDocument
	// maxWebFetches bounds fetch attempts, so unreachable pages and pages
	// without a usable passage spend it too.
	for attempts, c := range candidates {
		if len(documents) == verification.MaxEvidenceDocuments || attempts == maxWebFetches {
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
		excerpt := selectPassages(text, append(snippetTerm(c.snippet), anchors...), words)
		if excerpt == "" {
			continue
		}
		observation := doc.observation
		policy.Now = observation.ObservedAt
		observation.ObservedAt = observation.ObservedAt.Add(-clockSkewTolerance)
		snapshot, err := Capture(policy, WebProject, observation, excerpt)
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

const maxStoryLinks = 200

// storyLinks returns absolute HTTPS links cited by the candidate article. A
// failure only means no linked candidates; search still runs.
func (r WebRetriever) storyLinks(ctx context.Context, originalURL, title string) []string {
	if originalURL == "" {
		return nil
	}
	doc, err := fetchStory(ctx, r.story, originalURL, title)
	if err != nil || doc.mediaType != "text/html" {
		return nil
	}
	base, err := url.Parse(doc.observation.FinalURL)
	if err != nil {
		return nil
	}
	tokenizer := html.NewTokenizer(strings.NewReader(doc.body))
	var links []string
	for len(links) < maxStoryLinks {
		token := tokenizer.Next()
		if token == html.ErrorToken {
			break
		}
		if token != html.StartTagToken && token != html.SelfClosingTagToken {
			continue
		}
		name, hasAttributes := tokenizer.TagName()
		if string(name) != "a" || !hasAttributes {
			continue
		}
		for {
			key, value, more := tokenizer.TagAttr()
			if string(key) == "href" {
				if ref, err := base.Parse(strings.TrimSpace(string(value))); err == nil && ref.Scheme == "https" {
					links = append(links, ref.String())
				}
			}
			if !more {
				break
			}
		}
	}
	return links
}

var listingSegments = map[string]bool{"tag": true, "tags": true, "author": true, "authors": true, "category": true,
	"categories": true, "page": true, "topics": true, "topic": true, "archive": true, "archives": true, "search": true}

// articleScore counts story keywords in a URL path and reports listing pages:
// paths with a listing segment, or short section paths that name nothing
// from the story (for example /blogs/networking-and-content-delivery/).
func articleScore(raw string, words []string) (score int, listing bool) {
	u, err := url.Parse(raw)
	if err != nil {
		return 0, true
	}
	path := strings.ToLower(u.Path)
	var segments []string
	for _, segment := range strings.Split(path, "/") {
		if segment == "" {
			continue
		}
		if listingSegments[segment] {
			return 0, true
		}
		segments = append(segments, segment)
	}
	for _, word := range words {
		if strings.Contains(path, word) {
			score++
		}
	}
	if len(segments) > 0 && len(segments[0]) <= 5 && strings.Count(segments[0], "-") <= 1 && len(segments[0]) >= 2 && len(segments) > 1 {
		segments = segments[1:] // Ignore a locale prefix such as cn or pt-br.
	}
	return score, score == 0 && len(segments) <= 2 && strings.HasSuffix(path, "/")
}

// searchQueries uses the displayed text itself, so no extra model call is
// needed to plan the search. When a claim names a subject with an official
// site in the registry, the first query is restricted to that site: general
// web search otherwise favors mirrors and syndicated copies. Queries are
// bounded to the provider's 128 runes.
func searchQueries(title, summary string, claims []verification.Claim) []string {
	var queries []string
	add := func(text string) {
		text = strings.Join(strings.Fields(text), " ")
		if text == "" || len(queries) == maxWebQueries {
			return
		}
		if utf8.RuneCountInString(text) > 128 {
			text = string([]rune(text)[:128])
		}
		queries = append(queries, text)
	}
	for _, claim := range claims {
		if site, ok := trustedevidence.SiteFor(claim.Subject); claim.Subject != "" && ok {
			add("site:" + site + " " + title)
			break
		}
	}
	add(title)
	add(firstSentence(summary))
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

// passageTerms returns anchors (claim subjects and CVE identifiers), one of
// which must occur for a page to count, and version numbers, which only add
// passages to a page that already matched an anchor.
func passageTerms(title, summary string, claims []verification.Claim) (anchors, versions []string) {
	text := title + " " + summary
	for _, claim := range claims {
		if claim.Subject != "" {
			anchors = append(anchors, claim.Subject)
		}
	}
	anchors = append(anchors, cvePattern.FindAllString(text, -1)...)
	return anchors, versionPattern.FindAllString(text, -1)
}

// snippetTerm uses a provider snippet as an anchor only when it is long enough
// to be specific; it is truncated so an oversized snippet cannot cost much.
func snippetTerm(snippet string) []string {
	snippet = strings.Join(strings.Fields(snippet), " ")
	if utf8.RuneCountInString(snippet) < minSnippetRunes {
		return nil
	}
	if utf8.RuneCountInString(snippet) > maxSnippetRunes {
		snippet = string([]rune(snippet)[:maxSnippetRunes])
	}
	return []string{snippet}
}

var voidElements = map[string]bool{"area": true, "base": true, "br": true, "col": true, "embed": true, "hr": true,
	"img": true, "input": true, "link": true, "meta": true, "source": true, "track": true, "wbr": true}

var skippedElements = map[string]bool{"script": true, "style": true, "noscript": true, "nav": true, "header": true,
	"footer": true, "aside": true, "form": true, "svg": true, "template": true, "iframe": true, "title": true,
	"noembed": true, "noframes": true, "xmp": true, "head": true, "select": true, "button": true}

// pageText returns prose a reader would see, with whitespace collapsed.
// Markup, scripts, navigation chrome and elements hidden by attribute or
// inline style never reach the excerpt or the model.
func pageText(mediaType, body string) string {
	if mediaType != "text/html" {
		return strings.Join(strings.Fields(body), " ")
	}
	tokenizer := html.NewTokenizer(strings.NewReader(body))
	var b strings.Builder
	var hidden []string // Open elements whose content is skipped.
	for {
		switch tokenizer.Next() {
		case html.ErrorToken:
			return strings.Join(strings.Fields(b.String()), " ")
		case html.StartTagToken:
			name, hasAttributes := tokenizer.TagName()
			tag := string(name)
			if tag == "plaintext" {
				return strings.Join(strings.Fields(b.String()), " ")
			}
			// Void elements have no end tag and no content; hiding one must not
			// hide the rest of the page.
			if !voidElements[tag] && (skippedElements[tag] || (hasAttributes && hiddenByAttributes(tokenizer))) {
				hidden = append(hidden, tag)
			}
		case html.EndTagToken:
			name, _ := tokenizer.TagName()
			for i := len(hidden) - 1; i >= 0; i-- {
				if hidden[i] == string(name) {
					hidden = hidden[:i]
					break
				}
			}
		case html.TextToken:
			if len(hidden) == 0 {
				b.Write(tokenizer.Text())
				b.WriteByte(' ')
			}
		}
	}
}

func hiddenByAttributes(tokenizer *html.Tokenizer) bool {
	for {
		key, value, more := tokenizer.TagAttr()
		k, v := strings.ToLower(string(key)), strings.ToLower(strings.Join(strings.Fields(string(value)), ""))
		if k == "hidden" || (k == "aria-hidden" && v == "true") ||
			(k == "style" && (strings.Contains(v, "display:none") || strings.Contains(v, "visibility:hidden"))) {
			return true
		}
		if !more {
			return false
		}
	}
}

// selectPassages returns up to three passages of passageRunes, joined by an
// ellipsis. A page counts only if an anchor (claim subject, CVE identifier or a
// specific snippet) occurs as a whole word. Passages are the windows sharing
// the most keywords with the displayed text, so the excerpt shows the facts
// being checked rather than the first mention of a company name.
func selectPassages(text string, anchors, keywords []string) string {
	matched := false
	for _, term := range anchors {
		if utf8.RuneCountInString(strings.TrimSpace(term)) >= 2 && wordPattern(term).MatchString(text) {
			matched = true
			break
		}
	}
	if !matched {
		return ""
	}
	runes := []rune(text)
	lower := []rune(strings.ToLower(text))
	terms := make([]string, 0, len(anchors)+len(keywords))
	for _, term := range append(append([]string{}, anchors...), keywords...) {
		if term = strings.ToLower(strings.TrimSpace(term)); utf8.RuneCountInString(term) >= 2 {
			terms = append(terms, term)
		}
	}
	type window struct{ start, end, score int }
	var candidates []window
	for start := 0; start < len(runes); start += passageStride {
		end := min(len(runes), start+passageRunes)
		chunk := string(lower[start:end])
		score := 0
		for _, term := range terms {
			if strings.Contains(chunk, term) {
				score++
			}
		}
		if score > 0 {
			candidates = append(candidates, window{start, end, score})
		}
		if end == len(runes) {
			break
		}
	}
	sort.SliceStable(candidates, func(i, j int) bool { return candidates[i].score > candidates[j].score })
	var windows []window
	for _, c := range candidates {
		if len(windows) == maxPassages {
			break
		}
		overlaps := false
		for _, w := range windows {
			if c.start < w.end && w.start < c.end {
				overlaps = true
				break
			}
		}
		if !overlaps {
			windows = append(windows, c)
		}
	}
	sort.Slice(windows, func(i, j int) bool { return windows[i].start < windows[j].start })
	parts := make([]string, 0, len(windows))
	for _, w := range windows {
		parts = append(parts, strings.TrimSpace(string(runes[w.start:w.end])))
	}
	return strings.Join(parts, " … ")
}

// stopwords are frequent words that carry no fact to look for.
var stopwords = map[string]bool{"para": true, "como": true, "with": true, "from": true, "that": true, "this": true,
	"have": true, "será": true, "pela": true, "pelo": true, "seus": true, "suas": true, "mais": true, "into": true,
	"their": true, "about": true, "after": true, "também": true, "sobre": true, "entre": true, "while": true, "which": true}

// keywords returns the distinctive words and numbers of the displayed text.
func keywords(title, summary string) []string {
	seen := map[string]bool{}
	var out []string
	for _, field := range strings.FieldsFunc(title+" "+summary, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '.' && r != '-'
	}) {
		word := strings.ToLower(strings.Trim(field, ".-"))
		hasDigit := strings.IndexFunc(word, unicode.IsDigit) >= 0
		if (utf8.RuneCountInString(word) < 4 && !hasDigit) || stopwords[word] || seen[word] {
			continue
		}
		seen[word] = true
		out = append(out, word)
	}
	return out
}

// wordPattern matches term case-insensitively as a whole word: "Go" does not
// match "Google" and "1.2" does not match "11.25". Group 1 is the term.
func wordPattern(term string) *regexp.Regexp {
	return regexp.MustCompile(`(?i)(?:^|[^\p{L}\p{N}])(` + regexp.QuoteMeta(term) + `)(?:$|[^\p{L}\p{N}])`)
}

// publisherDomains returns the registrable domains of every host a story at
// originalURL may be read from (sources.StoryHosts).
func publisherDomains(originalURL string) map[string]bool {
	domains := map[string]bool{}
	u, err := url.Parse(originalURL)
	if err != nil {
		return domains
	}
	for _, host := range sources.StoryHosts(u.Hostname()) {
		if domain := verification.RegistrableDomain("https://" + host + "/"); domain != "" {
			domains[domain] = true
		}
	}
	return domains
}

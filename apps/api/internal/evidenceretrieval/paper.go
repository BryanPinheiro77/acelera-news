package evidenceretrieval

import (
	"context"
	"errors"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/net/html"
)

// Paper reading for explanations (ADR 0064). The text goes to the writer for
// one call and is never stored or served.
const (
	// ArxivInterval is arXiv's robots.txt crawl delay for generic agents.
	ArxivInterval = 15 * time.Second
	// MaxPaperRunes bounds the selected sections; the writer trims further to
	// fit the request beside the record.
	MaxPaperRunes   = 18000
	maxSectionRunes = 5000
	arxivHTMLPrefix = "https://arxiv.org/html/"
)

var errNotPaperPage = errors.New("not an arXiv HTML page")

// arxivGate spaces every direct request this process makes to arXiv, from
// any reader: paper pages, evidence pages and story links.
var arxivGate = newGate(ArxivInterval)

// hostGate returns the gate for a URL's host, or nil when it has none.
func hostGate(rawURL string) *gate {
	u, err := url.Parse(rawURL)
	if err != nil {
		return nil
	}
	if host := strings.ToLower(u.Hostname()); host == "arxiv.org" || strings.HasSuffix(host, ".arxiv.org") {
		return arxivGate
	}
	return nil
}

// gate admits one request per interval. Its turn is a one-slot channel, so a
// queued caller can give up on cancellation while another waits its turn.
type gate struct {
	turn     chan struct{}
	next     time.Time // Guarded by holding turn.
	interval time.Duration
}

func newGate(interval time.Duration) *gate {
	return &gate{turn: make(chan struct{}, 1), interval: interval}
}

// wait blocks until the interval since the previous request has passed, and
// reserves the next slot. Callers queue in turn.
func (g *gate) wait(ctx context.Context) error {
	select {
	case g.turn <- struct{}{}:
	case <-ctx.Done():
		return ctx.Err()
	}
	defer func() { <-g.turn }()
	if delay := time.Until(g.next); delay > 0 {
		timer := time.NewTimer(delay)
		defer timer.Stop()
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-timer.C:
		}
	}
	g.next = time.Now().Add(g.interval)
	return nil
}

// Paper returns the sections of an arXiv HTML page that explain the paper:
// its introduction, results and conclusion first, then the rest within
// MaxPaperRunes, in document order. Related work, appendices, references and
// similar sections are left out, and so is math markup.
func (m MaterialReader) Paper(ctx context.Context, rawURL string) (string, error) {
	if !strings.HasPrefix(rawURL, arxivHTMLPrefix) || strings.ContainsAny(rawURL[len(arxivHTMLPrefix):], "/?#") {
		return "", errNotPaperPage
	}
	doc, err := m.story.fetch(ctx, StoryProject, rawURL) // Waits for the arXiv gate.
	if err != nil {
		return "", err
	}
	if doc.mediaType != "text/html" {
		return "", errNotPaperPage
	}
	return paperText(doc.body), nil
}

type paperSection struct {
	title, text string
	priority    int // 0 left out, 1 first, 2 when room remains
}

var mathMarkup = regexp.MustCompile(`(?is)<math\b.*?</math>`)

// paperText selects sections from LaTeXML markup (arXiv's HTML papers).
func paperText(body string) string {
	sections := topSections(mathMarkup.ReplaceAllString(body, " "))
	if len(sections) == 0 {
		return ""
	}
	first := true
	for i := range sections {
		s := &sections[i]
		s.priority = sectionPriority(s.title)
		if s.priority != 0 && first {
			s.priority, first = 1, false // The introduction.
		}
		s.text = truncateRunes(s.text, maxSectionRunes)
	}
	keep := make([]bool, len(sections))
	budget := MaxPaperRunes
	for _, priority := range []int{1, 2} {
		for i, s := range sections {
			if s.priority == priority {
				if n := utf8.RuneCountInString(s.title) + utf8.RuneCountInString(s.text) + 4; n <= budget {
					keep[i], budget = true, budget-n
				}
			}
		}
	}
	var b strings.Builder
	for i, s := range sections {
		if keep[i] {
			if b.Len() > 0 {
				b.WriteString("\n\n")
			}
			b.WriteString("## " + s.title + "\n" + s.text)
		}
	}
	return b.String()
}

var (
	leftOut = []string{"related work", "background", "prior work", "preliminar", "acknowledg", "reference", "bibliograph",
		"appendix", "supplementary", "llm usage", "use of llm", "ethic", "impact statement", "broader impact",
		"reproducib", "author contribution", "funding", "competing interest"}
	firstSections = []string{"result", "experiment", "evaluat", "analys", "finding", "discussion", "conclusion",
		"limitation", "benchmark", "ablation", "case stud"}
)

func sectionPriority(title string) int {
	lower := strings.ToLower(title)
	for _, word := range leftOut {
		if strings.Contains(lower, word) {
			return 0
		}
	}
	for _, word := range firstSections {
		if strings.Contains(lower, word) {
			return 1
		}
	}
	return 2
}

// topSections returns each outermost <section class="ltx_section">: its
// heading and its prose, headings included.
func topSections(body string) []paperSection {
	tokenizer := html.NewTokenizer(strings.NewReader(body))
	var out []paperSection
	var raw strings.Builder
	depth := 0 // Open <section> elements inside the current top section.
	for {
		token := tokenizer.Next()
		if token == html.ErrorToken {
			return out
		}
		name, hasAttributes := tokenizer.TagName()
		if string(name) == "section" {
			switch token {
			case html.StartTagToken:
				if depth == 0 && hasAttributes && ltxSection(tokenizer) {
					depth = 1
					raw.Reset()
					continue
				}
				if depth > 0 {
					depth++
				}
			case html.EndTagToken:
				if depth > 0 {
					depth--
					if depth == 0 {
						out = append(out, section(raw.String()))
						continue
					}
				}
			}
		}
		if depth > 0 {
			raw.Write(tokenizer.Raw())
		}
	}
}

func ltxSection(tokenizer *html.Tokenizer) bool {
	for {
		key, value, more := tokenizer.TagAttr()
		if string(key) == "class" && strings.Contains(" "+string(value)+" ", " ltx_section ") {
			return true
		}
		if !more {
			return false
		}
	}
}

// section splits a section's markup into its first <h2> heading and text.
func section(markup string) paperSection {
	title := ""
	if heading, ok := elementHTML(markup, "h2"); ok {
		title = pageText("text/html", heading)
	}
	text := pageText("text/html", markup)
	text = strings.TrimSpace(strings.TrimPrefix(text, title))
	return paperSection{title: title, text: text}
}

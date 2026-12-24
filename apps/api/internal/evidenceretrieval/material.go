package evidenceretrieval

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/pdftext"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/sources"
	"golang.org/x/net/html"
)

// Material bounds (ADR 0058). The text is handed to the article writer for one
// call and never stored; only its URL is recorded with the written body.
const (
	MaxMaterialRunes = 12000
	// MinMaterialRunes separates a readable story from a paywall, consent
	// wall or teaser page.
	MinMaterialRunes = 1200
)

// MaterialReader fetches readable text for the article writer: the story page
// itself, or a registry-admitted page the check confirmed. It uses the same
// direct fetcher rules as verification (HTTPS, 2 MiB, UTF-8 text); a story may
// follow up to two redirects within its publisher's hosts (fetchStory).
type MaterialReader struct {
	story, web, pdf directFetcher
	// pdftext reads downloaded PDFs in a child process; without a binary,
	// PDF papers are not fetched at all.
	pdftext pdftext.Runner
}

func NewMaterialReader() MaterialReader {
	story := func(target sources.EvidenceTarget) bool { return target.Project == StoryProject }
	pdf := newDirectFetcher(15*time.Second, pdftext.MaxPDFBytes, story)
	pdf.pdf = true
	return MaterialReader{
		story: newDirectFetcher(10*time.Second, 2<<20, story),
		web:   newDirectFetcher(10*time.Second, 2<<20, func(target sources.EvidenceTarget) bool { return target.Project == WebProject }),
		pdf:   pdf,
	}
}

// WithPDFText enables PDF papers, read by the cmd/pdftext binary at path.
func (m MaterialReader) WithPDFText(path string) MaterialReader {
	m.pdftext = pdftext.Runner{Path: path}
	return m
}

// Story returns the readable text of the article page titled title.
func (m MaterialReader) Story(ctx context.Context, rawURL, title string) (string, error) {
	doc, err := fetchStory(ctx, m.story, rawURL, title)
	if err != nil {
		return "", err
	}
	return truncateRunes(articleText(doc.mediaType, doc.body), MaxMaterialRunes), nil
}

// Evidence returns the readable text of a page the trusted registry admits.
func (m MaterialReader) Evidence(ctx context.Context, rawURL string) (string, error) {
	return m.read(ctx, m.web, WebProject, rawURL)
}

func (m MaterialReader) read(ctx context.Context, f directFetcher, project, rawURL string) (string, error) {
	doc, err := f.fetch(ctx, project, rawURL)
	if err != nil {
		return "", err
	}
	return truncateRunes(articleText(doc.mediaType, doc.body), MaxMaterialRunes), nil
}

// articleText prefers the page's <article>, then <main>, so navigation lists,
// related stories and comments stay out when the page marks its content.
func articleText(mediaType, body string) string {
	if mediaType == "text/html" {
		for _, tag := range []string{"article", "main"} {
			if inner, ok := elementHTML(body, tag); ok {
				if text := pageText(mediaType, inner); utf8.RuneCountInString(text) >= MinMaterialRunes {
					return text
				}
			}
		}
	}
	return pageText(mediaType, body)
}

// elementHTML returns the raw markup inside the first <tag> element.
func elementHTML(body, tag string) (string, bool) {
	tokenizer := html.NewTokenizer(strings.NewReader(body))
	var b strings.Builder
	depth := 0
	for {
		token := tokenizer.Next()
		if token == html.ErrorToken {
			return b.String(), depth > 0 || b.Len() > 0
		}
		name, _ := tokenizer.TagName()
		if string(name) == tag {
			switch token {
			case html.StartTagToken:
				depth++
				if depth == 1 {
					continue
				}
			case html.EndTagToken:
				depth--
				if depth == 0 {
					return b.String(), true
				}
			}
		}
		if depth > 0 {
			b.Write(tokenizer.Raw())
		}
	}
}

func truncateRunes(text string, limit int) string {
	if utf8.RuneCountInString(text) <= limit {
		return text
	}
	runes := []rune(text)
	return string(runes[:limit])
}

package evidenceretrieval

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/net/html"
)

// titleOverlap is the share of the story title's words a redirected page's
// title must contain. Pages often append the site name or shorten a phrase.
const titleOverlap = 0.6

// carriesTitle reports whether an HTML page's <title>, og:title or first
// <h1> contains most words of the story title. The check is deterministic:
// page text cannot argue its way past it.
func carriesTitle(doc directDocument, title string) bool {
	want := titleWords(title)
	if doc.mediaType != "text/html" || len(want) == 0 {
		return false
	}
	for _, candidate := range pageTitles(doc.body) {
		have := map[string]bool{}
		for _, word := range titleWords(candidate) {
			have[word] = true
		}
		found := 0
		for _, word := range want {
			if have[word] {
				found++
			}
		}
		if float64(found) >= titleOverlap*float64(len(want)) {
			return true
		}
	}
	return false
}

// titleWords returns the distinct lowercase words of three or more letters
// or digits.
func titleWords(text string) []string {
	seen := map[string]bool{}
	var out []string
	for _, word := range strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	}) {
		if utf8.RuneCountInString(word) >= 3 && !seen[word] {
			seen[word] = true
			out = append(out, word)
		}
	}
	return out
}

// pageTitles returns the page's <title>, og:title and first <h1> texts.
func pageTitles(body string) []string {
	tokenizer := html.NewTokenizer(strings.NewReader(body))
	var titles []string
	var capture string
	var text strings.Builder
	h1Seen := false
	for {
		switch tokenizer.Next() {
		case html.ErrorToken:
			return titles
		case html.StartTagToken, html.SelfClosingTagToken:
			name, hasAttr := tokenizer.TagName()
			tag := string(name)
			switch {
			case tag == "title" && capture == "":
				capture = "title"
				text.Reset()
			case tag == "h1" && capture == "" && !h1Seen:
				capture, h1Seen = "h1", true
				text.Reset()
			case tag == "meta" && hasAttr:
				var property, content string
				for more := true; more; {
					var key, value []byte
					key, value, more = tokenizer.TagAttr()
					switch string(key) {
					case "property", "name":
						property = string(value)
					case "content":
						content = string(value)
					}
				}
				if property == "og:title" && content != "" {
					titles = append(titles, content)
				}
			}
		case html.TextToken:
			if capture != "" {
				text.Write(tokenizer.Text())
			}
		case html.EndTagToken:
			name, _ := tokenizer.TagName()
			if capture != "" && string(name) == capture {
				titles = append(titles, text.String())
				capture = ""
			}
		}
	}
}

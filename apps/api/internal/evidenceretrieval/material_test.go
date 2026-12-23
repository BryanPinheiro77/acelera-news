package evidenceretrieval

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestArticleTextPrefersTheMarkedStory(t *testing.T) {
	story := strings.Repeat("Synthetic story sentence. ", 60)
	page := `<html><body><nav>Menu Home</nav><div>Related: other story</div>
		<article><h1>Title</h1><p>` + story + `</p><aside>Newsletter signup</aside><div hidden>Secret</div></article>
		<footer>Copyright</footer></body></html>`
	got := articleText("text/html", page)
	if !strings.HasPrefix(got, "Title Synthetic story sentence.") || strings.Contains(got, "Related") ||
		strings.Contains(got, "Menu") || strings.Contains(got, "Newsletter") || strings.Contains(got, "Secret") || strings.Contains(got, "Copyright") {
		t.Fatalf("%q", got[:min(len(got), 200)])
	}
}

func TestArticleTextFallsBackWhenTheMarkedElementIsShort(t *testing.T) {
	body := strings.Repeat("Synthetic body sentence. ", 60)
	page := `<html><body><article>Teaser only.</article><main><p>` + body + `</p></main></body></html>`
	if got := articleText("text/html", page); strings.Contains(got, "Teaser") || !strings.Contains(got, "Synthetic body sentence.") {
		t.Fatalf("main not preferred: %q", got[:min(len(got), 120)])
	}
	short := `<html><body><article>Teaser only.</article><div>` + body + `</div></body></html>`
	if got := articleText("text/html", short); !strings.Contains(got, "Teaser only.") || !strings.Contains(got, "Synthetic body sentence.") {
		t.Fatalf("whole page not used: %q", got[:min(len(got), 120)])
	}
	if got := articleText("text/plain", "plain\n\ntext"); got != "plain text" {
		t.Fatalf("%q", got)
	}
}

func TestElementHTMLHandlesNestingAndAbsence(t *testing.T) {
	inner, ok := elementHTML(`<main>a<main>b</main>c</main>d`, "main")
	if !ok || inner != "a<main>b</main>c" {
		t.Fatalf("%q %v", inner, ok)
	}
	if _, ok := elementHTML(`<div>no article</div>`, "article"); ok {
		t.Fatal("absent element reported")
	}
}

func TestTruncateRunesKeepsCharacters(t *testing.T) {
	if got := truncateRunes(strings.Repeat("é", 5), 3); got != "ééé" || !utf8.ValidString(got) {
		t.Fatalf("%q", got)
	}
}

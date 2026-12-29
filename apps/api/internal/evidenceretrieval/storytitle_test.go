package evidenceretrieval

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/sources"
)

const storyTitle = "Gemini Decision 2: A frontier decision model"

func storyPage(title string) string {
	return fmt.Sprintf(`<html><head><title>%s</title></head><body><article><p>%s</p></article></body></html>`,
		title, strings.Repeat("Synthetic story text. ", 80))
}

// Story reads follow redirects only within the publisher's hosts (the source
// for deepmind.google declares blog.google), at most twice, and after a
// redirect only to a page carrying the story's title.
func TestStoryFetchFollowsOnlyPublisherRedirects(t *testing.T) {
	t.Setenv("HTTPS_PROXY", "http://127.0.0.1:1")
	const start = "https://deepmind.google/blog/decision"
	for _, test := range []struct {
		name     string
		routes   map[string]string // host+path -> Location, or "page:<title>"
		want     error
		final    string
		requests int
	}{
		{"no redirect", map[string]string{"deepmind.google/blog/decision": "page:Unrelated index"}, nil, start, 1},
		{"own slash", map[string]string{"deepmind.google/blog/decision": "/blog/decision/",
			"deepmind.google/blog/decision/": "page:" + storyTitle}, nil, start + "/", 2},
		{"declared host with tracking", map[string]string{
			"deepmind.google/blog/decision":  "https://blog.google/models/decision-2/?utm_source=deepmind.google",
			"blog.google/models/decision-2/": "page:Gemini Decision 2 — a frontier decision model | Google"},
			nil, "https://blog.google/models/decision-2/", 2},
		{"declared host, other story", map[string]string{"deepmind.google/blog/decision": "https://blog.google/other/",
			"blog.google/other/": "page:Our year in review"}, errResponse, "", 2},
		{"undeclared host", map[string]string{"deepmind.google/blog/decision": "https://openai.com/index/decision/",
			"openai.com/index/decision/": "page:" + storyTitle}, ErrRedirect, "", 1},
		{"query selecting content", map[string]string{"deepmind.google/blog/decision": "/blog/?id=7",
			"deepmind.google/blog/": "page:" + storyTitle}, ErrRedirect, "", 1},
		{"three hops", map[string]string{"deepmind.google/blog/decision": "/blog/a/", "deepmind.google/blog/a/": "/blog/b/",
			"deepmind.google/blog/b/": "/blog/c/", "deepmind.google/blog/c/": "page:" + storyTitle}, ErrRedirect, "", 3},
	} {
		t.Run(test.name, func(t *testing.T) {
			requests := 0
			f := directFixtureHosts(t, []string{"deepmind.google", "blog.google", "openai.com"}, func(w http.ResponseWriter, r *http.Request) {
				requests++
				route, ok := test.routes[r.Host+r.URL.Path]
				if !ok {
					w.WriteHeader(http.StatusNotFound)
					return
				}
				if title, page := strings.CutPrefix(route, "page:"); page {
					w.Header().Set("Content-Type", "text/html; charset=utf-8")
					_, _ = w.Write([]byte(storyPage(title)))
					return
				}
				w.Header().Set("Location", route)
				w.WriteHeader(http.StatusFound)
			})
			f.maxBytes = 2 << 20
			f.allowFetch = func(target sources.EvidenceTarget) bool { return target.Project == StoryProject }
			doc, err := fetchStory(t.Context(), f, start, storyTitle)
			if !errors.Is(err, test.want) || (err == nil) != (test.want == nil) || requests != test.requests {
				t.Fatalf("err %v, %d requests", err, requests)
			}
			if test.want == nil && doc.observation.RequestedURL != test.final {
				t.Fatalf("read %s", doc.observation.RequestedURL)
			}
		})
	}
}

func TestCarriesTitle(t *testing.T) {
	html := func(head string) directDocument { return directDocument{mediaType: "text/html", body: head} }
	for _, test := range []struct {
		name string
		doc  directDocument
		want bool
	}{
		{"og:title", html(`<head><title>Gemini Transcribe 1</title><meta property="og:title" content="Gemini Decision 2: A frontier decision model"></head>`), true},
		{"title with site", html(`<title>Gemini Decision 2: A frontier decision model — Google DeepMind</title>`), true},
		{"h1 only", html(`<body><h1>Gemini <em>Decision</em> 2: frontier decision model</h1></body>`), true},
		{"unrelated", html(`<title>AlphaFold Kinome</title><h1>Mapping the cell</h1>`), false},
		{"plain text", directDocument{mediaType: "text/plain", body: storyTitle}, false},
	} {
		if got := carriesTitle(test.doc, storyTitle); got != test.want {
			t.Errorf("%s: %v", test.name, got)
		}
	}
	// Versions and numbers must match exactly.
	for _, test := range []struct {
		story, page string
		want        bool
	}{
		{"Introducing GPT-5.1", "<title>Introducing GPT-4.1 | OpenAI</title>", false},
		{"Gemini Decision 3: A frontier decision model", "<title>Gemini Decision 2: A frontier decision model</title>", false},
		{"Introducing GPT\u20115.1", "<title>Introducing GPT-5.1 | OpenAI</title>", true},
		{"Patch for CVE-2026-1234 released", "<h1>Patch released for CVE-2026-1234</h1>", true},
		{"Patch for CVE-2026-1234 released", "<h1>Patch released for CVE-2026-1235</h1>", false},
	} {
		if got := carriesTitle(html(test.page), test.story); got != test.want {
			t.Errorf("%q on %q: %v", test.story, test.page, got)
		}
	}
	if carriesTitle(html(`<title>AI</title>`), "AI") {
		t.Error("a title without usable words matches nothing")
	}
}

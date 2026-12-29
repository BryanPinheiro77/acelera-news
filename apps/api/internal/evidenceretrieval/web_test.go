package evidenceretrieval

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/sources"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/verification"
)

// webFixture serves synthetic pages for several hosts over local TLS. DNS
// answers are public literals, so the production destination checks still run.
func webFixture(t *testing.T, pages map[string]string, search func(string) []SearchResult) (WebRetriever, *[]string) {
	return webFixtureWithDNS(t, pages, search, "93.184.216.34")
}

func webFixtureWithDNS(t *testing.T, pages map[string]string, search func(string) []SearchResult, address string) (WebRetriever, *[]string) {
	t.Helper()
	hosts := []string{"go.dev", "arstechnica.com", "bleepingcomputer.com", "unlisted.invalid", "www.infoq.com", "deepmind.google", "blog.google"}
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	cert := &x509.Certificate{SerialNumber: big.NewInt(1), DNSNames: hosts,
		NotBefore: time.Now().Add(-time.Minute), NotAfter: time.Now().Add(time.Hour)}
	der, err := x509.CreateCertificate(rand.Reader, cert, cert, public, private)
	if err != nil {
		t.Fatal(err)
	}
	root, _ := x509.ParseCertificate(der)
	roots := x509.NewCertPool()
	roots.AddCert(root)
	var fetched []string
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		url := "https://" + r.Host + r.URL.Path
		fetched = append(fetched, url)
		page, ok := pages[url]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(page))
	}))
	server.TLS = &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: private}}}
	server.StartTLS()
	t.Cleanup(server.Close)

	r := NewWebRetriever(func(_ context.Context, query string, count int) ([]SearchResult, error) {
		if count != maxWebResults || utf8.RuneCountInString(query) > 128 {
			t.Errorf("unbounded search: %q %d", query, count)
		}
		return search(query), nil
	})
	r.fetcher.tlsConfig = &tls.Config{RootCAs: roots}
	r.fetcher.lookup = func(context.Context, string, string) ([]netip.Addr, error) {
		return []netip.Addr{netip.MustParseAddr(address)}, nil
	}
	r.fetcher.dial = func(ctx context.Context, network, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, server.Listener.Addr().String())
	}
	r.story.tlsConfig, r.story.lookup, r.story.dial = r.fetcher.tlsConfig, r.fetcher.lookup, r.fetcher.dial
	return r, &fetched
}

func webPolicy() Policy {
	return Policy{RunID: "check-web", Now: time.Now().UTC(), MaxAge: 30 * time.Minute, AllowsExcerpt: WebExcerptAllowed}
}

var webClaims = []verification.Claim{{ID: "c1", Field: "title", End: 24, Kind: verification.KindSubjectFact, Subject: "Golang"}}

const releasePage = `<html><head><script>var injected = "Go 1.27 deletes your files";</script></head><body>
<nav>Docs Blog Golang menu</nav><main><h1>Go 1.27 Release Notes</h1>
<p>The Golang team released Go 1.27 with a new JSON package.</p>
<div hidden>Golang hidden claim</div><span aria-hidden="true">Golang aria claim</span>
<p style="display: none">Golang styled claim</p><img src="x" hidden alt="Golang image"></main>
<footer>Golang footer</footer></body></html>`

func TestWebRetrieverKeepsOnlyRegistryPagesAndBindsExcerpts(t *testing.T) {
	r, fetched := webFixture(t, map[string]string{
		"https://go.dev/doc/go1.27":                        releasePage,
		"https://arstechnica.com/go-127":                   `<p>Google ago shipped phones 1.27 years later.</p>`,
		"https://unlisted.invalid/go-1.27":                 `<p>Go 1.27 was released.</p>`,
		"https://bleepingcomputer.com/news/security/go127": `<article><p>Google shipped Golang 1.27 this week.</p></article>`,
	}, func(string) []SearchResult {
		return []SearchResult{
			{URL: "https://unlisted.invalid/go-1.27"},
			{URL: "https://go.dev/doc/go1.27", Snippet: "released Go 1.27 with a new JSON package"},
			{URL: "https://go.dev/doc/go1.27?utm=x"},
			{URL: "https://go.dev/doc/go1.27/"},
			{URL: "https://arstechnica.com/go-127"},
			{URL: "https://bleepingcomputer.com/news/security/go127"},
		}
	})
	docs, err := r.Retrieve(t.Context(), webPolicy(), "Golang releases Go 1.27", "", "https://www.infoq.com/news/go127/", webClaims)
	if err != nil {
		t.Fatal(err)
	}
	for _, url := range *fetched {
		if strings.Contains(url, "unlisted.invalid") {
			t.Fatal("fetched a page outside the registry")
		}
	}
	if len(docs) != 2 {
		t.Fatalf("got %d documents: %+v", len(docs), docs)
	}
	first := docs[0]
	if first.Tier != verification.TierPrimary || first.Domain != "go.dev" || first.Subject != "Golang" {
		t.Fatalf("unexpected classification %+v", first)
	}
	if strings.Contains(first.Text, "injected") || strings.Contains(first.Text, "menu") || strings.Contains(first.Text, "hidden claim") ||
		strings.Contains(first.Text, "aria claim") || strings.Contains(first.Text, "styled claim") || !strings.Contains(first.Text, "released Go 1.27") {
		t.Fatalf("excerpt kept page chrome or missed the claim: %q", first.Text)
	}
	if docs[1].Tier != verification.TierTrustedOutlet || docs[1].Subject != "" || docs[1].Domain != "bleepingcomputer.com" {
		t.Fatalf("unexpected outlet %+v", docs[1])
	}
	policy := webPolicy()
	policy.Now = time.Now().UTC()
	for _, doc := range docs {
		if err := doc.Snapshot.Revalidate(policy, doc.Text); err != nil {
			t.Fatal("excerpt not bound to its snapshot:", err)
		}
		if doc.Snapshot.Revalidate(policy, doc.Text+" tampered") == nil {
			t.Fatal("changed excerpt revalidated")
		}
	}
}

func TestWebRetrieverRefusesPrivateDestinationsAndReportsNoEvidence(t *testing.T) {
	r, _ := webFixtureWithDNS(t, map[string]string{"https://go.dev/doc/go1.27": releasePage}, func(string) []SearchResult {
		return []SearchResult{{URL: "https://go.dev/doc/go1.27"}, {URL: "http://go.dev/doc/go1.27"}, {URL: "https://unlisted.invalid/x"}}
	}, "10.0.0.7")
	if _, err := r.Retrieve(t.Context(), webPolicy(), "Golang releases Go 1.27", "", "https://www.infoq.com/news/go127/", webClaims); !errors.Is(err, ErrNoEvidence) {
		t.Fatal(err)
	}
}

func TestWebRetrieverBoundsFetchAttemptsNotDocuments(t *testing.T) {
	// Twenty admitted links: the first pages carry no passage about the story
	// and the rest are missing. Neither kind may extend the fetch bound.
	var story strings.Builder
	pages := map[string]string{}
	story.WriteString("<html><body><article>")
	for i := range 20 {
		link := "https://go.dev/doc/note" + strconv.Itoa(i)
		if i < 3 {
			pages[link] = "<html><body><p>Unrelated gardening advice.</p></body></html>"
		}
		story.WriteString(`<a href="` + link + `">note</a>`)
	}
	story.WriteString("</article></body></html>")
	pages["https://www.infoq.com/news/go127/"] = story.String()
	r, fetched := webFixture(t, pages, func(string) []SearchResult { return nil })
	if _, err := r.Retrieve(t.Context(), webPolicy(), "Golang releases Go 1.27", "", "https://www.infoq.com/news/go127/", webClaims); !errors.Is(err, ErrNoEvidence) {
		t.Fatal(err)
	}
	if len(*fetched) != 1+maxWebFetches {
		t.Fatalf("fetched %d pages, want the story and %d candidates: %v", len(*fetched), maxWebFetches, *fetched)
	}
}

func TestWebRetrieverRanksSearchHitsAfterDroppedListingLinks(t *testing.T) {
	// The story links only section listings, which are dropped; the search
	// hits must still be ranked so the best slug comes before the bound.
	var story strings.Builder
	story.WriteString("<html><body><article>")
	for i := range 20 {
		story.WriteString(`<a href="https://go.dev/doc/section` + strconv.Itoa(i) + `/">section</a>`)
	}
	story.WriteString("</article></body></html>")
	var hits []SearchResult
	for i := range 14 {
		hits = append(hits, SearchResult{URL: "https://go.dev/doc/note" + strconv.Itoa(i)})
	}
	hits = append(hits, SearchResult{URL: "https://go.dev/doc/go1.27"})
	r, _ := webFixture(t, map[string]string{
		"https://www.infoq.com/news/go127/": story.String(),
		"https://go.dev/doc/go1.27":         releasePage,
	}, func(string) []SearchResult { return hits })
	docs, err := r.Retrieve(t.Context(), webPolicy(), "Golang releases Go 1.27", "", "https://www.infoq.com/news/go127/", webClaims)
	if err != nil || len(docs) != 1 || docs[0].Domain != "go.dev" {
		t.Fatalf("docs=%+v err=%v", docs, err)
	}
}

func TestWebRetrieverPropagatesSearchFailureAndCancellation(t *testing.T) {
	failure := errors.New("synthetic search failure")
	r := NewWebRetriever(func(context.Context, string, int) ([]SearchResult, error) { return nil, failure })
	if _, err := r.Retrieve(t.Context(), webPolicy(), "Title", "", "", webClaims); !errors.Is(err, failure) {
		t.Fatal(err)
	}
	r, _ = webFixture(t, map[string]string{"https://go.dev/doc/go1.27": releasePage}, func(string) []SearchResult {
		return []SearchResult{{URL: "https://go.dev/doc/go1.27"}}
	})
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := r.Retrieve(ctx, webPolicy(), "Golang releases Go 1.27", "", "https://www.infoq.com/news/go127/", webClaims); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestSearchQueriesAreBoundedAndDerivedFromDisplayedText(t *testing.T) {
	queries := searchQueries(strings.Repeat("Título longo ", 20), "First sentence here. Second sentence ignored.", nil)
	if len(queries) != 2 || utf8.RuneCountInString(queries[0]) != 128 || queries[1] != "First sentence here." {
		t.Fatalf("%q", queries)
	}
	if got := searchQueries("Only title", "", nil); len(got) != 1 {
		t.Fatalf("%q", got)
	}
	directed := searchQueries("Golang releases Go 1.27", "Summary.", webClaims)
	if len(directed) != 3 || directed[0] != "site:go.dev Golang releases Go 1.27" || directed[1] != "Golang releases Go 1.27" || directed[2] != "Summary." {
		t.Fatalf("%q", directed)
	}
	unknown := []verification.Claim{{ID: "c", Field: "title", End: 5, Kind: verification.KindSubjectFact, Subject: "Unknown Vendor"}}
	if got := searchQueries("Title", "Summary.", unknown); len(got) != 2 || strings.HasPrefix(got[0], "site:") {
		t.Fatalf("%q", got)
	}
}

func TestSelectPassagesIsBoundedAndRequiresAnAnchor(t *testing.T) {
	text := strings.Repeat("filler ", 400) + "Go 1.27 adds JSON. " + strings.Repeat("more ", 400) + "CVE-2026-1234 fixed. " + strings.Repeat("tail ", 400) + "Golang end."
	got := selectPassages(text, []string{"Golang", "CVE-2026-1234"}, []string{"1.27"})
	if !strings.Contains(got, "Go 1.27") || !strings.Contains(got, "CVE-2026-1234") || !strings.Contains(got, "Golang") {
		t.Fatalf("missing passages: %q", got)
	}
	if utf8.RuneCountInString(got) > maxWebExcerptRunes || strings.Count(got, " … ") != 2 {
		t.Fatalf("unbounded excerpt (%d runes)", utf8.RuneCountInString(got))
	}
	if selectPassages(text, []string{"absent"}, []string{"1.27"}) != "" {
		t.Fatal("a version number alone made an unrelated page evidence")
	}
	for _, tc := range []struct{ text, term string }{
		{"Google released a phone.", "Go"},
		{"It happened ago.", "Go"},
		{"Version 11.25 shipped.", "1.2"},
	} {
		if selectPassages(tc.text, []string{tc.term}, nil) != "" {
			t.Fatalf("%q matched inside a word of %q", tc.term, tc.text)
		}
	}
	if selectPassages("Ships Go 1.2 today.", []string{"go"}, nil) == "" {
		t.Fatal("whole-word, case-insensitive match missed")
	}
	if snippetTerm("Go") != nil || len([]rune(snippetTerm(strings.Repeat("specific words ", 100))[0])) != maxSnippetRunes {
		t.Fatal("snippet anchors must be specific and bounded")
	}
}

func TestWebObservationsToleratesDatabaseClockLag(t *testing.T) {
	r, _ := webFixture(t, map[string]string{"https://go.dev/doc/go1.27": releasePage}, func(string) []SearchResult {
		return []SearchResult{{URL: "https://go.dev/doc/go1.27"}}
	})
	docs, err := r.Retrieve(t.Context(), webPolicy(), "Golang releases Go 1.27", "", "https://www.infoq.com/news/go127/", webClaims)
	if err != nil {
		t.Fatal(err)
	}
	policy := webPolicy()
	policy.Now = time.Now().UTC().Add(-2 * time.Second) // A database clock slightly behind.
	if err := docs[0].Snapshot.Revalidate(policy, docs[0].Text); err != nil {
		t.Fatal("small clock lag must not invalidate fresh evidence:", err)
	}
}

func TestWebTargetsRecheckTheRegistry(t *testing.T) {
	for _, raw := range []string{"https://go.dev/doc?x=1", "https://go.dev/doc/a/../b", "https://unlisted.invalid/", "https://go.dev/%2e%2e/", "https://go.dev./doc/x"} {
		if _, err := targetFor(WebProject, raw); err == nil {
			t.Fatalf("admitted %s", raw)
		}
	}
	target, err := targetFor(WebProject, "https://GO.dev/doc/go1.27#notes")
	if err != nil || target.URL != "https://go.dev/doc/go1.27" || target.DocumentType != verification.TierPrimary {
		t.Fatal(target, err)
	}
	if WebExcerptAllowed(sources.EvidenceTarget{Project: "go"}, "x") || WebExcerptAllowed(target, strings.Repeat("x", maxWebExcerptRunes+1)) {
		t.Fatal("web excerpt rule accepted a non-web target or an oversized excerpt")
	}
}

func TestTrackingParametersAreDroppedButContentQueriesRefused(t *testing.T) {
	got, err := canonicalWebURL("https://docs.gitlab.com/releases/19/gitlab-19-6-released/?utm_source=tldrdevops&utm_campaign=a%20b")
	if err != nil || got != "https://docs.gitlab.com/releases/19/gitlab-19-6-released/" {
		t.Fatal(got, err)
	}
	// Share markers and Cloudflare challenge tokens seen on AP News results.
	for _, raw := range []string{"https://apnews.com/article/chips-export-controls-c9e2?status=none",
		"https://apnews.com/article/nadella-ai-44c3?link_source=ta_thread_link&taid=6b28&utm_medium=social",
		"https://apnews.com/article/chips-export-controls-c9e2?__cf_chl_tk=CpxNVJa6pg1nw"} {
		if got, err := canonicalWebURL(raw); err != nil || strings.Contains(got, "?") {
			t.Fatalf("%s: %q %v", raw, got, err)
		}
	}
	for _, raw := range []string{"https://www.cve.org/CVERecord?id=CVE-2026-1", "https://go.dev/doc/?utm_source=x&page=2", "https://go.dev/doc/%2e%2e/", "https://apnews.com/article/x?status=none&p=2"} {
		if _, err := canonicalWebURL(raw); err == nil {
			t.Fatalf("accepted %s", raw)
		}
	}
}

func TestWebRetrieverNeverUsesTheArticlesOwnSource(t *testing.T) {
	r, fetched := webFixture(t, map[string]string{
		"https://bleepingcomputer.com/news/security/go127": `<p>Golang 1.27 was released this week.</p>`,
		"https://go.dev/doc/go1.27":                        releasePage,
	}, func(string) []SearchResult {
		return []SearchResult{{URL: "https://bleepingcomputer.com/news/security/go127"}, {URL: "https://go.dev/doc/go1.27"}}
	})
	docs, err := r.Retrieve(t.Context(), webPolicy(), "Golang releases Go 1.27", "", "https://www.bleepingcomputer.com/news/security/original/", webClaims)
	if err != nil || len(docs) != 1 || docs[0].Domain != "go.dev" {
		t.Fatalf("docs=%+v err=%v", docs, err)
	}
	for _, url := range *fetched {
		if strings.Contains(url, "bleepingcomputer") {
			t.Fatal("fetched the article's own source")
		}
	}
}

func TestPassagesFollowTheFactsNotTheFirstMention(t *testing.T) {
	text := "Golang overview. " + strings.Repeat("navigation filler text ", 60) + "In this release the Golang team ships a new JSON package and faster builds."
	got := selectPassages(text, []string{"Golang"}, keywords("Golang ships new JSON package", "Faster builds."))
	if !strings.Contains(got, "new JSON package") {
		t.Fatalf("passage missed the facts: %q", got)
	}
}

func TestArticleScoreDropsListingsAndRanksStorySlugs(t *testing.T) {
	words := keywords("Cloudflare Cuts DNS Build Delay with Targeted Zone Builds", "")
	for _, raw := range []string{
		"https://blog.cloudflare.com/tag/kafka/",
		"https://blog.cloudflare.com/author/alex-fattouche/",
		"https://aws.amazon.com/cn/blogs/china/",
		"https://aws.amazon.com/blogs/networking-and-content-delivery/",
	} {
		if _, listing := articleScore(raw, words); !listing {
			t.Fatalf("%s should be a listing", raw)
		}
	}
	story, listing := articleScore("https://blog.cloudflare.com/dns-targeted-zone-builds/", words)
	other, _ := articleScore("https://blog.cloudflare.com/some-other-post/", words)
	if listing || story <= other {
		t.Fatalf("story slug not preferred: %d vs %d", story, other)
	}
	if _, listing := articleScore("https://go.dev/doc/go1.27", keywords("Go 1.27", "")); listing {
		t.Fatal("short article path without trailing slash is not a listing")
	}
}

func TestWebRetrieverFollowsTheStorysOwnLinks(t *testing.T) {
	story := `<html><body><nav><a href="/news/other/">Other</a></nav><article><p>The Golang team shipped Go 1.27,
<a href="https://go.dev/doc/go1.27">according to the release notes</a> and <a href="https://unlisted.invalid/blog">a blog</a>.</p></article></body></html>`
	r, fetched := webFixture(t, map[string]string{
		"https://www.infoq.com/news/go127/": story,
		"https://go.dev/doc/go1.27":         releasePage,
	}, func(string) []SearchResult { return nil })
	docs, err := r.Retrieve(t.Context(), webPolicy(), "Golang releases Go 1.27", "", "https://www.infoq.com/news/go127/", webClaims)
	if err != nil || len(docs) != 1 || docs[0].Domain != "go.dev" {
		t.Fatalf("docs=%+v err=%v", docs, err)
	}
	for _, url := range *fetched {
		if strings.Contains(url, "unlisted.invalid") {
			t.Fatal("followed a link outside the registry")
		}
	}
	// The story itself can never become evidence.
	if _, err := Capture(webPolicy(), StoryProject, Observation{Origin: DirectOrigin, RequestedURL: "https://www.infoq.com/news/go127/",
		FinalURL: "https://www.infoq.com/news/go127/", ObservedAt: time.Now().UTC()}, "x"); err == nil {
		t.Fatal("story snapshot accepted as evidence")
	}
}

func TestPageTextSurvivesHiddenVoidElements(t *testing.T) {
	got := pageText("text/html", `<p>Before</p><img aria-hidden="true" src="x"><input hidden><p>The release shipped.</p>`)
	if got != "Before The release shipped." {
		t.Fatalf("%q", got)
	}
}

// A story's publisher includes the hosts its pages redirect to: a DeepMind
// story cannot be confirmed by blog.google, from links or search, while an
// independent page still counts.
func TestWebRetrieverExcludesThePublishersRedirectDomains(t *testing.T) {
	story := `<html><body><article><p>The Golang team shipped Go 1.27,
<a href="https://blog.google/models/go127/">as announced</a>.</p></article></body></html>`
	r, fetched := webFixture(t, map[string]string{
		"https://deepmind.google/blog/go127/": story,
		"https://blog.google/models/go127/":   releasePage,
		"https://go.dev/doc/go1.27":           releasePage,
	}, func(string) []SearchResult {
		return []SearchResult{{URL: "https://blog.google/models/go127/"}, {URL: "https://go.dev/doc/go1.27"}}
	})
	docs, err := r.Retrieve(t.Context(), webPolicy(), "Golang releases Go 1.27", "", "https://deepmind.google/blog/go127/", webClaims)
	if err != nil || len(docs) != 1 || docs[0].Domain != "go.dev" {
		t.Fatalf("docs=%+v err=%v", docs, err)
	}
	for _, url := range *fetched {
		if strings.Contains(url, "blog.google") {
			t.Fatal("fetched the publisher's own redirect domain as evidence")
		}
	}
	if got := publisherDomains("https://deepmind.google/blog/x/"); !got["deepmind.google"] || !got["blog.google"] || len(got) != 2 {
		t.Fatalf("publisher domains %v", got)
	}
}

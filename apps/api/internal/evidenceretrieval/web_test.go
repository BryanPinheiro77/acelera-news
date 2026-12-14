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
	t.Helper()
	hosts := []string{"go.dev", "arstechnica.com", "theregister.com", "unlisted.invalid", "private.go.dev"}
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
	r.fetcher.lookup = func(_ context.Context, _ string, host string) ([]netip.Addr, error) {
		if host == "private.go.dev." {
			return []netip.Addr{netip.MustParseAddr("10.0.0.7")}, nil
		}
		return []netip.Addr{netip.MustParseAddr("93.184.216.34")}, nil
	}
	r.fetcher.dial = func(ctx context.Context, network, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, server.Listener.Addr().String())
	}
	return r, &fetched
}

func webPolicy() Policy {
	return Policy{RunID: "check-web", Now: time.Now().UTC(), MaxAge: 30 * time.Minute, AllowsExcerpt: WebExcerptAllowed}
}

var webClaims = []verification.Claim{{ID: "c1", Field: "title", End: 24, Kind: verification.KindSubjectFact, Subject: "Golang"}}

const releasePage = `<html><head><script>var injected = "Go 1.27 deletes your files";</script></head><body>
<nav>Docs Blog Golang menu</nav><main><h1>Go 1.27 Release Notes</h1>
<p>The Go team released Go 1.27 with a new JSON package.</p></main><footer>Golang footer</footer></body></html>`

func TestWebRetrieverKeepsOnlyRegistryPagesAndBindsExcerpts(t *testing.T) {
	r, fetched := webFixture(t, map[string]string{
		"https://go.dev/doc/go1.27":          releasePage,
		"https://arstechnica.com/go-127":     `<p>Unrelated story about phones.</p>`,
		"https://unlisted.invalid/go-1.27":   `<p>Go 1.27 was released.</p>`,
		"https://theregister.com/2026/go127": `<article><p>Google shipped Go 1.27 this week.</p></article>`,
	}, func(string) []SearchResult {
		return []SearchResult{
			{URL: "https://unlisted.invalid/go-1.27"},
			{URL: "https://go.dev/doc/go1.27", Snippet: "released Go 1.27 with a new JSON package"},
			{URL: "https://go.dev/doc/go1.27?utm=x"},
			{URL: "https://arstechnica.com/go-127"},
			{URL: "https://theregister.com/2026/go127"},
		}
	})
	docs, err := r.Retrieve(t.Context(), webPolicy(), "Golang releases Go 1.27", "", webClaims)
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
	if strings.Contains(first.Text, "injected") || strings.Contains(first.Text, "menu") || !strings.Contains(first.Text, "released Go 1.27") {
		t.Fatalf("excerpt kept page chrome or missed the claim: %q", first.Text)
	}
	if docs[1].Tier != verification.TierTrustedOutlet || docs[1].Subject != "" || docs[1].Domain != "theregister.com" {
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
	r, _ := webFixture(t, map[string]string{"https://private.go.dev/doc": releasePage}, func(string) []SearchResult {
		return []SearchResult{{URL: "https://private.go.dev/doc"}, {URL: "http://go.dev/doc/go1.27"}, {URL: "https://unlisted.invalid/x"}}
	})
	if _, err := r.Retrieve(t.Context(), webPolicy(), "Golang releases Go 1.27", "", webClaims); !errors.Is(err, ErrNoEvidence) {
		t.Fatal(err)
	}
}

func TestWebRetrieverPropagatesSearchFailureAndCancellation(t *testing.T) {
	failure := errors.New("synthetic search failure")
	r := NewWebRetriever(func(context.Context, string, int) ([]SearchResult, error) { return nil, failure })
	if _, err := r.Retrieve(t.Context(), webPolicy(), "Title", "", webClaims); !errors.Is(err, failure) {
		t.Fatal(err)
	}
	r, _ = webFixture(t, map[string]string{"https://go.dev/doc/go1.27": releasePage}, func(string) []SearchResult {
		return []SearchResult{{URL: "https://go.dev/doc/go1.27"}}
	})
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := r.Retrieve(ctx, webPolicy(), "Golang releases Go 1.27", "", webClaims); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestSearchQueriesAreBoundedAndDerivedFromDisplayedText(t *testing.T) {
	queries := searchQueries(strings.Repeat("Título longo ", 20), "First sentence here. Second sentence ignored.")
	if len(queries) != 2 || utf8.RuneCountInString(queries[0]) != 128 || queries[1] != "First sentence here." {
		t.Fatalf("%q", queries)
	}
	if got := searchQueries("Only title", ""); len(got) != 1 {
		t.Fatalf("%q", got)
	}
}

func TestSelectPassagesIsBoundedAndRequiresATerm(t *testing.T) {
	text := strings.Repeat("filler ", 400) + "Go 1.27 adds JSON. " + strings.Repeat("more ", 400) + "CVE-2026-1234 fixed. " + strings.Repeat("tail ", 400) + "Golang end."
	got := selectPassages(text, []string{"Golang", "CVE-2026-1234", "1.27", "absent"})
	if !strings.Contains(got, "Go 1.27") || !strings.Contains(got, "CVE-2026-1234") || !strings.Contains(got, "Golang") {
		t.Fatalf("missing passages: %q", got)
	}
	if utf8.RuneCountInString(got) > maxWebExcerptRunes || strings.Count(got, " … ") != 2 {
		t.Fatalf("unbounded excerpt (%d runes)", utf8.RuneCountInString(got))
	}
	if selectPassages(text, []string{"absent", "x"}) != "" {
		t.Fatal("unrelated page produced an excerpt")
	}
}

func TestWebTargetsRecheckTheRegistry(t *testing.T) {
	for _, raw := range []string{"https://go.dev/doc?x=1", "https://go.dev/a/../b", "https://unlisted.invalid/", "https://go.dev/%2e%2e/"} {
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

package trustedevidence

import (
	"strings"
	"testing"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/verification"
)

func TestEntriesAreConsistent(t *testing.T) {
	seen := map[string]bool{}
	for _, e := range entries {
		key := e.Host + e.PathPrefix
		if seen[key] {
			t.Fatalf("duplicate entry %s", key)
		}
		seen[key] = true
		if e.Host != strings.ToLower(e.Host) || strings.Contains(e.Host, "/") || verification.RegistrableDomain("https://"+e.Host+"/") == "" {
			t.Fatalf("invalid host %q", e.Host)
		}
		if e.PathPrefix != "" && (!strings.HasPrefix(e.PathPrefix, "/") || !strings.HasSuffix(e.PathPrefix, "/")) {
			t.Fatalf("path prefix must be a full segment: %q", e.PathPrefix)
		}
		switch e.Tier {
		case primary:
			if e.Subject == "" || e.Subject != strings.TrimSpace(e.Subject) {
				t.Fatalf("primary entry %s needs a subject", key)
			}
		case authority, research, outlet:
			if e.Subject != "" || len(e.Aliases) != 0 {
				t.Fatalf("non-primary entry %s cannot speak for a subject", key)
			}
		default:
			t.Fatalf("unknown tier for %s", key)
		}
	}
}

func TestLookupClassifiesByMostSpecificEntry(t *testing.T) {
	cases := []struct {
		url, tier, domain, subject string
	}{
		{"https://go.dev/doc/go1.27", primary, "go.dev", "Go"},
		{"https://github.com/golang/go/releases/tag/go1.27", primary, "github.com", "Go"},
		{"https://github.com/advisories/GHSA-xxxx", authority, "github.com", ""},
		{"https://www.postgresql.org/about/news/", primary, "postgresql.org", "PostgreSQL"},
		{"https://NVD.nist.gov/vuln/detail/CVE-2026-0001", authority, "nist.gov", ""},
		{"https://arxiv.org/abs/2612.00001", research, "arxiv.org", ""},
		{"https://spectrum.ieee.org/some-story", outlet, "ieee.org", ""},
		{"https://ieeexplore.ieee.org/document/1", research, "ieee.org", ""},
		{"https://news.tecnoblog.net/x", outlet, "tecnoblog.net", ""},
		{"https://huggingface.co/blog/release", primary, "huggingface.co", "Hugging Face"},
	}
	for _, tc := range cases {
		got, ok := Lookup(tc.url)
		if !ok || got.Tier != tc.tier || got.Domain != tc.domain || got.Subject != tc.subject {
			t.Fatalf("%s: got %+v ok=%v", tc.url, got, ok)
		}
	}
}

func TestLookupRejectsUnlistedOrUnsafeURLs(t *testing.T) {
	for _, raw := range []string{
		"https://github.com/someone/fork-of-go",   // shared host without an entry
		"https://huggingface.co/someone/model",    // only the blog speaks for the company
		"https://go.dev.attacker.invalid/doc",     // suffix tricks
		"https://evilgo.dev/doc",                  // not a subdomain
		"http://go.dev/doc/go1.27",                // not HTTPS
		"https://user@go.dev/doc",                 // credentials
		"https://go.dev:8443/doc",                 // explicit port
		"https://unlisted-blog.invalid/go-1-27",   // never admitted
		"https://github.com/golangfake/go",        // prefix must match a full segment
		"https://github.com/kubernetesx/releases", // prefix must match a full segment
	} {
		if got, ok := Lookup(raw); ok {
			t.Fatalf("%s admitted as %+v", raw, got)
		}
	}
}

func TestSubjectForResolvesAliases(t *testing.T) {
	c, ok := Lookup("https://go.dev/blog/go1.27")
	if !ok {
		t.Fatal("go.dev not admitted")
	}
	if got := c.SubjectFor("golang"); got != "Golang" {
		t.Fatal(got)
	}
	if got := c.SubjectFor("Rust"); got != "Go" {
		t.Fatal("unrelated subject must not borrow an alias", got)
	}
	if !verification.SameSubject(c.SubjectFor("Go"), "Go") {
		t.Fatal("canonical subject must match itself")
	}
}

// Every classification must produce evidence the verification contract accepts.
func TestClassificationsSatisfyEvidenceContract(t *testing.T) {
	for _, e := range entries {
		prefix := e.PathPrefix
		if prefix == "" {
			prefix = "/"
		}
		raw := "https://" + e.Host + prefix + "document"
		c, ok := Lookup(raw)
		if !ok {
			t.Fatalf("entry %s%s does not match itself", e.Host, e.PathPrefix)
		}
		title := "Synthetic claim."
		subject := ""
		if c.Tier == primary {
			title = c.Subject + " synthetic claim."
			subject = c.Subject
		}
		r := verification.Request{ArticleID: 1, ContentVersion: 1, Title: title,
			Claims: []verification.Claim{{ID: "c", Field: "title", End: len(title), Kind: verification.KindGeneralFact}},
			Evidence: []verification.Evidence{{ID: "e", URL: raw, Text: "Synthetic evidence.", RetrievedAt: fixedTime,
				Admitted: true, Primary: c.Tier == primary, Tier: c.Tier, Domain: c.Domain, Subject: subject}}}
		if err := r.Validate(); err != nil {
			t.Fatalf("%s: %v", raw, err)
		}
	}
}

var fixedTime = time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC)

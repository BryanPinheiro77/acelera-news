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
		key := e.Host + strings.Join(e.Paths, ",") + "!" + strings.Join(e.Exclude, ",")
		if seen[key] {
			t.Fatalf("duplicate entry %s", key)
		}
		seen[key] = true
		if e.Host != strings.ToLower(e.Host) || strings.HasPrefix(e.Host, "www.") || strings.Contains(e.Host, "/") ||
			verification.RegistrableDomain(siteURL(e.Host, "/")) == "" {
			t.Fatalf("invalid host %q", e.Host)
		}
		for _, p := range append(append([]string{}, e.Paths...), e.Exclude...) {
			if !strings.HasPrefix(p, "/") || len(p) < 2 {
				t.Fatalf("invalid path %q on %s", p, e.Host)
			}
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

// Hosts where outsiders publish must only be admitted on owner-controlled
// paths that end at a full segment, so /openai/ cannot match /openai-fake.
// GitHub's own advisory IDs are the one deliberate partial segment.
func TestSharedHostsAreScoped(t *testing.T) {
	shared := SharedHosts
	for _, e := range entries {
		if !shared[e.Host] {
			continue
		}
		if len(e.Paths) == 0 {
			t.Fatalf("%s must never be admitted without paths", e.Host)
		}
		for _, p := range e.Paths {
			if !strings.HasSuffix(p, "/") && p != "/advisories/GHSA-" {
				t.Fatalf("%s path %q must end at a full segment", e.Host, p)
			}
		}
	}
}

func TestLookupClassifiesByMostSpecificEntry(t *testing.T) {
	cases := []struct {
		url, tier, domain, subject string
	}{
		{"https://go.dev/doc/go1.27", primary, "go.dev", "Go"},
		{"https://www.go.dev/blog/go1.27", primary, "go.dev", "Go"},
		{"https://github.com/kubernetes/kubernetes/releases/tag/v1.38.0", primary, "github.com", "Kubernetes"},
		{"https://github.com/advisories/GHSA-xxxx-yyyy-zzzz", authority, "github.com", ""},
		{"https://www.postgresql.org/docs/release/18.1/", primary, "postgresql.org", "PostgreSQL"},
		{"https://NVD.nist.gov/vuln/detail/CVE-2026-0001", authority, "nist.gov", ""},
		{"https://arxiv.org/abs/2612.00001", research, "arxiv.org", ""},
		{"https://lwn.net/Articles/1000000/", outlet, "lwn.net", ""},
		{"https://ieeexplore.ieee.org/document/1", research, "ieee.org", ""},
		{"https://tecnoblog.net/noticias/x/", outlet, "tecnoblog.net", ""},
		{"https://devblogs.microsoft.com/typescript/announcing-typescript-6/", primary, "microsoft.com", "TypeScript"},
		{"https://devblogs.microsoft.com/dotnet/announcing-dotnet-11/", primary, "microsoft.com", ".NET"},
		{"https://devblogs.microsoft.com/visualstudio/release/", primary, "microsoft.com", "Microsoft"},
		{"https://www.gov.br/anpd/pt-br/assuntos/noticias/x", primary, "www.gov.br", "ANPD"},
		{"https://apnews.com/article/tech-x", outlet, "apnews.com", ""},
		// v5 newsrooms, on article URLs rather than their listings.
		{"https://www.positivotecnologia.com.br/positivo-tecnologia-apresenta-linha-de-notebooks-pensados-para-simplificar-a-rotina-dos-usuarios-mexicanos/", primary, "positivotecnologia.com.br", "Positivo Tecnologia"},
		{"https://www.uber.com/us/en/newsroom/youber-2026/", primary, "uber.com", "Uber"},
		{"https://waymo.com/blog/2026/12/2026-year-in-review/", primary, "waymo.com", "Waymo"},
		{"https://www.crowdstrike.com/en-us/press-releases/crowdstrike-named-market-shaper-gartner-emerging-market-quadrant-ai-trism-services", primary, "crowdstrike.com", "CrowdStrike"},
		{"https://www.paloaltonetworks.com/company/press/2026/palo-alto-networks-to-acquire-clutch-security", primary, "paloaltonetworks.com", "Palo Alto Networks"},
		{"https://www.gov.br/anatel/pt-br/assuntos/noticias/x", primary, "www.gov.br", "Anatel"},
	}
	for _, tc := range cases {
		got, ok := Lookup(tc.url)
		if !ok || got.Tier != tc.tier || got.Domain != tc.domain || got.Subject != tc.subject {
			t.Fatalf("%s: got %+v ok=%v", tc.url, got, ok)
		}
	}
}

// v5 entries stay scoped: other paths and subdomains of these sites do not
// speak for the company.
func TestCompanyNewsroomsStayScoped(t *testing.T) {
	for _, url := range []string{
		"https://www.uber.com/us/en/ride/",
		"https://www.crowdstrike.com/en-us/platform/",
		"https://www.paloaltonetworks.com/cyberpedia/what-is-a-firewall",
		"https://www.totvs.com/produtos/",
		"https://loja.positivotecnologia.com.br/notebook",
		"https://www.gov.br/anatel/pt-br/regulado/",
		"https://waymo.com/careers/",
	} {
		if got, ok := Lookup(url); ok {
			t.Fatalf("%s admitted as %+v", url, got)
		}
	}
}

func TestLookupRejectsUserContentUnlistedAndUnsafeURLs(t *testing.T) {
	for _, raw := range []string{
		"https://pkg.go.dev/example.com/fake",                           // anyone can publish a module
		"https://github.com/golang/go/issues/1",                         // anyone can write issues
		"https://github.com/kubernetes/kubernetes/pull/1",               // anyone can open pull requests
		"https://github.com/kubernetes/kubernetes/discussions/1",        // community discussions
		"https://github.com/someone/fork-of-go",                         // shared host without an entry
		"https://huggingface.co/blog/someone/post",                      // community blog posts
		"https://answers.microsoft.com/en-us/x",                         // forum on a subject's domain
		"https://discussions.apple.com/thread/1",                        // forum on a subject's domain
		"https://community.openai.com/t/x",                              // forum on a subject's domain
		"https://www.postgresql.org/about/news/third-party-release/",    // third-party news
		"https://www.postgresql.org/message-id/x",                       // mailing list archive
		"https://apnews.com/press-release/x",                            // paid wire release
		"https://www.bloomberg.com/press-releases/x",                    // paid wire release
		"https://news.tecnoblog.net/x",                                  // subdomains do not inherit
		"https://huggingface.co/changelog-fake/model",                   // look-alike user namespace
		"https://github.com/kubernetes/kubernetes/issues/1",             // trackers stay out
		"https://kubernetes.io/blog/2026/12/01/community-post/",         // community-written blog
		"https://canaltech.com.br/apps/publieditorial/",                 // paid posts in normal paths
		"https://www.sec.gov/Archives/edgar/data/1/x.htm",               // filer-resolved sources deferred
		"https://layoffs.fyi/",                                          // crowd-sourced tracker
		"https://www.theregister.com/2026/12/01/sponsored_feature/",     // paid features share article paths
		"https://www.technologyreview.com/2026/07/02/1138433/insights/", // paid Insights share article paths
		"https://arstechnica.com/civis/threads/x/",                      // reader forum
		"https://go.dev.attacker.invalid/doc/x",                         // suffix tricks
		"https://evilgo.dev/doc/x",                                      // not the host
		"http://go.dev/doc/go1.27",                                      // not HTTPS
		"https://user@go.dev/doc/x",                                     // credentials
		"https://go.dev:8443/doc/x",                                     // explicit port
		"https://go.dev./doc/x",                                         // trailing dot
		"https://unlisted-blog.invalid/go-1-27",                         // never admitted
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
		prefix := "/"
		if len(e.Paths) > 0 {
			prefix = e.Paths[0]
		}
		raw := siteURL(e.Host, prefix+"document")
		c, ok := Lookup(raw)
		if !ok {
			t.Fatalf("entry %s%s does not match itself", e.Host, prefix)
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

// siteURL builds an HTTPS URL for an entry host. A host that is itself a
// public suffix (gov.br) is only reachable as www.<host>.
func siteURL(host, path string) string {
	if verification.RegistrableDomain("https://"+host+"/") == "" {
		host = "www." + host
	}
	return "https://" + host + path
}

func TestLocalePrefixesOnCompanySitesOnly(t *testing.T) {
	if c, ok := Lookup("https://aws.amazon.com/cn/blogs/opensource/agent-tokenomics/"); !ok || c.Subject != "AWS" {
		t.Fatalf("locale-prefixed AWS blog not admitted: %+v %v", c, ok)
	}
	if c, ok := Lookup("https://about.gitlab.com/ja-jp/blog/x/"); ok && c.Subject != "GitLab" {
		t.Fatalf("unexpected %+v", c)
	}
	for _, raw := range []string{
		"https://github.com/ja/kubernetes/kubernetes/releases/", // a user namespace, not a locale
		"https://aws.amazon.com/cn/marketplace/x/",              // locale does not widen paths
		"https://aws.amazon.com/xyz/blogs/aws/x/",               // not a locale segment
	} {
		if c, ok := Lookup(raw); ok {
			t.Fatalf("%s admitted as %+v", raw, c)
		}
	}
}

func TestSiteForFindsOwnedNonSharedHosts(t *testing.T) {
	if host, ok := SiteFor("aws"); !ok || host != "aws.amazon.com" {
		t.Fatal(host, ok)
	}
	if host, ok := SiteFor("Golang"); !ok || host != "go.dev" {
		t.Fatal(host, ok)
	}
	if host, ok := SiteFor("Unknown Vendor"); ok {
		t.Fatal("unknown subject has a site", host)
	}
	for _, e := range entries {
		if host, ok := SiteFor(e.Subject); e.Tier == primary && ok && SharedHosts[host] {
			t.Fatalf("site search directed at shared host %s", host)
		}
	}
}

func TestForgeUserContentNeverSpeaksForTheOwner(t *testing.T) {
	if c, ok := Lookup("https://github.com/Netflix/ja"); !ok || c.Subject != "Netflix" {
		t.Fatalf("Netflix repository not admitted: %+v %v", c, ok)
	}
	for _, raw := range []string{
		"https://github.com/Netflix/ja/issues/12",
		"https://github.com/Netflix/ja/pull/3",
		"https://github.com/Netflix/ja/discussions/7",
		"https://github.com/Netflix/ja/wiki/Home",
		"https://github.com/kubernetes/kubernetes/releases/../issues/1",
	} {
		if _, ok := Lookup(raw); ok {
			t.Fatalf("%s admitted", raw)
		}
	}
	for raw, subject := range map[string]string{
		"https://learn.microsoft.com/en-us/azure/virtual-machines/boot-diagnostics":                                           "Microsoft Azure",
		"https://techcommunity.microsoft.com/blog/azurecompute/announcing-public-preview-for-windows-remote-recovery/4576401": "Microsoft",
		"https://huggingface.co/docs/hub/containers":                                                                          "Hugging Face",
		"https://developer.paypal.com/community/blog/PayPal_MCP_Gateway/":                                                     "PayPal",
		"https://docs.aws.amazon.com/AmazonECR/latest/userguide/blob-mounting.html":                                           "AWS",
	} {
		if c, ok := Lookup(raw); !ok || c.Subject != subject {
			t.Fatalf("%s: %+v %v", raw, c, ok)
		}
	}
}

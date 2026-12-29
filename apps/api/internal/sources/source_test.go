package sources

import (
	"strings"
	"testing"
)

func TestAdmittedArticleURLs(t *testing.T) {
	source, err := Find("infoq")
	if err != nil {
		t.Fatal(err)
	}
	for _, raw := range []string{
		"http://www.infoq.com/news/example", "https://infoq.com.attacker.invalid/news/fixture",
		"https://www.infoq.com@attacker.invalid/", "https://user@www.infoq.com/", "javascript:alert(1)",
		"https://www.infoq.com:444/", "//www.infoq.com/news/fixture",
	} {
		if _, err := source.ArticleURL(raw); err == nil {
			t.Errorf("accepted unadmitted URL %q", raw)
		}
	}
	got, err := source.ArticleURL("https://WWW.INFOQ.COM/news/fixture/?page=1#section")
	if err != nil || got != "https://www.infoq.com/news/fixture/?page=1" {
		t.Fatalf("got %q, %v", got, err)
	}
	if _, err := Find("arbitrary-source"); err == nil {
		t.Fatal("unadmitted source accepted")
	}
}

func TestRegistryIsConsistent(t *testing.T) {
	ids, feeds := map[string]bool{}, map[string]bool{}
	for _, source := range registry {
		if source.ID == "" || ids[source.ID] || source.ID != strings.ToLower(source.ID) {
			t.Fatalf("invalid or duplicate id %q", source.ID)
		}
		ids[source.ID] = true
		for _, raw := range []string{source.FeedURL, source.WebsiteURL, source.PermissionURL} {
			if !strings.HasPrefix(raw, "https://") {
				t.Fatalf("%s: %q must be HTTPS", source.ID, raw)
			}
		}
		if feeds[source.FeedURL] {
			t.Fatalf("%s: duplicate feed", source.ID)
		}
		feeds[source.FeedURL] = true
		if source.Language != "en" && source.Language != "pt-BR" {
			t.Fatalf("%s: unexpected language %q", source.ID, source.Language)
		}
		if len(source.ArticleHosts) == 0 {
			t.Fatalf("%s: no article hosts", source.ID)
		}
		for _, host := range source.ArticleHosts {
			if host != strings.ToLower(host) || strings.Contains(host, "/") {
				t.Fatalf("%s: invalid host %q", source.ID, host)
			}
		}
		for _, p := range append(append([]string{}, source.IncludePaths...), source.ExcludePaths...) {
			if !strings.HasPrefix(p, "/") || !strings.HasSuffix(p, "/") {
				t.Fatalf("%s: path %q must be a full segment", source.ID, p)
			}
		}
		for _, c := range source.ExcludeCategories {
			if c != strings.ToLower(c) || c == "" {
				t.Fatalf("%s: category filters are lowercase substrings", source.ID)
			}
		}
		if found, err := Find(source.ID); err != nil || found.ID != source.ID {
			t.Fatal(source.ID, err)
		}
	}
	if len(AdmittedIDs()) != len(registry) {
		t.Fatal("AdmittedIDs out of sync")
	}
}

func TestAdmitsItemAppliesEditorialFilters(t *testing.T) {
	cases := []struct {
		source, url, title string
		categories         []string
		admit              bool
		author             string
	}{
		{"tecnoblog", "https://tecnoblog.net/noticias/x/", "Notícia", nil, true, ""},
		{"tecnoblog", "https://tecnoblog.net/achados/oferta/", "Oferta", nil, false, ""},
		{"tecnoblog", "https://tecnoblog.net/publieditoriais/x/", "Publi", nil, false, ""},
		{"lwn", "https://lwn.net/Articles/1000/", "[$] Subscriber feature", nil, false, ""},
		{"lwn", "https://lwn.net/Articles/1001/", "OpenWrt changes its security policy", nil, true, ""},
		{"thenewstack", "https://thenewstack.io/x/", "Story", []string{"AI", "sponsor-vendor"}, false, ""},
		{"thenewstack", "https://thenewstack.io/y/", "Story", []string{"AI"}, true, ""},
		{"neofeed", "https://neofeed.com.br/negocios/x/", "Story", []string{"Branded Content"}, false, ""},
		{"neofeed", "https://neofeed.com.br/brand-stories/x/", "Story", nil, false, ""},
		{"techcrunch", "https://techcrunch.com/sponsored/x/", "Story", nil, false, ""},
		{"techcrunch", "https://techcrunch.com/2026/12/15/x/", "Story", nil, true, ""},
		{"mobiletime", "https://www.mobiletime.com.br/colunistas/x/", "Coluna", nil, false, ""},
		{"infoq", "https://www.infoq.com/news/x/", "Story", []string{"Sponsored by nobody"}, true, ""},
		{"bleepingcomputer", "https://www.bleepingcomputer.com/news/security/backup-msp-stack/", "Backup is a security control", []string{"Security"}, false, "Sponsored by Kaseya"},
		{"bleepingcomputer", "https://www.bleepingcomputer.com/news/security/real-incident/", "Real incident", []string{"Security"}, true, "Bill Toulas"},
		{"lwn", "https://lwn.net/Articles/1002/", "Security updates for Monday", nil, false, ""},
		{"convergenciadigital", "https://convergenciadigital.com.br/opiniao/x/", "Coluna", []string{"Opinião"}, false, ""},
		{"convergenciadigital", "https://convergenciadigital.com.br/governo/x/", "Notícia", []string{"Governo"}, true, ""},
		{"openai", "https://openai.com/index/new-model/", "Introducing a model", []string{"Release"}, true, ""},
		{"openai", "https://openai.com/index/customer-story/", "How a startup uses ChatGPT", []string{"Startup"}, false, ""},
		{"openai", "https://openai.com/business/guides-and-resources/x/", "Guide", nil, false, ""},
		{"google-deepmind", "https://deepmind.google/blog/x/", "Research", nil, true, ""},
		{"meta-newsroom", "https://about.fb.com/news/2026/12/x/", "Announcement", []string{"AI"}, true, ""},
	}
	for _, tc := range cases {
		source, err := Find(tc.source)
		if err != nil {
			t.Fatal(err)
		}
		if got := source.AdmitsItem(tc.url, tc.title, tc.author, tc.categories); got != tc.admit {
			t.Fatalf("%s %s: got %v", tc.source, tc.url, got)
		}
	}
}

func TestDefaultTopicsUseTheCatalog(t *testing.T) {
	catalog := map[string]bool{"ai": true, "security": true, "development": true, "science": true, "open-source": true, "web": true}
	for _, s := range registry {
		for _, topic := range s.DefaultTopics {
			if !catalog[topic] {
				t.Fatalf("%s: unknown default topic %q", s.ID, topic)
			}
		}
	}
}

// News sources get bodies (ADR 0058) and primary sources explanations
// (ADR 0064), unless they opt out.
func TestArticleBodiesCoverSourcesThatHaveNotOptedOut(t *testing.T) {
	ids := ArticleBodyIDs()
	if len(ids) != len(AdmittedIDs())+len(PrimaryIDs()) {
		t.Fatal("a source is unexpectedly opted out")
	}
	for _, id := range []string{ids[0], ArxivSourceID, KEVSourceID, "sbc-sbseg"} {
		if !AllowsArticleBody(id) {
			t.Fatalf("%s refused", id)
		}
	}
	if AllowsArticleBody("unknown") {
		t.Fatal("unknown source allowed")
	}
	saved, savedPrimary := registry[0], primary[0]
	t.Cleanup(func() { registry[0], primary[0] = saved, savedPrimary })
	registry[0].NoArticleBody, primary[0].NoArticleBody = true, true
	if AllowsArticleBody(saved.ID) || AllowsArticleBody(savedPrimary.ID) || len(ArticleBodyIDs()) != len(ids)-2 {
		t.Fatal("opt-out ignored")
	}
}

func TestOfficialFeedsAreTheLabAnnouncementSources(t *testing.T) {
	for id, want := range map[string]bool{"openai": true, "google-deepmind": true, "meta-newsroom": true,
		"infoq": false, "unknown-source": false} {
		if got := IsOfficial(id); got != want {
			t.Errorf("%s: %v", id, got)
		}
	}
	for _, source := range registry {
		if source.Official && IsPrimary(source.ID) {
			t.Errorf("%s is both official and primary", source.ID)
		}
	}
}

func TestStoryHostsStayWithThePublisher(t *testing.T) {
	for host, want := range map[string]string{
		"deepmind.google": "deepmind.google,deepmind.google,blog.google",
		"openai.com":      "openai.com,openai.com",
		"unknown.example": "unknown.example",
	} {
		if got := strings.Join(StoryHosts(host), ","); got != want {
			t.Errorf("%s: %s", host, got)
		}
	}
}

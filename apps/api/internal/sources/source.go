package sources

import (
	"errors"
	"net/url"
	"strings"
	"time"
)

// Source is an explicitly admitted publisher, not an arbitrary user-supplied URL.
// The filters keep sponsored, affiliate and subscriber-only items out of the
// candidate pipeline; they never widen what ArticleURL accepts.
type Source struct {
	ID                    string
	PermissionURL         string
	Name                  string
	FeedURL               string
	WebsiteURL            string
	Language              string
	ArticleHosts          []string
	MinCollectionInterval time.Duration
	IncludePaths          []string // When set, article paths must start with one of these.
	ExcludePaths          []string
	ExcludeCategories     []string // Lowercase substrings of feed item categories.
	SkipTitlePrefixes     []string
	SummaryLimit          int  // Characters kept from the feed summary; 0 means the collector default.
	TrailingByline        bool // The feed appends "By <author>" to each summary; the author is stored separately.
	// DefaultTopics classify a story until verification classifies it
	// (issue: feed classification). IDs from the articles topic catalog.
	DefaultTopics []string
	// ContentType is "paper" for sources that only publish papers; empty
	// means news, classified further by verification.
	ContentType string
	// PeerReviewed marks sources whose papers passed peer review before
	// publication (conference proceedings), unlike preprints.
	PeerReviewed bool
	// MaxItemAge drops feed items published longer ago (or undated), for
	// feeds that keep their whole archive; 0 keeps every item.
	MaxItemAge time.Duration
	// Official marks a company's own announcement feed (ADR 0059): its page
	// is the primary source for the story, so an unconfirmed announcement is
	// published credited as an official announcement.
	Official bool
	// RedirectHosts are other hosts of the same publisher that its story
	// pages redirect to (ADR 0058), for example Google DeepMind posts moving
	// to blog.google. Reading a story may follow redirects to these hosts and
	// to ArticleHosts only.
	RedirectHosts []string
	// NoArticleBody opts a source out of AI-written bodies (ADR 0058) or
	// explanations (ADR 0064), for example after a publisher or arXiv
	// objects. Stored texts stop showing too.
	NoArticleBody bool
}

// sponsoredAuthors marks paid posts that publishers place in ordinary news
// paths and flag only in the byline ("Sponsored by Kaseya"). Applies to every source.
var sponsoredAuthors = []string{"sponsored by", "patrocinado por", "apresentado por", "brand studio", "partner content"}

// registry holds every admitted news source (docs/SOURCES.md). Reuse follows
// ADR 0035: title, a bounded summary, attribution and a link back.
var registry = []Source{
	{ID: "infoq", DefaultTopics: []string{"development"}, PermissionURL: "https://www.infoq.com/guidelines/", Name: "InfoQ", FeedURL: "https://feed.infoq.com/",
		WebsiteURL: "https://www.infoq.com/", Language: "en", ArticleHosts: []string{"www.infoq.com", "infoq.com"}, TrailingByline: true},
	{ID: "techcrunch", PermissionURL: "https://techcrunch.com/rss-terms-of-use", Name: "TechCrunch", FeedURL: "https://techcrunch.com/feed/",
		WebsiteURL: "https://techcrunch.com/", Language: "en", ArticleHosts: []string{"techcrunch.com"},
		ExcludePaths:      []string{"/sponsor/", "/sponsored/", "/events/"},
		ExcludeCategories: []string{"techcrunch events", "tc sessions", "disrupt 20", "sponsored"}},
	{ID: "lwn", DefaultTopics: []string{"open-source"}, PermissionURL: "https://lwn.net/op/FAQ.lwn", Name: "LWN.net", FeedURL: "https://lwn.net/headlines/rss",
		WebsiteURL: "https://lwn.net/", Language: "en", ArticleHosts: []string{"lwn.net"},
		IncludePaths: []string{"/Articles/"}, SkipTitlePrefixes: []string{"[$]", "Security updates for"}, SummaryLimit: 400},
	{ID: "cisa-news", DefaultTopics: []string{"security"}, PermissionURL: "https://www.cisa.gov/notification", Name: "CISA", FeedURL: "https://www.cisa.gov/news.xml",
		WebsiteURL: "https://www.cisa.gov/", Language: "en", ArticleHosts: []string{"www.cisa.gov", "cisa.gov"},
		IncludePaths: []string{"/news-events/"}},
	{ID: "therecord", DefaultTopics: []string{"security"}, PermissionURL: "https://www.recordedfuture.com/legal/terms-of-use", Name: "The Record", FeedURL: "https://therecord.media/feed",
		WebsiteURL: "https://therecord.media/", Language: "en", ArticleHosts: []string{"therecord.media"}},
	{ID: "securityweek", DefaultTopics: []string{"security"}, PermissionURL: "https://www.securityweek.com/", Name: "SecurityWeek", FeedURL: "https://www.securityweek.com/feed/",
		WebsiteURL: "https://www.securityweek.com/", Language: "en", ArticleHosts: []string{"www.securityweek.com", "securityweek.com"},
		ExcludeCategories: []string{"sponsor", "webinar", "virtual event"}},
	{ID: "bleepingcomputer", DefaultTopics: []string{"security"}, PermissionURL: "https://www.bleepingcomputer.com/user-agreement/", Name: "BleepingComputer",
		FeedURL: "https://www.bleepingcomputer.com/feed/", WebsiteURL: "https://www.bleepingcomputer.com/", Language: "en",
		ArticleHosts: []string{"www.bleepingcomputer.com", "bleepingcomputer.com"}, IncludePaths: []string{"/news/"},
		ExcludePaths: []string{"/news/deals/", "/news/sponsored/"}},
	{ID: "thenewstack", DefaultTopics: []string{"development"}, PermissionURL: "https://thenewstack.io/terms-of-use/", Name: "The New Stack", FeedURL: "https://thenewstack.io/feed/",
		WebsiteURL: "https://thenewstack.io/", Language: "en", ArticleHosts: []string{"thenewstack.io"},
		ExcludeCategories: []string{"sponsor"}},
	{ID: "tecnoblog", PermissionURL: "https://tecnoblog.net/sobre-o-tb/", Name: "Tecnoblog", FeedURL: "https://tecnoblog.net/feed/",
		WebsiteURL: "https://tecnoblog.net/", Language: "pt-BR", ArticleHosts: []string{"tecnoblog.net"},
		IncludePaths: []string{"/noticias/"}},
	{ID: "convergenciadigital", PermissionURL: "https://convergenciadigital.com.br/politica-de-privacidade-2/", Name: "Convergência Digital",
		FeedURL: "https://convergenciadigital.com.br/feed/", WebsiteURL: "https://convergenciadigital.com.br/", Language: "pt-BR",
		ArticleHosts: []string{"convergenciadigital.com.br", "www.convergenciadigital.com.br"},
		ExcludePaths: []string{"/especiais/", "/opiniao/"}, ExcludeCategories: []string{"patrocin", "publieditorial", "opinião"}},
	{ID: "mobiletime", PermissionURL: "https://www.mobiletime.com.br/politica-de-ia/", Name: "Mobile Time", FeedURL: "https://www.mobiletime.com.br/feed/",
		WebsiteURL: "https://www.mobiletime.com.br/", Language: "pt-BR", ArticleHosts: []string{"www.mobiletime.com.br", "mobiletime.com.br"},
		IncludePaths: []string{"/noticias/"}},
	{ID: "baguete", PermissionURL: "https://www.baguete.com.br/", Name: "Baguete", FeedURL: "https://www.baguete.com.br/rss/noticias/feed",
		WebsiteURL: "https://www.baguete.com.br/", Language: "pt-BR", ArticleHosts: []string{"www.baguete.com.br", "baguete.com.br"},
		IncludePaths: []string{"/noticias/"}},
	{ID: "neofeed", PermissionURL: "https://neofeed.com.br/termos-de-uso/", Name: "NeoFeed", FeedURL: "https://neofeed.com.br/feed/",
		WebsiteURL: "https://neofeed.com.br/", Language: "pt-BR", ArticleHosts: []string{"neofeed.com.br", "www.neofeed.com.br"},
		ExcludePaths: []string{"/brand-stories/"}, ExcludeCategories: []string{"branded content", "apresentado por"}},
	// Official AI lab announcements (ADR 0059): primary sources for model
	// releases, research and policy. Their feeds keep the whole archive.
	{ID: "openai", DefaultTopics: []string{"ai"}, PermissionURL: "https://openai.com/policies/row-terms-of-use/", Name: "OpenAI",
		FeedURL: "https://openai.com/news/rss.xml", WebsiteURL: "https://openai.com/news/", Language: "en",
		ArticleHosts: []string{"openai.com"}, IncludePaths: []string{"/index/"}, ExcludeCategories: []string{"startup", "guides"},
		MaxItemAge: officialFeedAge, Official: true},
	{ID: "google-deepmind", DefaultTopics: []string{"ai"}, PermissionURL: "https://policies.google.com/terms", Name: "Google DeepMind",
		FeedURL: "https://deepmind.google/blog/rss.xml", WebsiteURL: "https://deepmind.google/blog/", Language: "en",
		ArticleHosts: []string{"deepmind.google"}, IncludePaths: []string{"/blog/"}, MaxItemAge: officialFeedAge, Official: true,
		RedirectHosts: []string{"blog.google"}},
	{ID: "meta-newsroom", PermissionURL: "https://about.meta.com/legal/", Name: "Meta",
		FeedURL: "https://about.fb.com/feed/", WebsiteURL: "https://about.fb.com/news/", Language: "en",
		ArticleHosts: []string{"about.fb.com"}, IncludePaths: []string{"/news/"}, MaxItemAge: officialFeedAge, Official: true},
}

// officialFeedAge bounds the first collection of archive-sized feeds.
const officialFeedAge = 14 * 24 * time.Hour

// AdmittedIDs lists every admitted news source, for queries that must stay
// within the registry.
func AdmittedIDs() []string {
	ids := make([]string, 0, len(registry))
	for _, source := range registry {
		ids = append(ids, source.ID)
	}
	return ids
}

// ArticleBodyIDs lists the sources whose items get AI-written text: news
// sources get bodies (ADR 0058), primary sources explanations (ADR 0064).
func ArticleBodyIDs() []string {
	ids := []string{}
	for _, source := range append(append([]Source{}, registry...), primary...) {
		if !source.NoArticleBody {
			ids = append(ids, source.ID)
		}
	}
	return ids
}

// AllowsArticleBody reports whether an item's AI-written text may be shown:
// an admitted news or primary source that has not opted out.
func AllowsArticleBody(id string) bool {
	source, err := Find(id)
	return err == nil && !source.NoArticleBody
}

// IsOfficial reports whether id is an admitted official announcement feed.
func IsOfficial(id string) bool {
	source, err := Find(id)
	return err == nil && source.Official
}

func Find(id string) (Source, error) {
	for _, source := range registry {
		if source.ID == id {
			return source, nil
		}
	}
	for _, source := range primary {
		if source.ID == id {
			return source, nil
		}
	}
	return Source{}, errors.New("source is not admitted")
}

// AdmitsItem applies the source's path, category, title and byline filters to
// an article URL already accepted by ArticleURL.
func (s Source) AdmitsItem(canonicalURL, title, author string, categories []string) bool {
	lowerAuthor := strings.ToLower(author)
	for _, marker := range sponsoredAuthors {
		if strings.Contains(lowerAuthor, marker) {
			return false
		}
	}
	u, err := url.Parse(canonicalURL)
	if err != nil {
		return false
	}
	if len(s.IncludePaths) > 0 && !hasPathPrefix(u.Path, s.IncludePaths) {
		return false
	}
	if hasPathPrefix(u.Path, s.ExcludePaths) {
		return false
	}
	for _, prefix := range s.SkipTitlePrefixes {
		if strings.HasPrefix(strings.TrimSpace(title), prefix) {
			return false
		}
	}
	for _, category := range categories {
		category = strings.ToLower(category)
		for _, excluded := range s.ExcludeCategories {
			if strings.Contains(category, excluded) {
				return false
			}
		}
	}
	return true
}

func hasPathPrefix(path string, prefixes []string) bool {
	for _, prefix := range prefixes {
		if strings.HasPrefix(path, prefix) {
			return true
		}
	}
	return false
}

func (s Source) ArticleURL(raw string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme != "https" || u.User != nil || u.Port() != "" || u.Hostname() == "" {
		return "", errors.New("article URL is not an admitted HTTPS address")
	}
	for _, host := range s.ArticleHosts {
		if strings.EqualFold(u.Hostname(), host) {
			u.Host = strings.ToLower(u.Host)
			u.Fragment = ""
			return u.String(), nil
		}
	}
	return "", errors.New("article host is not admitted")
}

// StoryHosts lists the hosts a story page at host may redirect to: the host
// itself and, for the source whose article hosts include it, those article
// hosts and its declared redirect hosts.
func StoryHosts(host string) []string {
	hosts := []string{host}
	for _, source := range registry {
		for _, article := range source.ArticleHosts {
			if article == host {
				hosts = append(hosts, source.ArticleHosts...)
				return append(hosts, source.RedirectHosts...)
			}
		}
	}
	return hosts
}

package sources

// Primary sources publish their own records: arXiv's authors describe their
// papers and CISA lists exploited vulnerabilities. Their items are published
// directly with a label, not checked against other sources (ADR 0047). They
// are not RSS feeds, so AdmittedIDs (feed collection and verification) leaves
// them out; Find admits them for reading and translation.
const (
	ArxivSourceID      = "arxiv"
	ArxivFeedURL       = "https://rss.arxiv.org/atom/cs.AI+cs.LG+cs.CL+cs.CR+cs.DB+cs.DC+cs.SE"
	ArxivWebsiteURL    = "https://arxiv.org/"
	ArxivPermissionURL = "https://info.arxiv.org/help/api/tou.html"
)

var primary = []Source{
	{ID: ArxivSourceID, Name: "arXiv", FeedURL: ArxivFeedURL, WebsiteURL: ArxivWebsiteURL, PermissionURL: ArxivPermissionURL,
		Language: "en", ArticleHosts: []string{"arxiv.org"}},
	{ID: KEVSourceID, Name: "CISA KEV", FeedURL: KEVFeedURL, WebsiteURL: KEVWebsiteURL, PermissionURL: KEVPermissionURL,
		Language: "en", ArticleHosts: []string{"www.cisa.gov", "nvd.nist.gov"}},
}

// PrimaryIDs are the primary sources the worker collects and publishes directly.
func PrimaryIDs() []string { return []string{ArxivSourceID, KEVSourceID} }

// IsPrimary reports whether id is a primary source.
func IsPrimary(id string) bool { return id == ArxivSourceID || id == KEVSourceID }

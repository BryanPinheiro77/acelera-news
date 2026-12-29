package sources

import "strings"

// Primary sources publish their own records: arXiv's and SBC's authors describe
// their papers and CISA lists exploited vulnerabilities. Their items are published
// directly with a label, not checked against other sources (ADR 0047). They
// are not RSS feeds, so AdmittedIDs (feed collection and verification) leaves
// them out; Find admits them for reading and translation.
const (
	ArxivSourceID      = "arxiv"
	ArxivFeedURL       = "https://rss.arxiv.org/atom/cs.AI+cs.LG+cs.CL+cs.CR+cs.DB+cs.DC+cs.SE"
	ArxivWebsiteURL    = "https://arxiv.org/"
	ArxivPermissionURL = "https://info.arxiv.org/help/api/tou.html"
)

// SBC OpenLib proceedings (ADR 0052): peer-reviewed papers of Brazilian
// Computer Society events, harvested over each event's OAI-PMH endpoint.
const (
	SBCWebsiteURL    = "https://sol.sbc.org.br/"
	SBCPermissionURL = "https://sol.sbc.org.br/index.php/indice/faq"
)

func sbcEvent(event, name string, topics ...string) Source {
	return Source{ID: "sbc-" + event, Name: name + " · SBC", FeedURL: "https://sol.sbc.org.br/index.php/" + event + "/oai",
		WebsiteURL: "https://sol.sbc.org.br/index.php/" + event, PermissionURL: SBCPermissionURL, Language: "pt-BR",
		ArticleHosts: []string{"sol.sbc.org.br"}, DefaultTopics: topics, ContentType: "paper", PeerReviewed: true}
}

var sbc = []Source{
	sbcEvent("sbseg", "SBSeg", "security"),
	sbcEvent("sbbd", "SBBD", "development"),
	sbcEvent("sbes", "SBES", "development"),
	sbcEvent("bracis", "BRACIS", "ai"),
	sbcEvent("eniac", "ENIAC", "ai"),
}

var primary = append([]Source{
	{ID: ArxivSourceID, Name: "arXiv", FeedURL: ArxivFeedURL, WebsiteURL: ArxivWebsiteURL, PermissionURL: ArxivPermissionURL,
		Language: "en", ArticleHosts: []string{"arxiv.org"}},
	{ID: KEVSourceID, Name: "CISA KEV", FeedURL: KEVFeedURL, WebsiteURL: KEVWebsiteURL, PermissionURL: KEVPermissionURL,
		Language: "en", ArticleHosts: []string{"www.cisa.gov", "nvd.nist.gov"}},
}, sbc...)

// PrimaryIDs are the primary sources the worker collects and publishes directly.
func PrimaryIDs() []string {
	ids := []string{}
	for _, source := range primary {
		ids = append(ids, source.ID)
	}
	return ids
}

// IsPrimary reports whether id is a primary source.
func IsPrimary(id string) bool {
	for _, source := range primary {
		if source.ID == id {
			return true
		}
	}
	return false
}

// SBCIDs are the SBC OpenLib event sources.
func SBCIDs() []string {
	ids := []string{}
	for _, source := range sbc {
		ids = append(ids, source.ID)
	}
	return ids
}

// PeerReviewed reports whether id's papers passed peer review before
// publication.
func PeerReviewed(id string) bool {
	source, err := Find(id)
	return err == nil && source.PeerReviewed
}

// IsSBC reports whether id is an SBC OpenLib event source.
func IsSBC(id string) bool { return strings.HasPrefix(id, "sbc-") && IsPrimary(id) }

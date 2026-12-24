package articles

import "time"

// Candidate contains permitted discovery metadata, never a full article mirror.
type Candidate struct {
	Research   *ResearchMetadata `json:"research,omitempty"`
	ExternalID string            `json:"external_id"`
	URL        string            `json:"original_url"`
	Title      string            `json:"title"`
	Summary    string            `json:"summary"`
	Author     string            `json:"author"`
	Language   string            `json:"original_language"`
	Published  *time.Time        `json:"published_at"`
	Updated    *time.Time        `json:"source_updated_at"`
}

type Article struct {
	ID int64 `json:"id"`
	Candidate
	ContentType      ContentType  `json:"content_type,omitempty"`
	Topics           []Topic      `json:"topics,omitempty"`
	CursorAfter      string       `json:"cursor_after,omitempty"`
	Reading          *FeedReading `json:"reading,omitempty"`
	SourceID         string       `json:"source_id"`
	SourceName       string       `json:"source_name"`
	CollectedAt      time.Time    `json:"collected_at"`
	LanguageEvidence string       `json:"language_evidence"`
	Validation       string       `json:"technical_validation"`
	EvidenceStatus   string       `json:"evidence_status"`
	// PartialSummary means the summary was reduced to its verified sentences
	// (ADR 0042); readers should say so.
	PartialSummary bool `json:"partial_summary,omitempty"`
	// PeerReviewed: the paper's source publishes only peer-reviewed papers.
	PeerReviewed bool `json:"peer_reviewed,omitempty"`
	// Confirmation tells readers how a news story was published (ADR 0057):
	// "confirmed" by other trusted sources, "reported" by its own trusted
	// outlet only, or "official" from a company's own announcement feed
	// (ADR 0059). Primary-source papers and advisories leave it empty.
	Confirmation string `json:"confirmation,omitempty"`
	// CatalogAdded is when CISA added a KEV advisory to its catalog
	// (YYYY-MM-DD). It is not a publication date (ADR 0032).
	CatalogAdded string `json:"catalog_added_at,omitempty"`
	// AnnouncedAt is when arXiv announced a paper in its feed. Papers carry
	// no publication date, and an announcement is not one either.
	AnnouncedAt *time.Time `json:"announced_at,omitempty"`
	// FeedAt orders the feed, newest first, with ties broken by ID: the date
	// the card shows (publication, arXiv announcement or catalog day), never
	// later than collection, truncated to the second.
	FeedAt *time.Time `json:"feed_at,omitempty"`
	// AlsoIn lists other sources' reports grouped under this story
	// (ADR 0067), first collected first, at most MaxAlsoIn.
	AlsoIn []AlsoIn `json:"also_in,omitempty"`
}

// MaxAlsoIn bounds the grouped reports listed with a story, and
// maxAlsoInName the characters of each source name, so the list adds a
// bounded number of bytes to every card.
const (
	MaxAlsoIn     = 5
	maxAlsoInName = 80
)

// AlsoIn is another source's report of the same story, read at its internal
// page, which links the original.
type AlsoIn struct {
	ID         int64  `json:"id"`
	SourceName string `json:"source_name"`
}

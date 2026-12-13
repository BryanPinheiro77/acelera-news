package articles

import (
	"encoding/json"
	"errors"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

const MaxAbstractCharacters = 32000

// ResearchMetadata keeps the original abstract outside the short card summary.
// Creator is preserved as supplied; commas do not reliably delimit people.
type ResearchMetadata struct {
	ID               string     `json:"id"`
	Version          int        `json:"version"`
	Abstract         string     `json:"abstract"`
	Authors          []string   `json:"authors"`
	Creator          string     `json:"creator"`
	Categories       []string   `json:"categories"`
	PrimaryCategory  string     `json:"primary_category"`
	LicenseURL       string     `json:"license_url"`
	DOI              string     `json:"doi"`
	JournalReference string     `json:"journal_reference"`
	AnnounceType     string     `json:"announce_type"`
	AnnouncedAt      *time.Time `json:"announced_at"`
	FeedGeneratedAt  time.Time  `json:"feed_generated_at"`
	EntryGeneratedAt *time.Time `json:"entry_generated_at"`
}

var modernPaperID = regexp.MustCompile(`^([0-9]{2})(0[1-9]|1[0-2])\.([0-9]{4,5})$`)
var legacyPaperID = regexp.MustCompile(`^[a-z][a-z-]*(\.[A-Z]{2})?/[0-9]{2}(0[1-9]|1[0-2])[0-9]{3}$`)
var paperCategory = regexp.MustCompile(`^[a-z][a-z-]*(\.[A-Z]{2})?$`)

func ValidPaperID(id string) bool {
	if len(id) > 64 {
		return false
	}
	if match := modernPaperID.FindStringSubmatch(id); match != nil {
		if strings.Trim(match[3], "0") == "" {
			return false
		}
		if id[:4] >= "1501" {
			return len(match[3]) == 5
		}
		return id[:4] >= "0704" && len(match[3]) == 4
	}
	if !legacyPaperID.MatchString(id) {
		return false
	}
	date := strings.Split(id, "/")[1][:4]
	return (date >= "9108" || date <= "0703") && !strings.HasSuffix(id, "000")
}

func ValidateResearch(value ResearchMetadata) error {
	validText := func(text string, max int) bool {
		return utf8.ValidString(text) && !strings.ContainsRune(text, 0) && utf8.RuneCountInString(text) <= max
	}
	if !ValidPaperID(value.ID) || value.Version < 1 || value.Version > 100000 || !validText(value.Abstract, MaxAbstractCharacters) || strings.TrimSpace(value.Abstract) == "" || !validText(value.Creator, 16000) || len(value.Authors) > 256 || len(value.Categories) > 32 || len(value.Categories) == 0 || !validText(value.JournalReference, 2000) || !validText(value.DOI, 512) || !validText(value.LicenseURL, 2048) {
		return errors.New("invalid research metadata")
	}
	for _, author := range value.Authors {
		if strings.TrimSpace(author) == "" || !validText(author, 500) {
			return errors.New("invalid research author")
		}
	}
	for _, category := range value.Categories {
		if len(category) > 64 || !paperCategory.MatchString(category) {
			return errors.New("invalid research category")
		}
	}
	if value.PrimaryCategory != "" && !slices.Contains(value.Categories, value.PrimaryCategory) {
		return errors.New("primary category missing from categories")
	}
	if value.LicenseURL != "" {
		u, err := url.Parse(value.LicenseURL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil || u.Fragment != "" {
			return errors.New("invalid research license URL")
		}
	}
	switch value.AnnounceType {
	case "new", "cross", "replace", "replace-cross":
	default:
		return errors.New("invalid research announcement")
	}
	if value.FeedGeneratedAt.IsZero() {
		return errors.New("missing feed generation date")
	}
	body, err := json.Marshal(value)
	// Leave room for PostgreSQL JSONB's textual spacing under the schema byte cap.
	if err != nil || len(body) > 250000 {
		return errors.New("oversized research metadata")
	}
	return nil
}

func researchTopics(value ResearchMetadata) []Topic {
	topics := []Topic{}
	for _, category := range value.Categories {
		var topic Topic
		switch category {
		case "cs.AI", "cs.LG", "cs.CL":
			topic = TopicAI
		case "cs.CR":
			topic = TopicSecurity
		case "cs.DB", "cs.DC", "cs.SE":
			topic = TopicDevelopment
		}
		if topic != "" && !slices.Contains(topics, topic) {
			topics = append(topics, topic)
		}
	}
	slices.Sort(topics)
	return topics
}

// Observation timestamps/announcement kinds do not change the scientific content
// identity each time an announcement is repeated or appears in another category.
func candidateHashBody(item Candidate) ([]byte, error) {
	if item.Research != nil {
		research := *item.Research
		research.AnnounceType = ""
		research.AnnouncedAt = nil
		research.FeedGeneratedAt = time.Time{}
		research.EntryGeneratedAt = nil
		item.Research = &research
	}
	return json.Marshal(item)
}

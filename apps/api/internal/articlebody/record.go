package articlebody

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

// maxRecordBytes leaves most of the request for the paper's own text.
const maxRecordBytes = 6000

// paperRecord and advisoryRecord mirror the stored paper_metadata and
// kev_advisories fields an explanation uses (articles.ResearchMetadata and
// articles.KEVRecord; articles imports this package).
type paperRecord struct {
	ID               string   `json:"id"`
	Version          int      `json:"version"`
	Abstract         string   `json:"abstract"`
	Authors          []string `json:"authors"`
	Categories       []string `json:"categories"`
	JournalReference string   `json:"journal_reference"`
}

type advisoryRecord struct {
	CVEID          string   `json:"cveID"`
	Vendor         string   `json:"vendorProject"`
	Product        string   `json:"product"`
	Name           string   `json:"vulnerabilityName"`
	DateAdded      string   `json:"dateAdded"`
	Description    string   `json:"shortDescription"`
	RequiredAction string   `json:"requiredAction"`
	DueDate        string   `json:"dueDate"`
	RansomwareUse  string   `json:"knownRansomwareCampaignUse"`
	Notes          string   `json:"notes"`
	CWEs           []string `json:"cwes"`
}

// arxivID matches current arXiv identifiers, the only ones with HTML pages.
var arxivID = regexp.MustCompile(`^[0-9]{4}\.[0-9]{4,5}$`)

// sbcArticle is an SBC article page, whose PDF the reader can fetch.
var sbcArticle = regexp.MustCompile(`^https://sol\.sbc\.org\.br/index\.php/[a-z0-9_-]+/article/view/[0-9]+$`)

// explanation is what a paper or advisory candidate is explained from.
type explanation struct {
	record string // the record material's text
	review string // papers only
	// paperURLs are the paper's own text, tried in order: arXiv HTML, then
	// its PDF, or an SBC article page (ADR 0065).
	paperURLs []string
}

// explain builds the record for a candidate. peerReviewed comes from the
// source registry (SBC proceedings); arXiv papers have review status unknown.
// An empty record means nothing can be explained.
func explain(c Candidate, peerReviewed bool) explanation {
	var b strings.Builder
	line := func(label, value string) {
		if value = strings.TrimSpace(value); value != "" {
			fmt.Fprintf(&b, "%s: %s\n", label, value)
		}
	}
	if c.Kind == KindAdvisory {
		var r advisoryRecord
		if json.Unmarshal(c.Metadata, &r) != nil || strings.TrimSpace(r.CVEID) == "" || strings.TrimSpace(r.Description) == "" {
			return explanation{}
		}
		line("CVE", r.CVEID)
		line("Vulnerability", r.Name)
		line("Vendor", r.Vendor)
		line("Product", r.Product)
		line("Description", r.Description)
		line("Weaknesses (CWE)", strings.Join(r.CWEs, ", "))
		line("Known ransomware campaign use", r.RansomwareUse)
		line("Added to the catalog", r.DateAdded)
		line("Required action", r.RequiredAction)
		line("Due date for US federal agencies", r.DueDate)
		line("Notes and references", r.Notes)
		return explanation{record: fitBytes(b.String(), maxRecordBytes)}
	}
	review := ReviewUnknown
	if peerReviewed {
		review = ReviewPeerReviewed
	}
	abstract := c.Summary
	var r paperRecord
	if len(c.Metadata) > 0 {
		if json.Unmarshal(c.Metadata, &r) != nil {
			return explanation{}
		}
		if strings.TrimSpace(r.Abstract) != "" {
			abstract = r.Abstract
		}
	}
	if strings.TrimSpace(abstract) == "" {
		return explanation{}
	}
	line("Title", c.Title)
	line("Authors", strings.Join(r.Authors, ", "))
	line("Categories", strings.Join(r.Categories, ", "))
	line("Journal reference", r.JournalReference)
	line("Abstract", abstract)
	out := explanation{record: fitBytes(b.String(), maxRecordBytes), review: review}
	switch {
	case arxivID.MatchString(r.ID) && r.Version > 0:
		out.paperURLs = []string{fmt.Sprintf("https://arxiv.org/html/%sv%d", r.ID, r.Version),
			fmt.Sprintf("https://arxiv.org/pdf/%sv%d", r.ID, r.Version)}
	case sbcArticle.MatchString(c.URL):
		out.paperURLs = []string{c.URL}
	}
	return out
}

// partsText writes an explanation as retelling material, each paragraph
// preceded by its part, so a translation keeps the structure.
func partsText(paragraphs []string, sections []int) string {
	if len(paragraphs) != len(sections) {
		return ""
	}
	var b strings.Builder
	for i, p := range paragraphs {
		if sections[i] < 1 || sections[i] > len(Parts) {
			return ""
		}
		if i > 0 {
			b.WriteString("\n\n")
		}
		fmt.Fprintf(&b, "[%s] %s", Parts[sections[i]-1], p)
	}
	return b.String()
}

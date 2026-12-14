package articles

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/sources"
)

const MaxKEVBytes = 8 << 20
const MaxKEVRecords = 10000

// KEVRecord retains CISA's assertions, not precise affected versions, CVSS or
// a CVE Program rejection status. DueDate is a CISA deadline, not a global SLA.
type KEVRecord struct {
	CVEID          string   `json:"cveID"`
	Vendor         string   `json:"vendorProject"`
	Product        string   `json:"product"`
	Name           string   `json:"vulnerabilityName"`
	DateAdded      string   `json:"dateAdded"`
	Description    string   `json:"shortDescription"`
	RequiredAction string   `json:"requiredAction"`
	DueDate        string   `json:"dueDate"`
	RansomwareUse  string   `json:"knownRansomwareCampaignUse,omitempty"`
	ForensicTriage string   `json:"forensicTriage,omitempty"`
	Notes          string   `json:"notes,omitempty"`
	CWEs           []string `json:"cwes,omitempty"`
}

type KEVCatalog struct {
	Version  string      `json:"catalogVersion"`
	Released string      `json:"dateReleased"`
	Count    int         `json:"count"`
	Records  []KEVRecord `json:"vulnerabilities"`
}

var cveID = regexp.MustCompile(`^CVE-[0-9]{4}-[0-9]{4,19}$`)
var cweID = regexp.MustCompile(`^CWE-[0-9]{1,19}$`)

func kevText(value string, limit int, required bool) bool {
	return len(value) <= limit*utf8.UTFMax && utf8.ValidString(value) && !strings.ContainsRune(value, 0) && utf8.RuneCountInString(value) <= limit && (!required || strings.TrimSpace(value) != "")
}

func (r KEVRecord) Validate() error {
	_, err := r.validatedSize()
	return err
}

func (r KEVRecord) validatedSize() (int, error) {
	if !cveID.MatchString(r.CVEID) || !kevText(r.Vendor, 500, true) || !kevText(r.Product, 500, true) || !kevText(r.Name, 450, true) || !kevText(r.Description, 16000, true) || !kevText(r.RequiredAction, 16000, true) || !kevText(r.Notes, 16000, false) || !kevText(r.RansomwareUse, 100, false) || !kevText(r.ForensicTriage, 100, false) || len(r.CWEs) > 64 {
		return 0, errors.New("invalid KEV record")
	}
	for _, date := range []string{r.DateAdded, r.DueDate} {
		if len(date) != len(time.DateOnly) {
			return 0, errors.New("invalid KEV date")
		}
		if _, err := time.Parse(time.DateOnly, date); err != nil {
			return 0, errors.New("invalid KEV date")
		}
	}
	for _, cwe := range r.CWEs {
		if !cweID.MatchString(cwe) {
			return 0, errors.New("invalid KEV weakness identifier")
		}
	}
	body, err := json.Marshal(r)
	if err != nil || len(body) > 90000 {
		return 0, errors.New("oversized KEV record")
	}
	return len(body), nil
}

// Validate requires a complete, uniquely identified snapshot. One bad record
// refuses the batch so omissions cannot be mistaken for catalog removals.
func (c KEVCatalog) Validate() error {
	if !kevText(c.Version, 128, true) || len(c.Released) > 40 || c.Records == nil || c.Count != len(c.Records) || c.Count > MaxKEVRecords || c.Count < 0 {
		return errors.New("invalid KEV catalog")
	}
	released, err := time.Parse(time.RFC3339Nano, c.Released)
	if err != nil || released.IsZero() || released.Nanosecond()%1000 != 0 {
		return errors.New("invalid KEV release date")
	}
	seen := make(map[string]bool, c.Count)
	header := c
	header.Records = []KEVRecord{}
	encodedHeader, err := json.Marshal(header)
	if err != nil {
		return errors.New("invalid KEV header")
	}
	encodedBytes := len(encodedHeader)
	for i, record := range c.Records {
		size, err := record.validatedSize()
		if err != nil || seen[record.CVEID] || record.DateAdded > released.UTC().Format(time.DateOnly) {
			return errors.New("invalid or duplicate KEV record")
		}
		encodedBytes += size
		if i > 0 {
			encodedBytes++ // Array separators are absent from the empty header.
		}
		if encodedBytes > MaxKEVBytes {
			return errors.New("oversized KEV catalog")
		}
		seen[record.CVEID] = true
	}
	return nil
}

func (c KEVCatalog) digest() []byte {
	c.Records = slices.Clone(c.Records)
	slices.SortFunc(c.Records, func(a, b KEVRecord) int { return strings.Compare(a.CVEID, b.CVEID) })
	released, _ := time.Parse(time.RFC3339Nano, c.Released)
	c.Released = released.UTC().Format(time.RFC3339Nano)
	body, _ := json.Marshal(c) // Callers validate before taking an identity.
	hash := sha256.Sum256(body)
	return hash[:]
}

func kevCandidate(record KEVRecord) Candidate {
	excerpt := []rune(record.Description)
	if len(excerpt) > 1000 {
		excerpt = excerpt[:1000]
	}
	// Neither catalog release nor dateAdded is an original publication or
	// per-vulnerability modification date. Those article fields stay unknown.
	return Candidate{ExternalID: record.CVEID, URL: sources.KEVWebsiteURL, Title: record.CVEID + ": " + record.Name, Summary: string(excerpt), Author: "CISA", Language: "en"}
}

func kevContentHash(record KEVRecord, listed bool) []byte {
	body, _ := json.Marshal(struct {
		Record KEVRecord `json:"record"`
		Listed bool      `json:"listed"`
	}{record, listed})
	hash := sha256.Sum256(body)
	return hash[:]
}

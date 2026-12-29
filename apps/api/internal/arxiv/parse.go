// Package arxiv prepares bounded source-specific collection; no source is admitted.
package arxiv

import (
	"encoding/xml"
	"errors"
	"net/url"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/articles"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/paperlanguage"
)

// A combined feed holds at most 2,000 entries (arXiv's ceiling) of about
// 2.2 KB each; a full announcement reached 4.3 MB on 2026-12-22 (#134).
const MaxFeedBytes = 8 << 20
const MaxEntries = 2000

var categories = []string{"cs.AI", "cs.LG", "cs.CL", "cs.CR", "cs.DB", "cs.DC", "cs.SE"}

const FeedURL = "https://rss.arxiv.org/atom/cs.AI+cs.LG+cs.CL+cs.CR+cs.DB+cs.DC+cs.SE"

type Batch struct {
	Items      []articles.Candidate
	Rejected   int
	Duplicates int
	FetchedAt  time.Time
}
type atomFeed struct {
	XMLName xml.Name `xml:"http://www.w3.org/2005/Atom feed"`
	Updated string   `xml:"http://www.w3.org/2005/Atom updated"`
	Entries []entry  `xml:"http://www.w3.org/2005/Atom entry"`
}
type entry struct {
	ID        string `xml:"http://www.w3.org/2005/Atom id"`
	Title     string `xml:"http://www.w3.org/2005/Atom title"`
	Summary   string `xml:"http://www.w3.org/2005/Atom summary"`
	Published string `xml:"http://www.w3.org/2005/Atom published"`
	Updated   string `xml:"http://www.w3.org/2005/Atom updated"`
	Creator   string `xml:"http://purl.org/dc/elements/1.1/ creator"`
	Authors   []struct {
		Name string `xml:"http://www.w3.org/2005/Atom name"`
	} `xml:"http://www.w3.org/2005/Atom author"`
	Categories []struct {
		Term string `xml:"term,attr"`
	} `xml:"http://www.w3.org/2005/Atom category"`
	Primary struct {
		Term string `xml:"term,attr"`
	} `xml:"http://arxiv.org/schemas/atom primary_category"`
	License  string `xml:"http://purl.org/dc/elements/1.1/ rights"`
	Announce string `xml:"http://arxiv.org/schemas/atom announce_type"`
	DOI      string `xml:"http://arxiv.org/schemas/atom DOI"`
	Journal  string `xml:"http://arxiv.org/schemas/atom journal_reference"`
	Links    []struct {
		Rel  string `xml:"rel,attr"`
		Href string `xml:"href,attr"`
	} `xml:"http://www.w3.org/2005/Atom link"`
}

var versionedID = regexp.MustCompile(`^(.+)v([1-9][0-9]{0,5})$`)

func identity(raw string) (string, int, error) {
	raw = strings.TrimPrefix(strings.TrimSpace(raw), "oai:arXiv.org:")
	match := versionedID.FindStringSubmatch(raw)
	if match == nil || !articles.ValidPaperID(match[1]) {
		return "", 0, errors.New("invalid arXiv identity")
	}
	version, err := strconv.Atoi(match[2])
	if err != nil || version > 100000 {
		return "", 0, errors.New("invalid arXiv version")
	}
	return match[1], version, nil
}

func optionalDate(raw string, now time.Time) (*time.Time, error) {
	if raw == "" {
		return nil, nil
	}
	date, err := time.Parse(time.RFC3339, raw)
	if err != nil || date.After(now.Add(24*time.Hour)) {
		return nil, errors.New("invalid announcement date")
	}
	date = date.UTC()
	return &date, nil
}

func parseEntry(value entry, generated, now time.Time) (articles.Candidate, error) {
	id, version, err := identity(value.ID)
	if err != nil {
		return articles.Candidate{}, err
	}
	title := strings.Join(strings.Fields(value.Title), " ")
	if title == "" || utf8.RuneCountInString(title) > 500 || strings.ContainsRune(title, 0) {
		return articles.Candidate{}, errors.New("invalid title")
	}
	announce := strings.TrimSpace(value.Announce)
	abstract := strings.TrimSpace(value.Summary)
	prefix := "arXiv:" + id + "v" + strconv.Itoa(version) + " Announce Type: "
	if strings.HasPrefix(abstract, prefix) {
		tail := strings.TrimPrefix(abstract, prefix)
		separator := strings.Index(tail, "Abstract:")
		if separator < 0 {
			return articles.Candidate{}, errors.New("missing abstract marker")
		}
		supplied := strings.TrimSpace(tail[:separator])
		if announce == "" {
			announce = supplied
		} else if announce != supplied {
			return articles.Candidate{}, errors.New("announcement mismatch")
		}
		abstract = strings.TrimSpace(tail[separator+len("Abstract:"):])
	}
	if strings.HasPrefix(abstract, "arXiv:") {
		return articles.Candidate{}, errors.New("ambiguous abstract preamble")
	}
	meta := articles.ResearchMetadata{ID: id, Version: version, Abstract: abstract, Creator: strings.TrimSpace(value.Creator), LicenseURL: strings.TrimSpace(value.License), DOI: strings.TrimSpace(value.DOI), JournalReference: strings.TrimSpace(value.Journal), PrimaryCategory: value.Primary.Term, AnnounceType: announce, FeedGeneratedAt: generated}
	meta.AnnouncedAt, err = optionalDate(value.Published, now)
	if err != nil {
		return articles.Candidate{}, err
	}
	meta.EntryGeneratedAt, err = optionalDate(value.Updated, now)
	if err != nil {
		return articles.Candidate{}, err
	}
	for _, author := range value.Authors {
		meta.Authors = append(meta.Authors, strings.TrimSpace(author.Name))
	}
	selected := false
	for _, category := range value.Categories {
		if !slices.Contains(meta.Categories, category.Term) {
			meta.Categories = append(meta.Categories, category.Term)
		}
		if slices.Contains(categories, category.Term) {
			selected = true
		}
	}
	slices.Sort(meta.Categories)
	if !selected || articles.ValidateResearch(meta) != nil {
		return articles.Candidate{}, errors.New("invalid research record")
	}
	canonical := "https://arxiv.org/abs/" + id
	found := false
	for _, link := range value.Links {
		if link.Rel != "" && link.Rel != "alternate" {
			continue
		}
		parsed, err := url.Parse(link.Href)
		if err != nil || parsed.Scheme != "https" || parsed.Host != "arxiv.org" || parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" || (parsed.Path != "/abs/"+id && parsed.Path != "/abs/"+id+"v"+strconv.Itoa(version)) {
			return articles.Candidate{}, errors.New("unexpected abstract link")
		}
		found = true
	}
	if !found {
		return articles.Candidate{}, errors.New("missing abstract link")
	}
	excerpt := []rune(abstract)
	if len(excerpt) > 1000 {
		excerpt = excerpt[:1000]
	}
	author := meta.Creator
	if len(meta.Authors) > 0 {
		author = strings.Join(meta.Authors, ", ")
	}
	if utf8.RuneCountInString(author) > 300 {
		author = ""
	}
	return articles.Candidate{Research: &meta, ExternalID: id, URL: canonical, Title: title, Summary: string(excerpt), Author: author, Language: paperlanguage.Detect(title + " " + meta.Abstract)}, nil
}

// Parse handles announcement Atom, not the legacy search API's different dates.
// A repeat/cross-listing uses one base ID. Never turn an unversioned identity or
// supplied DOI into guessed version or peer-review status. Language inference
// uses the validated text separately; it is not supplied by the Atom feed.
func Parse(body []byte, now time.Time) (Batch, error) {
	if len(body) > MaxFeedBytes || !utf8.Valid(body) {
		return Batch{}, errors.New("invalid or oversized Atom body")
	}
	var feed atomFeed
	if xml.Unmarshal(body, &feed) != nil || len(feed.Entries) > MaxEntries {
		return Batch{}, errors.New("invalid or oversized Atom feed")
	}
	generated, err := optionalDate(feed.Updated, now)
	if err != nil || generated == nil {
		return Batch{}, errors.New("missing or invalid feed timestamp")
	}
	batch := Batch{Items: []articles.Candidate{}, FetchedAt: now.UTC()}
	seen := map[string]int{}
	conflicts := map[string]bool{}
	for _, value := range feed.Entries {
		item, err := parseEntry(value, *generated, now)
		if err != nil {
			batch.Rejected++
			continue
		}
		if index, ok := seen[item.ExternalID]; ok {
			batch.Duplicates++
			if item.Research.Version > batch.Items[index].Research.Version {
				batch.Items[index] = item
				delete(conflicts, item.ExternalID)
			} else if item.Research.Version == batch.Items[index].Research.Version && !samePaperContent(item, batch.Items[index]) {
				conflicts[item.ExternalID] = true
			}
			continue
		}
		seen[item.ExternalID] = len(batch.Items)
		batch.Items = append(batch.Items, item)
	}
	accepted := batch.Items[:0]
	for _, item := range batch.Items {
		if conflicts[item.ExternalID] {
			batch.Rejected++
			continue
		}
		accepted = append(accepted, item)
	}
	batch.Items = accepted
	return batch, nil
}

func samePaperContent(a, b articles.Candidate) bool {
	// Announcement observations may differ across cross-listings, not paper text.
	copyMetadata := func(m *articles.ResearchMetadata) *articles.ResearchMetadata {
		copy := *m
		copy.AnnounceType = ""
		copy.AnnouncedAt = nil
		copy.FeedGeneratedAt = time.Time{}
		copy.EntryGeneratedAt = nil
		return &copy
	}
	a.Research = copyMetadata(a.Research)
	b.Research = copyMetadata(b.Research)
	return reflect.DeepEqual(a, b)
}

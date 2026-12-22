// Package sbc harvests SBC OpenLib proceedings over each event's OAI-PMH
// endpoint (ADR 0052). Records are peer-reviewed papers described by their
// authors; only the title, a bounded abstract excerpt and a link are kept.
package sbc

import (
	"encoding/xml"
	"errors"
	"html"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/articles"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/paperlanguage"
)

const (
	MaxPageBytes   = 4 << 20
	MaxPageRecords = 500
	summaryLimit   = 1000
)

// Page is one OAI-PMH ListRecords response.
type Page struct {
	Items      []articles.Candidate
	Rejected   int
	Duplicates int
	// Token continues the list; empty on the last page.
	Token string
}

type response struct {
	XMLName xml.Name `xml:"http://www.openarchives.org/OAI/2.0/ OAI-PMH"`
	Error   *struct {
		Code string `xml:"code,attr"`
	} `xml:"http://www.openarchives.org/OAI/2.0/ error"`
	Records []record `xml:"http://www.openarchives.org/OAI/2.0/ ListRecords>record"`
	Token   string   `xml:"http://www.openarchives.org/OAI/2.0/ ListRecords>resumptionToken"`
}

type langText struct {
	Lang string `xml:"http://www.w3.org/XML/1998/namespace lang,attr"`
	Text string `xml:",chardata"`
}

type record struct {
	Header struct {
		Status     string   `xml:"status,attr"`
		Identifier string   `xml:"http://www.openarchives.org/OAI/2.0/ identifier"`
		Sets       []string `xml:"http://www.openarchives.org/OAI/2.0/ setSpec"`
	} `xml:"http://www.openarchives.org/OAI/2.0/ header"`
	Metadata struct {
		DC dublinCore `xml:"http://www.openarchives.org/OAI/2.0/oai_dc/ dc"`
	} `xml:"http://www.openarchives.org/OAI/2.0/ metadata"`
}

// A path tag would apply the OAI namespace to the oai_dc element, so the
// Dublin Core record is its own struct.
type dublinCore struct {
	Titles       []langText `xml:"http://purl.org/dc/elements/1.1/ title"`
	Creators     []string   `xml:"http://purl.org/dc/elements/1.1/ creator"`
	Descriptions []langText `xml:"http://purl.org/dc/elements/1.1/ description"`
	Date         string     `xml:"http://purl.org/dc/elements/1.1/ date"`
	Types        []string   `xml:"http://purl.org/dc/elements/1.1/ type"`
	Identifiers  []string   `xml:"http://purl.org/dc/elements/1.1/ identifier"`
	Language     string     `xml:"http://purl.org/dc/elements/1.1/ language"`
}

var tags = regexp.MustCompile(`<[^>]*>`)

// clean drops markup the abstracts sometimes carry and collapses whitespace.
func clean(raw string) string {
	return strings.Join(strings.Fields(html.UnescapeString(tags.ReplaceAllString(raw, " "))), " ")
}

// languages maps the record's ISO 639-2 language to the stored language and
// the xml:lang of its title and abstract.
var languages = map[string][2]string{"por": {"pt-BR", "pt-BR"}, "eng": {"en", "en-US"}}

func pick(values []langText, lang string) string {
	for _, value := range values {
		if value.Lang == lang {
			return clean(value.Text)
		}
	}
	return ""
}

func parseRecord(value record, event string, since, now time.Time) (articles.Candidate, error) {
	number, ok := strings.CutPrefix(value.Header.Identifier, "oai:sol.sbc.org.br:article/")
	if !ok || number == "" || len(number) > 12 || strings.Trim(number, "0123456789") != "" || number[0] == '0' {
		return articles.Candidate{}, errors.New("invalid record identifier")
	}
	for _, set := range value.Header.Sets {
		if _, section, _ := strings.Cut(set, ":"); slices.Contains(opening, section) {
			return articles.Candidate{}, errSkipped
		}
	}
	paper := false
	for _, kind := range value.Metadata.DC.Types {
		paper = paper || strings.TrimSpace(kind) == "info:eu-repo/semantics/article"
	}
	if !paper {
		return articles.Candidate{}, errors.New("not a paper")
	}
	language, ok := languages[strings.TrimSpace(value.Metadata.DC.Language)]
	if !ok {
		return articles.Candidate{}, errors.New("unsupported language")
	}
	date, err := time.Parse(time.DateOnly, strings.TrimSpace(value.Metadata.DC.Date))
	if err != nil || date.After(now) {
		return articles.Candidate{}, errors.New("invalid publication date")
	}
	if date.Before(since) {
		return articles.Candidate{}, errSkipped
	}
	canonical := "https://sol.sbc.org.br/index.php/" + event + "/article/view/" + number
	found := false
	for _, identifier := range value.Metadata.DC.Identifiers {
		if strings.TrimSpace(identifier) == canonical {
			found = true
		}
	}
	if !found {
		return articles.Candidate{}, errors.New("missing article link")
	}
	title := pick(value.Metadata.DC.Titles, language[1])
	if title == "" || utf8.RuneCountInString(title) > 500 {
		return articles.Candidate{}, errors.New("invalid title")
	}
	abstract := pick(value.Metadata.DC.Descriptions, language[1])
	if abstract == "" {
		return articles.Candidate{}, errors.New("missing abstract")
	}
	// Some authors fill the Portuguese fields in English (or the reverse).
	// When the abstract's own words clearly disagree with the record, the
	// stored language follows the text, so translation targets stay right.
	if detected := paperlanguage.Detect(abstract); detected == "en" {
		language[0] = "en"
	} else if detected == "pt" {
		language[0] = "pt-BR"
	}
	summary := []rune(abstract)
	if len(summary) > summaryLimit {
		summary = summary[:summaryLimit]
	}
	var authors []string
	for _, creator := range value.Metadata.DC.Creators {
		// OJS writes "Family, Given"; readers expect "Given Family".
		family, given, ok := strings.Cut(clean(creator), ", ")
		if name := strings.TrimSpace(given + " " + family); ok && given != "" {
			authors = append(authors, name)
		} else if family != "" {
			authors = append(authors, family)
		}
	}
	author := strings.Join(authors, ", ")
	if utf8.RuneCountInString(author) > 300 {
		author = ""
	}
	published := date.UTC()
	return articles.Candidate{ExternalID: "article/" + number, URL: canonical, Title: title, Summary: string(summary),
		Author: author, Language: language[0], Published: &published}, nil
}

var errSkipped = errors.New("outside the harvested papers")

// opening sections ("Abertura") hold each edition's foreword and committee
// lists, which OJS also types as articles.
var opening = []string{"OPEN", "PRE", "PREF", "ABT"}

// Parse reads one ListRecords page of event, keeping papers published on or
// after since. OAI "no records" is an empty last page, not an error.
func Parse(body []byte, event string, since, now time.Time) (Page, error) {
	if len(body) > MaxPageBytes || !utf8.Valid(body) {
		return Page{}, errors.New("invalid or oversized OAI-PMH page")
	}
	var value response
	if xml.Unmarshal(body, &value) != nil || len(value.Records) > MaxPageRecords {
		return Page{}, errors.New("invalid or oversized OAI-PMH page")
	}
	if value.Error != nil {
		if value.Error.Code == "noRecordsMatch" {
			return Page{Items: []articles.Candidate{}}, nil
		}
		return Page{}, errors.New("OAI-PMH request refused")
	}
	page := Page{Items: []articles.Candidate{}, Token: strings.TrimSpace(value.Token)}
	seen := map[string]bool{}
	for _, item := range value.Records {
		if item.Header.Status == "deleted" {
			continue
		}
		candidate, err := parseRecord(item, event, since, now)
		if errors.Is(err, errSkipped) {
			continue
		}
		if err != nil {
			page.Rejected++
			continue
		}
		if seen[candidate.ExternalID] {
			page.Duplicates++
			continue
		}
		seen[candidate.ExternalID] = true
		page.Items = append(page.Items, candidate)
	}
	return page, nil
}

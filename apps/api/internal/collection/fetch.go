package collection

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/articles"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/sources"
	"golang.org/x/net/html"
)

const maxFeedBytes = 4 << 20 // Some feeds embed full content we never read (Tecnoblog is ~1.2 MB).
const maxFeedEntries = 2000

type Batch struct {
	Items      []articles.Candidate
	Rejected   int
	Duplicates int
	// Filtered counts valid items the source's editorial filters skip
	// (sponsored, affiliate or subscriber-only); they are not stored.
	Filtered  int
	FetchedAt time.Time
}

type Fetcher struct{ Client *http.Client }

type feed struct {
	XMLName xml.Name
	Channel struct {
		Items []rssItem `xml:"item"`
	} `xml:"channel"`
	Entries []atomEntry `xml:"http://www.w3.org/2005/Atom entry"`
}

type rssItem struct {
	ID          string   `xml:"guid"`
	Title       string   `xml:"title"`
	URL         string   `xml:"link"`
	Description string   `xml:"description"`
	Published   string   `xml:"pubDate"`
	Creator     string   `xml:"http://purl.org/dc/elements/1.1/ creator"`
	Author      string   `xml:"author"`
	Categories  []string `xml:"category"`
}

type atomEntry struct {
	ID        string `xml:"id"`
	Title     string `xml:"title"`
	Summary   string `xml:"summary"`
	Published string `xml:"published"`
	Updated   string `xml:"updated"`
	Author    struct {
		Name string `xml:"name"`
	} `xml:"author"`
	Links []struct {
		Rel  string `xml:"rel,attr"`
		Href string `xml:"href,attr"`
	} `xml:"link"`
	Categories []struct {
		Term string `xml:"term,attr"`
	} `xml:"category"`
}

type feedValidators struct{ etag, lastModified string }

type feedResponse struct {
	Batch
	validators  feedValidators
	notModified bool
	failure     string
	transient   bool
	retryAfter  string
}

func (f Fetcher) Fetch(ctx context.Context, source sources.Source) (Batch, error) {
	response, err := f.fetch(ctx, source, feedValidators{})
	return response.Batch, err
}

func (f Fetcher) fetch(ctx context.Context, source sources.Source, previous feedValidators) (feedResponse, error) {
	u, err := url.Parse(source.FeedURL)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil {
		return feedResponse{failure: "http_refused"}, errors.New("feed URL must be an admitted HTTPS address")
	}
	client := http.Client{Timeout: 20 * time.Second}
	if f.Client != nil {
		client = *f.Client
	}
	client.Timeout = 20 * time.Second
	redirected := false
	redirectDenied := false
	client.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) >= 3 || req.URL.Scheme != "https" || req.URL.Host != u.Host || req.URL.User != nil {
			redirectDenied = true
			return errors.New("feed redirect is outside admitted origin")
		}
		redirected = true
		req.Header.Del("If-None-Match")
		req.Header.Del("If-Modified-Since")
		return nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, source.FeedURL, nil)
	if err != nil {
		return feedResponse{failure: "http_refused"}, errors.New("feed request could not be created")
	}
	req.Header.Set("User-Agent", "AceleraNews/0.1 (+https://github.com/BryanPinheiro77/acelera-news)")
	req.Header.Set("Accept", "application/rss+xml, application/atom+xml, application/xml, text/xml")
	if previous.etag != "" {
		req.Header.Set("If-None-Match", previous.etag)
	}
	if previous.lastModified != "" {
		req.Header.Set("If-Modified-Since", previous.lastModified)
	}
	response, err := client.Do(req)
	if err != nil {
		if redirectDenied {
			return feedResponse{failure: "http_refused"}, errors.New("feed request failed")
		}
		return feedResponse{failure: "fetch_failed", transient: true}, errors.New("feed request failed")
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusNotModified && !redirected && previous != (feedValidators{}) {
		return feedResponse{notModified: true, validators: responseValidators(response.Header, previous)}, nil
	}
	if response.StatusCode != http.StatusOK {
		transient := response.StatusCode == http.StatusTooManyRequests || response.StatusCode >= 500 && response.StatusCode <= 599
		return feedResponse{failure: "http_refused", transient: transient, retryAfter: response.Header.Get("Retry-After")}, fmt.Errorf("feed returned HTTP %d", response.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, maxFeedBytes+1))
	if err != nil {
		return feedResponse{failure: "fetch_failed", transient: true}, errors.New("feed body could not be read")
	}
	batch, err := Parse(body, source, time.Now().UTC())
	if err != nil {
		return feedResponse{failure: "invalid_feed"}, err
	}
	result := feedResponse{Batch: batch}
	if !redirected {
		result.validators = responseValidators(response.Header, feedValidators{})
	}
	return result, nil
}

func responseValidators(header http.Header, previous feedValidators) feedValidators {
	if etag := header.Get("ETag"); len(etag) <= 512 {
		tag := strings.TrimPrefix(etag, "W/")
		if len(tag) >= 2 && tag[0] == '"' && tag[len(tag)-1] == '"' {
			valid := true
			for _, c := range tag[1 : len(tag)-1] {
				if c <= ' ' || c > '~' || c == '"' {
					valid = false
					break
				}
			}
			if valid {
				previous.etag = etag
			}
		}
	}
	if value := header.Get("Last-Modified"); len(value) <= 128 {
		if modified, err := http.ParseTime(value); err == nil {
			previous.lastModified = modified.UTC().Format(http.TimeFormat)
		}
	}
	return previous
}

func retryDate(value string, now time.Time) time.Time {
	value = strings.TrimSpace(value)
	if date, err := http.ParseTime(value); err == nil {
		return date
	}
	if value == "" || strings.Trim(value, "0123456789") != "" {
		return time.Time{}
	}
	seconds, err := strconv.ParseUint(value, 10, 64)
	// A very long valid delay pauses the source instead of overflowing its due
	// time or turning a server refusal into an early request.
	maximum := time.Date(9999, 12, 31, 0, 0, 0, 0, time.UTC)
	if err != nil || seconds >= uint64(max(0, maximum.Unix()-now.Unix())) {
		return maximum
	}
	return time.Unix(now.Unix()+int64(seconds), int64(now.Nanosecond())).UTC()
}

// Parse validates publisher-provided metadata; it makes no factual-truth claim.
func Parse(body []byte, source sources.Source, now time.Time) (Batch, error) {
	if len(body) > maxFeedBytes {
		return Batch{}, errors.New("feed exceeds body limit")
	}
	var data feed
	if err := xml.Unmarshal(body, &data); err != nil {
		return Batch{}, errors.New("feed is not valid XML")
	}
	type parsedItem struct {
		articles.Candidate
		invalidDate bool
		categories  []string
	}
	items := make([]parsedItem, 0)
	switch {
	case data.XMLName.Local == "rss" && data.XMLName.Space == "":
		for _, item := range data.Channel.Items {
			author := item.Creator
			if author == "" {
				author = item.Author
			}
			published := parseDate(item.Published)
			items = append(items, parsedItem{Candidate: articles.Candidate{
				ExternalID: item.ID, URL: item.URL, Title: item.Title,
				Summary: item.Description, Author: author, Published: published, Language: source.Language,
			}, invalidDate: item.Published != "" && published == nil, categories: item.Categories})
		}
	case data.XMLName.Local == "feed" && data.XMLName.Space == "http://www.w3.org/2005/Atom":
		for _, item := range data.Entries {
			link := ""
			for _, candidate := range item.Links {
				if candidate.Rel == "" || candidate.Rel == "alternate" {
					link = candidate.Href
					break
				}
			}
			published, updated := parseDate(item.Published), parseDate(item.Updated)
			items = append(items, parsedItem{Candidate: articles.Candidate{
				ExternalID: item.ID, URL: link, Title: item.Title,
				Summary: item.Summary, Author: item.Author.Name, Language: source.Language,
				Published: published, Updated: updated,
			}, invalidDate: (item.Published != "" && published == nil) || (item.Updated != "" && updated == nil)})
			for _, category := range item.Categories {
				items[len(items)-1].categories = append(items[len(items)-1].categories, category.Term)
			}
		}
	default:
		return Batch{}, errors.New("feed format must be RSS 2.0 or Atom 1.0")
	}
	if len(items) > maxFeedEntries {
		return Batch{}, errors.New("feed exceeds entry limit")
	}
	batch := Batch{Items: make([]articles.Candidate, 0, len(items)), FetchedAt: now.UTC()}
	seenURLs, seenIDs := map[string]bool{}, map[string]bool{}
	for _, parsed := range items {
		item := parsed.Candidate
		canonical, err := source.ArticleURL(item.URL)
		item.Title = plainText(item.Title)
		item.Summary = plainText(item.Summary)
		if source.TrailingByline {
			// A byline is attribution, not a claim about the story.
			item.Summary = trailingByline.ReplaceAllString(item.Summary, "")
		}
		item.Author = plainText(item.Author)
		item.ExternalID = strings.TrimSpace(item.ExternalID)
		if err != nil || parsed.invalidDate || item.Title == "" || utf8.RuneCountInString(item.Title) > 500 || utf8.RuneCountInString(item.Author) > 300 || len(item.ExternalID) > 2048 || len(canonical) > 4096 || (item.Published != nil && item.Published.After(now.Add(24*time.Hour))) || (item.Updated != nil && item.Updated.After(now.Add(24*time.Hour))) {
			batch.Rejected++
			continue
		}
		stale := source.MaxItemAge > 0 && (item.Published == nil || now.Sub(*item.Published) > source.MaxItemAge)
		if stale || !source.AdmitsItem(canonical, item.Title, item.Author, parsed.categories) {
			batch.Filtered++
			continue
		}
		item.URL = canonical
		if item.ExternalID == "" {
			item.ExternalID = canonical
		}
		// Retain only a bounded discovery excerpt, not feed-provided full content.
		limit := 1000
		if source.SummaryLimit > 0 && source.SummaryLimit < limit {
			limit = source.SummaryLimit
		}
		if text := []rune(item.Summary); len(text) > limit {
			item.Summary = string(text[:limit])
		}
		if seenURLs[canonical] || seenIDs[item.ExternalID] {
			batch.Duplicates++
			continue
		}
		seenURLs[canonical], seenIDs[item.ExternalID] = true, true
		batch.Items = append(batch.Items, item)
	}
	return batch, nil
}

// One to four capitalized name words after a final " By ", and nothing else.
var trailingByline = regexp.MustCompile(`\s+By \p{Lu}[\p{L}\p{M}'’\-]*(?: \p{Lu}[\p{L}\p{M}'’\-]*){0,3}$`)

func parseDate(value string) *time.Time {
	value = strings.TrimSpace(value)
	// RFC 822 also allows a weekday and two-digit years ("Wed, 02 Dec 26 ...").
	for _, layout := range []string{time.RFC3339Nano, time.RFC1123Z, time.RFC822Z, "Mon, 02 Jan 06 15:04:05 -0700"} {
		if parsed, err := time.Parse(layout, value); err == nil {
			utc := parsed.UTC()
			return &utc
		}
	}
	// Go otherwise accepts unknown timezone abbreviations with an invented zero offset.
	if strings.HasSuffix(value, " GMT") || strings.HasSuffix(value, " UTC") {
		for _, layout := range []string{time.RFC1123, time.RFC822, "Mon, 02 Jan 06 15:04:05 MST"} {
			if parsed, err := time.ParseInLocation(layout, value, time.UTC); err == nil {
				utc := parsed.UTC()
				return &utc
			}
		}
	}
	return nil
}

func plainText(value string) string {
	doc, err := html.Parse(strings.NewReader(value))
	if err != nil {
		return ""
	}
	var text strings.Builder
	var visit func(*html.Node)
	visit = func(node *html.Node) {
		if node.Type == html.ElementNode && (node.Data == "script" || node.Data == "style" || node.Data == "iframe") {
			return
		}
		if node.Type == html.TextNode {
			text.WriteString(node.Data)
			text.WriteByte(' ')
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			visit(child)
		}
	}
	visit(doc)
	return strings.Join(strings.Fields(text.String()), " ")
}

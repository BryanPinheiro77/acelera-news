package collection

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/articles"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/sources"
	"golang.org/x/net/html"
)

const maxFeedBytes = 2 << 20
const maxFeedEntries = 2000

type Batch struct {
	Items      []articles.Candidate
	Rejected   int
	Duplicates int
	FetchedAt  time.Time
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
	ID          string `xml:"guid"`
	Title       string `xml:"title"`
	URL         string `xml:"link"`
	Description string `xml:"description"`
	Published   string `xml:"pubDate"`
	Creator     string `xml:"http://purl.org/dc/elements/1.1/ creator"`
	Author      string `xml:"author"`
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
}

func (f Fetcher) Fetch(ctx context.Context, source sources.Source) (Batch, error) {
	u, err := url.Parse(source.FeedURL)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil {
		return Batch{}, errors.New("feed URL must be an admitted HTTPS address")
	}
	client := http.Client{Timeout: 20 * time.Second}
	if f.Client != nil {
		client = *f.Client
	}
	client.Timeout = 20 * time.Second
	client.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) >= 3 || req.URL.Scheme != "https" || req.URL.Host != u.Host || req.URL.User != nil {
			return errors.New("feed redirect is outside admitted origin")
		}
		return nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, source.FeedURL, nil)
	if err != nil {
		return Batch{}, errors.New("feed request could not be created")
	}
	req.Header.Set("User-Agent", "AceleraNews/0.1 (+https://github.com/BryanPinheiro77/acelera-news)")
	req.Header.Set("Accept", "application/rss+xml, application/atom+xml, application/xml, text/xml")
	response, err := client.Do(req)
	if err != nil {
		return Batch{}, errors.New("feed request failed")
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return Batch{}, fmt.Errorf("feed returned HTTP %d", response.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, maxFeedBytes+1))
	if err != nil {
		return Batch{}, errors.New("feed body could not be read")
	}
	if len(body) > maxFeedBytes {
		return Batch{}, errors.New("feed exceeds body limit")
	}
	return Parse(body, source, time.Now().UTC())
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
			}, invalidDate: item.Published != "" && published == nil})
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
		item.Author = plainText(item.Author)
		item.ExternalID = strings.TrimSpace(item.ExternalID)
		if err != nil || parsed.invalidDate || item.Title == "" || utf8.RuneCountInString(item.Title) > 500 || utf8.RuneCountInString(item.Author) > 300 || len(item.ExternalID) > 2048 || len(canonical) > 4096 || (item.Published != nil && item.Published.After(now.Add(24*time.Hour))) || (item.Updated != nil && item.Updated.After(now.Add(24*time.Hour))) {
			batch.Rejected++
			continue
		}
		item.URL = canonical
		if item.ExternalID == "" {
			item.ExternalID = canonical
		}
		// Retain only a bounded discovery excerpt, not feed-provided full content.
		if text := []rune(item.Summary); len(text) > 1000 {
			item.Summary = string(text[:1000])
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

func parseDate(value string) *time.Time {
	value = strings.TrimSpace(value)
	for _, layout := range []string{time.RFC3339Nano, time.RFC1123Z, time.RFC822Z} {
		if parsed, err := time.Parse(layout, value); err == nil {
			utc := parsed.UTC()
			return &utc
		}
	}
	// Go otherwise accepts unknown timezone abbreviations with an invented zero offset.
	if strings.HasSuffix(value, " GMT") || strings.HasSuffix(value, " UTC") {
		for _, layout := range []string{time.RFC1123, time.RFC822} {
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

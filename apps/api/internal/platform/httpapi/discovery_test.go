package httpapi

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/articles"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/readinglanguage"
)

func TestDiscoveryQueryCursorAndLegacyBoundary(t *testing.T) {
	called := 0
	find := func(ctx context.Context, limit int, before articles.Position, filter articles.Filter) ([]articles.Article, error) {
		called++
		if limit != 3 || !filter.Matches(articles.Classification{Type: articles.ContentPaper, Topics: []articles.Topic{articles.TopicSecurity}}) {
			t.Fatal("incorrect query")
		}
		if before.ID == 0 {
			return []articles.Article{{ID: 9, ContentType: articles.ContentPaper}, {ID: 7, ContentType: articles.ContentPaper}, {ID: 6, ContentType: articles.ContentPaper}}, nil
		}
		if before.ID != 7 {
			t.Fatal("wrong boundary", before)
		}
		return nil, nil
	}
	handler := NewHandler(nil, nil, nil, find)
	get := func(query string) *httptest.ResponseRecorder {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest("GET", "/v1/articles?"+query, nil))
		return response
	}
	first := get("area=papers&topic=ai&topic=security&limit=2")
	if first.Code != 200 {
		t.Fatal(first.Code, first.Body.String())
	}
	var page struct {
		Items []articles.Article `json:"items"`
		Next  string             `json:"next_cursor"`
	}
	if json.Unmarshal(first.Body.Bytes(), &page) != nil || len(page.Items) != 2 || page.Items[1].CursorAfter != page.Next {
		t.Fatal("continuation response")
	}
	if response := get("area=papers&topic=security&topic=ai&limit=2&cursor=" + url.QueryEscape(page.Next)); response.Code != 200 {
		t.Fatal("continuation rejected")
	}
	for _, query := range []string{"area=news&topic=ai&topic=security&cursor=" + page.Next, "area=papers&before=7", "area=papers&area=news", "area=papers&topic=Segurança", "area=papers&limit=0", "area=papers&cursor=", "area=papers&topic=ai;security", "area=papers&topic=ai&unknown=x"} {
		if response := get(query); response.Code != 400 {
			t.Fatal("bad query accepted", query, response.Code)
		}
	}
	if called != 2 {
		t.Fatal("invalid queries reached store", called)
	}
}

// Clients opt in to the date order (ADR 0063); its cursors carry the emitted
// date and are not interchangeable with ID-order cursors.
func TestDiscoveryDateOrderIsNegotiated(t *testing.T) {
	at := time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)
	var seen []articles.Position
	find := func(_ context.Context, _ int, before articles.Position, filter articles.Filter) ([]articles.Article, error) {
		seen = append(seen, before)
		item := articles.Article{ID: 9, ContentType: articles.ContentNews}
		if filter.OrderedByDate() {
			item.FeedAt = &at
		}
		return []articles.Article{item, item}, nil
	}
	handler := NewHandler(nil, nil, nil, find)
	get := func(query string) *httptest.ResponseRecorder {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest("GET", "/v1/articles?"+query, nil))
		return response
	}
	var page struct {
		Items []map[string]any `json:"items"`
		Next  string           `json:"next_cursor"`
	}
	dated := get("area=news&order=date&limit=1")
	if dated.Code != 200 || json.Unmarshal(dated.Body.Bytes(), &page) != nil || page.Items[0]["feed_at"] != "2026-12-22T10:00:00Z" {
		t.Fatal("date order response", dated.Code, dated.Body.String())
	}
	if response := get("area=news&order=date&limit=1&cursor=" + page.Next); response.Code != 200 || !seen[1].At.Equal(at) || seen[1].ID != 9 {
		t.Fatal("date cursor", response.Code, seen)
	}
	for _, query := range []string{"area=news&limit=1&cursor=" + page.Next, "area=news&order=id", "area=news&order=date&order=date", "area=news&order="} {
		if response := get(query); response.Code != 400 {
			t.Fatal("bad order query accepted", query, response.Code)
		}
	}
	page.Items = nil
	plain := get("area=news&limit=1")
	if plain.Code != 200 || json.Unmarshal(plain.Body.Bytes(), &page) != nil || page.Items[0]["feed_at"] != nil {
		t.Fatal("ID order leaked feed_at", plain.Body.String())
	}
	if response := get("area=news&order=date&cursor=" + page.Next); response.Code != 400 {
		t.Fatal("ID cursor accepted in date order", response.Code)
	}
}

func TestFeedLanguageIsOptInAndIndependentOfDiscoveryCursor(t *testing.T) {
	filter, err := articles.AreaFilter("papers", []string{"security"})
	if err != nil {
		t.Fatal(err)
	}
	cursor := articles.EncodeCursor(filter, articles.Position{ID: 7})
	calls := 0
	localized := func(_ context.Context, limit int, before articles.Position, got articles.Filter, locale readinglanguage.Locale) ([]articles.Article, error) {
		calls++
		if limit != 21 || before.ID != 7 || articles.EncodeCursor(got, before) != cursor || locale != "es" {
			t.Fatalf("unexpected localized query: %d, %+v, %v, %s", limit, before, got, locale)
		}
		return []articles.Article{}, nil
	}
	list := func(context.Context, int, int64) ([]articles.Article, error) {
		return []articles.Article{{ID: 7}}, nil
	}
	handler := NewLocalizedHandler(nil, list, nil, nil, localized, 0)
	get := func(query string) *httptest.ResponseRecorder {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest("GET", "/v1/articles"+query, nil))
		return response
	}
	if response := get(""); response.Code != 200 || strings.Contains(response.Body.String(), "reading_language") {
		t.Fatal("legacy response changed", response.Code, response.Body.String())
	}
	if response := get("?area=papers&topic=security&cursor=" + cursor + "&language=es"); response.Code != 200 ||
		!strings.Contains(response.Body.String(), `"reading_language":"es"`) {
		t.Fatal("localized continuation failed", response.Code, response.Body.String())
	}
	for _, query := range []string{"?language=", "?language=fr", "?language=en&language=es", "?language=pt-br",
		"?area=news&topic=security&cursor=" + cursor + "&language=es"} {
		if response := get(query); response.Code != 400 {
			t.Fatal("invalid query accepted", query, response.Code)
		}
	}
	if calls != 1 {
		t.Fatal("invalid or legacy request reached localized store", calls)
	}
}

// Issue #110: q narrows discovery, binds the cursor and is validated in Go.
func TestSearchQueryRoutesToDiscoveryAndIsBounded(t *testing.T) {
	var got []articles.Filter
	find := func(_ context.Context, _ int, _ articles.Position, filter articles.Filter) ([]articles.Article, error) {
		got = append(got, filter)
		return []articles.Article{{ID: 9}}, nil
	}
	handler := NewLocalizedHandler(nil, nil, nil, find, nil, 0)
	get := func(query string) *httptest.ResponseRecorder {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest("GET", "/v1/articles"+query, nil))
		return response
	}
	response := get("?q=Seguran%C3%A7a+vazamento&area=news")
	if response.Code != 200 || len(got) != 1 || strings.Join(got[0].SearchTerms(), ",") != "seguranca,vazamento" {
		t.Fatal("search not applied", response.Code, response.Body.String(), got)
	}
	plain, _ := articles.AreaFilter("news", nil)
	if strings.Contains(response.Body.String(), articles.EncodeCursor(plain, articles.Position{ID: 9})) {
		t.Fatal("search cursor not bound to the query")
	}
	for _, query := range []string{"?q=a", "?q=%2B%2B", "?q=" + strings.Repeat("x", 101), "?q=um+dois+tres+quatro+cinco+seis+sete", "?q=go&q=pg"} {
		if response := get(query); response.Code != 400 {
			t.Fatal("invalid search accepted", query, response.Code)
		}
	}
	if len(got) != 1 {
		t.Fatal("invalid search reached storage")
	}
}

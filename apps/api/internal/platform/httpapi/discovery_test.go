package httpapi

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/articles"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/readinglanguage"
)

func TestDiscoveryQueryCursorAndLegacyBoundary(t *testing.T) {
	called := 0
	find := func(ctx context.Context, limit int, before int64, filter articles.Filter) ([]articles.Article, error) {
		called++
		if limit != 3 || !filter.Matches(articles.Classification{Type: articles.ContentPaper, Topics: []articles.Topic{articles.TopicSecurity}}) {
			t.Fatal("incorrect query")
		}
		if before == 0 {
			return []articles.Article{{ID: 9, ContentType: articles.ContentPaper}, {ID: 7, ContentType: articles.ContentPaper}, {ID: 6, ContentType: articles.ContentPaper}}, nil
		}
		if before != 7 {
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

func TestFeedLanguageIsOptInAndIndependentOfDiscoveryCursor(t *testing.T) {
	filter, err := articles.AreaFilter("papers", []string{"security"})
	if err != nil {
		t.Fatal(err)
	}
	cursor := articles.EncodeCursor(filter, 7)
	calls := 0
	localized := func(_ context.Context, limit int, before int64, got articles.Filter, locale readinglanguage.Locale) ([]articles.Article, error) {
		calls++
		if limit != 21 || before != 7 || articles.EncodeCursor(got, before) != cursor || locale != "es" {
			t.Fatalf("unexpected localized query: %d, %d, %v, %s", limit, before, got, locale)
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
	find := func(_ context.Context, _ int, _ int64, filter articles.Filter) ([]articles.Article, error) {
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
	if strings.Contains(response.Body.String(), articles.EncodeCursor(plain, 9)) {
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

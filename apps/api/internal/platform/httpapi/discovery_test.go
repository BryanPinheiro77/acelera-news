package httpapi

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/articles"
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

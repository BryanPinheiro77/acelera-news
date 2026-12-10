package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/articles"
)

func TestArticlePaginationAndDeadline(t *testing.T) {
	handler := NewHandler(func(context.Context) error { return nil }, func(ctx context.Context, limit int, before int64) ([]articles.Article, error) {
		deadline, ok := ctx.Deadline()
		if !ok || time.Until(deadline) > 2*time.Second {
			t.Fatal("article query has no bounded deadline")
		}
		if limit != 3 || before != 10 {
			t.Fatalf("limit=%d before=%d", limit, before)
		}
		return []articles.Article{{ID: 9}, {ID: 8}, {ID: 7}}, nil
	}, nil)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest("GET", "/v1/articles?limit=2&before=10", nil))
	var body struct {
		Items []articles.Article `json:"items"`
		Next  string             `json:"next_before"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if response.Code != 200 || len(body.Items) != 2 || body.Next != "8" {
		t.Fatalf("response=%s", response.Body.String())
	}
}

func TestArticleValidationEmptyAndFailure(t *testing.T) {
	for _, test := range []struct {
		path string
		list articleList
		code int
		body string
	}{
		{"/v1/articles?limit=0", nil, 400, "invalid_limit"},
		{"/v1/articles?limit=51", nil, 400, "invalid_limit"},
		{"/v1/articles?limit=oops", nil, 400, "invalid_limit"},
		{"/v1/articles?before=-1", nil, 400, "invalid_cursor"},
		{"/v1/articles?before=99999999999999999999999", nil, 400, "invalid_cursor"},
		{"/v1/articles", func(context.Context, int, int64) ([]articles.Article, error) { return nil, nil }, 200, `"items":[]`},
		{"/v1/articles", func(context.Context, int, int64) ([]articles.Article, error) {
			return nil, errors.New("secret database detail")
		}, 503, "unavailable"},
	} {
		t.Run(test.path+test.body, func(t *testing.T) {
			handler := NewHandler(func(context.Context) error { return nil }, test.list, nil)
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, test.path, nil))
			if response.Code != test.code || !strings.Contains(response.Body.String(), test.body) || strings.Contains(response.Body.String(), "secret") {
				t.Fatalf("response=%d %s", response.Code, response.Body.String())
			}
		})
	}
}

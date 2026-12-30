package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/articles"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/reading"
)

func TestPublicRoutesAnswer429WithRetryAfterAndProbesAreExempt(t *testing.T) {
	list := func(context.Context, int, int64) ([]articles.Article, error) { return nil, nil }
	read := func(context.Context, int64, string, string) (reading.Document, error) { return reading.Document{}, nil }
	handler := NewLocalizedHandler(func(context.Context) error { return nil }, list, read, nil, nil, 4)
	get := func(target, client string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodGet, target, nil)
		r.Header.Set(ClientHeader, client)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w
	}
	// Both public routes share one bucket per client.
	for i := range ClientBurst {
		target := "/v1/articles"
		if i%2 == 1 {
			target = "/v1/articles/1/reading"
		}
		if w := get(target, "203.0.113.9"); w.Code == http.StatusTooManyRequests {
			t.Fatalf("request %d limited", i+1)
		}
	}
	w := get("/v1/articles/1/reading", "203.0.113.9")
	if w.Code != http.StatusTooManyRequests || w.Header().Get("Retry-After") != "1" || !strings.Contains(w.Body.String(), "rate_limited") {
		t.Fatalf("got %d %q %s", w.Code, w.Header().Get("Retry-After"), w.Body.String())
	}
	if w := get("/v1/articles", "203.0.113.10"); w.Code == http.StatusTooManyRequests {
		t.Fatal("a different client was limited")
	}
	for _, probe := range []string{"/healthz", "/readyz"} {
		if w := get(probe, "203.0.113.9"); w.Code != http.StatusOK {
			t.Fatalf("%s limited: %d", probe, w.Code)
		}
	}
}

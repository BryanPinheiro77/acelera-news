package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/articles"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/reading"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/readinglanguage"
)

func TestPublicReadSlotsSharedAcrossRoutesAndReleasedOnCancellation(t *testing.T) {
	var storageCalls atomic.Int32
	entered := make(chan struct{})
	list := func(ctx context.Context, _ int, _ int64) ([]articles.Article, error) {
		if storageCalls.Add(1) == 1 {
			close(entered)
			<-ctx.Done()
			return nil, ctx.Err()
		}
		return nil, nil
	}
	read := func(context.Context, int64, string, string) (reading.Document, error) {
		storageCalls.Add(1)
		return reading.Document{}, nil
	}
	localized := func(context.Context, int, articles.Position, articles.Filter, readinglanguage.Locale) ([]articles.Article, error) {
		storageCalls.Add(1)
		return nil, nil
	}
	handler := NewLocalizedHandler(func(context.Context) error { return nil }, list, read, nil, localized, 1)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan int, 1)
	go func() {
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, httptest.NewRequestWithContext(ctx, http.MethodGet, "/v1/articles", nil))
		done <- recorder.Code
	}()
	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("initial read did not enter storage")
	}

	for _, target := range []string{
		"/v1/articles?limit=20",
		"/v1/articles?area=news&language=pt-BR",
		"/v1/articles/1/reading",
	} {
		req := httptest.NewRequest(http.MethodGet, target, nil)
		req.Header.Set("Forwarded", "for=192.0.2.10")
		req.Header.Set("X-Forwarded-For", "192.0.2.20")
		req.Header.Set("Cookie", "session=synthetic-private-value")
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, req)
		if recorder.Code != http.StatusServiceUnavailable || recorder.Header().Get("Retry-After") != "1" ||
			recorder.Header().Get("Cache-Control") != "no-store" || strings.TrimSpace(recorder.Body.String()) != `{"status":"reading_busy"}` {
			t.Fatalf("unexpected saturated response for %s: %d %v %s", target, recorder.Code, recorder.Header(), recorder.Body)
		}
	}

	for _, invalid := range []string{
		"/v1/articles?limit=100",
		"/v1/articles?area=unknown&language=pt-BR",
		"/v1/articles/not-a-number/reading",
		"/v1/articles/1/reading?choice=" + strings.Repeat("x", maxReadQueryBytes),
	} {
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, invalid, nil))
		if recorder.Code != http.StatusBadRequest || recorder.Header().Get("Retry-After") != "" {
			t.Fatalf("invalid input hit the admission limit: %d %s", recorder.Code, recorder.Body)
		}
	}

	for _, target := range []string{"/healthz", "/readyz"} {
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, target, nil))
		if recorder.Code != http.StatusOK {
			t.Fatalf("probe %s was limited: %d", target, recorder.Code)
		}
	}
	if got := storageCalls.Load(); got != 1 {
		t.Fatalf("rejected reads reached storage: %d", got)
	}
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("canceled read did not release its slot")
	}
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/v1/articles/1/reading", nil))
	if recorder.Code != http.StatusOK || storageCalls.Load() != 2 {
		t.Fatalf("slot unavailable after cancellation: %d %d", recorder.Code, storageCalls.Load())
	}
	recorder = httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequestWithContext(ctx, http.MethodGet, "/v1/articles/1/reading", nil))
	if storageCalls.Load() != 2 || recorder.Code != http.StatusServiceUnavailable || recorder.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("canceled admission violated the HTTP contract or reached storage: %d %d", recorder.Code, storageCalls.Load())
	}
}

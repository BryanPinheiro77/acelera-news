package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/articles"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/reading"
)

func TestClientLimiterBurstRefillAndRetryAfter(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	l := newClientLimiter(func() time.Time { return now })
	for i := range ClientBurst {
		if ok, _ := l.allow("a"); !ok {
			t.Fatalf("request %d of the burst refused", i+1)
		}
	}
	ok, wait := l.allow("a")
	if ok || wait != 500*time.Millisecond {
		t.Fatalf("burst exceeded: ok=%v wait=%v", ok, wait)
	}
	if ok, _ := l.allow("b"); !ok {
		t.Fatal("another client shares the first client's bucket")
	}
	now = now.Add(time.Minute) // 120 tokens, capped at the burst.
	for range ClientBurst {
		if ok, _ := l.allow("a"); !ok {
			t.Fatal("bucket did not refill")
		}
	}
	if ok, _ := l.allow("a"); ok {
		t.Fatal("refill exceeded the burst")
	}
}

func TestClientKeyGroupsIPv6AndRejectsForgedValues(t *testing.T) {
	request := func(header, remote string) *http.Request {
		r := httptest.NewRequest(http.MethodGet, "/v1/articles", nil)
		r.RemoteAddr = remote
		if header != "" {
			r.Header.Set(ClientHeader, header)
		}
		return r
	}
	for _, c := range []struct{ header, remote, want string }{
		{"203.0.113.7", "10.0.0.2:5000", "203.0.113.7"},
		{"2001:db8:1:2:aaaa::1", "10.0.0.2:5000", "2001:db8:1:2::/64"},
		{"2001:db8:1:2:bbbb::9", "10.0.0.2:5000", "2001:db8:1:2::/64"},
		{"::ffff:203.0.113.7", "10.0.0.2:5000", "203.0.113.7"},
		{"not-an-ip", "10.0.0.2:5000", "10.0.0.2"},
		{"", "198.51.100.4:443", "198.51.100.4"},
	} {
		if got := clientKey(request(c.header, c.remote)); got != c.want {
			t.Fatalf("%q via %q: got %q want %q", c.header, c.remote, got, c.want)
		}
	}
}

func TestSweepKeepsMemoryBounded(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	l := newClientLimiter(func() time.Time { return now })
	for i := range maxTrackedClients + 10 {
		l.allow(string(rune(i)) + "k")
	}
	if len(l.clients) > maxTrackedClients {
		t.Fatalf("tracked %d clients", len(l.clients))
	}
}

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

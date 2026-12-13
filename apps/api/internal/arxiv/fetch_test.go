package arxiv

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type localTransport struct {
	base   http.RoundTripper
	target string
}

func (t localTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	copy := r.Clone(r.Context())
	copy.URL.Host = t.target
	return t.base.RoundTrip(copy)
}

func localCollector(t *testing.T, handler http.HandlerFunc) *Collector {
	t.Helper()
	server := httptest.NewTLSServer(handler)
	t.Cleanup(server.Close)
	client := server.Client()
	client.Transport = localTransport{client.Transport, strings.TrimPrefix(server.URL, "https://")}
	c := New()
	c.enabled, c.client = true, client
	return c
}

func TestCollectorDisabledAndLocalProtocol(t *testing.T) {
	if _, err := New().Fetch(context.Background()); !errors.Is(err, ErrDisabled) {
		t.Fatal("source enabled")
	}
	var calls atomic.Int32
	c := localCollector(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.URL.Path != "/atom/cs.AI+cs.LG+cs.CL+cs.CR+cs.DB+cs.DC+cs.SE" || r.Header.Get("Accept") != "application/atom+xml" || r.Header.Get("User-Agent") == "" {
			t.Error("incorrect request")
		}
		w.Write(fixtureFeed(fixtureEntry))
	})
	batch, err := c.Fetch(context.Background())
	if err != nil || len(batch.Items) != 1 || calls.Load() != 1 {
		t.Fatalf("%+v %v", batch, err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if _, err := c.Fetch(ctx); !errors.Is(err, context.DeadlineExceeded) || calls.Load() != 1 {
		t.Fatal("rate wait ignored cancellation or sent request")
	}
	c.gate <- struct{}{}
	ctx2, cancel2 := context.WithCancel(context.Background())
	cancel2()
	if _, err := c.Fetch(ctx2); !errors.Is(err, context.Canceled) {
		t.Fatal("queued call ignored cancellation")
	}
	<-c.gate
}

func TestCollectorRejectsRedirectStatusAndOversize(t *testing.T) {
	for name, handler := range map[string]http.HandlerFunc{
		"redirect": func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, "https://example.test/forbidden", http.StatusFound)
		},
		"status":   func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusTooManyRequests) },
		"oversize": func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(strings.Repeat("x", MaxFeedBytes+1))) },
	} {
		t.Run(name, func(t *testing.T) {
			var calls atomic.Int32
			c := localCollector(t, func(w http.ResponseWriter, r *http.Request) { calls.Add(1); handler(w, r) })
			if _, err := c.Fetch(context.Background()); err == nil || calls.Load() != 1 {
				t.Fatal("failure accepted, retried or redirected")
			}
		})
	}
}

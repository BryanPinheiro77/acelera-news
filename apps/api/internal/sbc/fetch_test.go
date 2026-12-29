package sbc

import (
	"context"
	"errors"
	"io"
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

func TestCollectorFollowsResumptionTokens(t *testing.T) {
	if _, err := New().Fetch(context.Background(), "sbc-sbseg", testSince); !errors.Is(err, ErrDisabled) {
		t.Fatal("collection enabled")
	}
	since := time.Now().UTC().AddDate(0, 0, -90)
	recent := time.Now().UTC().AddDate(0, 0, -5).Format(time.DateOnly)
	var calls atomic.Int32
	c := localCollector(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		query := r.URL.Query()
		if r.URL.Path != "/index.php/sbseg/oai" || r.Header.Get("User-Agent") == "" || query.Get("verb") != "ListRecords" {
			t.Errorf("incorrect request %s", r.URL)
		}
		switch query.Get("resumptionToken") {
		case "":
			if query.Get("metadataPrefix") != "oai_dc" || query.Get("from") != since.Format(time.DateOnly) {
				t.Errorf("first page query %s", r.URL.RawQuery)
			}
			w.Write(page("sbseg", "second", fixture{number: "1", date: recent}, fixture{number: "2", date: recent}))
		case "second":
			if query.Has("from") || query.Has("metadataPrefix") {
				t.Errorf("continuation repeats arguments %s", r.URL.RawQuery)
			}
			w.Write(page("sbseg", "", fixture{number: "2", date: recent}, fixture{number: "3", date: recent}))
		}
	})
	c.last = time.Now().Add(-time.Minute)
	started := time.Now()
	batch, err := c.Fetch(context.Background(), "sbc-sbseg", since)
	if err != nil || len(batch.Items) != 3 || batch.Duplicates != 1 || calls.Load() != 2 {
		t.Fatalf("%+v %v", batch, err)
	}
	if time.Since(started) < 2*time.Second {
		t.Fatal("pages were not paced")
	}
	if _, err := c.Fetch(context.Background(), "arxiv", since); err == nil {
		t.Fatal("non-SBC source harvested")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if _, err := c.Fetch(ctx, "sbc-sbseg", since); !errors.Is(err, context.DeadlineExceeded) || calls.Load() != 2 {
		t.Fatal("rate wait ignored cancellation or sent request")
	}
}

func TestCollectorRejectsRedirectStatusOversizeAndEndlessLists(t *testing.T) {
	for name, handler := range map[string]http.HandlerFunc{
		"redirect": func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, "https://example.test/forbidden", http.StatusFound)
		},
		"status":   func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusServiceUnavailable) },
		"oversize": func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(strings.Repeat("x", MaxPageBytes+1))) },
		"endless":  func(w http.ResponseWriter, r *http.Request) { w.Write(page("bracis", "again")) },
	} {
		t.Run(name, func(t *testing.T) {
			var calls atomic.Int32
			c := localCollector(t, func(w http.ResponseWriter, r *http.Request) { calls.Add(1); handler(w, r) })
			c.last = time.Now().Add(-time.Hour)
			if name == "endless" {
				// Skip the pacing so the page bound is reached quickly.
				c.client.Transport = pacedOff{c.client.Transport, c}
			}
			if _, err := c.Fetch(context.Background(), "sbc-bracis", testSince); err == nil {
				t.Fatal("failure accepted")
			}
			if want := map[bool]int32{true: MaxPages, false: 1}[name == "endless"]; calls.Load() != want {
				t.Fatalf("calls %d, want %d", calls.Load(), want)
			}
		})
	}
}

// pacedOff rewinds the collector's last request time after each request.
type pacedOff struct {
	base http.RoundTripper
	c    *Collector
}

func (p pacedOff) RoundTrip(r *http.Request) (*http.Response, error) {
	response, err := p.base.RoundTrip(r)
	p.c.last = time.Time{}
	return response, err
}

func TestCollectorReportsCancellationDuringTheRequest(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	c := localCollector(t, func(w http.ResponseWriter, r *http.Request) {
		cancel()
		<-r.Context().Done()
	})
	if _, err := c.Fetch(ctx, "sbc-sbes", testSince); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation lost: %v", err)
	}
}

// cancelOnRead cancels the caller while the response body is read and then
// reports a clean EOF: the empty page that can race a cancellation.
type cancelOnRead struct{ cancel context.CancelFunc }

func (c cancelOnRead) RoundTrip(*http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(readFunc(func([]byte) (int, error) {
		c.cancel()
		return 0, io.EOF
	}))}, nil
}

type readFunc func([]byte) (int, error)

func (f readFunc) Read(p []byte) (int, error) { return f(p) }

func TestCollectorReportsCancellationOverAnEmptyRacingPage(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	c := New()
	c.enabled, c.client = true, &http.Client{Transport: cancelOnRead{cancel}}
	if _, err := c.Fetch(ctx, "sbc-sbes", testSince); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation lost: %v", err)
	}
}

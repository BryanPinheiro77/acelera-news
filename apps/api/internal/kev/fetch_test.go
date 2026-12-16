package kev

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/articles"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/sources"
)

func TestDisabledAndUnadmittedByDefault(t *testing.T) {
	if _, err := New().Fetch(context.Background(), articles.KEVState{}); !errors.Is(err, ErrDisabled) {
		t.Fatal(err)
	}
	// KEV is admitted as a primary source (ADR 0047); New still never fetches.
	if _, err := sources.Find(sources.KEVSourceID); err != nil || !sources.IsPrimary(sources.KEVSourceID) {
		t.Fatal("KEV is not admitted as a primary source")
	}
}

func TestConditionalTransportAndRefusals(t *testing.T) {
	body := encodeCatalog(t, syntheticCatalog())
	var calls atomic.Int32
	var status atomic.Int32
	status.Store(200)
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.Header.Get("Accept") != "application/json" {
			t.Error("missing JSON accept header")
		}
		if r.Header.Get("If-None-Match") != "" && r.Header.Get("If-None-Match") != `"synthetic-v1"` {
			t.Error("wrong ETag")
		}
		if r.Header.Get("If-None-Match") != "" && r.Header.Get("If-Modified-Since") != "Tue, 01 Dec 2026 12:00:00 GMT" {
			t.Error("missing Last-Modified conditional header")
		}
		if status.Load() == 302 {
			w.Header().Set("Location", "/must-not-follow")
		}
		w.Header().Set("ETag", `"synthetic-v1"`)
		w.Header().Set("Last-Modified", "Tue, 01 Dec 2026 12:00:00 GMT")
		w.WriteHeader(int(status.Load()))
		if status.Load() == 200 {
			_, _ = w.Write(body)
		}
	}))
	defer server.Close()
	c := New()
	c.enabled, c.endpoint, c.client = true, server.URL, server.Client()
	first, err := c.Fetch(context.Background(), articles.KEVState{})
	if err != nil || first.NotModified || first.Validators.ETag != `"synthetic-v1"` || first.Catalog.Count != 1 {
		t.Fatalf("response=%+v err=%v", first, err)
	}
	prior := articles.KEVState{Hash: make([]byte, 32), Validators: first.Validators}
	beforeInvalid := calls.Load()
	if _, err := c.Fetch(context.Background(), articles.KEVState{Validators: prior.Validators}); err == nil || calls.Load() != beforeInvalid {
		t.Fatal("validators without prior snapshot dispatched")
	}
	status.Store(304)
	second, err := c.Fetch(context.Background(), prior)
	if err != nil || !second.NotModified || second.Catalog.Records != nil || second.CheckedAt.IsZero() {
		t.Fatalf("conditional=%+v err=%v", second, err)
	}
	if _, err := c.Fetch(context.Background(), articles.KEVState{}); err == nil {
		t.Fatal("accepted unsolicited 304")
	}
	for _, code := range []int32{302, 403, 429, 503} {
		status.Store(code)
		before := calls.Load()
		if _, err := c.Fetch(context.Background(), prior); err == nil || calls.Load() != before+1 {
			t.Fatalf("status=%d retried/followed redirect or accepted failure: %v", code, err)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	before := calls.Load()
	if _, err := c.Fetch(ctx, prior); !errors.Is(err, context.Canceled) || calls.Load() != before {
		t.Fatal("canceled request dispatched", err)
	}
}

func TestBoundedBodiesAndInFlightCancellation(t *testing.T) {
	for _, body := range []string{`{"count":1}`, strings.Repeat("x", articles.MaxKEVBytes+1)} {
		server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(body)) }))
		c := New()
		c.enabled, c.endpoint, c.client = true, server.URL, server.Client()
		_, err := c.Fetch(context.Background(), articles.KEVState{})
		server.Close()
		if err == nil {
			t.Fatal("accepted malformed/oversized HTTP body")
		}
	}
	started := make(chan struct{})
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(started)
		<-r.Context().Done()
	}))
	defer server.Close()
	c := New()
	c.enabled, c.endpoint, c.client = true, server.URL, server.Client()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	result := make(chan error, 1)
	go func() { _, err := c.Fetch(ctx, articles.KEVState{}); result <- err }()
	<-started
	cancel()
	if err := <-result; !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

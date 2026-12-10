package deepseek

import (
	"context"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/providerbudget"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestFetchUsesOfficialDocumentAdmission(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		_, _ = w.Write([]byte(`{"title":"Synthetic fixture","content":"Synthetic release evidence for adapter tests only."}`))
	}))
	defer server.Close()
	c := New("synthetic-key")
	c.enabled = true
	c.endpoint = server.URL
	c.http = *server.Client()
	c.budget = &fakeLedger{}
	c.prices = &providerbudget.PriceBook{Version: providerbudget.PriceVersion, ReviewedAt: time.Now().Add(-time.Minute), ValidUntil: time.Now().Add(time.Hour)}
	c.runID = "synthetic-run"
	for _, raw := range []string{
		"https://go.dev/blog/unadmitted", "https://go.dev:443/doc/go1.26",
		"https://github.com/other/kubernetes/blob/master/CHANGELOG/CHANGELOG-1.37.md",
		"https://www.postgresql.org/docs/release/18.0/?redirect=other",
	} {
		if _, err := c.Fetch(context.Background(), raw); err == nil {
			t.Fatalf("admission bypassed: %s", raw)
		}
	}
	if calls.Load() != 0 {
		t.Fatal("unadmitted path reached simulated provider")
	}
	for _, raw := range []string{
		"https://go.dev/doc/go1.26", "https://www.postgresql.org/docs/release/18.0/",
		"https://github.com/kubernetes/kubernetes/blob/master/CHANGELOG/CHANGELOG-1.37.md",
	} {
		if _, err := c.Fetch(context.Background(), raw); err != nil {
			t.Fatalf("approved location rejected: %v", err)
		}
	}
	if calls.Load() != 3 {
		t.Fatal("expected three local fixture calls")
	}
}

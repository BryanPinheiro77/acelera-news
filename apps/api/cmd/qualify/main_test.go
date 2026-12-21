package main

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/verification"
)

func loadCases(t *testing.T, path string) []Case {
	t.Helper()
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var cases []Case
	if err := json.Unmarshal(body, &cases); err != nil {
		t.Fatal(err)
	}
	return cases
}

// The case files are frozen before any paid run; this checks their shape
// offline so the experiment cannot fail on malformed inputs.
func TestQualificationCasesAreWellFormed(t *testing.T) {
	authored := loadCases(t, "../../../../docs/qualification/authored-cases.json")
	real := loadCases(t, "../../../../docs/qualification/real-cases.json")
	if len(authored) != 30 || len(real) != 20 {
		t.Fatalf("expected 30 authored and 20 real cases, got %d and %d", len(authored), len(real))
	}
	seen := map[string]bool{}
	for _, c := range append(append([]Case{}, authored...), real...) {
		if c.ID == "" || seen[c.ID] || (c.Expected != "publish" && c.Expected != "withhold") || c.Title == "" || c.Note == "" {
			t.Fatalf("invalid case %+v", c)
		}
		seen[c.ID] = true
	}
	for _, c := range authored {
		if len(c.Evidence) == 0 {
			t.Fatalf("%s: authored cases carry evidence", c.ID)
		}
		// A whole-text claim stands in for the model's manifest here.
		r := verification.Request{ArticleID: 1, ContentVersion: 1, Title: c.Title, Summary: c.Summary,
			Claims: []verification.Claim{{ID: "t", Field: "title", End: len(c.Title), Kind: verification.KindGeneralFact}}}
		if c.Summary != "" {
			r.Claims = append(r.Claims, verification.Claim{ID: "s", Field: "summary", End: len(c.Summary), Kind: verification.KindGeneralFact})
		}
		for _, e := range c.Evidence {
			r.Evidence = append(r.Evidence, verification.Evidence{ID: e.ID, URL: e.URL, Text: e.Text, RetrievedAt: time.Now().UTC(),
				Admitted: e.Tier != "", Primary: e.Tier == verification.TierPrimary, Tier: e.Tier, Domain: e.Domain, Subject: e.Subject})
		}
		if err := r.Validate(); err != nil {
			t.Fatalf("%s: %v", c.ID, err)
		}
	}
	for _, c := range real {
		if len(c.Evidence) != 0 {
			t.Fatalf("%s: real cases must find their own evidence", c.ID)
		}
	}
}

// Only this command may construct the qualification client, and only
// cmd/worker may construct the production provider client; cmd/withdraw may
// also construct the production publication store, only to withdraw. The
// explicitly applied paper-language repair (ADR 0048) may correct and republish
// an already published primary paper atomically, without a provider client.
func TestOnlyQualifyUsesTheEnabledClient(t *testing.T) {
	err := filepath.WalkDir("../..", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") {
			return err
		}
		if strings.HasPrefix(path, "../../cmd/qualify/") || strings.HasSuffix(path, "internal/platform/deepseek/budget.go") {
			return nil
		}
		body, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		// Private-gate tests exercise public constructors with synthetic keys
		// and assert that none can activate newsletter assessment transport.
		constructorGateTest := strings.HasSuffix(path, "internal/platform/deepseek/newsletter_test.go")
		if !constructorGateTest && strings.Contains(string(body), "NewQualification(") {
			t.Errorf("%s constructs an enabled provider client", path)
		}
		if !strings.HasPrefix(path, "../../cmd/worker/") && strings.Contains(string(body), "deepseek.NewProduction(") {
			t.Errorf("%s constructs a production provider client outside cmd/worker", path)
		}
		// cmd/withdraw only withdraws; it needs the enabled store's gate.
		// Integration tests may exercise the enabled store against isolated schemas.
		if !strings.HasPrefix(path, "../../cmd/worker/") && !strings.HasPrefix(path, "../../cmd/withdraw/") && !strings.HasPrefix(path, "../../cmd/paper-language/") &&
			!strings.HasSuffix(path, "_integration_test.go") && strings.Contains(string(body), "publication.NewProduction(") {
			t.Errorf("%s constructs a production publication store outside cmd/worker", path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

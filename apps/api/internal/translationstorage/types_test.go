package translationstorage

import (
	"errors"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/translation"
	"strings"
	"testing"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/reading"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/readinglanguage"
)

func readyFixture() Completion {
	return Completion{Outcome: "ready", Reason: "translation_completed", Kind: readinglanguage.Machine, Text: &reading.Text{Title: "Tradução sintética", Summary: "Resumo sintético"}, Provenance: Provenance{"synthetic-provider", "synthetic-model", "synthetic-prompt-v1"}}
}

func keyFixture() readinglanguage.TranslationKey {
	return readinglanguage.TranslationKey{Snapshot: readinglanguage.Snapshot{ArticleID: 1, ContentVersion: 1, ContentHash: [32]byte{1}, OriginalLanguage: "en", Scope: readinglanguage.TitleSummary}, Target: readinglanguage.Portuguese}
}

func TestCompletionValidationAndFingerprint(t *testing.T) {
	valid := readyFixture()
	one, err := valid.fingerprint()
	if err != nil {
		t.Fatal(err)
	}
	two, _ := readyFixture().fingerprint()
	if one != two {
		t.Fatal("equal submissions have different fingerprints")
	}
	changed := readyFixture()
	changed.Text.Summary += " changed"
	three, _ := changed.fingerprint()
	if three == one {
		t.Fatal("changed submission has same fingerprint")
	}
	for _, mutate := range []func(*Completion){
		func(c *Completion) { c.Text = nil }, func(c *Completion) { c.Text.Title = "\t\u00a0" }, func(c *Completion) { c.Text.Summary = string([]byte{0xff}) },
		func(c *Completion) { c.Text.Title = "a\x00b" }, func(c *Completion) { c.Text.Title = strings.Repeat("á", 501) }, func(c *Completion) { c.Text.Summary = strings.Repeat("á", translation.MaxTranslatedSummaryRunes+1) },
		func(c *Completion) { c.Kind = "" }, func(c *Completion) { c.Provenance.Model = "" }, func(c *Completion) { c.Provenance.Provider = "https://secret.example" },
		func(c *Completion) { c.Outcome = "stale" }, func(c *Completion) { c.Reason = "provider_failure" },
	} {
		c := readyFixture()
		mutate(&c)
		if _, err := c.fingerprint(); !errors.Is(err, ErrInvalid) {
			t.Fatal("invalid completion accepted")
		}
	}
	for _, c := range []Completion{
		{Outcome: "failed", Reason: "provider_failure"}, {Outcome: "failed", Reason: "budget_denied"}, {Outcome: "failed", Reason: "uncertain_execution"},
		{Outcome: "canceled", Reason: "canceled"}, {Outcome: "ready", Reason: "translation_completed", Kind: readinglanguage.Human, Text: &reading.Text{Title: "Human synthetic", Summary: ""}},
	} {
		if _, err := c.fingerprint(); err != nil {
			t.Fatal("valid completion rejected", err)
		}
	}
}

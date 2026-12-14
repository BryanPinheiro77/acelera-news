package translationstorage

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/providerbudget"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/reading"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/readinglanguage"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/translation"
)

type localGenerator struct {
	dispatchHook func(translation.Request, func(context.Context, providerbudget.Reservation) error)
	calls        int
	hook         func(translation.Request)
	failure      error
	invalid      bool
}

func (g *localGenerator) GenerateClaimed(ctx context.Context, request translation.Request, authorize func(context.Context, providerbudget.Reservation) error) (translation.Generated, error) {
	if g.dispatchHook != nil {
		g.dispatchHook(request, authorize)
	}
	return g.Generate(ctx, request)
}

func (g *localGenerator) Generate(_ context.Context, r translation.Request) (translation.Generated, error) {
	g.calls++
	if g.hook != nil {
		g.hook(r)
	}
	if g.failure != nil {
		return translation.Generated{}, g.failure
	}
	id, err := r.InputID()
	if err != nil {
		return translation.Generated{}, err
	}
	data, _ := json.Marshal(map[string]string{"contract_version": translation.Version, "input_id": id, "target_language": string(r.Key.Target), "title": "Tradução sintética do executor", "summary": "Resumo sintético sem chamada de API."})
	if r.Key.Scope == readinglanguage.ResearchAbstract {
		data, _ = json.Marshal(map[string]string{"contract_version": translation.AbstractVersion, "input_id": id, "target_language": string(r.Key.Target), "abstract": "Resumo científico sintético completo. [7] n=128; E=mc^2."})
	}
	if g.invalid {
		data = []byte(`{"title":"invalid synthetic response"}`)
	}
	return translation.Generated{Body: io.NopCloser(strings.NewReader(string(data))), Provenance: translation.Provenance{Provider: "synthetic-provider", Model: "synthetic-model", PromptVersion: "synthetic-local-v1"}}, nil
}

func TestGenerationCapturedSourceToStoredReader(t *testing.T) {
	f, s, key, _ := repositoryFixture(t)
	g := &localGenerator{hook: func(request translation.Request) {
		if request.Original.Title != "Synthetic original" || request.Original.Summary != "Synthetic source summary" || request.Key != key {
			t.Fatal("executor did not receive exact admitted original")
		}
	}}
	result, err := translation.Execute(f.ctx, s, g, "synthetic-end-to-end", key)
	if err != nil || result.Saved.Status != "ready" || g.calls != 1 {
		t.Fatal(result, err)
	}
	doc, err := integratedReader(f, s).Read(f.ctx, key.ArticleID, "pt-BR", "")
	if err != nil || doc.Status != readinglanguage.Translated || doc.Content == nil || doc.Content.Title != "Tradução sintética do executor" || doc.TranslationKind != readinglanguage.Machine {
		t.Fatal("generated fixture not readable", err)
	}
	for _, requestID := range []string{"synthetic-end-to-end", "synthetic-ready-reuse"} {
		result, err := translation.Execute(f.ctx, s, g, requestID, key)
		if err != nil || result.Skipped == "" || g.calls != 1 {
			t.Fatal("replay/reuse dispatched again", err)
		}
	}
	var title, summary string
	var providerCalls int
	if err := f.pool.QueryRow(f.ctx, `SELECT title,summary,(SELECT count(*) FROM provider_attempts) FROM articles WHERE id=$1`, key.ArticleID).Scan(&title, &summary, &providerCalls); err != nil || title != "Synthetic original" || summary != "Synthetic source summary" || providerCalls != 0 {
		t.Fatal("original changed or paid provider attempt occurred", err)
	}
}

func TestGenerationSourceCorrectionAndRevocation(t *testing.T) {
	for _, scenario := range []string{"source_change", "permission_loss", "invalid_output", "uncertain"} {
		t.Run(scenario, func(t *testing.T) {
			f, s, key, allow := repositoryFixture(t)
			g := &localGenerator{hook: func(translation.Request) {
				switch scenario {
				case "source_change":
					if _, err := f.pool.Exec(f.ctx, `UPDATE articles SET content_version=content_version+1,title='Synthetic changed original' WHERE id=$1`, key.ArticleID); err != nil {
						t.Fatal(err)
					}
				case "permission_loss":
					allow.Store(false)
				}
			}}
			if scenario == "invalid_output" {
				g.invalid = true
			}
			if scenario == "uncertain" {
				g.failure = errors.New("synthetic ambiguous transport failure")
			}
			result, err := translation.Execute(f.ctx, s, g, "synthetic-revalidate", key)
			expected := "ready"
			switch scenario {
			case "source_change":
				expected = "stale"
			case "permission_loss":
				expected = "unavailable"
			case "invalid_output", "uncertain":
				expected = "failed"
			}
			if result.Saved.Status != expected {
				t.Fatal("generation not fenced", result, err)
			}
			if (scenario == "invalid_output" || scenario == "uncertain") && err == nil {
				t.Fatal("generation error not reported")
			}
			if record, err := s.Lookup(f.ctx, key); err != nil || record != nil && record.Text != nil {
				t.Fatal("unusable output exposed", err)
			}
			if scenario == "uncertain" {
				_, err := translation.Execute(f.ctx, s, g, "synthetic-uncertain-retry", key)
				requireError(t, err, ErrUncertain)
				if g.calls != 1 {
					t.Fatal("uncertain generation retried")
				}
			}
			var retained int
			if err := f.pool.QueryRow(f.ctx, `SELECT count(*) FROM translation_results WHERE title IS NOT NULL OR summary IS NOT NULL`).Scan(&retained); err != nil || retained != 0 {
				t.Fatal("non-serving output kept translated body", err)
			}
		})
	}
}

func TestGenerationDefaultAdmissionAndReplayCapture(t *testing.T) {
	f, s, key, _ := repositoryFixture(t)
	g := &localGenerator{}
	_, err := translation.Execute(f.ctx, New(f.pool), g, "synthetic-default-deny", key)
	requireError(t, err, ErrNotAdmitted)
	if g.calls != 0 {
		t.Fatal("production admission allowed generator")
	}
	first, err := s.Begin(f.ctx, "synthetic-capture-only", key)
	if err != nil || !first.Created || first.Original.Title != "Synthetic original" {
		t.Fatal("source capture missing", err)
	}
	replay, err := s.Begin(f.ctx, "synthetic-capture-only", key)
	if err != nil || replay.Created || replay.Original != (reading.Text{}) {
		t.Fatal("replay exposed dispatch input", err)
	}
	_, err = translation.Execute(f.ctx, s, g, "synthetic-other-pending", key)
	requireError(t, err, ErrPending)
	if g.calls != 0 {
		t.Fatal("pending generation dispatched again")
	}
}

func TestGenerationPersistenceFailureNeverRedispatches(t *testing.T) {
	f, s, key, _ := repositoryFixture(t)
	if _, err := f.pool.Exec(f.ctx, `CREATE FUNCTION synthetic_executor_reject() RETURNS trigger AS $$ BEGIN RAISE EXCEPTION 'synthetic persistence failure'; END; $$ LANGUAGE plpgsql;
        CREATE TRIGGER synthetic_executor_reject BEFORE INSERT ON translation_results FOR EACH ROW EXECUTE FUNCTION synthetic_executor_reject()`); err != nil {
		t.Fatal(err)
	}
	g := &localGenerator{}
	_, err := translation.Execute(f.ctx, s, g, "synthetic-failed-persistence", key)
	requireError(t, err, translation.ErrPersistence)
	if g.calls != 1 {
		t.Fatal("generation not exercised")
	}
	if _, err := f.pool.Exec(f.ctx, `DROP TRIGGER synthetic_executor_reject ON translation_results`); err != nil {
		t.Fatal(err)
	}
	replayed, err := translation.Execute(f.ctx, s, g, "synthetic-failed-persistence", key)
	if err != nil || replayed.Skipped != "request_replayed" || g.calls != 1 {
		t.Fatal("completion failure redispatched work", replayed, err)
	}
	_, err = translation.Execute(f.ctx, s, g, "synthetic-new-after-persistence-failure", key)
	requireError(t, err, ErrPending)
	if g.calls != 1 {
		t.Fatal("new request bypassed pending work")
	}
	record, err := s.Lookup(f.ctx, key)
	if err != nil || record == nil || record.Descriptor.Status != readinglanguage.TranslationPending || record.Text != nil {
		t.Fatal("failed persistence did not remain pending", err)
	}
}

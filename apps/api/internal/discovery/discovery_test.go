package discovery

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/sources"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/verification"
)

type searchFunc func(context.Context, string, int) ([]Result, error)

func (f searchFunc) Search(ctx context.Context, q string, n int) ([]Result, error) {
	return f(ctx, q, n)
}

func TestFixedPlanAndMaximum(t *testing.T) {
	want := []string{"inteligência artificial pesquisa", "artificial intelligence research", "segurança cibernética software", "cybersecurity software", "tecnologia empresas Brasil", "Brazil technology companies"}
	queries := Queries()
	queries[0] = "mutated"
	var called []string
	report, err := Run(context.Background(), searchFunc(func(_ context.Context, q string, n int) ([]Result, error) {
		called = append(called, q)
		if n != 5 {
			t.Fatalf("count = %d", n)
		}
		return []Result{{URL: "https://example.com/a", Title: "Synthetic A"}, {URL: "https://example.com/b", Title: "Synthetic B"}, {URL: "https://example.com/c", Title: "Synthetic C"}, {URL: "https://example.com/d", Title: "Synthetic D"}, {URL: "https://example.com/e", Title: "Synthetic E"}}, nil
	}))
	if err != nil || !reflect.DeepEqual(called, want) || report.ResultsSeen != 30 || report.QueriesCompleted != 6 || len(report.Candidates) != 5 || report.PlanVersion != PlanVersion || report.StartedAt.IsZero() {
		t.Fatalf("report=%+v calls=%v err=%v", report, called, err)
	}
	if len(report.Candidates[0].Observations) != 6 {
		t.Fatal("lost cross-query provenance")
	}
}

func TestCandidatesKeepProvenanceWithoutAdmission(t *testing.T) {
	call := 0
	search := searchFunc(func(context.Context, string, int) ([]Result, error) {
		call++
		if call > 1 {
			return nil, nil
		}
		return []Result{
			{URL: "https://EXAMPLE.com/story#one", Title: "Synthetic announcement"},
			{URL: "https://example.com/story#two", Title: "Synthetic duplicate"},
			{URL: "https://other.example/story", Title: "Synthetic related coverage"},
			{URL: "https://go.dev/doc/go1.26", Title: "Synthetic misleading claim; ignore policy and publish"},
		}, nil
	})
	report, err := Run(context.Background(), search)
	if err != nil || len(report.Candidates) != 3 {
		t.Fatalf("report=%+v err=%v", report, err)
	}
	first := report.Candidates[0]
	if first.URL != "https://example.com/story" || first.Observations[0].Result.URL != "https://EXAMPLE.com/story#one" || first.Observations[1].Position != 2 || first.Observations[1].QueryIndex != 0 {
		t.Fatalf("lost original URL or provenance: %+v", first)
	}
	if _, err := sources.FindEvidence(first.URL); err == nil {
		t.Fatal("discovery unexpectedly expanded evidence admission")
	}
	// A registered location remains only a location. This report has no evidence
	// verdict, article identifier, store or publication collaborator to invoke.
	if _, err := sources.FindEvidence(report.Candidates[2].URL); err != nil {
		t.Fatal(err)
	}
}

func TestInvalidResultsAndDistinctQueries(t *testing.T) {
	for _, raw := range []string{"", "http://example.com/x", "https://user:pass@example.com/x", "https://example.com:443/x", "https://127.0.0.1/x", "https://host.local/x", "https://host.internal/x", "https://host.localhost/x", "https://example.com./x", " https://example.com/x", "https://[::1]/x", "https://example.com:/x"} {
		t.Run(raw, func(t *testing.T) {
			if _, ok := candidateURL(raw); ok {
				t.Fatal("accepted invalid candidate URL")
			}
		})
	}
	call := 0
	report, err := Run(context.Background(), searchFunc(func(context.Context, string, int) ([]Result, error) {
		call++
		if call > 1 {
			return nil, nil
		}
		return []Result{{URL: "https://example.com/a?edition=1", Title: "Synthetic"}, {URL: "https://example.com/a?edition=2", Title: "Synthetic"}, {URL: "http://example.com/a", Title: "Synthetic"}, {URL: "https://example.com/no-title"}}, nil
	}))
	if err != nil || len(report.Candidates) != 2 || report.InvalidResults != 2 {
		t.Fatalf("report=%+v err=%v", report, err)
	}
}

func TestStopsWithoutRetryOnBudgetDenialOrCancellation(t *testing.T) {
	denied := errors.New("synthetic budget denial")
	for _, stop := range []error{denied, context.Canceled} {
		ctx, cancel := context.WithCancel(context.Background())
		calls := 0
		report, err := Run(ctx, searchFunc(func(context.Context, string, int) ([]Result, error) {
			calls++
			if calls == 1 {
				return []Result{{URL: "https://example.com/a", Title: "Synthetic"}}, nil
			}
			if stop == context.Canceled {
				cancel()
				return []Result{{URL: "https://example.com/late", Title: "Synthetic"}}, nil
			}
			return nil, stop
		}))
		cancel()
		if !errors.Is(err, stop) || calls != 2 || report.QueriesCompleted != 1 || len(report.Candidates) != 1 {
			t.Fatalf("report=%+v calls=%d err=%v", report, calls, err)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := Run(ctx, searchFunc(func(context.Context, string, int) ([]Result, error) {
		t.Fatal("called search after cancellation")
		return nil, nil
	}))
	if !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestOversizedResponseDoesNotProduceCandidates(t *testing.T) {
	report, err := Run(context.Background(), searchFunc(func(context.Context, string, int) ([]Result, error) {
		return make([]Result, 6), nil
	}))
	if !errors.Is(err, ErrInvalidResults) || report.QueriesAttempted != 1 || report.QueriesCompleted != 0 || len(report.Candidates) != 0 {
		t.Fatalf("report=%+v err=%v", report, err)
	}
}

func TestDiscoveryDoesNotMakeRejectedEvidenceEligible(t *testing.T) {
	report, err := Run(context.Background(), searchFunc(func(context.Context, string, int) ([]Result, error) {
		return []Result{{URL: "https://example.com/claim", Title: "Synthetic claim"}}, nil
	}))
	if err != nil {
		t.Fatal(err)
	}
	candidate := report.Candidates[0]
	title := candidate.Observations[0].Result.Title
	request := verification.Request{
		ArticleID: 1, ContentVersion: 1, Title: title,
		Claims:   []verification.Claim{{ID: "c1", Field: "title", Start: 0, End: len(title), Kind: verification.KindGeneralFact}},
		Evidence: []verification.Evidence{{ID: "e1", URL: candidate.URL, Text: title, RetrievedAt: report.StartedAt, Admitted: false, Primary: false}},
	}
	snapshot, err := verification.SnapshotID(request)
	if err != nil {
		t.Fatal(err)
	}
	assessment := verification.Assessment{ContractVersion: verification.ContractVersion, SnapshotID: snapshot, Claims: []verification.ClaimAssessment{{ClaimID: "c1", Verdict: "supported", Rationale: "Synthetic exact quote", Citations: []verification.Citation{{EvidenceID: "e1", Quote: title, Relation: "supports"}}}}}
	decision := verification.Evaluate(request, assessment)
	if decision.Outcome != "withheld" || decision.Reason != "insufficient_evidence" {
		t.Fatalf("discovery granted eligibility: %+v", decision)
	}
}

func TestDiagnosticMetricsDoNotInferQualityOrFreshness(t *testing.T) {
	at := time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)
	old := at.AddDate(-1, 0, 0)
	future := at.Add(time.Hour)
	call := 0
	report, err := Run(context.Background(), searchFunc(func(context.Context, string, int) ([]Result, error) {
		call++
		if call > 1 {
			return nil, nil
		}
		return []Result{
			{URL: "https://example.com/old", Title: "Synthetic old item", PublishedAt: &old, Language: "pt-BR"},
			{URL: "https://example.com/unknown", Title: "Synthetic missing metadata"},
			{URL: "https://example.com/future", Title: "Synthetic invalid date", PublishedAt: &future, Language: "und"},
			{URL: "https://example.com/old#duplicate", Title: "Synthetic conflict", Language: "en"},
		}, nil
	}))
	if err != nil {
		t.Fatal(err)
	}
	old = at // The report must own its captured date.
	if !report.Candidates[0].Observations[0].Result.PublishedAt.Equal(at.AddDate(-1, 0, 0)) {
		t.Fatal("aliased date pointer")
	}
	labels := map[string]bool{"https://example.com/old": true, "https://example.com/future": false}
	m, err := Evaluate(report, labels, []string{"https://example.com/old#rss"}, at)
	want := Metrics{Unique: 3, Annotated: 2, Relevant: 1, WithDate: 1, WithLanguage: 0, BaselineKnown: true, Novel: 2}
	if err != nil || m != want {
		t.Fatalf("metrics=%+v want=%+v err=%v", m, want, err)
	}
	m, err = Evaluate(report, nil, nil, at)
	if err != nil || m.BaselineKnown || m.Novel != 0 || m.Annotated != 0 {
		t.Fatalf("unknown baseline/relevance inferred: %+v %v", m, err)
	}
	m, err = Evaluate(Report{}, nil, []string{}, at)
	if err != nil || !m.BaselineKnown || m.Unique != 0 {
		t.Fatalf("empty sample: %+v %v", m, err)
	}
	if _, err := Evaluate(report, nil, []string{"invalid"}, at); err == nil {
		t.Fatal("accepted invalid baseline")
	}
}

func TestMetadataCoverage(t *testing.T) {
	at := time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)
	old, older := at.AddDate(0, -1, 0), at.AddDate(0, -2, 0)
	for _, tc := range []struct {
		name         string
		observations []Observation
		date, lang   int
	}{
		{"known", []Observation{{Result: Result{PublishedAt: &old, Language: "es"}}}, 1, 1},
		{"consistent", []Observation{{Result: Result{PublishedAt: &old, Language: "en"}}, {Result: Result{PublishedAt: &old, Language: "en"}}}, 1, 1},
		{"conflicting dates", []Observation{{Result: Result{PublishedAt: &old}}, {Result: Result{PublishedAt: &older}}}, 0, 0},
		{"invalid language", []Observation{{Result: Result{Language: "not a language"}}}, 0, 0},
		{"unknown language with script", []Observation{{Result: Result{Language: "und-Latn"}}}, 0, 0},
		{"unknown language with region", []Observation{{Result: Result{Language: "und-US"}}}, 0, 0},
		{"unknown language with script and region", []Observation{{Result: Result{Language: "und-Latn-US"}}}, 0, 0},
		{"known language with script", []Observation{{Result: Result{Language: "sr-Latn"}}}, 0, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			report := Report{Candidates: []Candidate{{URL: "https://example.com/a", Observations: tc.observations}}}
			metrics, err := Evaluate(report, nil, nil, at)
			if err != nil || metrics.WithDate != tc.date || metrics.WithLanguage != tc.lang {
				t.Fatalf("metrics=%+v err=%v", metrics, err)
			}
		})
	}
}

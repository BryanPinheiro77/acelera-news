// Command qualify runs the paid qualification experiment (#82, ADR 0037). It
// checks labeled cases with the real provider and policy and reports false
// publications and coverage. It never writes articles or publication state;
// provider calls go through the persistent budget ledger.
package main

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/evidenceretrieval"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/platform/deepseek"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/providerbudget"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/verification"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Case is one labeled item. Authored cases carry their evidence; real cases
// are checked end to end with provider search and Go fetching.
type Case struct {
	ID       string     `json:"id"`
	Title    string     `json:"title"`
	Summary  string     `json:"summary"`
	Expected string     `json:"expected"` // publish or withhold
	Note     string     `json:"note"`
	Evidence []Evidence `json:"evidence,omitempty"`
}

type Evidence struct {
	ID      string `json:"id"`
	URL     string `json:"url"`
	Text    string `json:"text"`
	Tier    string `json:"tier"`
	Domain  string `json:"domain"`
	Subject string `json:"subject"`
}

type Result struct {
	ID       string               `json:"id"`
	Expected string               `json:"expected"`
	Outcome  string               `json:"outcome"`
	Reason   string               `json:"reason"`
	Error    string               `json:"error,omitempty"`
	RunID    string               `json:"run_id"`
	Claims   []verification.Claim `json:"claims,omitempty"`
	Sources  []string             `json:"sources,omitempty"`
}

type Report struct {
	Mode               string   `json:"mode"`
	Cases              int      `json:"cases"`
	FalsePublications  []string `json:"false_publications"`
	ExpectedPublish    int      `json:"expected_publish"`
	CorrectlyPublished int      `json:"correctly_published"`
	Errors             int      `json:"errors"`
	EstimatedUSD       float64  `json:"estimated_usd"`
	Results            []Result `json:"results"`
}

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stderr, nil)))
	if err := run(); err != nil {
		slog.Error(err.Error())
		os.Exit(1)
	}
}

func run() error {
	casesPath := flag.String("cases", "", "JSON file with labeled cases")
	mode := flag.String("mode", "", "authored (supplied evidence) or real (provider search and Go fetch)")
	out := flag.String("out", "", "report path")
	confirm := flag.Bool("confirm-spend", false, "confirm paid provider calls within the ADR 0037 limits")
	flag.Parse()
	if !*confirm {
		return errors.New("refusing to run: paid calls need -confirm-spend")
	}
	if (*mode != "authored" && *mode != "real") || *casesPath == "" || *out == "" {
		return errors.New("usage: qualify -mode authored|real -cases FILE -out FILE -confirm-spend")
	}
	key, dsn := os.Getenv("DEEPSEEK_API_KEY"), os.Getenv("DATABASE_URL")
	if key == "" || dsn == "" {
		return errors.New("DEEPSEEK_API_KEY and DATABASE_URL are required")
	}
	var cases []Case
	body, err := os.ReadFile(*casesPath)
	if err != nil || json.Unmarshal(body, &cases) != nil || len(cases) == 0 {
		return errors.New("cases file is missing or invalid")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return errors.New("database configuration is invalid")
	}
	defer pool.Close()
	store := providerbudget.Store{Pool: pool}
	now := time.Now().UTC()
	prices := providerbudget.PriceBook{Version: providerbudget.PriceVersion, ReviewedAt: now, ValidUntil: now.Add(23 * time.Hour)}

	report := Report{Mode: *mode, Cases: len(cases), FalsePublications: []string{}}
	for i, c := range cases {
		if ctx.Err() != nil {
			break
		}
		runID := "qualify-" + now.Format("20060102") + "-" + strings.ToLower(rand.Text()[:8])
		client := deepseek.NewQualification(key, store, runID, prices)
		result := check(ctx, *mode, int64(i+1), c, client, runID)
		report.Results = append(report.Results, result)
		if c.Expected == "publish" {
			report.ExpectedPublish++
		}
		switch {
		case result.Error != "":
			report.Errors++
		case result.Outcome == "eligible" && c.Expected != "publish":
			report.FalsePublications = append(report.FalsePublications, c.ID)
		case result.Outcome == "eligible":
			report.CorrectlyPublished++
		}
		slog.Info("case checked", "id", c.ID, "expected", c.Expected, "outcome", result.Outcome, "reason", result.Reason)
		if strings.Contains(result.Error, "budget_") {
			slog.Warn("provider budget stopped the experiment", "after", c.ID)
			break
		}
	}
	var nanos int64
	_ = pool.QueryRow(ctx, `SELECT COALESCE(sum(charged_nanos),0) FROM provider_attempts WHERE run_id LIKE 'qualify-%'`).Scan(&nanos)
	report.EstimatedUSD = float64(nanos) / 1e9
	encoded, _ := json.MarshalIndent(report, "", "  ")
	if err := os.WriteFile(*out, encoded, 0o644); err != nil {
		return errors.New("report could not be written")
	}
	fmt.Printf("cases=%d false_publications=%d correctly_published=%d/%d errors=%d estimated_usd=%.4f\n",
		report.Cases, len(report.FalsePublications), report.CorrectlyPublished, report.ExpectedPublish, report.Errors, report.EstimatedUSD)
	return nil
}

func check(ctx context.Context, mode string, articleID int64, c Case, client *deepseek.Client, runID string) Result {
	result := Result{ID: c.ID, Expected: c.Expected, RunID: runID, Outcome: "withheld"}
	fail := func(stage string, err error) Result {
		result.Error = stage + ": " + controlled(err)
		result.Reason = stage + "_failure"
		return result
	}
	input := verification.ExtractionInput{ArticleID: articleID, ContentVersion: 1, Title: c.Title, Summary: c.Summary}
	extraction, _, err := client.Extract(ctx, input)
	if err != nil {
		return fail("extract", err)
	}
	result.Claims = extraction.Claims
	request := verification.Request{ArticleID: articleID, ContentVersion: 1, Title: c.Title, Summary: c.Summary, Claims: extraction.Claims}
	switch mode {
	case "authored":
		for _, e := range c.Evidence {
			request.Evidence = append(request.Evidence, verification.Evidence{ID: e.ID, URL: e.URL, Text: e.Text,
				RetrievedAt: time.Now().UTC(), Admitted: e.Tier != "", Primary: e.Tier == verification.TierPrimary,
				Tier: e.Tier, Domain: e.Domain, Subject: e.Subject})
		}
	case "real":
		policy := evidenceretrieval.Policy{RunID: runID, MaxAge: 30 * time.Minute, AllowsExcerpt: evidenceretrieval.WebExcerptAllowed}
		retriever := evidenceretrieval.NewWebRetriever(func(ctx context.Context, query string, count int) ([]evidenceretrieval.SearchResult, error) {
			hits, err := client.Search(ctx, query, count)
			results := make([]evidenceretrieval.SearchResult, 0, len(hits))
			for _, h := range hits {
				results = append(results, evidenceretrieval.SearchResult{URL: h.URL, Snippet: h.Snippet})
			}
			return results, err
		})
		docs, err := retriever.Retrieve(ctx, policy, c.Title, c.Summary, extraction.Claims)
		if errors.Is(err, evidenceretrieval.ErrNoEvidence) {
			result.Reason = "no_admitted_evidence"
			return result
		}
		if err != nil {
			return fail("retrieve", err)
		}
		for _, d := range docs {
			ref := d.Snapshot.Reference()
			request.Evidence = append(request.Evidence, verification.Evidence{ID: d.ID, URL: ref.Final.URL, Text: d.Text,
				RetrievedAt: ref.ObservedAt, Admitted: true, Primary: d.Tier == verification.TierPrimary,
				Tier: d.Tier, Domain: d.Domain, Subject: d.Subject})
			result.Sources = append(result.Sources, ref.Final.URL)
		}
	}
	if len(request.Evidence) == 0 {
		result.Reason = "no_admitted_evidence"
		return result
	}
	if err := request.Validate(); err != nil {
		return fail("request", err)
	}
	assessment, _, err := client.Assess(ctx, request)
	if err != nil {
		return fail("assess", err)
	}
	decision := verification.Evaluate(request, assessment)
	result.Outcome, result.Reason = decision.Outcome, decision.Reason
	return result
}

// controlled keeps provider failures to their code; it never prints bodies.
func controlled(err error) string {
	var failure *deepseek.Failure
	if errors.As(err, &failure) {
		return failure.Code
	}
	switch {
	case errors.Is(err, providerbudget.ErrDollars):
		return "budget_dollars_exhausted"
	case errors.Is(err, context.Canceled):
		return "canceled"
	}
	msg := err.Error()
	if len(msg) > 120 {
		msg = msg[:120]
	}
	return msg
}

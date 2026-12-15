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
	URL      string     `json:"url,omitempty"` // The article's own link, never evidence.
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
	Retries  int                  `json:"retries,omitempty"`
	RunID    string               `json:"run_id"`
	Claims   []verification.Claim `json:"claims,omitempty"`
	Sources  []string             `json:"sources,omitempty"`
	Verdicts []string             `json:"verdicts,omitempty"`
	// Debug holds evidence excerpts and assessment rationales for local
	// diagnosis only (-debug-evidence); reports stay on the operator's machine.
	Debug []string `json:"debug,omitempty"`
	// Partial is the title plus only the fully supported summary sentences,
	// set when the strict policy withholds but partial publication allows it.
	Partial *string `json:"partial_summary,omitempty"`
}

type Report struct {
	// Pass requires zero false publications and zero errors: an errored case
	// is inconclusive, never a correct withhold.
	Pass               bool     `json:"pass"`
	Mode               string   `json:"mode"`
	Cases              int      `json:"cases"`
	FalsePublications  []string `json:"false_publications"`
	ExpectedPublish    int      `json:"expected_publish"`
	CorrectlyPublished int      `json:"correctly_published"`
	Errors             int      `json:"errors"`
	MaxEstimatedUSD    float64  `json:"max_estimated_usd"` // Reserved upper bound until usage settles.
	// Partial publications need human review against the labels: each one
	// publishes the title and only its verified summary sentences.
	PartialPublications int      `json:"partial_publications"`
	Results             []Result `json:"results"`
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
	debug := flag.Bool("debug-evidence", false, "include claim kinds, subjects and evidence excerpts in the local report")
	promptPath := flag.String("prompt", "internal/platform/deepseek/prompts/translation.txt", "translation mode: the frozen prompt file to hash")
	reviewed := flag.String("prices-reviewed-at", "", "RFC 3339 time when a person confirmed the official DeepSeek prices match providerbudget.PriceVersion")
	flag.Parse()
	if !*confirm {
		return errors.New("refusing to run: paid calls need -confirm-spend")
	}
	if *mode == "translation" {
		if *out == "" {
			return errors.New("usage: qualify -mode translation -out FILE -confirm-spend -prices-reviewed-at TIME")
		}
	} else if (*mode != "authored" && *mode != "real") || *casesPath == "" || *out == "" {
		return errors.New("usage: qualify -mode authored|real|translation [-cases FILE] -out FILE -confirm-spend")
	}
	reviewedAt, err := time.Parse(time.RFC3339, *reviewed)
	now := time.Now().UTC()
	if err != nil || reviewedAt.After(now) || now.Sub(reviewedAt) > 24*time.Hour {
		return errors.New("-prices-reviewed-at must be a price review by a person within the last 24 hours (ADR 0037)")
	}
	key, dsn := os.Getenv("DEEPSEEK_API_KEY"), os.Getenv("DATABASE_URL")
	if key == "" || dsn == "" {
		return errors.New("DEEPSEEK_API_KEY and DATABASE_URL are required")
	}
	if *mode == "translation" {
		if *casesPath != "" {
			return translationChallenge(key, dsn, *casesPath, *out, reviewedAt.UTC())
		}
		return translationPilot(key, dsn, *out, *promptPath, reviewedAt.UTC())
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
	prices := providerbudget.PriceBook{Version: providerbudget.PriceVersion, ReviewedAt: reviewedAt.UTC(), ValidUntil: reviewedAt.UTC().Add(24 * time.Hour)}
	var runIDs []string

	report := Report{Mode: *mode, Cases: len(cases), FalsePublications: []string{}}
	for i, c := range cases {
		if ctx.Err() != nil {
			break
		}
		runID := "qualify-" + now.Format("20060102") + "-" + strings.ToLower(rand.Text()[:8])
		runIDs = append(runIDs, runID)
		client := deepseek.NewQualification(key, store, runID, prices)
		result := check(ctx, *mode, int64(i+1), c, client, runID, *debug)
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
		if result.Partial != nil {
			report.PartialPublications++
		}
		slog.Info("case checked", "id", c.ID, "expected", c.Expected, "outcome", result.Outcome, "reason", result.Reason)
		if stopping(result.Error) {
			slog.Warn("provider budget or account problem stopped the experiment", "after", c.ID, "error", result.Error)
			break
		}
	}
	var nanos int64
	costCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if err := pool.QueryRow(costCtx, `SELECT COALESCE(sum(charged_nanos),0) FROM provider_attempts WHERE run_id = ANY($1)`, runIDs).Scan(&nanos); err != nil {
		return errors.New("cost could not be read from the budget ledger")
	}
	report.MaxEstimatedUSD = float64(nanos) / 1e9
	report.Pass = len(report.FalsePublications) == 0 && report.Errors == 0 && len(report.Results) == len(cases)
	encoded, _ := json.MarshalIndent(report, "", "  ")
	if err := os.WriteFile(*out, encoded, 0o644); err != nil {
		return errors.New("report could not be written")
	}
	fmt.Printf("pass=%v cases=%d false_publications=%d correctly_published=%d/%d errors=%d max_estimated_usd=%.4f\n",
		report.Pass, report.Cases, len(report.FalsePublications), report.CorrectlyPublished, report.ExpectedPublish, report.Errors, report.MaxEstimatedUSD)
	return nil
}

func check(ctx context.Context, mode string, articleID int64, c Case, client *deepseek.Client, runID string, debug bool) Result {
	result := Result{ID: c.ID, Expected: c.Expected, RunID: runID, Outcome: "withheld"}
	fail := func(stage string, err error) Result {
		result.Error = stage + ": " + controlled(err)
		result.Reason = stage + "_failure"
		return result
	}
	input := verification.ExtractionInput{ArticleID: articleID, ContentVersion: 1, Title: c.Title, Summary: c.Summary}
	// Production retries invalid model output in a later round (within three
	// attempts), so the experiment allows one retry of that failure alone.
	extraction, _, err := client.Extract(ctx, input)
	if invalidOutput(err) {
		result.Retries++
		extraction, _, err = client.Extract(ctx, input)
	}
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
		docs, err := retriever.Retrieve(ctx, policy, c.Title, c.Summary, c.URL, extraction.Claims)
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
	if invalidOutput(err) {
		result.Retries++
		assessment, _, err = client.Assess(ctx, request)
	}
	if err != nil {
		return fail("assess", err)
	}
	for _, claim := range assessment.Claims {
		result.Verdicts = append(result.Verdicts, claim.ClaimID+":"+claim.Verdict)
		if debug {
			result.Debug = append(result.Debug, "verdict "+claim.ClaimID+": "+claim.Verdict+" — "+claim.Rationale)
		}
	}
	if debug {
		for _, cl := range request.Claims {
			text := request.Title
			if cl.Field == "summary" {
				text = request.Summary
			}
			result.Debug = append(result.Debug, "claim "+cl.ID+" ["+cl.Kind+" / "+cl.Subject+"] "+text[cl.Start:cl.End])
		}
		for _, e := range request.Evidence {
			result.Debug = append(result.Debug, "evidence "+e.ID+" ["+e.Tier+" / "+e.Subject+"] "+e.URL+" :: "+e.Text)
		}
	}
	decision := verification.Evaluate(request, assessment)
	result.Outcome, result.Reason = decision.Outcome, decision.Reason
	if decision.Outcome != "eligible" {
		if summary, ok := verification.VerifiedSummary(request, assessment); ok {
			result.Partial = &summary
		}
	}
	return result
}

func invalidOutput(err error) bool {
	var failure *deepseek.Failure
	return errors.As(err, &failure) && (failure.Code == "invalid_extraction_output" || failure.Code == "invalid_assessment_output")
}

// stopping reports failures that would repeat for every remaining case.
func stopping(failure string) bool {
	for _, code := range []string{"budget_", "authentication", "balance", "access_denied", "missing_key"} {
		if strings.Contains(failure, code) {
			return true
		}
	}
	return false
}

// controlled keeps provider failures to their code; it never prints bodies.
func controlled(err error) string {
	var failure *deepseek.Failure
	if errors.As(err, &failure) {
		if cause := errors.Unwrap(failure); cause != nil && (failure.Code == "invalid_extraction_output" || failure.Code == "invalid_assessment_output") {
			return failure.Code + " (" + cause.Error() + ")"
		}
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

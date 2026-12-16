package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/platform/deepseek"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/providerbudget"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/reading"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/readinglanguage"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/translation"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/translationeval"
	"github.com/jackc/pgx/v5/pgxpool"
)

// translationPilot runs the bounded pilot in docs/TRANSLATION-EVALUATION.md:
// one stable run, one response per frozen case, no retries. It stops new
// dispatch on any failure, because an incomplete run cannot pass the rubric.
// The output is a provider_capture responses artifact for cmd/translation-eval.
func translationPilot(key, dsn, out, promptPath string, reviewedAt time.Time) error {
	prompt, err := os.ReadFile(promptPath)
	if err != nil {
		return errors.New("prompt file unavailable")
	}
	plan, err := translationeval.Prepare(prompt)
	if err != nil {
		return err
	}
	cases, err := translationeval.CaseRequests()
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return errors.New("database configuration is invalid")
	}
	defer pool.Close()
	runID := "qualify-tr-" + time.Now().UTC().Format("20060102") + "-" + strings.ToLower(rand.Text()[:8])
	prices := providerbudget.PriceBook{Version: providerbudget.PriceVersion, ReviewedAt: reviewedAt, ValidUntil: reviewedAt.Add(24 * time.Hour)}
	client := deepseek.NewQualification(key, providerbudget.Store{Pool: pool}, runID, prices)
	_, _, model := deepseek.PromptVersions()
	responses := translationeval.Responses{Version: translationeval.Version, DatasetSHA256: plan.DatasetSHA256,
		PromptSHA256: plan.PromptSHA256, SchemaSHA256: plan.SchemaSHA256, Origin: "provider_capture",
		Model: model, PromptVersion: deepseek.TranslationPromptVersion()}
	var failure error
	for _, c := range cases {
		request := c.Request
		request.RequestID = runID + "-" + c.CaseID
		started := time.Now()
		generated, err := client.Generate(ctx, request)
		if err != nil {
			failure = fmt.Errorf("case %s: %w", c.CaseID, err)
			break
		}
		body, err := io.ReadAll(io.LimitReader(generated.Body, 1<<20))
		generated.Body.Close()
		if err != nil {
			failure = fmt.Errorf("case %s: unreadable response", c.CaseID)
			break
		}
		slog.Info("translated", "case", c.CaseID, "ms", time.Since(started).Milliseconds())
		responses.Items = append(responses.Items, translationeval.Response{CaseID: c.CaseID, Body: string(body)})
		// Protected-text and contract failures stop dispatch as the plan requires.
		if _, err := translation.Decode(strings.NewReader(string(body)), request); err != nil {
			failure = fmt.Errorf("case %s: structural failure", c.CaseID)
			break
		}
	}
	data, err := json.MarshalIndent(responses, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(out, data, 0o600); err != nil {
		return errors.New("responses file could not be written")
	}
	fmt.Printf("translation pilot run=%s captured=%d/%d\n", runID, len(responses.Items), len(cases))
	return failure
}

// ChallengeItem pairs one real English item with its pt-BR translation for a
// bilingual reviewer. Real items were never used to tune the prompt.
type ChallengeItem struct {
	ID       string       `json:"id"`
	Original reading.Text `json:"original"`
	Output   reading.Text `json:"output"`
	Error    string       `json:"error,omitempty"`
	Raw      string       `json:"raw,omitempty"`
}

// translationChallenge translates real cases (title and summary, en) into
// pt-BR: the fresh challenge set required before activation. Decoding uses the
// production contract, so a structural failure is recorded, never repaired.
func translationChallenge(key, dsn, casesPath, out string, reviewedAt time.Time) error {
	var cases []Case
	body, err := os.ReadFile(casesPath)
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
	runID := "qualify-tc-" + time.Now().UTC().Format("20060102") + "-" + strings.ToLower(rand.Text()[:8])
	prices := providerbudget.PriceBook{Version: providerbudget.PriceVersion, ReviewedAt: reviewedAt, ValidUntil: reviewedAt.Add(24 * time.Hour)}
	client := deepseek.NewQualification(key, providerbudget.Store{Pool: pool}, runID, prices)
	var items []ChallengeItem
	failures := 0
	for i, c := range cases {
		original := reading.Text{Title: c.Title, Summary: c.Summary}
		data, _ := json.Marshal(original)
		request := translation.Request{RequestID: runID + "-" + c.ID, Original: original,
			Key: readinglanguage.TranslationKey{Snapshot: readinglanguage.Snapshot{ArticleID: int64(i + 1), ContentVersion: 1,
				ContentHash: sha(data), OriginalLanguage: "en", Scope: readinglanguage.TitleSummary}, Target: readinglanguage.Portuguese}}
		item := ChallengeItem{ID: c.ID, Original: original}
		generated, err := client.Generate(ctx, request)
		if err == nil {
			var result translation.Result
			body, _ := io.ReadAll(io.LimitReader(generated.Body, 1<<20))
			generated.Body.Close()
			result, err = translation.Decode(strings.NewReader(string(body)), request)
			if err != nil {
				item.Raw = string(body) // Local diagnosis only.
			}
			if err == nil {
				item.Output = result.Text
			}
		}
		if err != nil {
			// Fixed internal codes only; provider bodies never reach errors.
			item.Error = "failure: " + err.Error()
			failures++
		}
		items = append(items, item)
	}
	data, err := json.MarshalIndent(items, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(out, data, 0o600); err != nil {
		return errors.New("challenge file could not be written")
	}
	fmt.Printf("translation challenge run=%s items=%d failures=%d\n", runID, len(items), failures)
	return nil
}

func sha(data []byte) [32]byte { return sha256.Sum256(data) }

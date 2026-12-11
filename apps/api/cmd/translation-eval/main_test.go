package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/translationeval"
)

// Exercise the compiled process: calling Score alone cannot detect accidentally
// returning success from main when the artifact is incomplete or still unreviewed.
func TestCLIExitContract(t *testing.T) {
	dir := t.TempDir()
	binary := filepath.Join(dir, "translation-eval")
	buildCtx, stopBuild := context.WithTimeout(context.Background(), 90*time.Second)
	defer stopBuild()
	build := exec.CommandContext(buildCtx, "go", "build", "-o", binary, ".")
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build CLI: %v\n%s", err, output)
	}
	prompt := []byte("Synthetic CLI fixture prompt; no model execution.")
	promptPath := writeFixture(t, dir, "prompt.txt", prompt)
	plan, err := translationeval.Prepare(prompt)
	if err != nil {
		t.Fatal(err)
	}
	dataset, err := translationeval.Load()
	if err != nil {
		t.Fatal(err)
	}
	responses := translationeval.Responses{
		Version: plan.Version, DatasetSHA256: plan.DatasetSHA256,
		PromptSHA256: plan.PromptSHA256, SchemaSHA256: plan.SchemaSHA256,
		Origin: "synthetic_replay", Model: "synthetic-model", PromptVersion: "synthetic-cli-fixture",
	}
	var reviews translationeval.Reviews
	for i, c := range dataset.Cases {
		body := fixtureJSON(t, map[string]string{
			"contract_version": plan.Inputs[i].Payload.ContractVersion,
			"input_id":         plan.Inputs[i].Payload.InputID,
			"target_language":  string(c.Target),
			"title":            c.Reference.Title, "summary": c.Reference.Summary,
		})
		responses.Items = append(responses.Items, translationeval.Response{CaseID: c.ID, Body: string(body)})
		reviews.Items = append(reviews.Items, translationeval.Review{
			CaseID: c.ID, ResponseSHA256: translationeval.Digest(body), Reviewer: "synthetic-cli-fixture",
			Meaning: "faithful", Language: "correct", Naturalness: 4,
			Notes: "Authored fixture replay tests process behavior, not a real model or bilingual assessment.",
		})
	}
	responsesPath := writeFixture(t, dir, "responses.json", fixtureJSON(t, responses))
	reviewsPath := writeFixture(t, dir, "reviews.json", fixtureJSON(t, reviews))
	blocked := translationeval.Reviews{Items: append([]translationeval.Review(nil), reviews.Items...)}
	blocked.Items[0].Meaning = "changed"
	blockedPath := writeFixture(t, dir, "blocked.json", fixtureJSON(t, blocked))
	incomplete := responses
	incomplete.Items = incomplete.Items[:23]
	incompletePath := writeFixture(t, dir, "incomplete.json", fixtureJSON(t, incomplete))
	alias := strings.Replace(string(fixtureJSON(t, blocked)), `"meaning":"changed"`, `"meaning":"changed","Meaning":"faithful"`, 1)
	aliasPath := writeFixture(t, dir, "alias.json", []byte(alias))

	for _, tc := range []struct {
		name, status, diagnostic string
		args                     []string
		exit                     int
	}{
		{name: "plan", exit: 0},
		{name: "complete", status: "criteria_met", args: []string{"-responses", responsesPath, "-reviews", reviewsPath}},
		{name: "missing review", status: "needs_semantic_review", args: []string{"-responses", responsesPath}, exit: 1},
		{name: "changed meaning", status: "blocked", args: []string{"-responses", responsesPath, "-reviews", blockedPath}, exit: 1},
		{name: "missing case", status: "incomplete", args: []string{"-responses", incompletePath}, exit: 1},
		{name: "ambiguous field", diagnostic: "invalid or mismatched translation evaluation artifact", args: []string{"-responses", responsesPath, "-reviews", aliasPath}, exit: 1},
		{name: "review without responses", diagnostic: "reviews require responses", args: []string{"-reviews", reviewsPath}, exit: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, binary, append([]string{"-prompt", promptPath}, tc.args...)...)
			cmd.Dir = dir        // Explicit file paths must work outside the API checkout.
			cmd.Env = []string{} // The fixture process receives no inherited credentials.
			var stderr strings.Builder
			cmd.Stderr = &stderr
			output, err := cmd.Output()
			if ctx.Err() != nil {
				t.Fatal("CLI process exceeded its deadline")
			}
			exit := 0
			if err != nil {
				var exitErr *exec.ExitError
				if !errors.As(err, &exitErr) {
					t.Fatal("CLI could not execute:", err)
				}
				exit = exitErr.ExitCode()
			}
			if exit != tc.exit {
				t.Fatalf("exit=%d, want=%d; stderr=%s", exit, tc.exit, stderr.String())
			}
			if tc.exit == 0 && stderr.Len() != 0 {
				t.Fatalf("successful CLI emitted a diagnostic: %s", stderr.String())
			}
			if tc.exit != 0 && !strings.HasPrefix(stderr.String(), "translation evaluation failed:") {
				t.Fatalf("failed CLI lost its diagnostic prefix: %s", stderr.String())
			}
			if tc.diagnostic != "" {
				if len(output) != 0 || !strings.Contains(stderr.String(), tc.diagnostic) {
					t.Fatalf("artifact/argument failure emitted success output or lost diagnostic: %s / %s", output, stderr.String())
				}
				return
			}
			if tc.name == "plan" {
				var got translationeval.Plan
				if json.Unmarshal(output, &got) != nil || len(got.Inputs) != 24 || !got.Synthetic || got.ProviderCallsEnabled {
					t.Fatalf("invalid offline plan: %s", output)
				}
			} else {
				var got translationeval.Report
				if json.Unmarshal(output, &got) != nil || got.Status != tc.status || len(got.Cases) != 24 || got.QualityApproval || got.Origin != "synthetic_replay" {
					t.Fatalf("unexpected report: %s", output)
				}
			}
		})
	}
}

func fixtureJSON(t *testing.T, value any) []byte {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func writeFixture(t *testing.T, dir, name string, data []byte) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

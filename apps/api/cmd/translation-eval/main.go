// translation-eval reads local files only. It cannot dispatch provider work.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/translationeval"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "translation evaluation failed:", err)
		os.Exit(1)
	}
}
func run() error {
	promptPath := flag.String("prompt", "internal/platform/deepseek/prompts/translation.txt", "local frozen prompt file")
	responsesPath := flag.String("responses", "", "optional local response artifact; omit to prepare offline plan")
	reviewsPath := flag.String("reviews", "", "optional local review artifact, bound to response hashes")
	flag.Parse()
	promptFile, err := os.Open(*promptPath)
	if err != nil {
		return fmt.Errorf("prompt file unavailable")
	}
	defer promptFile.Close()
	// Bound prompt reads as well as artifact reads; never read credentials/env.
	prompt, err := io.ReadAll(io.LimitReader(promptFile, (64<<10)+1))
	if err != nil {
		return fmt.Errorf("prompt file unreadable")
	}
	plan, err := translationeval.Prepare(prompt)
	if err != nil {
		return err
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if *responsesPath == "" {
		if *reviewsPath != "" {
			return fmt.Errorf("reviews require responses")
		}
		return enc.Encode(plan)
	}
	f, err := os.Open(*responsesPath)
	if err != nil {
		return fmt.Errorf("responses file unavailable")
	}
	defer f.Close()
	responses, err := translationeval.ReadResponses(f)
	if err != nil {
		return err
	}
	var reviews translationeval.Reviews
	if *reviewsPath != "" {
		f, err := os.Open(*reviewsPath)
		if err != nil {
			return fmt.Errorf("reviews file unavailable")
		}
		defer f.Close()
		reviews, err = translationeval.ReadReviews(f)
		if err != nil {
			return err
		}
	}
	report, err := translationeval.Score(plan, responses, reviews)
	if err != nil {
		return err
	}
	if err := enc.Encode(report); err != nil {
		return err
	}
	if report.Status != "criteria_met" {
		return fmt.Errorf("offline report is blocked or still requires responses/reviews")
	}
	return nil
}

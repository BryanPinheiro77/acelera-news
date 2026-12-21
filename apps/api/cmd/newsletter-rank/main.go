// newsletter-rank prepares request batches or validates a local assessment
// artifact and prints highlights. No provider or email transport is constructed.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/newsletter"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/platform/config"
	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		slog.Error(err.Error())
		os.Exit(1)
	}
}

func run(args []string, output io.Writer) error {
	flags := flag.NewFlagSet("newsletter-rank", flag.ContinueOnError)
	cutoffRaw := flags.String("cutoff", "", "Frozen edition cutoff in RFC3339 (required)")
	responsesPath := flags.String("responses", "", "Local JSON array of assessment responses; omit to print request batches")
	if err := flags.Parse(args); err != nil {
		return err
	}
	cutoff, err := time.Parse(time.RFC3339, *cutoffRaw)
	if err != nil || flags.NArg() != 0 {
		return errors.New("valid -cutoff is required; no positional arguments")
	}
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, cfg.DatabaseURL)
	if err != nil {
		return errors.New("newsletter database configuration invalid")
	}
	defer pool.Close()
	items, err := newsletter.LoadCandidates(ctx, pool, cutoff)
	if err != nil {
		return err
	}
	requests, err := newsletter.Requests(items, cutoff)
	if err != nil {
		return err
	}
	if *responsesPath == "" {
		return json.NewEncoder(output).Encode(requests)
	}
	file, err := os.Open(*responsesPath)
	if err != nil {
		return errors.New("newsletter assessment file unavailable")
	}
	defer file.Close()
	assessor, err := newsletter.ReadAssessments(file, requests)
	if err != nil {
		return err
	}
	selection, err := newsletter.Rank(ctx, items, cutoff, assessor)
	if err != nil {
		return err
	}
	if err := newsletter.Revalidate(ctx, pool, selection); err != nil {
		return err
	}
	return json.NewEncoder(output).Encode(selection)
}

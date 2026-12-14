package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/opsreport"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/platform/config"
	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	flags := flag.NewFlagSet("pipeline-report", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	hours := flags.Int("hours", 24, "UTC reporting window in hours (maximum 168)")
	runID := flags.String("run", "", "Optional backend provider run for allowance reporting")
	if err := flags.Parse(os.Args[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			fmt.Fprintln(os.Stdout, "Usage: pipeline-report [-hours 1..168] [-run provider-run]")
			return nil
		}
		return errors.New("invalid pipeline-report options")
	}
	if flags.NArg() != 0 {
		return errors.New("unexpected pipeline-report arguments")
	}
	if err := opsreport.Validate(*hours, *runID); err != nil {
		return err
	}
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	pool, err := pgxpool.New(ctx, cfg.DatabaseURL)
	if err != nil {
		return opsreport.ErrUnavailable
	}
	defer pool.Close()
	report, err := opsreport.Read(ctx, pool, *hours, *runID)
	if err != nil {
		return err
	}
	encoder := json.NewEncoder(os.Stdout)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(report); err != nil {
		return errors.New("pipeline report output unavailable")
	}
	return nil
}

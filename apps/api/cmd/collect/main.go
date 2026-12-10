package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/articles"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/collection"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/platform/config"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/sources"
	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	if err := run(); err != nil {
		slog.Error(err.Error())
		os.Exit(1)
	}
}

func run() error {
	sourceID := flag.String("source", "infoq", "Admitted source identifier")
	dryRun := flag.Bool("dry-run", false, "Fetch and validate without database writes")
	flag.Parse()
	if flag.NArg() != 0 {
		return errors.New("unexpected collection arguments")
	}
	source, err := sources.Find(*sourceID)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	var repository collection.Repository
	if !*dryRun {
		cfg, err := config.Load()
		if err != nil {
			return err
		}
		pool, err := pgxpool.New(ctx, cfg.DatabaseURL)
		if err != nil {
			return errors.New("database configuration is invalid")
		}
		defer pool.Close()
		repository = articles.Store{Pool: pool}
	}
	report, err := collection.Collect(ctx, source, collection.Fetcher{}, repository)
	if err != nil {
		return err
	}
	return json.NewEncoder(os.Stdout).Encode(report)
}

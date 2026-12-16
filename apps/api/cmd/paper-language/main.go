// paper-language previews or applies one bounded batch of stored arXiv language
// corrections. It never fetches content or runs translation/provider jobs.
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

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/platform/config"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/publication"
	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		slog.Error(err.Error())
		os.Exit(1)
	}
}

func run(args []string) error {
	flags := flag.NewFlagSet("paper-language", flag.ContinueOnError)
	apply := flags.Bool("apply", false, "Apply corrections and enqueue translations; default previews only")
	limit := flags.Int("limit", 32, "Maximum records in this batch (1-150)")
	after := flags.Int64("after-id", 0, "Continue after this article ID")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 || *limit < 1 || *limit > 150 || *after < 0 {
		return errors.New("invalid paper language batch arguments")
	}
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, cfg.DatabaseURL)
	if err != nil {
		return errors.New("invalid database configuration")
	}
	defer pool.Close()
	rows, err := pool.Query(ctx, `SELECT id FROM articles WHERE source_id='arxiv' AND original_language='und'
		AND publication_status='published' AND evidence_status='passed' AND withheld_reason='primary_source'
		AND id>$1 ORDER BY id LIMIT $2`, *after, *limit)
	if err != nil {
		return errors.New("paper language batch unavailable")
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return errors.New("paper language batch unavailable")
		}
		ids = append(ids, id)
	}
	rows.Close()
	if rows.Err() != nil {
		return errors.New("paper language batch unavailable")
	}
	store := publication.NewProduction(pool)
	for _, id := range ids {
		result, err := store.RepairPaperLanguage(ctx, id, *apply)
		if err != nil {
			return err
		}
		if err := json.NewEncoder(os.Stdout).Encode(struct {
			ID       int64  `json:"id"`
			Language string `json:"language"`
			Applied  bool   `json:"applied"`
		}{id, result.Language, result.Changed}); err != nil {
			return err
		}
	}
	return nil
}

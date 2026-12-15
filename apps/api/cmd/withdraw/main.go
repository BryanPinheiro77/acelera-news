// Command withdraw takes one published article off the site (ADR 0043). It is
// the operator's path to pull an automatic publication; the audit trail
// records the operation, reason and content version.
package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/publication"
	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	article := flag.Int64("article", 0, "article ID to withdraw")
	version := flag.Int("version", 0, "content version currently published")
	reason := flag.String("reason", "", "source_withdrawn, correction_pending or source_not_admitted")
	operation := flag.String("operation", "", "unique operation ID, e.g. manual-20261215-1 (repeat it to retry safely)")
	flag.Parse()
	if err := run(*article, *version, *reason, *operation); err != nil {
		slog.Error("withdrawal failed", "error", err)
		os.Exit(1)
	}
}

func run(article int64, version int, reason, operation string) error {
	if article < 1 || version < 1 || reason == "" || operation == "" {
		return fmt.Errorf("-article, -version, -reason and -operation are required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		return fmt.Errorf("database unavailable")
	}
	defer pool.Close()
	result, err := publication.NewProduction(pool).Withdraw(ctx, operation, article, version, reason)
	if err != nil {
		return err
	}
	fmt.Printf("article %d version %d: %s (%s)\n", result.ArticleID, result.ContentVersion, result.Status, result.Reason)
	return nil
}

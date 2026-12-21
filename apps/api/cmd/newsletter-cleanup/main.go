// newsletter-cleanup applies retention only. It cannot send email or rank news.
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/newsletterdelivery"
	"github.com/jackc/pgx/v5/pgxpool"
)

func run(ctx context.Context) error {
	if os.Getenv("NEWSLETTER_CLEANUP_APPLY") != "1" {
		return errors.New("explicit NEWSLETTER_CLEANUP_APPLY=1 is required")
	}
	if os.Getenv("DATABASE_URL") == "" {
		return errors.New("DATABASE_URL is required")
	}
	pool, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		return errors.New("newsletter database unavailable")
	}
	defer pool.Close()
	service := newsletterdelivery.New(pool, nil, "")
	total := int64(0)
	for range 100 {
		n, err := service.Cleanup(ctx)
		if err != nil {
			return err
		}
		total += n
		if n == 0 {
			fmt.Printf("Newsletter retention rows removed: %d\n", total)
			return nil
		}
	}
	return errors.New("newsletter cleanup pass limit reached; run again to finish")
}
func main() {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	if err := run(ctx); err != nil {
		fmt.Fprintln(os.Stderr, err.Error())
		os.Exit(1)
	}
}

// erasure-replay redoes, after a dump is restored, the account deletions and
// newsletter cancellations recorded in the API log since the dump (#229, ADR
// 0070). It reads the log on stdin, prints counts only, and changes nothing
// without ERASURE_REPLAY_APPLY=1. Replaying twice is harmless.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/accounts"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/newsletterdelivery"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/platform/erasure"
	"github.com/jackc/pgx/v5/pgxpool"
)

func run(ctx context.Context, input io.Reader, output io.Writer) error {
	recorder := erasure.NewRecorder(os.Getenv("ERASURE_SECRET"))
	if recorder == nil {
		return fmt.Errorf("ERASURE_SECRET must be the %d+ byte secret that wrote the records", erasure.MinSecretBytes)
	}
	secret := []byte(os.Getenv("NEWSLETTER_SECRET"))
	if len(secret) < newsletterdelivery.MinSecretBytes {
		return errors.New("NEWSLETTER_SECRET is required to find subscriptions")
	}
	if os.Getenv("DATABASE_URL") == "" {
		return errors.New("DATABASE_URL is required")
	}
	records, err := erasure.ReadRecords(input)
	if err != nil {
		return fmt.Errorf("reading the log: %w", err)
	}
	fmt.Fprintf(output, "Erasure records read: %d accounts, %d newsletter\n", len(records[erasure.Account]), len(records[erasure.Newsletter]))
	pool, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		return errors.New("database unavailable")
	}
	defer pool.Close()
	apply := os.Getenv("ERASURE_REPLAY_APPLY") == "1"
	deleted, err := accounts.ReplayErasures(ctx, pool, recorder, records, apply)
	if err != nil {
		return fmt.Errorf("replaying account erasures: %w", err)
	}
	canceled, err := newsletterdelivery.New(pool, secret, "").ReplayErasures(ctx, recorder, records, apply)
	if err != nil {
		return fmt.Errorf("replaying newsletter erasures: %w", err)
	}
	verb := "would be erased (dry run; set ERASURE_REPLAY_APPLY=1 to apply)"
	if apply {
		verb = "erased again"
	}
	fmt.Fprintf(output, "Addresses with an account, registration or account email %s: %d\n", verb, deleted)
	fmt.Fprintf(output, "Newsletter subscriptions %s: %d\n", verb, canceled)
	return nil
}

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	if err := run(ctx, os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err.Error())
		os.Exit(1)
	}
}

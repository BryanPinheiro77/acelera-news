package main

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/platform/config"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/platform/database"
	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	if err := run(); err != nil {
		slog.Error(err.Error())
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, cfg.DatabaseURL)
	if err != nil {
		return errors.New("database configuration is invalid")
	}
	defer pool.Close()
	if err := database.Migrate(ctx, pool); err != nil {
		return err
	}
	slog.Info("database migrations applied")
	return nil
}

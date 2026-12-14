package main

import (
	"context"
	"errors"
	"flag"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/collection"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/worker"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Sources carry their own 15-minute due times; the tick only bounds how soon a
// due source is noticed.
const collectionTick = time.Minute

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))
	if err := run(); err != nil {
		// Connection errors may contain credentials. Log only a controlled message.
		slog.Error(err.Error())
		os.Exit(1)
	}
}

func run() error {
	once := flag.Bool("once", false, "Run one pass of each enabled stage and exit")
	flag.Parse()
	if flag.NArg() != 0 {
		return errors.New("unexpected worker arguments")
	}
	cfg, err := worker.LoadConfig(os.LookupEnv)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := pgxpool.New(ctx, cfg.DatabaseURL)
	if err != nil {
		return errors.New("database configuration is invalid")
	}
	defer pool.Close()

	var stages []worker.Stage
	if cfg.Collection.Enabled {
		schedule := collection.NewSchedule(pool, collection.Fetcher{})
		stages = append(stages, worker.Stage{
			Name: "collection", LockKey: worker.CollectionLockKey, Interval: collectionTick,
			Pass: func(ctx context.Context) error {
				result, err := schedule.RunPass(ctx, cfg.Collection.Sources)
				slog.InfoContext(ctx, "collection pass", "claimed", result.Claimed, "completed", result.Completed,
					"not_modified", result.NotModified, "failed", result.Failed, "skipped", result.Skipped)
				return err
			},
		})
	}
	runner := worker.Runner{Stages: stages, Lock: worker.AdvisoryLocker{Pool: pool}}
	slog.Info("worker starting", "collection", cfg.Collection.Enabled, "once", *once)
	if *once {
		runner.RunOnce(ctx)
		return nil
	}

	server := &http.Server{
		Addr:              cfg.Address,
		Handler:           worker.HealthHandler(pool.Ping),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       5 * time.Second,
		WriteTimeout:      5 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	serverErrors := make(chan error, 1)
	go func() {
		slog.Info("worker health listening", "address", cfg.Address)
		serverErrors <- server.ListenAndServe()
	}()
	runCtx, cancelRun := context.WithCancel(ctx)
	defer cancelRun()
	done := make(chan struct{})
	go func() {
		runner.Run(runCtx)
		close(done)
	}()

	var result error
	select {
	case err := <-serverErrors:
		if !errors.Is(err, http.ErrServerClosed) {
			result = errors.New("worker could not serve health checks")
		}
	case <-ctx.Done():
	}
	// In-flight passes record cancellation through their own recovery paths.
	cancelRun()
	<-done
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		_ = server.Close()
		return errors.New("worker graceful shutdown did not complete")
	}
	return result
}

package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/accounts"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/articles"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/newsletterdelivery"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/platform/config"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/platform/httpapi"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/reading"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/sources"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/translationstorage"

	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	if err := run(); err != nil {
		// Connection errors may contain credentials. Log only a controlled message.
		slog.Error(err.Error())
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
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
	readLimit, err := config.ReadConcurrency(pool.Config().MaxConns)
	if err != nil {
		return err
	}

	store := articles.Store{Pool: pool}
	translations := translationstorage.New(pool)
	reader := reading.Service{Load: store.ReadPublished, Admit: sources.ReadingPermissions, LookupTranslation: translations.Lookup}
	// Newsletter constructors remain disabled. No address, token secret, mail
	// credential or scheduler is activated by starting the ordinary API.
	mux := http.NewServeMux()
	// mux.Handle("/v1/accounts/", accounts.New(pool, nil).Handler())
	// mux.Handle("/v1/newsletter/", newsletterdelivery.Handler(newsletterdelivery.New(pool, nil, ""), os.Getenv("SITE_URL")))
	mux.Handle("/v1/accounts/", accounts.New(pool, nil).Handler())
	mux.Handle("/v1/newsletter/", newsletterdelivery.Handler(newsletterdelivery.New(pool, nil, ""), os.Getenv("SITE_URL")))
	mux.Handle("/", httpapi.NewLocalizedHandler(pool.Ping, store.ListPublished, reader.Read, store.Discover, store.LocalizedFeed, readLimit))
	server := &http.Server{
		Addr:              cfg.Address,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	serverErrors := make(chan error, 1)
	go func() {
		slog.Info("API listening", "address", cfg.Address)
		serverErrors <- server.ListenAndServe()
	}()

	select {
	case err := <-serverErrors:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return errors.New("API could not serve HTTP requests")
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			_ = server.Close()
			return errors.New("API graceful shutdown did not complete")
		}
		return nil
	}
}

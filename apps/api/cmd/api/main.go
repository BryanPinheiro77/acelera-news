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
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/admin"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/articlebody"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/articles"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/hostmetrics"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/newsletterdelivery"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/platform/config"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/platform/erasure"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/platform/httpapi"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/platform/resend"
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
	reader := reading.Service{Load: store.ReadPublished, Admit: sources.ReadingPermissions, LookupTranslation: translations.Lookup,
		LoadBody: articlebody.Store{Pool: pool}.Read,
		BodyPending: func(ctx context.Context, id int64, language string) (bool, error) {
			return articlebody.Store{Pool: pool}.Pending(ctx, id, language, sources.ArticleBodyIDs(), sources.PrimaryIDs())
		}}
	// Newsletter mail turns on only with a complete configuration (ADR 0053);
	// otherwise subscribing reports the newsletter as unavailable.
	newsletterConfig, err := newsletterdelivery.LoadConfig(os.LookupEnv)
	if err != nil {
		return err
	}
	if newsletterConfig.Warning != "" {
		slog.Error(newsletterConfig.Warning)
	}
	newsletter := newsletterdelivery.New(pool, nil, "")
	if newsletterConfig.Enabled {
		newsletter = newsletterdelivery.NewProduction(pool, newsletterConfig, resend.NewProduction(newsletterConfig.ResendKey, newsletterConfig.From))
	}
	// Erasures are recorded in the log by pseudonym so a restored dump can have
	// them redone (#229, ADR 0070).
	erasures := erasure.NewRecorder(os.Getenv("ERASURE_SECRET"))
	if erasures == nil {
		slog.Warn("ERASURE_SECRET is not set: erasures will not be recorded for a restore")
	}
	newsletter.WithErasureLog(erasures)
	// The admin panel exists only with a configured password hash (ADR 0060).
	adminAuth, err := admin.NewAuth(pool, os.Getenv("ADMIN_PASSWORD_HASH"))
	if err != nil {
		return err
	}
	mux := http.NewServeMux()
	// Registration and password recovery need account email (#234); without a
	// complete configuration they stay unavailable. Erasure of the newsletter
	// stays unavailable (fail closed) until the newsletter secret is configured.
	mailConfig := accounts.LoadMailConfig(os.LookupEnv)
	if mailConfig.Warning != "" {
		slog.Error(mailConfig.Warning)
	}
	var accountMailer *accounts.Mailer
	if mailConfig.Enabled {
		accountMailer = accounts.NewMailer(resend.NewProduction(mailConfig.Key, mailConfig.From), mailConfig.Secret, mailConfig.Site)
	}
	// New passwords are checked against known breaches with k-anonymity (#235).
	accountService := accounts.New(pool, accountMailer).WithNewsletter(newsletter).WithBreachCheck(accounts.NewPwnedPasswords()).WithErasureLog(erasures)
	go accountService.RunMailer(ctx)
	go accountService.RunCleanup(ctx)
	mux.Handle("/v1/accounts/", accountService.Handler())
	metricsSources := hostmetrics.Sources{Proc: "/proc", Disk: "/", ContainersDir: os.Getenv("HOST_METRICS_DIR")}
	mux.Handle("/v1/admin/", admin.Handler(adminAuth, func(ctx context.Context) (admin.Overview, error) {
		view, err := admin.ReadOverview(ctx, pool)
		if err == nil {
			resources := hostmetrics.Read(ctx, metricsSources)
			view.Resources = &resources
		}
		return view, err
	}))
	mux.Handle("/v1/newsletter/", newsletterdelivery.Handler(newsletter, os.Getenv("SITE_URL")))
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

package main

import (
	"context"
	"errors"
	"flag"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/articlebody"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/articles"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/checking"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/collection"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/evidenceretrieval"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/newsletterdelivery"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/platform/deepseek"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/platform/resend"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/primarysources"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/providerbudget"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/publication"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/sources"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/storygroups"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/translationrun"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/translationstorage"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/verificationhistory"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/worker"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Sources carry their own 15-minute due times; the tick only bounds how soon a
// due source is noticed. Checking runs every 5 minutes (ADR 0057).
const (
	collectionTick   = time.Minute
	verificationTick = 5 * time.Minute
	translationTick  = 5 * time.Minute
	articleBodyTick  = 5 * time.Minute
	// The provider ledger admits one attempt at a time, and back-to-back
	// translation or writing calls leave a waiting check no gap. Checking
	// (about a minute) starts each tick; translation (about 20 seconds) and
	// writing (one story) follow in their own phases. This separates phases;
	// it is not a priority guarantee.
	translationOffset = 2 * time.Minute
	articleBodyOffset = 3*time.Minute + 30*time.Second
	// arXiv announces once per weekday and asks for gentle polling; the KEV
	// mirror changes a few times a week.
	papersTick     = 6 * time.Hour
	advisoriesTick = 6 * time.Hour
	// Proceedings come out once a year per event; a daily pass also spends
	// the daily allowance.
	proceedingsTick = 24 * time.Hour
	// The Monday edition goes out within minutes of 09:00 São Paulo, and
	// retention cleanup keeps pace with it.
	newsletterTick = 15 * time.Minute
	// Grouping follows publication, which checking does every 5 minutes.
	storyGroupsTick = 5 * time.Minute
)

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

	poolConfig, err := pgxpool.ParseConfig(cfg.DatabaseURL)
	if err != nil {
		return errors.New("database configuration is invalid")
	}
	worker.SizePool(poolConfig)
	pool, err := pgxpool.NewWithConfig(ctx, poolConfig)
	if err != nil {
		return errors.New("database configuration is invalid")
	}
	defer pool.Close()

	for _, warning := range cfg.Warnings {
		slog.Error(warning)
	}
	var stages []worker.Stage
	var feeds []string
	var events []string
	papers, advisories := false, false
	for _, id := range cfg.Collection.Sources {
		switch {
		case id == sources.ArxivSourceID:
			papers = true
		case id == sources.KEVSourceID:
			advisories = true
		case sources.IsSBC(id):
			events = append(events, id)
		default:
			feeds = append(feeds, id)
		}
	}
	// Primary sources are published as collected (ADR 0047).
	publishPrimary := publication.NewProduction(pool).PublishPrimary
	if cfg.Collection.Enabled && papers {
		round := primarysources.NewPapers(pool, publishPrimary)
		stages = append(stages, worker.Stage{
			Name: "papers", LockKey: worker.PapersLockKey, Interval: papersTick,
			Pass: func(ctx context.Context) error {
				result, err := round.Run(ctx)
				slog.InfoContext(ctx, "papers pass", "collected", result.Collected, "published", result.Published)
				return err
			},
		})
	}
	if cfg.Collection.Enabled && advisories {
		round := primarysources.NewAdvisories(pool, publishPrimary)
		stages = append(stages, worker.Stage{
			Name: "advisories", LockKey: worker.AdvisoriesLockKey, Interval: advisoriesTick,
			Pass: func(ctx context.Context) error {
				result, err := round.Run(ctx)
				slog.InfoContext(ctx, "advisories pass", "collected", result.Collected, "published", result.Published, "not_modified", result.NotModified)
				return err
			},
		})
	}
	if cfg.Collection.Enabled && len(events) > 0 {
		round := primarysources.NewProceedings(pool, events, publishPrimary)
		stages = append(stages, worker.Stage{
			Name: "proceedings", LockKey: worker.ProceedingsLockKey, Interval: proceedingsTick,
			Pass: func(ctx context.Context) error {
				result, err := round.Run(ctx)
				slog.InfoContext(ctx, "proceedings pass", "collected", result.Collected, "published", result.Published)
				return err
			},
		})
	}
	if cfg.Collection.Enabled && len(feeds) > 0 {
		schedule := collection.NewSchedule(pool, collection.Fetcher{})
		stages = append(stages, worker.Stage{
			Name: "collection", LockKey: worker.CollectionLockKey, Interval: collectionTick,
			Pass: func(ctx context.Context) error {
				result, err := schedule.RunPass(ctx, feeds)
				slog.InfoContext(ctx, "collection pass", "claimed", result.Claimed, "completed", result.Completed,
					"not_modified", result.NotModified, "failed", result.Failed, "skipped", result.Skipped)
				return err
			},
		})
	}
	// Grouping reads published stories and calls no provider (ADR 0067).
	stages = append(stages, worker.Stage{
		Name: "story_groups", LockKey: worker.StoryGroupsLockKey, Interval: storyGroupsTick,
		Pass: func(ctx context.Context) error {
			result, err := storygroups.Run(ctx, pool, time.Now())
			slog.InfoContext(ctx, "story groups pass", "compared", result.Compared, "grouped", result.Grouped, "promoted", result.Promoted)
			return err
		},
	})
	if cfg.Verification.Enabled {
		extract, assess, model := deepseek.PromptVersions()
		versions := verificationhistory.Versions{ExtractionPrompt: extract, AssessmentPrompt: assess, Model: model}
		// ADR 0043: verification and automatic publication are live behind
		// WORKER_VERIFICATION_ENABLED, the provider key and a human price
		// review. Once the review expires the provider client reports itself
		// disabled and each round stops before capturing anything.
		prices := providerbudget.PriceBook{Version: providerbudget.PriceVersion, ReviewedAt: cfg.PricesReviewedAt,
			ValidUntil: cfg.PricesReviewedAt.Add(providerbudget.ProductionPriceValidity), Production: true}
		store := publication.NewProduction(pool)
		check := checking.Checker(store, versions, func(runID string) checking.Provider {
			return deepseek.NewProduction(cfg.ProviderKey, providerbudget.Store{Pool: pool}, runID, prices)
		}, articles.Store{Pool: pool}.SetClassification)
		round := checking.Round{
			Select: func(ctx context.Context, limit int) ([]checking.Candidate, error) {
				return checking.SelectCandidates(ctx, pool, limit)
			},
			Check: check, Now: time.Now,
		}
		stages = append(stages, worker.Stage{
			Name: "verification", LockKey: worker.VerificationLockKey, Interval: verificationTick,
			Pass: func(ctx context.Context) error {
				// Finish attributions an earlier failure interrupted (ADR 0057).
				if recovered, err := store.RecoverAttributions(ctx); err != nil {
					slog.WarnContext(ctx, "attribution recovery failed")
				} else if recovered > 0 {
					slog.InfoContext(ctx, "attribution recovery", "published", recovered)
				}
				result, err := round.RunRound(ctx)
				slog.InfoContext(ctx, "verification round", "selected", result.Selected, "checked", result.Checked,
					"failed", result.Failed, "stopped", result.Stopped)
				return err
			},
		})
	}
	if cfg.Translation.Enabled {
		// Reconciliation and expired-attempt recovery run without provider
		// calls. Generation is live only with a valid human price review
		// (ADR 0044); otherwise the generator stays disabled.
		round := translationrun.Round{Pool: pool, Store: translationstorage.New(pool), Now: time.Now,
			NewGenerator: func(runID string) translationrun.Generator {
				if cfg.PricesReviewedAt.IsZero() {
					return deepseek.NewBudgeted(cfg.ProviderKey, providerbudget.Store{Pool: pool}, runID)
				}
				return deepseek.NewProduction(cfg.ProviderKey, providerbudget.Store{Pool: pool}, runID, providerbudget.PriceBook{
					Version: providerbudget.PriceVersion, ReviewedAt: cfg.PricesReviewedAt,
					ValidUntil: cfg.PricesReviewedAt.Add(providerbudget.ProductionPriceValidity), Production: true})
			}}
		stages = append(stages, worker.Stage{
			Name: "translation", LockKey: worker.TranslationLockKey, Interval: translationTick, Offset: translationOffset,
			Pass: func(ctx context.Context) error {
				result, err := round.RunRound(ctx)
				slog.InfoContext(ctx, "translation round", "reconciled", result.Reconciled, "enqueued", result.Enqueued,
					"recovered", result.Recovered, "claimed", result.Claimed, "consume_skipped", result.ConsumeSkipped)
				return err
			},
		})
	}
	if cfg.ArticleBody.Enabled {
		// ADR 0058: bodies for published news, and ADR 0064: explanations of
		// papers and advisories, after checking and translation
		// in priority; the round yields once the day's budget is 60% used.
		prices := providerbudget.PriceBook{Version: providerbudget.PriceVersion, ReviewedAt: cfg.PricesReviewedAt,
			ValidUntil: cfg.PricesReviewedAt.Add(providerbudget.ProductionPriceValidity), Production: true}
		budget := providerbudget.Store{Pool: pool}
		round := articlebody.Round{Store: articlebody.Store{Pool: pool}, Read: evidenceretrieval.NewMaterialReader().WithPDFText(pdfTextPath()),
			NewWriter: func(runID string) articlebody.Writer {
				return deepseek.NewArticleProduction(cfg.ProviderKey, budget, runID, prices)
			},
			Today: budget.Today, Sources: sources.ArticleBodyIDs(), Primary: sources.PrimaryIDs(), PeerReviewed: sources.PeerReviewed, Now: time.Now,
			Name: func(id string) (string, bool) {
				source, err := sources.Find(id)
				return source.Name, err == nil
			}}
		stages = append(stages, worker.Stage{
			Name: "article_body", LockKey: worker.ArticleBodyLockKey, Interval: articleBodyTick, Offset: articleBodyOffset,
			Pass: func(ctx context.Context) error {
				result, err := round.Run(ctx)
				slog.InfoContext(ctx, "article body round", "yielded", result.Yielded, "selected", result.Selected,
					"written", result.Written, "unwritable", result.Unwritable, "rewritten", result.Rewritten, "stopped", result.Stopped)
				return err
			},
		})
	}
	// Newsletter (ADR 0050, 0053): retention cleanup always runs. With mail
	// configured and a valid price review, the pass also ranks and sends the
	// Monday edition; RunWeekly does nothing outside its 24 hours. Each pass
	// has its own run ID, so its ranking batches share one run allowance.
	newsletterConfig, err := newsletterdelivery.LoadConfig(os.LookupEnv)
	if err != nil {
		return err
	}
	if newsletterConfig.Warning != "" {
		slog.Error(newsletterConfig.Warning)
	}
	newsletter := newsletterdelivery.New(pool, nil, "")
	weekly := newsletterConfig.Enabled && cfg.ProviderKey != "" && !cfg.PricesReviewedAt.IsZero()
	if newsletterConfig.Enabled {
		newsletter = newsletterdelivery.NewProduction(pool, newsletterConfig, resend.NewProduction(newsletterConfig.ResendKey, newsletterConfig.From))
		if !weekly {
			slog.Error("newsletter editions disabled: ranking needs DEEPSEEK_API_KEY and a current DEEPSEEK_PRICES_REVIEWED_AT")
		}
	}
	stages = append(stages, worker.Stage{
		Name: "newsletter", LockKey: worker.NewsletterLockKey, Interval: newsletterTick,
		Pass: func(ctx context.Context) error {
			removed, err := newsletterdelivery.CleanupAll(ctx, newsletter)
			if err != nil || !weekly {
				slog.InfoContext(ctx, "newsletter pass", "removed", removed)
				return err
			}
			now := time.Now()
			prices := providerbudget.PriceBook{Version: providerbudget.PriceVersion, ReviewedAt: cfg.PricesReviewedAt,
				ValidUntil: cfg.PricesReviewedAt.Add(providerbudget.ProductionPriceValidity), Production: true}
			assessor := deepseek.NewNewsletterProduction(cfg.ProviderKey, providerbudget.Store{Pool: pool}, "newsletter-"+now.UTC().Format("20060102T1504"), prices)
			// The stored ranking attempts bound paid retries per edition.
			sent, err := newsletter.RunWeekly(ctx, now, assessor)
			if errors.Is(err, newsletterdelivery.ErrRankingAttempts) {
				slog.InfoContext(ctx, "newsletter pass", "removed", removed, "skipped", "ranking attempts exhausted for this edition")
				return nil
			}
			slog.InfoContext(ctx, "newsletter pass", "removed", removed, "sent", sent)
			return err
		},
	})
	runner := worker.Runner{Stages: stages, Lock: worker.AdvisoryLocker{Pool: pool}}
	slog.Info("worker starting", "collection", cfg.Collection.Enabled, "verification", cfg.Verification.Enabled,
		"translation", cfg.Translation.Enabled, "once", *once)
	if *once {
		if err := runner.RunOnce(ctx); err != nil {
			return errors.New("worker one-shot pass did not complete")
		}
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
	runErr := make(chan error, 1)
	go func() { runErr <- runner.Run(runCtx) }()

	var result error
	select {
	case err := <-serverErrors:
		if !errors.Is(err, http.ErrServerClosed) {
			result = errors.New("worker could not serve health checks")
		}
	case <-ctx.Done():
	}
	// Restore default signal handling so a second signal forces exit while
	// in-flight passes record cancellation through their own recovery paths.
	stop()
	cancelRun()
	if err := <-runErr; err != nil && result == nil {
		result = errors.New("worker stages are misconfigured")
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		_ = server.Close()
		return errors.New("worker graceful shutdown did not complete")
	}
	return result
}

// pdfTextPath is the cmd/pdftext binary installed beside the worker (ADR
// 0065). Without it, PDF papers are explained from their record alone.
func pdfTextPath() string {
	self, err := os.Executable()
	if err != nil {
		return ""
	}
	path := filepath.Join(filepath.Dir(self), "pdftext")
	if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() {
		slog.Warn("pdftext binary not found; PDF papers use their record alone", "path", path)
		return ""
	}
	return path
}

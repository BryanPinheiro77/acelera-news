package worker

import (
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/sources"
	"slices"
	"strings"
	"testing"
	"time"
)

func env(values map[string]string) func(string) (string, bool) {
	return func(name string) (string, bool) {
		value, ok := values[name]
		return value, ok
	}
}

func TestLoadConfigStartsWithEveryStageDisabled(t *testing.T) {
	cfg, err := LoadConfig(env(map[string]string{"DATABASE_URL": "postgres://example.invalid/example"}))
	if err != nil || cfg.Address != "127.0.0.1:8081" || cfg.Collection.Enabled || cfg.Collection.Sources != nil {
		t.Fatal(cfg, err)
	}
	for _, off := range []string{"false", " false "} {
		cfg, err := LoadConfig(env(map[string]string{"DATABASE_URL": "postgres://example.invalid/example",
			"WORKER_COLLECTION_ENABLED": off, "WORKER_TRANSLATION_ENABLED": off}))
		if err != nil || cfg.Collection.Enabled {
			t.Fatal(off, cfg, err)
		}
	}
}

func TestLoadConfigRequiresDatabaseURLWithoutEchoingIt(t *testing.T) {
	if _, err := LoadConfig(env(nil)); err == nil {
		t.Fatal("missing database configuration must fail")
	}
	_, err := LoadConfig(env(map[string]string{"DATABASE_URL": "postgres://user:secret@db/x", "WORKER_COLLECTION_ENABLED": "yes"}))
	if err == nil || strings.Contains(err.Error(), "secret") {
		t.Fatal(err)
	}
}

func TestLoadConfigEnablesCollectionOnlyWithAdmittedSources(t *testing.T) {
	base := map[string]string{"DATABASE_URL": "postgres://example.invalid/example", "WORKER_COLLECTION_ENABLED": "true"}
	cfg, err := LoadConfig(env(withValues(base, "WORKER_COLLECTION_SOURCES", " infoq ")))
	if err != nil || !cfg.Collection.Enabled || !slices.Equal(cfg.Collection.Sources, []string{"infoq"}) {
		t.Fatal(cfg, err)
	}
	// An empty list means every admitted source.
	all, err := LoadConfig(env(base))
	if err != nil || !slices.Equal(all.Collection.Sources, append(sources.AdmittedIDs(), sources.PrimaryIDs()...)) {
		t.Fatal("empty sources must mean every admitted source", all.Collection.Sources, err)
	}
	for _, sources := range []string{"unknown", "infoq,unknown", "infoq,infoq", "infoq,", strings.Repeat("infoq,", 32) + "infoq"} {
		if _, err := LoadConfig(env(withValues(base, "WORKER_COLLECTION_SOURCES", sources))); err == nil {
			t.Fatalf("accepted collection sources %q", sources)
		}
	}
	disabled := map[string]string{"DATABASE_URL": "postgres://example.invalid/example", "WORKER_COLLECTION_SOURCES": "infoq"}
	if _, err := LoadConfig(env(disabled)); err == nil {
		t.Fatal("sources without the collection gate must fail")
	}
}

func TestLoadConfigRejectsAmbiguousOrUnavailableGates(t *testing.T) {
	base := map[string]string{"DATABASE_URL": "postgres://example.invalid/example"}
	for _, name := range []string{"WORKER_COLLECTION_ENABLED", "WORKER_VERIFICATION_ENABLED", "WORKER_TRANSLATION_ENABLED", "WORKER_ARTICLE_BODY_ENABLED", "WORKER_DISCOVERY_ENABLED"} {
		for _, raw := range []string{"1", "TRUE", "on", "yes"} {
			if _, err := LoadConfig(env(withValues(base, name, raw))); err == nil {
				t.Fatalf("accepted %s=%q", name, raw)
			}
		}
	}
	for _, name := range []string{"WORKER_DISCOVERY_ENABLED"} {
		if _, err := LoadConfig(env(withValues(base, name, "true"))); err == nil {
			t.Fatalf("%s=true must fail closed", name)
		}
	}
}

func withValues(base map[string]string, name, value string) map[string]string {
	values := make(map[string]string, len(base)+1)
	for k, v := range base {
		values[k] = v
	}
	values[name] = value
	return values
}

func TestLoadConfigProviderStagesNeedAKey(t *testing.T) {
	for _, gate := range []string{"WORKER_VERIFICATION_ENABLED", "WORKER_TRANSLATION_ENABLED"} {
		base := map[string]string{"DATABASE_URL": "postgres://example.invalid/example", gate: "true"}
		// Without a key the paid work is off with a warning; the worker still starts.
		if cfg, err := LoadConfig(env(base)); err != nil || cfg.Verification.Enabled || len(cfg.Warnings) != 1 {
			t.Fatalf("%s without a provider key: %+v %v", gate, cfg, err)
		}
		keyed := withValues(withValues(base, "DEEPSEEK_API_KEY", "synthetic-key"),
			"DEEPSEEK_PRICES_REVIEWED_AT", time.Now().UTC().Add(-time.Hour).Format(time.RFC3339))
		cfg, err := LoadConfig(env(keyed))
		if err != nil || cfg.ProviderKey != "synthetic-key" || cfg.Verification.Enabled == cfg.Translation.Enabled {
			t.Fatal(gate, cfg.Verification, cfg.Translation, err)
		}
	}
	off, err := LoadConfig(env(map[string]string{"DATABASE_URL": "postgres://example.invalid/example", "DEEPSEEK_API_KEY": "synthetic-key"}))
	if err != nil || off.Verification.Enabled || off.Translation.Enabled || off.ProviderKey != "" {
		t.Fatal("a key alone must not enable a provider stage")
	}
}

// ADR 0043: verification needs a human price review no older than 30 days.
func TestLoadConfigVerificationNeedsARecentPriceReview(t *testing.T) {
	base := map[string]string{"DATABASE_URL": "postgres://example.invalid/example", "WORKER_VERIFICATION_ENABLED": "true",
		"DEEPSEEK_API_KEY": "synthetic-key"}
	// Missing, malformed, expired or future reviews turn only verification
	// off, with a warning, and never stop collection.
	for _, reviewed := range []string{"", "yesterday", time.Now().Add(-30 * 24 * time.Hour).Format(time.RFC3339), time.Now().Add(time.Minute).Format(time.RFC3339)} {
		cfg, err := LoadConfig(env(withValues(withValues(withValues(base, "DEEPSEEK_PRICES_REVIEWED_AT", reviewed),
			"WORKER_COLLECTION_ENABLED", "true"), "WORKER_COLLECTION_SOURCES", "infoq")))
		if err != nil || cfg.Verification.Enabled || !cfg.Collection.Enabled || len(cfg.Warnings) != 1 {
			t.Fatalf("review %q: %+v %v", reviewed, cfg, err)
		}
	}
	at := time.Now().UTC().Add(-29 * 24 * time.Hour).Truncate(time.Second)
	cfg, err := LoadConfig(env(withValues(base, "DEEPSEEK_PRICES_REVIEWED_AT", at.Format(time.RFC3339))))
	if err != nil || !cfg.PricesReviewedAt.Equal(at) {
		t.Fatal(cfg.PricesReviewedAt, err)
	}
}

// ADR 0044: translation generation needs the same price review; without it
// the stage keeps its unpaid work and warns.
func TestLoadConfigTranslationGenerationNeedsAPriceReview(t *testing.T) {
	base := map[string]string{"DATABASE_URL": "postgres://example.invalid/example", "WORKER_TRANSLATION_ENABLED": "true",
		"DEEPSEEK_API_KEY": "synthetic-key"}
	cfg, err := LoadConfig(env(base))
	if err != nil || !cfg.Translation.Enabled || !cfg.PricesReviewedAt.IsZero() || len(cfg.Warnings) != 1 {
		t.Fatalf("%+v %v", cfg, err)
	}
	at := time.Now().UTC().Add(-time.Hour).Truncate(time.Second)
	cfg, err = LoadConfig(env(withValues(base, "DEEPSEEK_PRICES_REVIEWED_AT", at.Format(time.RFC3339))))
	if err != nil || !cfg.PricesReviewedAt.Equal(at) || len(cfg.Warnings) != 0 {
		t.Fatalf("%+v %v", cfg, err)
	}
	if cfg, err := LoadConfig(env(withValues(base, "DEEPSEEK_PRICES_REVIEWED_AT", "soon"))); err != nil || !cfg.PricesReviewedAt.IsZero() || len(cfg.Warnings) != 1 {
		t.Fatal("malformed review must disable generation with a warning", cfg, err)
	}
}

// ADR 0053: the newsletter ranking needs the provider settings even when
// verification and translation stay off, and it never turns them on.
func TestLoadConfigNewsletterAloneLoadsTheProviderSettings(t *testing.T) {
	at := time.Now().UTC().Add(-time.Hour).Truncate(time.Second)
	cfg, err := LoadConfig(env(map[string]string{"DATABASE_URL": "postgres://example.invalid/example", "NEWSLETTER_ENABLED": "true",
		"DEEPSEEK_API_KEY": "synthetic-key", "DEEPSEEK_PRICES_REVIEWED_AT": at.Format(time.RFC3339)}))
	if err != nil || cfg.ProviderKey != "synthetic-key" || !cfg.PricesReviewedAt.Equal(at) || cfg.Verification.Enabled || cfg.Translation.Enabled || len(cfg.Warnings) != 0 {
		t.Fatalf("%+v %v", cfg, err)
	}
	cfg, err = LoadConfig(env(map[string]string{"DATABASE_URL": "postgres://example.invalid/example", "NEWSLETTER_ENABLED": "true"}))
	if err != nil || cfg.ProviderKey != "" || !cfg.PricesReviewedAt.IsZero() {
		t.Fatalf("%+v %v", cfg, err)
	}
}

// ADR 0058: article bodies are paid and need the key and a price review; any
// gap turns only them off, with a warning.
func TestLoadConfigArticleBodiesNeedAKeyAndPriceReview(t *testing.T) {
	base := map[string]string{"DATABASE_URL": "postgres://example.invalid/example", "WORKER_ARTICLE_BODY_ENABLED": "true"}
	if cfg, err := LoadConfig(env(base)); err != nil || cfg.ArticleBody.Enabled || len(cfg.Warnings) != 1 {
		t.Fatalf("without a key: %+v %v", cfg, err)
	}
	keyed := withValues(base, "DEEPSEEK_API_KEY", "synthetic-key")
	if cfg, err := LoadConfig(env(keyed)); err != nil || cfg.ArticleBody.Enabled || len(cfg.Warnings) != 1 {
		t.Fatalf("without a price review: %+v %v", cfg, err)
	}
	reviewed := withValues(keyed, "DEEPSEEK_PRICES_REVIEWED_AT", time.Now().UTC().Add(-time.Hour).Format(time.RFC3339))
	cfg, err := LoadConfig(env(reviewed))
	if err != nil || !cfg.ArticleBody.Enabled || cfg.Verification.Enabled || cfg.Translation.Enabled || len(cfg.Warnings) != 0 {
		t.Fatalf("reviewed: %+v %v", cfg, err)
	}
	if cfg, err := LoadConfig(env(map[string]string{"DATABASE_URL": "postgres://example.invalid/example"})); err != nil || cfg.ArticleBody.Enabled {
		t.Fatal("article bodies must default to off")
	}
}

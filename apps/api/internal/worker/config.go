// Package worker composes gated runtime passes. Every stage starts disabled.
package worker

import (
	"errors"
	"strings"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/providerbudget"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/sources"
)

const maxCollectionSources = 32

type Config struct {
	Address      string
	DatabaseURL  string
	Collection   CollectionConfig
	Verification StageConfig
	Translation  StageConfig
	// ArticleBody writes AI bodies for published news (ADR 0058).
	ArticleBody StageConfig
	// ProviderKey is required by provider-backed stages. The key alone never
	// authorizes spending: verification also needs PricesReviewedAt (ADR 0043).
	ProviderKey string
	// PricesReviewedAt is when a human last checked DeepSeek's official
	// prices against providerbudget.PriceVersion (ADR 0043). Required for
	// verification; the review stays valid for ProductionPriceValidity.
	PricesReviewedAt time.Time
	// Warnings name stages turned off at startup for a reason the operator
	// must fix, such as an expired price review. The worker logs them as errors.
	Warnings []string
}

type StageConfig struct{ Enabled bool }

type CollectionConfig struct {
	Enabled bool
	Sources []string
}

// Stages that exist offline but have no worker composition yet. Enabling one
// fails closed instead of starting a worker that silently ignores it.
var unavailableStages = []string{"DISCOVERY"}

// LoadConfig reads server environment through lookup so tests never depend on
// the process environment. Connection strings never appear in errors.
func LoadConfig(lookup func(string) (string, bool)) (Config, error) {
	cfg := Config{Address: value(lookup, "WORKER_ADDR"), DatabaseURL: value(lookup, "DATABASE_URL")}
	if cfg.Address == "" {
		cfg.Address = "127.0.0.1:8081"
	}
	if cfg.DatabaseURL == "" {
		return Config{}, errors.New("DATABASE_URL is required")
	}
	enabled, err := gate(lookup, "WORKER_COLLECTION_ENABLED")
	if err != nil {
		return Config{}, err
	}
	rawSources := value(lookup, "WORKER_COLLECTION_SOURCES")
	if enabled {
		ids, err := collectionSources(rawSources)
		if err != nil {
			return Config{}, err
		}
		cfg.Collection = CollectionConfig{Enabled: true, Sources: ids}
	} else if rawSources != "" {
		return Config{}, errors.New("WORKER_COLLECTION_SOURCES requires WORKER_COLLECTION_ENABLED=true")
	}
	if cfg.Verification.Enabled, err = gate(lookup, "WORKER_VERIFICATION_ENABLED"); err != nil {
		return Config{}, err
	}
	if cfg.Translation.Enabled, err = gate(lookup, "WORKER_TRANSLATION_ENABLED"); err != nil {
		return Config{}, err
	}
	if cfg.ArticleBody.Enabled, err = gate(lookup, "WORKER_ARTICLE_BODY_ENABLED"); err != nil {
		return Config{}, err
	}
	// Paid work needs the provider key and a human price review (ADR 0043,
	// 0044). Anything missing turns only the paid work off, with a warning, so
	// a default configuration never takes collection down. The newsletter's
	// weekly ranking is paid work too (ADR 0053); the worker reports it.
	if cfg.Verification.Enabled || cfg.Translation.Enabled || cfg.ArticleBody.Enabled || value(lookup, "NEWSLETTER_ENABLED") == "true" {
		cfg.ProviderKey = value(lookup, "DEEPSEEK_API_KEY")
		raw := value(lookup, "DEEPSEEK_PRICES_REVIEWED_AT")
		reviewed, parseErr := time.Parse(time.RFC3339, raw)
		reason := ""
		switch {
		case cfg.ProviderKey == "":
			reason = "DEEPSEEK_API_KEY is not set"
		case raw == "":
			reason = "DEEPSEEK_PRICES_REVIEWED_AT is not set"
		case parseErr != nil:
			reason = "DEEPSEEK_PRICES_REVIEWED_AT is not an RFC3339 time"
		default:
			if age := now().Sub(reviewed); age < 0 || age >= providerbudget.ProductionPriceValidity {
				reason = "DEEPSEEK_PRICES_REVIEWED_AT is in the future or older than 30 days; review the prices again"
			} else {
				cfg.PricesReviewedAt = reviewed.UTC()
			}
		}
		if reason != "" {
			if cfg.Verification.Enabled {
				cfg.Verification.Enabled = false
				cfg.Warnings = append(cfg.Warnings, "verification disabled: "+reason)
			}
			if cfg.ArticleBody.Enabled {
				cfg.ArticleBody.Enabled = false
				cfg.Warnings = append(cfg.Warnings, "article bodies disabled: "+reason)
			}
			if cfg.Translation.Enabled {
				// The stage still reconciles and recovers without provider calls.
				cfg.Warnings = append(cfg.Warnings, "translation generation disabled: "+reason)
			}
		}
	}
	for _, stage := range unavailableStages {
		name := "WORKER_" + stage + "_ENABLED"
		on, err := gate(lookup, name)
		if err != nil {
			return Config{}, err
		}
		if on {
			return Config{}, errors.New(name + " is not available in this worker yet")
		}
	}
	return cfg, nil
}

// now is replaceable in tests.
var now = time.Now

func value(lookup func(string) (string, bool), name string) string {
	raw, _ := lookup(name)
	return strings.TrimSpace(raw)
}

// gate accepts only an unset value, "false" or "true", so a typo never enables
// or silently disables a stage.
func gate(lookup func(string) (string, bool), name string) (bool, error) {
	switch value(lookup, name) {
	case "", "false":
		return false, nil
	case "true":
		return true, nil
	default:
		return false, errors.New(name + " must be true or false")
	}
}

func collectionSources(raw string) ([]string, error) {
	if raw == "" {
		// Default: every admitted feed plus the primary sources (ADR 0047).
		return append(sources.AdmittedIDs(), sources.PrimaryIDs()...), nil
	}
	parts := strings.Split(raw, ",")
	if len(parts) > maxCollectionSources {
		return nil, errors.New("WORKER_COLLECTION_SOURCES lists too many sources")
	}
	seen := make(map[string]bool, len(parts))
	ids := make([]string, 0, len(parts))
	for _, part := range parts {
		id := strings.TrimSpace(part)
		if _, err := sources.Find(id); err != nil {
			return nil, errors.New("WORKER_COLLECTION_SOURCES must list only admitted sources")
		}
		if seen[id] {
			return nil, errors.New("WORKER_COLLECTION_SOURCES must not repeat a source")
		}
		seen[id] = true
		ids = append(ids, id)
	}
	return ids, nil
}

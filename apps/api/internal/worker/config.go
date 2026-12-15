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
	if cfg.Verification.Enabled || cfg.Translation.Enabled {
		if cfg.ProviderKey = value(lookup, "DEEPSEEK_API_KEY"); cfg.ProviderKey == "" {
			return Config{}, errors.New("DEEPSEEK_API_KEY is required when verification or translation is enabled")
		}
	}
	raw := value(lookup, "DEEPSEEK_PRICES_REVIEWED_AT")
	if cfg.Verification.Enabled || (cfg.Translation.Enabled && raw != "") {
		reviewed, err := time.Parse(time.RFC3339, raw)
		if err != nil {
			return Config{}, errors.New("DEEPSEEK_PRICES_REVIEWED_AT must be the RFC3339 time of a human price review when verification or translation generation is enabled")
		}
		// An expired or future review turns paid work off but keeps the
		// unpaid stages running, so a restart never takes collection down.
		if age := now().Sub(reviewed); age < 0 || age >= providerbudget.ProductionPriceValidity {
			if cfg.Verification.Enabled {
				cfg.Verification.Enabled = false
				cfg.Warnings = append(cfg.Warnings, "verification disabled: DEEPSEEK_PRICES_REVIEWED_AT is in the future or older than 30 days; review the prices again")
			}
			if cfg.Translation.Enabled {
				cfg.Warnings = append(cfg.Warnings, "translation generation disabled: DEEPSEEK_PRICES_REVIEWED_AT is in the future or older than 30 days; review the prices again")
			}
		} else {
			cfg.PricesReviewedAt = reviewed.UTC()
		}
	}
	// Translation generation is paid (ADR 0044): without a valid review the
	// stage still reconciles and recovers, but never calls the provider.
	if cfg.Translation.Enabled && raw == "" {
		cfg.Warnings = append(cfg.Warnings, "translation generation disabled: set DEEPSEEK_PRICES_REVIEWED_AT to enable it")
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
		return nil, errors.New("WORKER_COLLECTION_SOURCES is required when collection is enabled")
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

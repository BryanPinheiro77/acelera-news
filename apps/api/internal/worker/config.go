// Package worker composes gated runtime passes. Every stage starts disabled.
package worker

import (
	"errors"
	"strings"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/sources"
)

const maxCollectionSources = 32

type Config struct {
	Address     string
	DatabaseURL string
	Collection  CollectionConfig
}

type CollectionConfig struct {
	Enabled bool
	Sources []string
}

// Stages that exist offline but have no worker composition yet. Enabling one
// fails closed instead of starting a worker that silently ignores it.
var unavailableStages = []string{"VERIFICATION", "TRANSLATION", "DISCOVERY"}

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

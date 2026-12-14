package config

import (
	"errors"
	"os"
	"strconv"
)

type Config struct {
	Address     string
	DatabaseURL string
}

func Load() (Config, error) {
	cfg := Config{
		Address:     os.Getenv("API_ADDR"),
		DatabaseURL: os.Getenv("DATABASE_URL"),
	}
	if cfg.Address == "" {
		cfg.Address = "127.0.0.1:8080"
	}
	if cfg.DatabaseURL == "" {
		return Config{}, errors.New("DATABASE_URL is required")
	}
	return cfg, nil
}

// ReadConcurrency returns a process-local admission limit. A multiprocess
// deployment must budget the sum of its configured database pools.
func ReadConcurrency(maxPoolConnections int32) (int, error) {
	// Keep at least one connection outside public reading when the pool
	// supports it. A one-connection pool cannot isolate probe capacity.
	maxReads := min(64, max(1, int(maxPoolConnections)-1))
	value, set := os.LookupEnv("API_READ_CONCURRENCY")
	if !set {
		return min(4, maxReads), nil
	}
	limit, err := strconv.Atoi(value)
	if err != nil || limit < 1 || limit > maxReads {
		return 0, errors.New("API_READ_CONCURRENCY must be a positive integer within pool capacity and at most 64")
	}
	return limit, nil
}

package config

import (
	"errors"
	"os"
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

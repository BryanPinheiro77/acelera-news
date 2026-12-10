package config

import "testing"

func TestLoadRequiresDatabaseURL(t *testing.T) {
	t.Setenv("DATABASE_URL", "")
	if _, err := Load(); err == nil {
		t.Fatal("missing database configuration must fail")
	}
}

func TestLoadDefaultsToLoopback(t *testing.T) {
	t.Setenv("API_ADDR", "")
	t.Setenv("DATABASE_URL", "postgres://example.invalid/example")
	cfg, err := Load()
	if err != nil || cfg.Address != "127.0.0.1:8080" {
		t.Fatalf("unexpected configuration: address=%q error=%v", cfg.Address, err)
	}
}

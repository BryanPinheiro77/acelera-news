package config

import (
	"os"
	"testing"
)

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

func TestReadConcurrencyIsBoundedByPoolCapacity(t *testing.T) {
	t.Setenv("API_READ_CONCURRENCY", "3")
	if limit, err := ReadConcurrency(5); err != nil || limit != 3 {
		t.Fatal(limit, err)
	}
	for _, value := range []string{"", "0", "5", "invalid", "2147483648"} {
		t.Setenv("API_READ_CONCURRENCY", value)
		if _, err := ReadConcurrency(5); err == nil {
			t.Fatalf("accepted invalid API_READ_CONCURRENCY %q", value)
		}
	}
	t.Setenv("API_READ_CONCURRENCY", "65")
	if _, err := ReadConcurrency(128); err == nil {
		t.Fatal("accepted a cap above the maximum")
	}
}

func TestReadConcurrencyDefaultReservesPoolCapacity(t *testing.T) {
	t.Setenv("API_READ_CONCURRENCY", "")
	if err := os.Unsetenv("API_READ_CONCURRENCY"); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		pool int32
		want int
	}{{8, 4}, {3, 2}, {2, 1}, {1, 1}} {
		if got, err := ReadConcurrency(test.pool); err != nil || got != test.want {
			t.Fatalf("pool=%d got=%d want=%d error=%v", test.pool, got, test.want, err)
		}
	}
}

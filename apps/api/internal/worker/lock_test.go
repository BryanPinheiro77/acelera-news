package worker

import (
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestSizePoolKeepsLargerLimit(t *testing.T) {
	for _, tc := range []struct{ configured, want int32 }{{4, MinPoolConns}, {MinPoolConns + 4, MinPoolConns + 4}} {
		cfg, err := pgxpool.ParseConfig("postgres://synthetic@localhost/synthetic")
		if err != nil {
			t.Fatal(err)
		}
		cfg.MaxConns = tc.configured
		SizePool(cfg)
		if cfg.MaxConns != tc.want {
			t.Errorf("configured %d: got %d, want %d", tc.configured, cfg.MaxConns, tc.want)
		}
	}
}

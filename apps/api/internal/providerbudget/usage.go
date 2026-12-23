package providerbudget

import (
	"context"
	"errors"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/platform/database"
	"github.com/jackc/pgx/v5"
)

// DayUsage is today's committed attempt count and estimated charge (UTC day
// by the database clock). It is a snapshot for deciding whether optional work
// should yield; Reserve still enforces every limit on its own.
type DayUsage struct {
	Attempts int
	USDNanos int64
}

func (s Store) Today(ctx context.Context) (DayUsage, error) {
	if s.Pool == nil {
		return DayUsage{}, ErrUnavailable
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	var u DayUsage
	err := s.Pool.QueryRow(ctx, `SELECT used, usd_nanos FROM provider_budget_days
		WHERE day = (clock_timestamp() AT TIME ZONE 'UTC')::date`).Scan(&u.Attempts, &u.USDNanos)
	if errors.Is(err, pgx.ErrNoRows) {
		return DayUsage{}, nil
	}
	if err != nil {
		return DayUsage{}, database.WithContextCause(ctx, ErrUnavailable)
	}
	return u, nil
}

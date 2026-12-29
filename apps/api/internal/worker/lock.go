package worker

import (
	"context"
	"errors"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/platform/database"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Advisory lock keys for worker stages. database.Migrate uses 7192046101.
const (
	CollectionLockKey   int64 = 7192046201
	VerificationLockKey int64 = 7192046202
	TranslationLockKey  int64 = 7192046203
	PapersLockKey       int64 = 7192046204
	AdvisoriesLockKey   int64 = 7192046205
	ProceedingsLockKey  int64 = 7192046206
	NewsletterLockKey   int64 = 7192046207
	ArticleBodyLockKey  int64 = 7192046208
	StoryGroupsLockKey  int64 = 7192046209
)

// MinPoolConns lets the nine stages run together: each holds one connection
// for its lock while its pass uses others, and health checks need one more.
// pgxpool defaults to max(4, NumCPU), which starved concurrent stages on the
// 1-vCPU production host (#123).
const MinPoolConns = 16

// SizePool raises the pool's connection limit to MinPoolConns; a larger
// pool_max_conns in the database URL is kept.
func SizePool(cfg *pgxpool.Config) {
	cfg.MaxConns = max(cfg.MaxConns, MinPoolConns)
}

var ErrLockUnavailable = errors.New("worker stage lock unavailable")

// AdvisoryLocker holds a session-level PostgreSQL advisory lock on a dedicated
// pooled connection for the duration of one pass. The pass itself uses the
// pool, so existing leases and reservations keep their own guarantees.
type AdvisoryLocker struct{ Pool *pgxpool.Pool }

func (l AdvisoryLocker) TryRun(ctx context.Context, key int64, fn func(context.Context) error) (bool, error) {
	acquireCtx, stop := context.WithTimeout(ctx, 5*time.Second)
	defer stop()
	conn, err := l.Pool.Acquire(acquireCtx)
	if err != nil {
		return false, database.WithContextCause(acquireCtx, ErrLockUnavailable)
	}
	defer conn.Release()
	var locked bool
	if err := conn.QueryRow(acquireCtx, `SELECT pg_try_advisory_lock($1)`, key).Scan(&locked); err != nil {
		return false, database.WithContextCause(acquireCtx, ErrLockUnavailable)
	}
	if !locked {
		return false, nil
	}
	defer func() {
		unlockCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
		defer cancel()
		var released bool
		if err := conn.QueryRow(unlockCtx, `SELECT pg_advisory_unlock($1)`, key).Scan(&released); err != nil || !released {
			// Closing the session releases every lock it holds; the pool
			// discards the closed connection on release.
			_ = conn.Conn().Close(unlockCtx)
		}
	}()
	return true, fn(ctx)
}

package database

import (
	"context"
	"crypto/sha256"
	"embed"
	"errors"
	"io/fs"

	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed migrations/*.sql
var migrations embed.FS

// Migrate applies immutable numbered migrations transactionally under one lock.
func Migrate(ctx context.Context, pool *pgxpool.Pool) error {
	return migrate(ctx, pool, migrations)
}

// migrate runs every pending file of files in one transaction, so a failure
// leaves the schema and the registry exactly as they were.
func migrate(ctx context.Context, pool *pgxpool.Pool, files fs.FS) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return errors.New("migration transaction could not start")
	}
	defer tx.Rollback(context.Background())
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(7192046101)`); err != nil {
		return errors.New("migration lock unavailable")
	}
	if _, err := tx.Exec(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (name text PRIMARY KEY, checksum bytea NOT NULL, applied_at timestamptz NOT NULL DEFAULT now())`); err != nil {
		return errors.New("migration registry unavailable")
	}
	names, err := fs.Glob(files, "migrations/*.sql")
	if err != nil {
		return errors.New("migration files unavailable")
	}
	for _, name := range names {
		body, err := fs.ReadFile(files, name)
		if err != nil {
			return errors.New("migration could not be read")
		}
		hash := sha256.Sum256(body)
		var applied []byte
		rows, err := tx.Query(ctx, `SELECT checksum FROM schema_migrations WHERE name=$1`, name)
		if err != nil {
			return errors.New("migration registry could not be read")
		}
		if rows.Next() {
			err = rows.Scan(&applied)
		}
		rows.Close()
		if err != nil || rows.Err() != nil {
			return errors.New("migration registry could not be read")
		}
		if applied != nil {
			if string(applied) != string(hash[:]) {
				return errors.New("an applied migration was modified")
			}
			continue
		}
		if _, err := tx.Exec(ctx, string(body)); err != nil {
			return errors.New("content migration failed")
		}
		if _, err := tx.Exec(ctx, `INSERT INTO schema_migrations(name,checksum) VALUES ($1,$2)`, name, hash[:]); err != nil {
			return errors.New("migration could not be recorded")
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return errors.New("migration could not commit")
	}
	return nil
}

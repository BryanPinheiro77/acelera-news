package database

import (
	"context"
	"crypto/rand"
	"io/fs"
	"os"
	"testing"
	"testing/fstest"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// isolated returns a pool whose search_path is a fresh schema, dropped after the test.
func isolated(t *testing.T) (*pgxpool.Pool, context.Context) {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set TEST_DATABASE_URL for isolated migration tests")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	t.Cleanup(cancel)
	admin, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(admin.Close)
	schema := pgx.Identifier{"migrate_" + rand.Text()}.Sanitize()
	if _, err = admin.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		c, stop := context.WithTimeout(context.Background(), 5*time.Second)
		defer stop()
		_, _ = admin.Exec(c, "DROP SCHEMA "+schema+" CASCADE")
	})
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool, ctx
}

func files(m map[string]string) fstest.MapFS {
	out := fstest.MapFS{}
	for name, body := range m {
		out["migrations/"+name] = &fstest.MapFile{Data: []byte(body)}
	}
	return out
}

func applied(t *testing.T, ctx context.Context, pool *pgxpool.Pool) []string {
	t.Helper()
	rows, err := pool.Query(ctx, `SELECT name FROM schema_migrations ORDER BY name`)
	if err != nil {
		t.Fatal(err)
	}
	names, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	return names
}

func tableExists(t *testing.T, ctx context.Context, pool *pgxpool.Pool, name string) bool {
	t.Helper()
	var ok bool
	if err := pool.QueryRow(ctx, `SELECT to_regclass($1) IS NOT NULL`, name).Scan(&ok); err != nil {
		t.Fatal(err)
	}
	return ok
}

// A release whose second pending migration fails must leave the database as
// the previous release left it, so the old release keeps running (OPERATIONS.md).
func TestFailedMigrationLeavesSchemaAndRegistryUnchanged(t *testing.T) {
	pool, ctx := isolated(t)
	base := map[string]string{"001_base.sql": `CREATE TABLE synthetic_base (id int PRIMARY KEY)`}
	if err := migrate(ctx, pool, files(base)); err != nil {
		t.Fatal(err)
	}
	next := files(map[string]string{
		"001_base.sql":   base["001_base.sql"],
		"002_added.sql":  `CREATE TABLE synthetic_added (id int PRIMARY KEY)`,
		"003_broken.sql": `ALTER TABLE synthetic_missing ADD COLUMN x int`,
	})
	if err := migrate(ctx, pool, next); err == nil || err.Error() != "content migration failed" {
		t.Fatalf("broken migration error = %v", err)
	}
	if got := applied(t, ctx, pool); len(got) != 1 || got[0] != "migrations/001_base.sql" {
		t.Fatalf("registry after failure = %v", got)
	}
	if tableExists(t, ctx, pool, "synthetic_added") {
		t.Fatal("the migration before the failing one was kept")
	}

	// Fixing forward with a corrected file applies both pending migrations.
	next["migrations/003_broken.sql"] = &fstest.MapFile{Data: []byte(`ALTER TABLE synthetic_base ADD COLUMN x int`)}
	if err := migrate(ctx, pool, next); err != nil {
		t.Fatal(err)
	}
	if got := applied(t, ctx, pool); len(got) != 3 || !tableExists(t, ctx, pool, "synthetic_added") {
		t.Fatalf("registry after fix = %v", got)
	}
}

func TestModifiedAppliedMigrationIsRejectedWithoutChanges(t *testing.T) {
	pool, ctx := isolated(t)
	if err := migrate(ctx, pool, files(map[string]string{"001_base.sql": `CREATE TABLE synthetic_base (id int)`})); err != nil {
		t.Fatal(err)
	}
	edited := files(map[string]string{
		"001_base.sql":  `CREATE TABLE synthetic_base (id bigint)`,
		"002_added.sql": `CREATE TABLE synthetic_added (id int)`,
	})
	if err := migrate(ctx, pool, edited); err == nil || err.Error() != "an applied migration was modified" {
		t.Fatalf("edited migration error = %v", err)
	}
	if got := applied(t, ctx, pool); len(got) != 1 || tableExists(t, ctx, pool, "synthetic_added") {
		t.Fatalf("edited migration changed the database: %v", got)
	}
}

// The real files must apply to an empty schema and be idempotent on a second run.
func TestEmbeddedMigrationsApplyOnceAndRerunCleanly(t *testing.T) {
	pool, ctx := isolated(t)
	for range 2 {
		if err := Migrate(ctx, pool); err != nil {
			t.Fatal(err)
		}
	}
	names, err := fs.Glob(migrations, "migrations/*.sql")
	if err != nil {
		t.Fatal(err)
	}
	if got := applied(t, ctx, pool); len(got) != len(names) {
		t.Fatalf("applied %d of %d embedded migrations", len(got), len(names))
	}
}

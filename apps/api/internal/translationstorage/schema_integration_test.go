package translationstorage

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/translation"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/platform/database"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type fixture struct {
	pool      *pgxpool.Pool
	ctx       context.Context
	articleID int64
	hash      [32]byte
}

func schemaFixture(t *testing.T) fixture {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set TEST_DATABASE_URL to run isolated translation schema tests")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	t.Cleanup(cancel)
	admin, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal("invalid integration database configuration")
	}
	t.Cleanup(admin.Close)
	name := "translation_test_" + hex.EncodeToString(randomID(t))
	quoted := pgx.Identifier{name}.Sanitize()
	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+quoted); err != nil {
		t.Fatal("could not create translation test schema")
	}
	t.Cleanup(func() {
		cleanup, stop := context.WithTimeout(context.Background(), 5*time.Second)
		defer stop()
		if _, err := admin.Exec(cleanup, "DROP SCHEMA "+quoted+" CASCADE"); err != nil {
			t.Error("could not remove translation test schema")
		}
	})
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal("invalid integration database configuration")
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = name
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal("could not open translation test schema")
	}
	t.Cleanup(pool.Close)
	for range 2 {
		if err := database.Migrate(ctx, pool); err != nil {
			t.Fatal(err)
		}
	}
	f := fixture{pool: pool, ctx: ctx, hash: sha256.Sum256([]byte("synthetic translation source v1"))}
	_, err = pool.Exec(ctx, `INSERT INTO sources(id,name,feed_url,website_url,permission_url,content_scope)
        VALUES('synthetic','Synthetic fixture only','https://preview.invalid/feed','https://preview.invalid','https://preview.invalid/permissions','metadata_and_summary')`)
	if err != nil {
		t.Fatal(err)
	}
	err = pool.QueryRow(ctx, `INSERT INTO articles(source_id,source_entry_id,original_url,title,summary,author,original_language,collected_at,last_seen_at,content_hash)
        VALUES('synthetic','synthetic-v1','https://preview.invalid/original','Synthetic original','Synthetic source summary','','en',now(),now(),$1) RETURNING id`, f.hash[:]).Scan(&f.articleID)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func randomID(t *testing.T) []byte {
	t.Helper()
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	return b
}

func (f fixture) translation(t *testing.T, target string) int64 {
	t.Helper()
	var id int64
	err := f.pool.QueryRow(f.ctx, `INSERT INTO translations(article_id,content_version,content_hash,original_language,content_scope,target_language)
        VALUES($1,1,$2,'en','title_summary',$3) RETURNING id`, f.articleID, f.hash[:], target).Scan(&id)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func (f fixture) attempt(t *testing.T, translationID int64, request string) int64 {
	t.Helper()
	var id int64
	err := f.pool.QueryRow(f.ctx, `INSERT INTO translation_attempts(translation_id,request_id) VALUES($1,$2) RETURNING id`, translationID, request).Scan(&id)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func (f fixture) current(t *testing.T, translationID, attemptID int64) {
	t.Helper()
	if _, err := f.pool.Exec(f.ctx, `UPDATE translations SET current_attempt_id=$2 WHERE id=$1`, translationID, attemptID); err != nil {
		t.Fatal(err)
	}
}

func (f fixture) state(t *testing.T, id int64, want string) {
	t.Helper()
	var status string
	var title, summary *string
	err := f.pool.QueryRow(f.ctx, `SELECT status,title,summary FROM translation_current WHERE id=$1`, id).Scan(&status, &title, &summary)
	if err != nil || status != want {
		t.Fatalf("status=%q want=%q err=%v", status, want, err)
	}
	if status == "ready" {
		if title == nil || summary == nil {
			t.Fatal("ready projection lacks a body")
		}
	} else if title != nil || summary != nil {
		t.Fatal("non-ready projection contains a body")
	}
}

func sqlState(t *testing.T, err error, expected string) {
	t.Helper()
	var db *pgconn.PgError
	if !errors.As(err, &db) || db.Code != expected {
		t.Fatalf("expected SQLSTATE %s, got %v", expected, err)
	}
}

const readySQL = `INSERT INTO translation_results(attempt_id,outcome,reason,translation_kind,title,summary,provider,model,prompt_version)
    VALUES($1,'ready','translation_completed','machine','Tradução sintética','Resumo sintético','synthetic-provider','synthetic-model','synthetic-prompt-v1')`

func TestSchemaCurrentProjectionAndRetryHistory(t *testing.T) {
	f := schemaFixture(t)
	id := f.translation(t, "pt-BR")
	f.state(t, id, "unavailable") // Missing attempt never pretends work is pending.
	first := f.attempt(t, id, "synthetic-first")
	f.current(t, id, first)
	f.state(t, id, "pending")
	if _, err := f.pool.Exec(f.ctx, `INSERT INTO translation_results(attempt_id,outcome,reason) VALUES($1,'failed','provider_failure')`, first); err != nil {
		t.Fatal(err)
	}
	f.state(t, id, "failed")
	second := f.attempt(t, id, "synthetic-retry")
	f.current(t, id, second)
	f.state(t, id, "pending")
	if _, err := f.pool.Exec(f.ctx, readySQL, second); err != nil {
		t.Fatal(err)
	}
	f.state(t, id, "ready")
	var attempts, results int
	if err := f.pool.QueryRow(f.ctx, `SELECT (SELECT count(*) FROM translation_attempts),(SELECT count(*) FROM translation_results)`).Scan(&attempts, &results); err != nil || attempts != 2 || results != 2 {
		t.Fatal("retry lost history", err)
	}
	_, err := f.pool.Exec(f.ctx, `UPDATE translations SET current_attempt_id=$2 WHERE id=$1`, id, first)
	sqlState(t, err, "55000")
	_, err = f.pool.Exec(f.ctx, `UPDATE translations SET current_attempt_id=NULL WHERE id=$1`, id)
	sqlState(t, err, "55000")
	var title, summary, status string
	if err := f.pool.QueryRow(f.ctx, `SELECT title,summary,publication_status FROM articles WHERE id=$1`, f.articleID).Scan(&title, &summary, &status); err != nil || title != "Synthetic original" || summary != "Synthetic source summary" || status != "withheld" {
		t.Fatal("translation mutated/published original", err)
	}
}

func TestSchemaLateCompletionCannotReplaceCurrentAttempt(t *testing.T) {
	f := schemaFixture(t)
	id := f.translation(t, "pt-BR")
	first := f.attempt(t, id, "synthetic-old-worker")
	f.current(t, id, first)
	second := f.attempt(t, id, "synthetic-current-worker")
	f.current(t, id, second)
	if _, err := f.pool.Exec(f.ctx, readySQL, first); err != nil {
		t.Fatal(err)
	}
	f.state(t, id, "pending") // Late old result stays history, never current text.
	if _, err := f.pool.Exec(f.ctx, `INSERT INTO translation_results(attempt_id,outcome,reason) VALUES($1,'unavailable','permission_denied')`, second); err != nil {
		t.Fatal(err)
	}
	f.state(t, id, "unavailable")
	other := f.translation(t, "es")
	_, err := f.pool.Exec(f.ctx, `UPDATE translations SET current_attempt_id=$2 WHERE id=$1`, other, second)
	sqlState(t, err, "23503")
}

func TestSchemaReadyBodyAndProvenanceConstraints(t *testing.T) {
	f := schemaFixture(t)
	id := f.translation(t, "pt-BR")
	for index, columns := range []string{
		`'ready','translation_completed',NULL,NULL,NULL,NULL,NULL,NULL`,
		`'ready','translation_completed','machine','Title','Summary',NULL,NULL,NULL`,
		`'ready','translation_completed','human','Title','Summary','provider','model','prompt'`,
		`'ready','translation_completed','machine','   ','Summary','provider','model','prompt'`,
		`'ready','provider_failure','machine','Title','Summary','provider','model','prompt'`,
		`'failed','provider_failure',NULL,'Leaked text','Summary',NULL,NULL,NULL`,
		`'failed','snapshot_changed',NULL,NULL,NULL,NULL,NULL,NULL`,
		`'failed','provider_failure',NULL,NULL,NULL,'provider',NULL,NULL`,
	} {
		request := "synthetic-invalid-" + strings.Repeat("x", index+1)
		attempt := f.attempt(t, id, request)
		// SQL fragments are constant synthetic test data, never publisher input.
		_, err := f.pool.Exec(f.ctx, `INSERT INTO translation_results(attempt_id,outcome,reason,translation_kind,title,summary,provider,model,prompt_version) VALUES($1,`+columns+`)`, attempt)
		sqlState(t, err, "23514")
	}
	attempt := f.attempt(t, id, "synthetic-human")
	if _, err := f.pool.Exec(f.ctx, `INSERT INTO translation_results(attempt_id,outcome,reason,translation_kind,title,summary) VALUES($1,'ready','translation_completed','human','Título sintético','')`, attempt); err != nil {
		t.Fatal(err)
	}
	f.current(t, id, attempt)
	f.state(t, id, "ready")
	_, err := f.pool.Exec(f.ctx, readySQL, attempt)
	sqlState(t, err, "23505")
}

func TestSchemaImmutableHistoryAndTransactionalRollback(t *testing.T) {
	f := schemaFixture(t)
	id := f.translation(t, "pt-BR")
	attempt := f.attempt(t, id, "synthetic-immutable")
	f.current(t, id, attempt)
	if _, err := f.pool.Exec(f.ctx, readySQL, attempt); err != nil {
		t.Fatal(err)
	}
	for _, query := range []string{
		`UPDATE translation_attempts SET request_id=request_id`, `DELETE FROM translation_attempts`, `TRUNCATE translation_attempts CASCADE`,
		`UPDATE translation_results SET reason=reason`, `DELETE FROM translation_results`, `TRUNCATE translation_results`,
		`UPDATE translations SET content_version=content_version+1`, `DELETE FROM translations`, `TRUNCATE translations CASCADE`,
	} {
		_, err := f.pool.Exec(f.ctx, query)
		sqlState(t, err, "55000")
	}
	f.state(t, id, "ready")
	second := f.attempt(t, id, "synthetic-rollback")
	f.current(t, id, second)
	tx, err := f.pool.Begin(f.ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(context.Background())
	if _, err := tx.Exec(f.ctx, readySQL, second); err != nil {
		t.Fatal(err)
	}
	_, err = tx.Exec(f.ctx, `UPDATE translations SET current_attempt_id=$2 WHERE id=$1`, id, attempt)
	sqlState(t, err, "55000")
	if err := tx.Commit(f.ctx); err == nil {
		t.Fatal("failed transaction committed")
	}
	f.state(t, id, "pending")
	var count int
	if err := f.pool.QueryRow(f.ctx, `SELECT count(*) FROM translation_results WHERE attempt_id=$1`, second).Scan(&count); err != nil || count != 0 {
		t.Fatal("partial completion survived rollback", err)
	}
}

func TestSchemaExactKeyAndSourceChanges(t *testing.T) {
	f := schemaFixture(t)
	id := f.translation(t, "pt-BR")
	attempt := f.attempt(t, id, "synthetic-version-one")
	f.current(t, id, attempt)
	if _, err := f.pool.Exec(f.ctx, readySQL, attempt); err != nil {
		t.Fatal(err)
	}
	_, err := f.pool.Exec(f.ctx, `INSERT INTO translations(article_id,content_version,content_hash,original_language,content_scope,target_language) VALUES($1,1,$2,'en','title_summary','pt-BR')`, f.articleID, f.hash[:])
	sqlState(t, err, "23505")
	// Exercise every supported key dimension independently; scope is deliberately
	// limited to title_summary until another scope is admitted and implemented.
	for _, query := range []string{
		`INSERT INTO translations(article_id,content_version,content_hash,original_language,content_scope,target_language) SELECT article_id,content_version+1,content_hash,original_language,content_scope,target_language FROM translations WHERE id=$1`,
		`INSERT INTO translations(article_id,content_version,content_hash,original_language,content_scope,target_language) SELECT article_id,content_version,decode(repeat('01',32),'hex'),original_language,content_scope,target_language FROM translations WHERE id=$1`,
		`INSERT INTO translations(article_id,content_version,content_hash,original_language,content_scope,target_language) SELECT article_id,content_version,content_hash,'es',content_scope,target_language FROM translations WHERE id=$1`,
		`INSERT INTO translations(article_id,content_version,content_hash,original_language,content_scope,target_language) SELECT article_id,content_version,content_hash,original_language,content_scope,'es' FROM translations WHERE id=$1`,
	} {
		if _, err := f.pool.Exec(f.ctx, query, id); err != nil {
			t.Fatal("distinct key collided", err)
		}
	}
	// A future Go lookup must use the exact stored snapshot, not article ID alone.
	const matching = `SELECT count(*) FROM translation_current t JOIN articles a ON a.id=t.article_id
        WHERE a.id=$1 AND t.content_version=a.content_version AND t.content_hash=a.content_hash
        AND t.original_language=a.original_language AND t.content_scope='title_summary' AND t.target_language='pt-BR' AND t.status='ready'`
	var count int
	if err := f.pool.QueryRow(f.ctx, matching, f.articleID).Scan(&count); err != nil || count != 1 {
		t.Fatal("matching snapshot not found", err)
	}
	if _, err := f.pool.Exec(f.ctx, `UPDATE articles SET content_version=content_version+1,content_hash=decode(repeat('02',32),'hex'),title='Synthetic changed original' WHERE id=$1`, f.articleID); err != nil {
		t.Fatal(err)
	}
	if err := f.pool.QueryRow(f.ctx, matching, f.articleID).Scan(&count); err != nil || count != 0 {
		t.Fatal("changed original matched stale translation", err)
	}
	f.state(t, id, "ready") // Retained internal history is NOT serving eligibility.
	stale := f.attempt(t, id, "synthetic-stale-result")
	f.current(t, id, stale)
	if _, err := f.pool.Exec(f.ctx, `INSERT INTO translation_results(attempt_id,outcome,reason) VALUES($1,'stale','snapshot_changed')`, stale); err != nil {
		t.Fatal(err)
	}
	f.state(t, id, "unavailable")
}

func TestSchemaConcurrentIdentityAndCompletion(t *testing.T) {
	f := schemaFixture(t)
	type result struct {
		n   int64
		err error
	}
	ch := make(chan result, 8)
	for range 8 {
		go func() {
			tag, err := f.pool.Exec(f.ctx, `INSERT INTO translations(article_id,content_version,content_hash,original_language,content_scope,target_language)
            VALUES($1,1,$2,'en','title_summary','pt-BR') ON CONFLICT DO NOTHING`, f.articleID, f.hash[:])
			ch <- result{tag.RowsAffected(), err}
		}()
	}
	var inserted int64
	for range 8 {
		r := <-ch
		if r.err != nil {
			t.Fatal(r.err)
		}
		inserted += r.n
	}
	if inserted != 1 {
		t.Fatal("concurrent duplicate keys created", inserted)
	}
	var id int64
	if err := f.pool.QueryRow(f.ctx, `SELECT id FROM translations`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	attempt := f.attempt(t, id, "synthetic-concurrent-completion")
	f.current(t, id, attempt)
	for range 2 {
		go func() { tag, err := f.pool.Exec(f.ctx, readySQL, attempt); ch <- result{tag.RowsAffected(), err} }()
	}
	success, conflict := 0, 0
	for range 2 {
		r := <-ch
		if r.err == nil {
			success++
		} else {
			sqlState(t, r.err, "23505")
			conflict++
		}
	}
	if success != 1 || conflict != 1 {
		t.Fatal("completion was not single-assignment")
	}
	f.state(t, id, "ready")
}

func TestSchemaRejectsInvalidKeysAndOversizedBodies(t *testing.T) {
	f := schemaFixture(t)
	for _, change := range []struct {
		version                 int
		hash                    []byte
		language, scope, target string
	}{
		{0, f.hash[:], "en", "title_summary", "pt-BR"},
		{1, []byte{1}, "en", "title_summary", "pt-BR"},
		{1, make([]byte, 32), "en", "title_summary", "pt-BR"},
		{1, f.hash[:], "", "title_summary", "pt-BR"},
		{1, f.hash[:], "en", "full_text", "pt-BR"},
		{1, f.hash[:], "en", "title", "pt-BR"},
		{1, f.hash[:], "en", "title_summary", "fr"},
	} {
		_, err := f.pool.Exec(f.ctx, `INSERT INTO translations(article_id,content_version,content_hash,original_language,content_scope,target_language) VALUES($1,$2,$3,$4,$5,$6)`,
			f.articleID, change.version, change.hash, change.language, change.scope, change.target)
		sqlState(t, err, "23514")
	}
	id := f.translation(t, "pt-BR")
	for index, text := range [][2]string{{strings.Repeat("a", 501), "Summary"}, {"Title", strings.Repeat("é", translation.MaxTranslatedSummaryRunes+1)}} {
		request := "synthetic-size-" + strings.Repeat("x", index+1)
		attempt := f.attempt(t, id, request)
		_, err := f.pool.Exec(f.ctx, `INSERT INTO translation_results(attempt_id,outcome,reason,translation_kind,title,summary) VALUES($1,'ready','translation_completed','human',$2,$3)`, attempt, text[0], text[1])
		sqlState(t, err, "23514")
	}
	valid := f.attempt(t, id, "synthetic-unicode-limit")
	if _, err := f.pool.Exec(f.ctx, `INSERT INTO translation_results(attempt_id,outcome,reason,translation_kind,title,summary) VALUES($1,'ready','translation_completed','human',$2,$3)`, valid, strings.Repeat("é", 500), strings.Repeat("á", 1000)); err != nil {
		t.Fatal("valid character counts were treated as byte counts", err)
	}
	_, err := f.pool.Exec(f.ctx, `INSERT INTO translation_attempts(translation_id,request_id) VALUES($1,'synthetic-unicode-limit')`, id)
	sqlState(t, err, "23505")
	_, err = f.pool.Exec(f.ctx, `INSERT INTO translation_results(attempt_id,outcome,reason) VALUES(9223372036854775807,'failed','provider_failure')`)
	sqlState(t, err, "23503")
}

func TestSchemaNonServingTerminalOutcomesRetainHistory(t *testing.T) {
	f := schemaFixture(t)
	id := f.translation(t, "es")
	for _, result := range [][3]string{
		{"synthetic-cancel", "canceled", "canceled"},
		{"synthetic-stale", "stale", "snapshot_changed"},
		{"synthetic-budget", "failed", "budget_denied"},
		{"synthetic-uncertain", "failed", "uncertain_execution"},
	} {
		attempt := f.attempt(t, id, result[0])
		f.current(t, id, attempt)
		if _, err := f.pool.Exec(f.ctx, `INSERT INTO translation_results(attempt_id,outcome,reason) VALUES($1,$2,$3)`, attempt, result[1], result[2]); err != nil {
			t.Fatal(err)
		}
		want := "unavailable"
		if result[1] == "failed" {
			want = "failed"
		}
		f.state(t, id, want)
	}
	var count int
	if err := f.pool.QueryRow(f.ctx, `SELECT count(*) FROM translation_results`).Scan(&count); err != nil || count != 4 {
		t.Fatal("terminal history missing", err)
	}
}

func TestSchemaSubmissionFingerprintBounds(t *testing.T) {
	f := schemaFixture(t)
	id := f.translation(t, "pt-BR")
	for index, hash := range [][]byte{{}, {1}, make([]byte, 31), make([]byte, 33)} {
		attempt := f.attempt(t, id, "synthetic-hash-"+strings.Repeat("x", index+1))
		_, err := f.pool.Exec(f.ctx, `INSERT INTO translation_results(attempt_id,outcome,reason,submission_hash) VALUES($1,'failed','provider_failure',$2)`, attempt, hash)
		sqlState(t, err, "23514")
	}
	attempt := f.attempt(t, id, "synthetic-valid-fingerprint")
	if _, err := f.pool.Exec(f.ctx, `INSERT INTO translation_results(attempt_id,outcome,reason,submission_hash) VALUES($1,'failed','provider_failure',$2)`, attempt, f.hash[:]); err != nil {
		t.Fatal(err)
	}
}

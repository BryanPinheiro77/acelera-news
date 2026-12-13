package translationstorage

import (
	"context"
	"crypto/sha256"
	"testing"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/readinglanguage"
	"github.com/jackc/pgx/v5"
)

// Direct SQL tests the storage contract only. It does not grant admission or
// implement enqueue/claim behavior; those require a future locked repository.
func TestJobSchemaConcurrentIntentIdentityAndNewConnectionVisibility(t *testing.T) {
	f, store, key, _ := repositoryFixture(t)
	id := f.translation(t, "pt-BR")
	type result struct {
		created int64
		err     error
	}
	ch := make(chan result, 8)
	for range 8 {
		go func() {
			tag, err := f.pool.Exec(f.ctx, `INSERT INTO translation_jobs(translation_id) VALUES($1) ON CONFLICT DO NOTHING`, id)
			ch <- result{tag.RowsAffected(), err}
		}()
	}
	var created int64
	for range 8 {
		r := <-ch
		if r.err != nil {
			t.Error(r.err)
		}
		created += r.created
	}
	if t.Failed() {
		return
	}
	if created != 1 {
		t.Fatalf("duplicate enqueues created %d jobs", created)
	}
	var enqueued time.Time
	if err := f.pool.QueryRow(f.ctx, `SELECT enqueued_at FROM translation_jobs WHERE translation_id=$1`, id).Scan(&enqueued); err != nil || enqueued.IsZero() {
		t.Fatal("job has no durable enqueue time", err)
	}
	conn, err := pgx.ConnectConfig(f.ctx, f.pool.Config().ConnConfig.Copy())
	if err != nil {
		t.Fatal("could not open another connection to isolated schema")
	}
	defer func() {
		cleanup, stop := context.WithTimeout(context.Background(), 2*time.Second)
		defer stop()
		_ = conn.Close(cleanup)
	}()
	var recovered time.Time
	if err := conn.QueryRow(f.ctx, `SELECT enqueued_at FROM translation_jobs WHERE translation_id=$1`, id).Scan(&recovered); err != nil || !recovered.Equal(enqueued) {
		t.Fatal("committed intent is not visible to a new connection", err)
	}
	// Queued intent alone must not make the current reader report generation.
	record, err := store.Lookup(f.ctx, key)
	if err != nil || record == nil || record.Descriptor.Status != readinglanguage.TranslationUnavailable || record.Text != nil {
		t.Fatal("job pretended to be an executing/ready translation", err)
	}
	var attempts, results, provider int
	err = f.pool.QueryRow(f.ctx, `SELECT (SELECT count(*) FROM translation_attempts),
        (SELECT count(*) FROM translation_results),(SELECT count(*) FROM provider_attempts)`).Scan(&attempts, &results, &provider)
	if err != nil || attempts != 0 || results != 0 || provider != 0 {
		t.Fatal("job intent created execution/accounting history", err)
	}
}

func TestJobSchemaImmutableIdentityAndForeignKey(t *testing.T) {
	f := schemaFixture(t)
	id := f.translation(t, "pt-BR")
	other := f.translation(t, "es")
	_, err := f.pool.Exec(f.ctx, `INSERT INTO translation_jobs(translation_id) VALUES($1)`, id)
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.pool.Exec(f.ctx, `INSERT INTO translation_jobs(translation_id) VALUES($1)`, id)
	sqlState(t, err, "23505")
	_, err = f.pool.Exec(f.ctx, `INSERT INTO translation_jobs(translation_id) VALUES($1)`, other+1000)
	sqlState(t, err, "23503")
	_, err = f.pool.Exec(f.ctx, `TRUNCATE translation_jobs`)
	sqlState(t, err, "0A000") // The lease foreign key blocks truncating intents alone.
	for _, statement := range []string{
		`UPDATE translation_jobs SET enqueued_at=enqueued_at+interval '1 second'`,
		`UPDATE translation_jobs SET translation_id=(SELECT max(id) FROM translations)`,
		`DELETE FROM translation_jobs`,
		`TRUNCATE translation_jobs, translation_job_leases`,
	} {
		_, err = f.pool.Exec(f.ctx, statement)
		sqlState(t, err, "55000")
	}
	var count int
	if err := f.pool.QueryRow(f.ctx, `SELECT count(*) FROM translation_jobs WHERE translation_id=$1`, id).Scan(&count); err != nil || count != 1 {
		t.Fatal("job intent was mutated", err)
	}
}

func TestJobSchemaVersionsLocalesAndRollback(t *testing.T) {
	f, store, key, _ := repositoryFixture(t)
	first := f.translation(t, "pt-BR")
	spanish := f.translation(t, "es")
	if _, err := f.pool.Exec(f.ctx, `INSERT INTO translation_jobs(translation_id) VALUES($1),($2)`, first, spanish); err != nil {
		t.Fatal(err)
	}
	// A correction needs a separate translation key/job, preserving old intent.
	newHash := sha256.Sum256([]byte("synthetic corrected job source"))
	if _, err := f.pool.Exec(f.ctx, `UPDATE articles SET content_version=2,content_hash=$2 WHERE id=$1`, f.articleID, newHash[:]); err != nil {
		t.Fatal(err)
	}
	var corrected int64
	err := f.pool.QueryRow(f.ctx, `INSERT INTO translations(article_id,content_version,content_hash,original_language,content_scope,target_language)
        VALUES($1,2,$2,'en','title_summary','pt-BR') RETURNING id`, f.articleID, newHash[:]).Scan(&corrected)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(f.ctx, `INSERT INTO translation_jobs(translation_id) VALUES($1)`, corrected); err != nil {
		t.Fatal(err)
	}
	if record, err := store.Lookup(f.ctx, key); err != nil || record != nil {
		t.Fatal("old queued version remained readable", err)
	}
	tx, err := f.pool.Begin(f.ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(context.Background())
	var rolledBack int64
	err = tx.QueryRow(f.ctx, `INSERT INTO translations(article_id,content_version,content_hash,original_language,content_scope,target_language)
        VALUES($1,2,$2,'en','title_summary','es') RETURNING id`, f.articleID, newHash[:]).Scan(&rolledBack)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(f.ctx, `INSERT INTO translation_jobs(translation_id) VALUES($1)`, rolledBack); err != nil {
		t.Fatal(err)
	}
	if err := tx.Rollback(f.ctx); err != nil {
		t.Fatal(err)
	}
	var jobs, translations int
	err = f.pool.QueryRow(f.ctx, `SELECT (SELECT count(*) FROM translation_jobs),(SELECT count(*) FROM translations)`).Scan(&jobs, &translations)
	if err != nil || jobs != 3 || translations != 3 {
		t.Fatal("version/locale work was lost or rolled-back work persisted", err)
	}
}

package publication

import (
	"context"
	"testing"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/articles"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/evidenceretrieval"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/platform/httpapi"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/readinglanguage"
)

func admitSyntheticTranslation(source, scope string, content readinglanguage.Scope) readinglanguage.Permissions {
	allowed := source == "infoq" && scope == "metadata_and_summary" && content == readinglanguage.TitleSummary
	return readinglanguage.Permissions{ReadOriginal: allowed, Translate: allowed}
}

func TestPublicationCommitsExactIntentsWithReplayAndCorrection(t *testing.T) {
	s, ctx, id, candidate := fixture(t)
	s.translationPermissions = admitSyntheticTranslation
	const attempt = "synthetic-linked-publication"
	request, assessment := capture(t, s, ctx, id, attempt)
	complete(t, s, ctx, attempt, request, assessment)
	type applied struct {
		result Result
		err    error
	}
	results := make(chan applied, 2)
	for range 2 {
		go func() {
			result, err := s.Apply(ctx, attempt)
			results <- applied{result, err}
		}()
	}
	first, replay := <-results, <-results
	must(t, first.err)
	must(t, replay.err)
	if first.result.Status != "published" || first.result.EventID == 0 || first.result != replay.result {
		t.Fatalf("publication replay diverged: %+v %+v", first.result, replay.result)
	}
	assertPublicationIntents(t, s, ctx, id, 2, 2)
	articlesStore := articles.Store{Pool: s.pool}
	var version int
	var hash []byte
	must(t, s.pool.QueryRow(ctx, "SELECT content_version, content_hash FROM articles WHERE id=$1", id).Scan(&version, &hash))
	must(t, articlesStore.SetClassification(ctx, id, version, hash,
		articles.Classification{Type: articles.ContentNews, Topics: []articles.Topic{articles.TopicDevelopment}}))
	handler := httpapi.NewHandler(s.pool.Ping, articlesStore.ListPublished, nil, articlesStore.Discover)
	assertReleaseFeed(t, handler, id)
	assertPublicationIntents(t, s, ctx, id, 2, 2)

	candidate.Title = "Synthetic second revision."
	_, err := (articles.Store{Pool: s.pool}).Save(ctx, "infoq", []articles.Candidate{candidate}, time.Now().UTC(), 0, 0)
	must(t, err)
	_, err = s.Apply(ctx, attempt)
	must(t, err)
	assertPublicationIntents(t, s, ctx, id, 2, 0)

	const corrected = "synthetic-linked-correction"
	request, assessment = capture(t, s, ctx, id, corrected)
	complete(t, s, ctx, corrected, request, assessment)
	_, err = s.Apply(ctx, corrected)
	must(t, err)
	assertPublicationIntents(t, s, ctx, id, 4, 2)
	_, err = s.Withdraw(ctx, "synthetic-linked-withdrawal", id, 2, "source_withdrawn")
	must(t, err)
	_, err = s.Apply(ctx, corrected)
	must(t, err)
	status, _, _ := state(t, s, ctx, id)
	if status != "withdrawn" {
		t.Fatal("replay restored a withdrawn publication")
	}
	assertPublicationIntents(t, s, ctx, id, 4, 2)
}

func TestPublicationSkipsUnadmittedOrIneligibleIntents(t *testing.T) {
	for _, name := range []string{"rights denied", "unknown original"} {
		t.Run(name, func(t *testing.T) {
			s, ctx, id, candidate := fixture(t)
			if name == "rights denied" {
				// Real sources may be translated (ADR 0044); deny it explicitly.
				s.translationPermissions = func(source, stored string, scope readinglanguage.Scope) readinglanguage.Permissions {
					return readinglanguage.Permissions{ReadOriginal: true}
				}
			} else {
				s.translationPermissions = admitSyntheticTranslation
				candidate.Language = "und"
				_, err := (articles.Store{Pool: s.pool}).Save(ctx, "infoq", []articles.Candidate{candidate}, time.Now().UTC(), 0, 0)
				must(t, err)
			}
			const attempt = "synthetic-no-translation"
			request, assessment := capture(t, s, ctx, id, attempt)
			complete(t, s, ctx, attempt, request, assessment)
			result, err := s.Apply(ctx, attempt)
			must(t, err)
			if result.Status != "published" {
				t.Fatal("translation eligibility prevented publication")
			}
			assertPublicationIntents(t, s, ctx, id, 0, 0)

			s.translationPermissions = admitSyntheticTranslation
			replay, err := s.Apply(ctx, attempt)
			must(t, err)
			if replay != result {
				t.Fatal("historical publication replay changed the result")
			}
			assertPublicationIntents(t, s, ctx, id, 0, 0)
		})
	}
}

func TestPublicationRollsBackArticleEventAndAllIntentsOnEnqueueFailure(t *testing.T) {
	for _, failure := range []struct {
		name, trigger string
	}{
		{"second locale write", `CREATE TRIGGER reject_job BEFORE INSERT ON translation_jobs
			FOR EACH ROW EXECUTE FUNCTION reject_synthetic_job()`},
		{"commit", `CREATE CONSTRAINT TRIGGER reject_job AFTER INSERT ON translation_jobs
			DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION reject_synthetic_job()`},
	} {
		t.Run(failure.name, func(t *testing.T) {
			s, ctx, id, _ := fixture(t)
			s.translationPermissions = admitSyntheticTranslation
			const attempt = "synthetic-retry-publication"
			request, assessment := capture(t, s, ctx, id, attempt)
			complete(t, s, ctx, attempt, request, assessment)
			_, err := s.pool.Exec(ctx, `CREATE FUNCTION reject_synthetic_job() RETURNS trigger LANGUAGE plpgsql AS $$
				BEGIN
					IF (SELECT target_language FROM translations WHERE id=NEW.translation_id)='es'
					AND EXISTS (SELECT 1 FROM translation_jobs j JOIN translations t ON t.id=j.translation_id
						WHERE t.target_language='pt-BR') THEN
						RAISE EXCEPTION 'synthetic second locale failure';
					END IF;
					RETURN NEW;
				END $$;`+failure.trigger)
			must(t, err)
			result, err := s.Apply(ctx, attempt)
			want(t, err, ErrUnavailable)
			if result != (Result{}) {
				t.Fatal("failed transaction returned a publication event")
			}
			assertNoObservedApply(t, s, ctx, id)
			assertPublicationIntents(t, s, ctx, id, 0, 0)
			var translations int
			must(t, s.pool.QueryRow(ctx, "SELECT count(*) FROM translations").Scan(&translations))
			if translations != 0 {
				t.Fatal("failed transaction left a partial translation key")
			}
			_, err = s.pool.Exec(ctx, "DROP TRIGGER reject_job ON translation_jobs")
			must(t, err)
			result, err = s.Apply(ctx, attempt)
			must(t, err)
			if result.Status != "published" {
				t.Fatal("retry did not publish after the write error was removed")
			}
			assertPublicationIntents(t, s, ctx, id, 2, 2)
		})
	}
}

func TestPublicationRollsBackIfEvidenceExpiresDuringEnqueue(t *testing.T) {
	s, ctx, id, _ := fixture(t)
	s.translationPermissions = admitSyntheticTranslation
	const attempt = "synthetic-expiry-during-enqueue"
	policy, excerpts := recordObservedResult(t, s, ctx, id, attempt, time.Hour)
	var translationID int64
	must(t, s.pool.QueryRow(ctx, `INSERT INTO translations(article_id,content_version,content_hash,original_language,content_scope,target_language)
		SELECT id,content_version,content_hash,original_language,'title_summary','es' FROM articles WHERE id=$1 RETURNING id`, id).Scan(&translationID))
	lock, err := s.pool.Begin(ctx)
	must(t, err)
	defer lock.Rollback(ctx)
	_, err = lock.Exec(ctx, "SELECT id FROM translations WHERE id=$1 FOR UPDATE", translationID)
	must(t, err)

	var observedAt time.Time
	for _, excerpt := range excerpts {
		observedAt = excerpt.Snapshot.Reference().ObservedAt
	}
	var now time.Time
	must(t, s.pool.QueryRow(ctx, "SELECT clock_timestamp()").Scan(&now))
	deadline := now.Add(2 * time.Second)
	policy.MaxAge = deadline.Sub(observedAt)
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	applied := make(chan error, 1)
	go func() {
		_, err := s.ApplyObserved(ctx, attempt, policy, excerpts)
		applied <- err
	}()
	poll := time.NewTicker(10 * time.Millisecond)
	defer poll.Stop()
	var sawWait bool
	for {
		var blocked, expired bool
		must(t, s.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM pg_stat_activity
			WHERE $1::integer=ANY(pg_blocking_pids(pid))), clock_timestamp()>=$2::timestamptz`,
			lock.Conn().PgConn().PID(), deadline).Scan(&blocked, &expired))
		sawWait = sawWait || blocked
		if expired {
			break
		}
		select {
		case err := <-applied:
			t.Fatalf("publication returned before the enqueue lock wait ended: %v", err)
		case <-ctx.Done():
			t.Fatal("database clock did not reach the evidence deadline")
		case <-poll.C:
		}
	}
	if !sawWait {
		t.Fatal("publication did not reach enqueue before evidence expired")
	}
	must(t, lock.Commit(ctx))
	err = <-applied
	want(t, err, ErrEvidence)
	want(t, err, evidenceretrieval.ErrExpired)
	assertNoObservedApply(t, s, ctx, id)
	assertPublicationIntents(t, s, ctx, id, 0, 0)
}

func assertPublicationIntents(t *testing.T, s *Store, ctx context.Context, id int64, all, current int) {
	t.Helper()
	var jobs, exact, unexpected, attempts, provider int
	must(t, s.pool.QueryRow(ctx, `SELECT count(*),
		count(*) FILTER (WHERE (t.content_version,t.content_hash,t.original_language)=(a.content_version,a.content_hash,a.original_language)),
		count(*) FILTER (WHERE t.content_scope<>'title_summary' OR t.target_language NOT IN ('es','pt-BR')),
		(SELECT count(*) FROM translation_attempts), (SELECT count(*) FROM provider_attempts)
		FROM translation_jobs j JOIN translations t ON t.id=j.translation_id JOIN articles a ON a.id=t.article_id
		WHERE t.article_id=$1`, id).Scan(&jobs, &exact, &unexpected, &attempts, &provider))
	if jobs != all || exact != current || unexpected != 0 || attempts != 0 || provider != 0 {
		t.Fatalf("invalid job history: total=%d current=%d unexpected=%d attempts=%d provider=%d", jobs, exact, unexpected, attempts, provider)
	}
}

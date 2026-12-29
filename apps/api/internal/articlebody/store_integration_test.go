package articlebody

import (
	"context"
	"crypto/rand"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/platform/database"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/verification"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func isolated(t *testing.T) (*pgxpool.Pool, context.Context) {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set TEST_DATABASE_URL for isolated article body tests")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	t.Cleanup(cancel)
	admin, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(admin.Close)
	schema := "articlebody_" + rand.Text()
	quoted := pgx.Identifier{schema}.Sanitize()
	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+quoted); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		c, stop := context.WithTimeout(context.Background(), 5*time.Second)
		defer stop()
		_, _ = admin.Exec(c, "DROP SCHEMA "+quoted+" CASCADE")
	})
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = quoted
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := database.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	_, err = pool.Exec(ctx, `INSERT INTO sources(id,name,feed_url,website_url,permission_url,content_scope) VALUES
		('news-fixture','Fictional outlet fixture','https://fixture.invalid/feed','https://fixture.invalid','https://fixture.invalid/terms','metadata_and_summary'),
		('other-fixture','Fictional other fixture','https://other.invalid/feed','https://other.invalid','https://other.invalid/terms','metadata_and_summary')`)
	if err != nil {
		t.Fatal(err)
	}
	return pool, ctx
}

// Every story here is fictional.
func seedStory(t *testing.T, pool *pgxpool.Pool, ctx context.Context, id int64, source, status, reason string) {
	t.Helper()
	evidence := "passed"
	if status != "published" {
		evidence = "not_checked"
	}
	_, err := pool.Exec(ctx, `INSERT INTO articles(id,source_id,source_entry_id,original_url,title,summary,display_summary,author,original_language,
		collected_at,last_seen_at,content_hash,publication_status,evidence_status,withheld_reason) OVERRIDING SYSTEM VALUE
		VALUES($1::bigint,$2,$1::bigint::text,'https://fixture.invalid/story/'||$1::bigint::text,'Synthetic story '||$1::bigint::text,'Synthetic summary','Synthetic shown summary','','en',
		clock_timestamp(),clock_timestamp(),decode(repeat('01',32),'hex'),$3,$4,$5)`, id, source, status, evidence, reason)
	if err != nil {
		t.Fatal(err)
	}
}

// attachCheck records the confirming check a published story cites. Only
// registry pages cited as support qualify: e1 and e4. e2 is a release
// document, e3 is cited only as contradicting and e5 was retrieved but not
// cited; they come first so a selection that ignores citations would pick them.
func attachCheck(t *testing.T, pool *pgxpool.Pool, ctx context.Context, id int64) {
	t.Helper()
	attempt := "synthetic-attempt-" + rand.Text()
	_, err := pool.Exec(ctx, `INSERT INTO verification_attempts(id,article_id,source_id,original_url,original_language,content_version,content_hash,
		title,summary,input_snapshot,extraction_contract,assessment_contract,policy_version,extraction_prompt,assessment_prompt,model)
		SELECT $2,id,source_id,original_url,original_language,content_version,content_hash,title,summary,repeat('a',64),$3,'v1',$4,'synthetic','synthetic','synthetic'
		FROM articles WHERE id=$1`, id, attempt, verification.ExtractionVersion, verification.PolicyVersion)
	if err != nil {
		t.Fatal(err)
	}
	manifest := `{"version":"synthetic","claims":[],"evidence":[
		{"id":"e5","url":"https://registry.invalid/uncited","provenance":{"project":"web"}},
		{"id":"e3","url":"https://registry.invalid/contradicting","provenance":{"project":"web"}},
		{"id":"e2","url":"https://release.invalid/notes","provenance":{"project":"go"}},
		{"id":"e1","url":"https://registry.invalid/first","provenance":{"project":"web"}},
		{"id":"e4","url":"https://registry.invalid/second","provenance":{"project":"web"}}],
		"assessments":[
		{"claim_id":"c1","verdict":"supported","citations":[{"evidence_id":"e3","relation":"contradicts"},{"evidence_id":"e2","relation":"supports"},{"evidence_id":"e1","relation":"supports"}]},
		{"claim_id":"c2","verdict":"supported","citations":[{"evidence_id":"e4","relation":"supports"}]}]}`
	_, err = pool.Exec(ctx, `INSERT INTO verification_results(attempt_id,request_snapshot,completion_hash,policy_outcome,reason,applicability,
		observed_content_version,observed_content_hash,references_manifest)
		VALUES($1,repeat('b',64),decode(repeat('02',32),'hex'),'eligible','offline_policy_satisfied','current',1,decode(repeat('01',32),'hex'),$2::jsonb)`, attempt, manifest)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE articles SET last_verification_attempt_id=$2 WHERE id=$1`, id, attempt); err != nil {
		t.Fatal(err)
	}
}

func byID(candidates []Candidate) map[int64]Candidate {
	out := map[int64]Candidate{}
	for _, c := range candidates {
		out[c.ArticleID] = c
	}
	return out
}

func TestCandidatesAreCurrentPublishedNewsWithTheirCheckEvidence(t *testing.T) {
	pool, ctx := isolated(t)
	seedStory(t, pool, ctx, 1, "news-fixture", "published", "")
	attachCheck(t, pool, ctx, 1)
	seedStory(t, pool, ctx, 2, "news-fixture", "published", "primary_source")
	seedStory(t, pool, ctx, 3, "news-fixture", "withheld", "evidence_policy_pending")
	seedStory(t, pool, ctx, 4, "other-fixture", "published", "")
	seedStory(t, pool, ctx, 5, "news-fixture", "published", "source_attributed")
	attachCheck(t, pool, ctx, 5) // A credited story cites no confirming pages.
	// RSS stories classified as papers keep their own reading; outlet reports
	// classified as security advisories are news and get bodies (ADR 0064).
	for id, kind := range map[int64]string{6: "paper", 7: "security-advisory", 8: "news", 9: "unknown"} {
		seedStory(t, pool, ctx, id, "news-fixture", "published", "")
		if _, err := pool.Exec(ctx, `INSERT INTO article_discovery(article_id,content_version,content_hash,content_type,topics)
			VALUES($1,1,decode(repeat('01',32),'hex'),$2,ARRAY['security'])`, id, kind); err != nil {
			t.Fatal(err)
		}
	}

	store := Store{Pool: pool}
	got, err := store.Candidates(ctx, 10, []string{"news-fixture"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 6 || got[0].ArticleID != 9 || got[1].ArticleID != 8 || got[2].ArticleID != 7 || got[3].ArticleID != 5 || got[4].ArticleID != 2 || got[5].ArticleID != 1 || got[0].Kind != KindNews {
		t.Fatalf("got %+v", got)
	}
	c := byID(got)
	if !slices.Equal(c[1].Evidence, []string{"https://registry.invalid/first", "https://registry.invalid/second"}) {
		t.Fatalf("evidence %v", c[1].Evidence)
	}
	if len(c[2].Evidence) != 0 || len(c[5].Evidence) != 0 {
		t.Fatalf("unexpected evidence %v %v", c[2].Evidence, c[5].Evidence)
	}
	if !slices.Equal(c[1].Missing, Languages) || c[1].Summary != "Synthetic shown summary" || c[1].URL != "https://fixture.invalid/story/1" || c[1].Language != "en" {
		t.Fatalf("%+v", c[1])
	}
}

func TestSavedBodiesAndTerminalOrRecentAttemptsLeaveTheQueue(t *testing.T) {
	pool, ctx := isolated(t)
	seedStory(t, pool, ctx, 1, "news-fixture", "published", "")
	store := Store{Pool: pool}
	candidates, err := store.Candidates(ctx, 10, []string{"news-fixture"}, nil)
	if err != nil || len(candidates) != 1 {
		t.Fatal(candidates, err)
	}
	c := candidates[0]

	attempt, err := store.Begin(ctx, c, "pt-BR")
	if err != nil {
		t.Fatal(err)
	}
	sources := []Source{{URL: c.URL, Role: RoleOriginal}}
	paragraphs := []string{"Um.", "Dois.", "Três."}
	if err := store.Save(ctx, attempt, c, "pt-BR", Response{Paragraphs: paragraphs}, sources, "synthetic-model"); err != nil {
		t.Fatal(err)
	}
	body, err := store.Read(ctx, 1, 1, "pt-BR")
	if err != nil || body == nil || !slices.Equal(body.Paragraphs, paragraphs) || len(body.Sources) != 1 || body.Sources[0] != sources[0] {
		t.Fatalf("%+v %v", body, err)
	}
	if body, err := store.Read(ctx, 1, 1, "en"); err != nil || body != nil {
		t.Fatalf("missing language: %+v %v", body, err)
	}

	// English was judged insufficient: terminal. Spanish failed just now:
	// it waits RetryAfter before the next try.
	for language, outcome := range map[string]string{"en": "insufficient", "es": "failed"} {
		id, err := store.Begin(ctx, c, language)
		if err != nil {
			t.Fatal(err)
		}
		if err := store.Finish(ctx, id, outcome, ""); err != nil {
			t.Fatal(err)
		}
	}
	if got, err := store.Candidates(ctx, 10, []string{"news-fixture"}, nil); err != nil || len(got) != 0 {
		t.Fatalf("%+v %v", got, err)
	}
	// Budget refusals before sending space retries but never use attempts.
	for range MaxAttempts + 1 {
		if _, err := pool.Exec(ctx, `INSERT INTO article_body_attempts(article_id,content_version,language,started_at,outcome,finished_at)
			VALUES(1,1,'es',clock_timestamp()-interval '2 hours','deferred',clock_timestamp())`); err != nil {
			t.Fatal(err)
		}
	}
	// Old failures retry until MaxAttempts.
	if _, err := pool.Exec(ctx, `UPDATE article_body_attempts SET started_at=started_at-interval '1 hour' WHERE language='es'`); err != nil {
		t.Fatal(err)
	}
	if got, err := store.Candidates(ctx, 10, []string{"news-fixture"}, nil); err != nil || len(got) != 1 || !slices.Equal(got[0].Missing, []string{"es"}) {
		t.Fatalf("%+v %v", got, err)
	}
	for range MaxAttempts - 1 {
		if _, err := pool.Exec(ctx, `INSERT INTO article_body_attempts(article_id,content_version,language,started_at)
			VALUES(1,1,'es',clock_timestamp()-interval '2 hours')`); err != nil {
			t.Fatal(err)
		}
	}
	if got, err := store.Candidates(ctx, 10, []string{"news-fixture"}, nil); err != nil || len(got) != 0 {
		t.Fatalf("attempt bound: %+v %v", got, err)
	}

	// Rejections under the former 12-word copy guard, relabeled by migration
	// 032, no longer use attempts; copy rejections after it still do.
	if _, err := pool.Exec(ctx, `UPDATE article_body_attempts SET outcome='failed', reason='copied_text', finished_at=clock_timestamp()
		WHERE language='es' AND outcome IS DISTINCT FROM 'deferred'`); err != nil {
		t.Fatal(err)
	}
	migration, err := os.ReadFile("../platform/database/migrations/032_body_copy_guard_25.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, string(migration)); err != nil {
		t.Fatal(err)
	}
	if got, err := store.Candidates(ctx, 10, []string{"news-fixture"}, nil); err != nil || len(got) != 1 || !slices.Equal(got[0].Missing, []string{"es"}) {
		t.Fatalf("relabeled rejections: %+v %v", got, err)
	}
	for range MaxAttempts {
		if _, err := pool.Exec(ctx, `INSERT INTO article_body_attempts(article_id,content_version,language,started_at,outcome,reason,finished_at)
			VALUES(1,1,'es',clock_timestamp()-interval '2 hours','failed','copied_text',clock_timestamp())`); err != nil {
			t.Fatal(err)
		}
	}
	if got, err := store.Candidates(ctx, 10, []string{"news-fixture"}, nil); err != nil || len(got) != 0 {
		t.Fatalf("new copy rejections: %+v %v", got, err)
	}
	// A rewrite refused after a charged first call counts the same (#175).
	if _, err := pool.Exec(ctx, `UPDATE article_body_attempts SET reason='rewrite_refused' WHERE language='es' AND reason='copied_text'`); err != nil {
		t.Fatal(err)
	}
	if got, err := store.Candidates(ctx, 10, []string{"news-fixture"}, nil); err != nil || len(got) != 0 {
		t.Fatalf("refused rewrites: %+v %v", got, err)
	}
	if _, err := pool.Exec(ctx, `UPDATE article_body_attempts SET reason='copied_text' WHERE reason='rewrite_refused'`); err != nil {
		t.Fatal(err)
	}

	// Unreadable pages before publisher redirects were followed, relabeled by
	// migration 033, no longer use attempts either; later ones still do.
	if _, err := pool.Exec(ctx, `UPDATE article_body_attempts SET outcome='unavailable', reason='no_readable_material'
		WHERE language='es' AND reason='copied_text'`); err != nil {
		t.Fatal(err)
	}
	reopen, err := os.ReadFile("../platform/database/migrations/033_reopen_unreadable_bodies.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, string(reopen)); err != nil {
		t.Fatal(err)
	}
	if got, err := store.Candidates(ctx, 10, []string{"news-fixture"}, nil); err != nil || len(got) != 1 || !slices.Equal(got[0].Missing, []string{"es"}) {
		t.Fatalf("relabeled unreadable pages: %+v %v", got, err)
	}
	for range MaxAttempts {
		if _, err := pool.Exec(ctx, `INSERT INTO article_body_attempts(article_id,content_version,language,started_at,outcome,reason,finished_at)
			VALUES(1,1,'es',clock_timestamp()-interval '2 hours','unavailable','no_readable_material',clock_timestamp())`); err != nil {
			t.Fatal(err)
		}
	}
	if got, err := store.Candidates(ctx, 10, []string{"news-fixture"}, nil); err != nil || len(got) != 0 {
		t.Fatalf("new unreadable pages: %+v %v", got, err)
	}
}

func TestBodyForChangedStoryIsDiscarded(t *testing.T) {
	pool, ctx := isolated(t)
	seedStory(t, pool, ctx, 1, "news-fixture", "published", "")
	store := Store{Pool: pool}
	candidates, err := store.Candidates(ctx, 10, []string{"news-fixture"}, nil)
	if err != nil || len(candidates) != 1 {
		t.Fatal(candidates, err)
	}
	c := candidates[0]
	attempt, err := store.Begin(ctx, c, "pt-BR")
	if err != nil {
		t.Fatal(err)
	}
	// The source edited the story while the body was being written.
	if _, err := pool.Exec(ctx, `UPDATE articles SET title='Synthetic edited title', content_hash=decode(repeat('03',32),'hex') WHERE id=1`); err != nil {
		t.Fatal(err)
	}
	err = store.Save(ctx, attempt, c, "pt-BR", Response{Paragraphs: []string{"Um.", "Dois.", "Três."}}, []Source{{URL: c.URL, Role: RoleOriginal}}, "synthetic-model")
	if !errors.Is(err, ErrConflict) {
		t.Fatalf("got %v", err)
	}
	var stored int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM article_bodies`).Scan(&stored); err != nil || stored != 0 {
		t.Fatal(stored, err)
	}
	// The edited story is withheld until checked again, so it is no candidate.
	if got, err := store.Candidates(ctx, 10, []string{"news-fixture"}, nil); err != nil || len(got) != 0 {
		t.Fatalf("%+v %v", got, err)
	}
}

func TestDatabaseBoundsBodies(t *testing.T) {
	pool, ctx := isolated(t)
	seedStory(t, pool, ctx, 1, "news-fixture", "published", "")
	store := Store{Pool: pool}
	candidates, err := store.Candidates(ctx, 10, []string{"news-fixture"}, nil)
	if err != nil || len(candidates) != 1 {
		t.Fatal(candidates, err)
	}
	attempt, err := store.Begin(ctx, candidates[0], "pt-BR")
	if err != nil {
		t.Fatal(err)
	}
	// Two paragraphs are below the database minimum.
	if err := store.Save(ctx, attempt, candidates[0], "pt-BR", Response{Paragraphs: []string{"Um.", "Dois."}}, []Source{{URL: candidates[0].URL, Role: RoleOriginal}}, "synthetic-model"); err == nil {
		t.Fatal("database accepted a two-paragraph body")
	}
}

// Papers and KEV advisories from primary sources are explained (ADR 0064);
// the same sources' items are never news candidates.
func TestExplanationCandidatesCarryTheirRecordAndKeepTheirParts(t *testing.T) {
	pool, ctx := isolated(t)
	if _, err := pool.Exec(ctx, `INSERT INTO sources(id,name,feed_url,website_url,permission_url,content_scope) VALUES
		('primary-fixture','Fictional primary fixture','https://primary.invalid/feed','https://primary.invalid','https://primary.invalid/terms','metadata_and_summary')`); err != nil {
		t.Fatal(err)
	}
	seedStory(t, pool, ctx, 20, "primary-fixture", "published", "primary_source")
	seedStory(t, pool, ctx, 21, "primary-fixture", "published", "primary_source")
	seedStory(t, pool, ctx, 22, "primary-fixture", "published", "primary_source") // Neither paper nor advisory.
	if _, err := pool.Exec(ctx, `INSERT INTO paper_metadata(article_id,arxiv_id,arxiv_version,content_version,content_hash,metadata)
		VALUES(20,'2612.00001',2,1,decode(repeat('01',32),'hex'),'{"id":"2612.00001","version":2,"abstract":"Synthetic abstract.","feed_generated_at":"2026-12-23T00:00:00Z"}')`); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO kev_advisories(article_id,cve_id,content_version,content_hash,listed,last_catalog_version,last_catalog_released_at,metadata)
		VALUES(21,'CVE-2026-0001',1,decode(repeat('01',32),'hex'),true,'synthetic',now(),'{"cveID":"CVE-2026-0001","shortDescription":"Synthetic flaw."}')`); err != nil {
		t.Fatal(err)
	}
	store := Store{Pool: pool}
	if got, err := store.Candidates(ctx, 10, []string{"primary-fixture"}, nil); err != nil || len(got) != 2 || got[0].Kind != KindNews || got[1].ArticleID != 21 {
		t.Fatalf("without primary sources the non-papers are news: %+v %v", got, err)
	}
	got, err := store.Candidates(ctx, 10, []string{"primary-fixture"}, []string{"primary-fixture"})
	if err != nil || len(got) != 2 {
		t.Fatalf("%+v %v", got, err)
	}
	c := byID(got)
	if c[20].Kind != KindPaper || explain(c[20], false).paperURLs[0] != "https://arxiv.org/html/2612.00001v2" ||
		c[21].Kind != KindAdvisory || !strings.Contains(explain(c[21], false).record, "CVE: CVE-2026-0001") {
		t.Fatalf("%+v", got)
	}
	attempt, err := store.Begin(ctx, c[20], "es")
	if err != nil {
		t.Fatal(err)
	}
	written := Response{Paragraphs: []string{"Qué.", "Cómo.", "Por qué.", "Límites."}, Sections: []int{1, 2, 3, 4}}
	if err := store.Save(ctx, attempt, c[20], "es", written, []Source{{URL: c[20].URL, Role: RoleRecord}}, "synthetic-model"); err != nil {
		t.Fatal(err)
	}
	body, err := store.Read(ctx, 20, 1, "es")
	if err != nil || body == nil || body.Kind != KindPaper || !slices.Equal(body.Sections, written.Sections) || body.Sources[0].Role != RoleRecord {
		t.Fatalf("%+v %v", body, err)
	}
	var version string
	if err := pool.QueryRow(ctx, `SELECT prompt_version FROM article_bodies WHERE article_id=20`).Scan(&version); err != nil || version != ExplainerVersion {
		t.Fatal(version, err)
	}
	// The database refuses an explanation whose parts do not match its paragraphs.
	attempt, _ = store.Begin(ctx, c[21], "es")
	bad := Response{Paragraphs: []string{"Uno.", "Dos.", "Tres."}, Sections: []int{1, 2}}
	if err := store.Save(ctx, attempt, c[21], "es", bad, []Source{{URL: c[21].URL, Role: RoleRecord}}, "synthetic-model"); err == nil {
		t.Fatal("mismatched sections accepted")
	}
}

// Stories and advisories come before papers, whatever their order of
// collection, so a newer paper batch cannot spend the day's body share first
// (ADR 0066).
func TestStoriesAndAdvisoriesComeBeforeNewerPapers(t *testing.T) {
	pool, ctx := isolated(t)
	if _, err := pool.Exec(ctx, `INSERT INTO sources(id,name,feed_url,website_url,permission_url,content_scope) VALUES
		('primary-fixture','Fictional primary fixture','https://primary.invalid/feed','https://primary.invalid','https://primary.invalid/terms','metadata_and_summary')`); err != nil {
		t.Fatal(err)
	}
	seedStory(t, pool, ctx, 30, "news-fixture", "published", "source_attributed")
	seedStory(t, pool, ctx, 31, "primary-fixture", "published", "primary_source")
	seedStory(t, pool, ctx, 40, "primary-fixture", "published", "primary_source")
	seedStory(t, pool, ctx, 41, "primary-fixture", "published", "primary_source")
	if _, err := pool.Exec(ctx, `INSERT INTO paper_metadata(article_id,arxiv_id,arxiv_version,content_version,content_hash,metadata)
		SELECT id,'2612.000'||id,1,1,decode(repeat('01',32),'hex'),jsonb_build_object('id','2612.000'||id,'version',1,
			'abstract','Synthetic abstract.','feed_generated_at','2026-12-23T00:00:00Z') FROM articles WHERE id IN (40,41)`); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO kev_advisories(article_id,cve_id,content_version,content_hash,listed,last_catalog_version,last_catalog_released_at,metadata)
		VALUES(31,'CVE-2026-0031',1,decode(repeat('01',32),'hex'),true,'synthetic',now(),'{"cveID":"CVE-2026-0031"}')`); err != nil {
		t.Fatal(err)
	}
	got, err := Store{Pool: pool}.Candidates(ctx, 10, []string{"news-fixture", "primary-fixture"}, []string{"primary-fixture"})
	if err != nil {
		t.Fatal(err)
	}
	var order []int64
	for _, c := range got {
		order = append(order, c.ArticleID)
	}
	if !slices.Equal(order, []int64{31, 30, 41, 40}) {
		t.Fatalf("order %v", order)
	}
	// With a limit, papers wait for the stories.
	if got, err := (Store{Pool: pool}).Candidates(ctx, 2, []string{"news-fixture", "primary-fixture"}, []string{"primary-fixture"}); err != nil || len(got) != 2 || got[1].Kind == KindPaper {
		t.Fatalf("%+v %v", got, err)
	}
}

// Pending follows the candidate rules for one story and language, but keeps a
// story between tries pending so readers see the notice until it is final.
func TestPendingMatchesTheQueueAndIgnoresRetrySpacing(t *testing.T) {
	pool, ctx := isolated(t)
	seedStory(t, pool, ctx, 1, "news-fixture", "published", "source_attributed")
	seedStory(t, pool, ctx, 2, "news-fixture", "withheld", "evidence_policy_pending")
	seedStory(t, pool, ctx, 3, "other-fixture", "published", "source_attributed")
	store := Store{Pool: pool}
	news := []string{"news-fixture"}
	pending := func(id int64, language string) bool {
		t.Helper()
		got, err := store.Pending(ctx, id, language, news, nil)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	if !pending(1, "pt-BR") || pending(2, "pt-BR") || pending(3, "pt-BR") {
		t.Fatal("only the published story of an allowed source is pending")
	}
	if _, err := store.Pending(ctx, 1, "fr", news, nil); err == nil {
		t.Fatal("unsupported language accepted")
	}
	candidates, err := store.Candidates(ctx, 10, news, nil)
	if err != nil || len(candidates) != 1 {
		t.Fatal(candidates, err)
	}
	c := candidates[0]
	// A body ends it; a final "insufficient" ends it; a recent failure keeps
	// it pending until the tries run out.
	attempt, err := store.Begin(ctx, c, "pt-BR")
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Save(ctx, attempt, c, "pt-BR", Response{Paragraphs: []string{"Um.", "Dois.", "Três."}},
		[]Source{{URL: c.URL, Role: RoleOriginal}}, "synthetic-model"); err != nil {
		t.Fatal(err)
	}
	finish := func(language, outcome string) {
		t.Helper()
		id, err := store.Begin(ctx, c, language)
		if err != nil {
			t.Fatal(err)
		}
		if err := store.Finish(ctx, id, outcome, ""); err != nil {
			t.Fatal(err)
		}
	}
	finish("en", "insufficient")
	finish("es", "failed")
	if pending(1, "pt-BR") || pending(1, "en") || !pending(1, "es") {
		t.Fatal("written and insufficient end it; a spaced retry stays pending")
	}
	for range MaxAttempts - 2 {
		finish("es", "failed")
	}
	// The last allowed try is running: still pending until it ends.
	last, err := store.Begin(ctx, c, "es")
	if err != nil {
		t.Fatal(err)
	}
	if !pending(1, "es") {
		t.Fatal("the running last try was not pending")
	}
	// Abandoned past the running window, it no longer counts.
	if _, err := pool.Exec(ctx, `UPDATE article_body_attempts SET started_at = started_at - interval '1 hour' WHERE id = $1`, last); err != nil {
		t.Fatal(err)
	}
	if pending(1, "es") {
		t.Fatal("an abandoned last try still pending")
	}
	if err := store.Finish(ctx, last, "failed", ""); err != nil {
		t.Fatal(err)
	}
	if pending(1, "es") {
		t.Fatal("exhausted tries still pending")
	}
}

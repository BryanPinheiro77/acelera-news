package translationstorage

import (
	"slices"
	"testing"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/readinglanguage"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/translation"
)

func TestOfflinePassOrdersAndResumesBoundedWork(t *testing.T) {
	f, store, _, _ := repositoryFixture(t)
	newer := f.translation(t, "pt-BR")
	older := f.translation(t, "es")
	if _, err := f.pool.Exec(f.ctx, `INSERT INTO translation_jobs(translation_id,enqueued_at)
		VALUES($1,now()),($2,now()-interval '1 minute')`, newer, older); err != nil {
		t.Fatal(err)
	}
	var order []readinglanguage.Locale
	generator := &localGenerator{hook: func(request translation.Request) { order = append(order, request.Key.Target) }}
	first, err := store.RunOfflinePass(f.ctx, generator, QueuePosition{}, 1)
	if err != nil || first.Examined != 1 || first.Claimed != 1 || first.Next.translationID != older {
		t.Fatal(first, err)
	}
	second, err := store.RunOfflinePass(f.ctx, generator, first.Next, 2)
	if err != nil || second.Examined != 1 || second.Claimed != 1 || second.Next != (QueuePosition{}) {
		t.Fatal(second, err)
	}
	if !slices.Equal(order, []readinglanguage.Locale{"es", "pt-BR"}) || tableCounts(t, f) != [4]int64{2, 2, 2, 0} {
		t.Fatal("wrong queue order or execution history", order)
	}
	empty, err := store.RunOfflinePass(f.ctx, generator, QueuePosition{}, 2)
	if err != nil || empty != (OfflinePassResult{}) || generator.calls != 2 {
		t.Fatal("a new sweep retried completed work", empty, err)
	}
}

func TestOfflinePassSkipsLockedAndDeniedCandidates(t *testing.T) {
	f, store, _, _ := repositoryFixture(t)
	locked := f.translation(t, "pt-BR")
	if _, err := f.pool.Exec(f.ctx, `INSERT INTO sources(id,name,feed_url,website_url,permission_url,content_scope)
		VALUES('denied-fixture','Synthetic denied','https://denied.invalid/feed','https://denied.invalid','https://denied.invalid/permissions','metadata_and_summary')`); err != nil {
		t.Fatal(err)
	}
	addArticle := func(source, name string) fixture {
		t.Helper()
		articleFixture := f
		err := f.pool.QueryRow(f.ctx, `INSERT INTO articles(source_id,source_entry_id,original_url,title,summary,author,original_language,collected_at,last_seen_at,content_hash,evidence_status,publication_status,display_summary)
			VALUES($1,$2,'https://preview.invalid/'||$2,'Synthetic title','Synthetic summary','','en',now(),now(),$3,'passed','published','Synthetic summary') RETURNING id`,
			source, name, f.hash[:]).Scan(&articleFixture.articleID)
		if err != nil {
			t.Fatal(err)
		}
		return articleFixture
	}
	denied := addArticle("denied-fixture", "denied")
	allowed := addArticle("synthetic", "allowed")
	refused := denied.translation(t, "es")
	unlocked := allowed.translation(t, "es")
	if _, err := f.pool.Exec(f.ctx, `INSERT INTO translation_jobs(translation_id,enqueued_at)
		VALUES($1,now()),($2,now()),($3,now())`, locked, refused, unlocked); err != nil {
		t.Fatal(err)
	}
	lock, err := f.pool.Begin(f.ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Rollback(f.ctx)
	if _, err := lock.Exec(f.ctx, `SELECT id FROM articles WHERE id=$1 FOR UPDATE`, f.articleID); err != nil {
		t.Fatal(err)
	}
	var processed []int64
	generator := &localGenerator{hook: func(request translation.Request) { processed = append(processed, request.Key.ArticleID) }}

	first, err := store.RunOfflinePass(f.ctx, generator, QueuePosition{}, 1)
	if err != nil || first.Examined != 1 || first.Claimed != 0 || first.Next.translationID != refused {
		t.Fatal("denied candidate did not consume one slot", first, err)
	}
	second, err := store.RunOfflinePass(f.ctx, generator, first.Next, 1)
	if err != nil || second.Examined != 1 || second.Claimed != 1 || second.Next.translationID != unlocked {
		t.Fatal("eligible tied candidate was skipped", second, err)
	}
	if err := lock.Rollback(f.ctx); err != nil {
		t.Fatal(err)
	}
	third, err := store.RunOfflinePass(f.ctx, generator, QueuePosition{}, 4)
	if err != nil || third.Examined != 2 || third.Claimed != 1 ||
		!slices.Equal(processed, []int64{allowed.articleID, f.articleID}) {
		t.Fatal("fresh sweep did not revisit the formerly locked row", third, processed, err)
	}
	if tableCounts(t, f) != [4]int64{3, 2, 2, 0} {
		t.Fatal("denied candidate wrote execution history or provider was used")
	}
}

func TestOfflinePassStopsOnFailureAndResumesWithoutRetry(t *testing.T) {
	f, store, _, _ := repositoryFixture(t)
	first := f.translation(t, "pt-BR")
	second := f.translation(t, "es")
	if _, err := f.pool.Exec(f.ctx, `INSERT INTO translation_jobs(translation_id,enqueued_at)
		VALUES($1,now()),($2,now())`, first, second); err != nil {
		t.Fatal(err)
	}
	generator := &localGenerator{invalid: true}
	initial, err := store.RunOfflinePass(f.ctx, generator, QueuePosition{}, 2)
	requireError(t, err, translation.ErrOutput)
	if initial.Examined != 1 || initial.Claimed != 1 || initial.Next.translationID != first || generator.calls != 1 {
		t.Fatal("pass did not stop after failure", initial)
	}

	generator.invalid = false
	result, err := store.RunOfflinePass(f.ctx, generator, initial.Next, 2)
	if err != nil || result.Examined != 1 || result.Claimed != 1 || result.Next != (QueuePosition{}) {
		t.Fatal("pass did not resume after the failed key", result, err)
	}
	empty, err := store.RunOfflinePass(f.ctx, generator, QueuePosition{}, 2)
	if err != nil || empty != (OfflinePassResult{}) || generator.calls != 2 || tableCounts(t, f) != [4]int64{2, 2, 2, 0} {
		t.Fatal("completed or failed attempts entered a fresh pass", empty, err)
	}
}

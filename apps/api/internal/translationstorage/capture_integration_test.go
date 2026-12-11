package translationstorage

import (
	"testing"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/reading"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/readinglanguage"
)

func TestBeginCapturesOriginalOnlyForNewAdmittedWork(t *testing.T) {
	f, s, key, _ := repositoryFixture(t)
	first, err := s.Begin(f.ctx, "synthetic-captured-source", key)
	if err != nil || !first.Created || first.Original != (reading.Text{Title: "Synthetic original", Summary: "Synthetic source summary"}) {
		t.Fatal("new work did not capture exact source text", err)
	}
	replay, err := s.Begin(f.ctx, "synthetic-captured-source", key)
	if err != nil || replay.Created || replay.Original != (reading.Text{}) {
		t.Fatal("replay returned dispatch text", err)
	}
	if _, err := f.pool.Exec(f.ctx, `UPDATE articles SET title='Synthetic changed text' WHERE id=$1`, key.ArticleID); err != nil {
		t.Fatal(err)
	}
	if first.Original.Title != "Synthetic original" {
		t.Fatal("captured input changed with the source")
	}
	_, err = s.Begin(f.ctx, "synthetic-capture-after-change", key)
	requireError(t, err, ErrStale)
}

func TestBeginRejectsUnnecessarySameLanguageWork(t *testing.T) {
	f, s, key, _ := repositoryFixture(t)
	key.Target = readinglanguage.English
	_, err := s.Begin(f.ctx, "synthetic-unnecessary-translation", key)
	requireError(t, err, ErrInvalid)
	var attempts int
	if err := f.pool.QueryRow(f.ctx, `SELECT count(*) FROM translation_attempts`).Scan(&attempts); err != nil || attempts != 0 {
		t.Fatal("same-language work created attempt", err)
	}
}

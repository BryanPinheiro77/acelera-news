package storygroups

import (
	"context"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	// corpusAge bounds the stories read for word statistics and primaries;
	// maxCorpus bounds the read itself. Ten days of production news were
	// about 200 stories.
	corpusAge = 7 * 24 * time.Hour
	maxCorpus = 3000
)

// Result counts one pass.
type Result struct {
	Compared, Grouped int
}

// Run groups recent published news, comparing Portuguese text: the original
// when the story is in Portuguese, otherwise its ready pt-BR translation, or
// the original when that is not ready yet. Only stories collected within
// Window of now join groups, so an old story never disappears from the feed
// later. It calls no provider.
func Run(ctx context.Context, pool *pgxpool.Pool, now time.Time) (Result, error) {
	stories, err := load(ctx, pool, now)
	if err != nil {
		return Result{}, err
	}
	links := Group(stories)
	if len(links) == 0 {
		return Result{Compared: len(stories)}, nil
	}
	batch := &pgx.Batch{}
	for _, l := range links {
		// The stage lock makes passes exclusive; the guards keep groups one
		// level deep even so.
		batch.Queue(`INSERT INTO story_duplicates (article_id, primary_id, similarity)
			SELECT $1, $2, $3 WHERE NOT EXISTS (SELECT 1 FROM story_duplicates WHERE article_id = $2)
				AND NOT EXISTS (SELECT 1 FROM story_duplicates WHERE primary_id = $1)
			ON CONFLICT (article_id) DO NOTHING`, l.Duplicate, l.Primary, l.Similarity)
	}
	if err := pool.SendBatch(ctx, batch).Close(); err != nil {
		return Result{}, err
	}
	return Result{Compared: len(stories), Grouped: len(links)}, nil
}

func load(ctx context.Context, pool *pgxpool.Pool, now time.Time) ([]Story, error) {
	rows, err := pool.Query(ctx, `SELECT a.id, a.source_id, LEAST(COALESCE(a.published_at, a.collected_at), a.collected_at),
			a.collected_at, a.original_language, a.title, a.display_summary,
			COALESCE(t.title, ''), COALESCE(t.summary, ''), COALESCE(g.primary_id, 0)
		FROM articles a
		JOIN article_discovery d ON d.article_id = a.id AND d.content_version = a.content_version
			AND d.content_hash = a.content_hash AND d.content_type = 'news'
		LEFT JOIN translation_reading_current t ON t.article_id = a.id AND t.content_version = a.content_version
			AND t.content_hash = a.content_hash AND t.original_language = a.original_language
			AND t.content_scope = 'title_summary' AND t.target_language = 'pt-BR' AND t.status = 'ready'
		LEFT JOIN story_duplicates g ON g.article_id = a.id
		WHERE a.publication_status = 'published' AND a.evidence_status = 'passed' AND a.collected_at > $1
		ORDER BY a.collected_at DESC, a.id DESC LIMIT $2`, now.Add(-corpusAge), maxCorpus)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Story, error) {
		var s Story
		var language, title, summary, translatedTitle, translatedSummary string
		err := row.Scan(&s.ID, &s.SourceID, &s.At, &s.Collected, &language, &title, &summary,
			&translatedTitle, &translatedSummary, &s.Primary)
		if !strings.HasPrefix(language, "pt") && translatedTitle != "" {
			title, summary = translatedTitle, translatedSummary
		}
		s.Text = Text{Title: Tokens(title), Summary: Tokens(summary)}
		s.Groupable = now.Sub(s.Collected) <= Window
		return s, err
	})
}

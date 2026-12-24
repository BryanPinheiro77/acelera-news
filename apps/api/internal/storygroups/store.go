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

// Result counts one pass: the stories read and the links stored.
type Result struct {
	Compared, Grouped int
}

// Run groups recent published news, comparing Portuguese text: the original
// when the story is in Portuguese, otherwise its ready pt-BR translation, or
// the original when that is not ready yet. Only stories collected within
// Window of now join groups, so an old story never disappears from the feed
// later. It calls no provider.
func Run(ctx context.Context, pool *pgxpool.Pool, now time.Time) (Result, error) {
	stories, snapshots, err := load(ctx, pool, now)
	if err != nil {
		return Result{}, err
	}
	links, err := Group(ctx, stories)
	if err != nil {
		return Result{}, err
	}
	if len(links) == 0 {
		return Result{Compared: len(stories)}, nil
	}
	grouped, err := insert(ctx, pool, links, snapshots)
	if err != nil {
		return Result{}, err
	}
	return Result{Compared: len(stories), Grouped: grouped}, nil
}

// insert stores the links and returns how many it stored.
func insert(ctx context.Context, pool *pgxpool.Pool, links []Link, snapshots map[int64]snapshot) (int, error) {
	batch := &pgx.Batch{}
	for _, l := range links {
		// The stage lock makes passes exclusive; the guards keep groups one
		// level deep even so. The link records the compared content and is
		// skipped when either story changed since it was read.
		d, p := snapshots[l.Duplicate], snapshots[l.Primary]
		batch.Queue(`INSERT INTO story_duplicates (article_id, primary_id, similarity,
				article_version, article_hash, primary_version, primary_hash)
			SELECT d.id, p.id, $3, d.content_version, d.content_hash, p.content_version, p.content_hash
			FROM articles d, articles p
			WHERE d.id = $1 AND p.id = $2 AND d.content_version = $4 AND d.content_hash = $5
				AND p.content_version = $6 AND p.content_hash = $7
				AND NOT EXISTS (SELECT 1 FROM story_duplicates WHERE article_id = $2)
				AND NOT EXISTS (SELECT 1 FROM story_duplicates WHERE primary_id = $1)
			ON CONFLICT (article_id) DO NOTHING`, l.Duplicate, l.Primary, l.Similarity,
			d.version, d.hash, p.version, p.hash)
	}
	results := pool.SendBatch(ctx, batch)
	grouped := 0
	for range links {
		tag, err := results.Exec()
		if err != nil {
			results.Close()
			return 0, err
		}
		grouped += int(tag.RowsAffected())
	}
	if err := results.Close(); err != nil {
		return 0, err
	}
	return grouped, nil
}

// snapshot is the content a story had when it was read.
type snapshot struct {
	version int32
	hash    []byte
}

func load(ctx context.Context, pool *pgxpool.Pool, now time.Time) ([]Story, map[int64]snapshot, error) {
	rows, err := pool.Query(ctx, `SELECT a.id, a.source_id, LEAST(COALESCE(a.published_at, a.collected_at), a.collected_at),
			a.collected_at, a.content_version, a.content_hash, a.original_language, a.title, a.display_summary,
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
		return nil, nil, err
	}
	snapshots := map[int64]snapshot{}
	stories, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Story, error) {
		var s Story
		var snap snapshot
		var language, title, summary, translatedTitle, translatedSummary string
		err := row.Scan(&s.ID, &s.SourceID, &s.At, &s.Collected, &snap.version, &snap.hash, &language, &title, &summary,
			&translatedTitle, &translatedSummary, &s.Primary)
		if !strings.HasPrefix(language, "pt") && translatedTitle != "" {
			title, summary = translatedTitle, translatedSummary
		}
		s.Text = Text{Title: Tokens(title), Summary: Tokens(summary), IDs: Identifiers(title, summary)}
		s.Groupable = now.Sub(s.Collected) <= Window
		snapshots[s.ID] = snap
		return s, err
	})
	return stories, snapshots, err
}

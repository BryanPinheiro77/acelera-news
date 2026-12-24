package admin

import (
	"context"
	"encoding/json"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/hostmetrics"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/opsreport"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/sources"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// MaxSubscribers bounds the listed newsletter subscribers; counts stay exact.
const MaxSubscribers = 500

// MaxWithheld bounds the listed withheld items (issue #203).
const MaxWithheld = 300

// MaxWithheldBytes bounds the encoded withheld list so that, with the other
// bounded sections, the overview stays well below the 2 MiB the admin page
// accepts. Source titles and URLs can be long and JSON escaping enlarges
// them, so a row count alone cannot guarantee that.
const MaxWithheldBytes = 512 << 10

type Overview struct {
	Newsletter   Newsletter       `json:"newsletter"`
	Articles     Articles         `json:"articles"`
	Sources      []SourceActivity `json:"sources"`
	Translations map[string]int64 `json:"stored_translations"`
	Bodies       map[string]int64 `json:"article_bodies"`
	Pipeline     opsreport.Report `json:"pipeline_24h"`
	Withheld     []WithheldItem   `json:"withheld_7d"`
	// WithheldPartial reports that more items matched than are listed.
	WithheldPartial bool `json:"withheld_7d_partial"`
	// Resources is filled by the caller; nil when it reads none.
	Resources *hostmetrics.Resources `json:"resources"`
}

// WithheldItem is a checked item kept off the site. Title and URL come from
// the source: untrusted text for display only.
type WithheldItem struct {
	ID          int64      `json:"id"`
	Source      string     `json:"source"`
	Title       string     `json:"title"`
	URL         string     `json:"url"`
	Reason      string     `json:"reason"`
	CollectedAt time.Time  `json:"collected_at"`
	CheckedAt   *time.Time `json:"checked_at"`
}

type Newsletter struct {
	Active        int64        `json:"active"`
	Pending       int64        `json:"pending"`
	Canceled      int64        `json:"canceled"`
	LastEditionAt *time.Time   `json:"last_edition_at"`
	Delivered30d  int64        `json:"deliveries_accepted_30d"`
	Rejected30d   int64        `json:"deliveries_rejected_30d"`
	Subscribers   []Subscriber `json:"subscribers"`
}

type Subscriber struct {
	Email       string     `json:"email"`
	State       string     `json:"state"`
	CreatedAt   time.Time  `json:"created_at"`
	ConfirmedAt *time.Time `json:"confirmed_at"`
}

type Articles struct {
	Collected       int64            `json:"collected"`
	Published       int64            `json:"published"`
	Published24h    map[string]int64 `json:"published_24h_by_reason"`
	Withheld24h     map[string]int64 `json:"withheld_24h_by_reason"`
	UncheckedNews   int64            `json:"unchecked_news_7d"`
	OldestUnchecked *time.Time       `json:"oldest_unchecked_news_7d"`
}

type SourceActivity struct {
	ID              string     `json:"id"`
	Name            string     `json:"name"`
	Collected7d     int64      `json:"collected_7d"`
	Published7d     int64      `json:"published_7d"`
	LastCollectedAt *time.Time `json:"last_collected_at"`
}

// ReadOverview reads two read-only snapshots, the pipeline report and then
// the rest, so their numbers can differ by moments. Subscriber emails are personal
// data: they are returned only to an authorized admin and never logged.
func ReadOverview(ctx context.Context, pool *pgxpool.Pool) (Overview, error) {
	pipeline, err := opsreport.Read(ctx, pool, 24, "")
	if err != nil {
		return Overview{}, ErrUnavailable
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	tx, err := pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return Overview{}, ErrUnavailable
	}
	defer tx.Rollback(context.WithoutCancel(ctx))
	view := Overview{Pipeline: pipeline}
	if err := readNewsletter(ctx, tx, &view.Newsletter); err != nil {
		return Overview{}, ErrUnavailable
	}
	if err := readArticles(ctx, tx, &view); err != nil {
		return Overview{}, ErrUnavailable
	}
	if err := readWithheld(ctx, tx, &view); err != nil {
		return Overview{}, ErrUnavailable
	}
	if err := tx.Commit(ctx); err != nil {
		return Overview{}, ErrUnavailable
	}
	return view, nil
}

func readNewsletter(ctx context.Context, tx pgx.Tx, n *Newsletter) error {
	err := tx.QueryRow(ctx, `SELECT
		(SELECT count(*) FILTER (WHERE state='active') FROM newsletter_subscriptions),
		(SELECT count(*) FILTER (WHERE state='pending') FROM newsletter_subscriptions),
		(SELECT count(*) FILTER (WHERE state='canceled') FROM newsletter_subscriptions),
		(SELECT max(created_at) FROM newsletter_editions),
		(SELECT count(*) FILTER (WHERE state='accepted') FROM newsletter_deliveries WHERE kind='edition' AND created_at > now() - interval '30 days'),
		(SELECT count(*) FILTER (WHERE state='rejected') FROM newsletter_deliveries WHERE kind='edition' AND created_at > now() - interval '30 days')`).
		Scan(&n.Active, &n.Pending, &n.Canceled, &n.LastEditionAt, &n.Delivered30d, &n.Rejected30d)
	if err != nil {
		return err
	}
	rows, err := tx.Query(ctx, `SELECT email, state, created_at, confirmed_at FROM newsletter_subscriptions
		WHERE state IN ('active','pending') ORDER BY created_at DESC, id LIMIT $1`, MaxSubscribers)
	if err != nil {
		return err
	}
	n.Subscribers, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (Subscriber, error) {
		var s Subscriber
		return s, row.Scan(&s.Email, &s.State, &s.CreatedAt, &s.ConfirmedAt)
	})
	return err
}

func readArticles(ctx context.Context, tx pgx.Tx, view *Overview) error {
	a := &view.Articles
	err := tx.QueryRow(ctx, `SELECT count(*), count(*) FILTER (WHERE publication_status='published') FROM articles`).
		Scan(&a.Collected, &a.Published)
	if err != nil {
		return err
	}
	// Every entry into published counts: checking applies it as
	// assessment_applied, while attribution and primary sources are audited as
	// state_changed. The reason is the publication path.
	if a.Published24h, err = counts(ctx, tx, `SELECT reason, count(*) FROM publication_events
		WHERE to_status='published' AND from_status<>'published' AND occurred_at > now() - interval '24 hours' GROUP BY reason`); err != nil {
		return err
	}
	if a.Withheld24h, err = counts(ctx, tx, `SELECT reason, count(*) FROM publication_events
		WHERE kind='assessment_applied' AND to_status='withheld' AND occurred_at > now() - interval '24 hours' GROUP BY reason`); err != nil {
		return err
	}
	// Primary-source catalogs (KEV, proceedings) and papers follow their own
	// rounds; this is the news backlog waiting for checking.
	news := sources.AdmittedIDs()
	if err := tx.QueryRow(ctx, `SELECT count(*), min(collected_at) FROM articles
		WHERE source_id = ANY($1) AND evidence_status='not_checked' AND collected_at > now() - interval '7 days'`, news).
		Scan(&a.UncheckedNews, &a.OldestUnchecked); err != nil {
		return err
	}
	if view.Translations, err = counts(ctx, tx, `SELECT target_language, count(*) FROM translations GROUP BY target_language`); err != nil {
		return err
	}
	if view.Bodies, err = counts(ctx, tx, `SELECT language, count(*) FROM article_bodies GROUP BY language`); err != nil {
		return err
	}
	rows, err := tx.Query(ctx, `SELECT source_id,
		count(*) FILTER (WHERE collected_at > now() - interval '7 days'),
		count(*) FILTER (WHERE collected_at > now() - interval '7 days' AND publication_status='published'),
		max(collected_at)
		FROM articles GROUP BY source_id ORDER BY source_id`)
	if err != nil {
		return err
	}
	view.Sources, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (SourceActivity, error) {
		var s SourceActivity
		err := row.Scan(&s.ID, &s.Collected7d, &s.Published7d, &s.LastCollectedAt)
		if source, findErr := sources.Find(s.ID); findErr == nil {
			s.Name = source.Name
		}
		return s, err
	})
	return err
}

// readWithheld lists items collected in the last 7 days that are currently
// withheld or withdrawn, most recently collected first. Items still waiting
// for a check are not listed. The list stops at MaxWithheld items or
// MaxWithheldBytes of encoded JSON, whichever comes first, and says so.
func readWithheld(ctx context.Context, tx pgx.Tx, view *Overview) error {
	rows, err := tx.Query(ctx, `SELECT a.id, a.source_id, a.title, a.original_url, a.withheld_reason, a.collected_at, vr.completed_at
		FROM articles a LEFT JOIN verification_results vr ON vr.attempt_id = a.last_verification_attempt_id
		WHERE a.publication_status IN ('withheld', 'withdrawn') AND a.withheld_reason <> 'evidence_policy_pending'
			AND a.collected_at > now() - interval '7 days'
		ORDER BY a.collected_at DESC, a.id DESC LIMIT $1`, MaxWithheld+1)
	if err != nil {
		return err
	}
	items, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (WithheldItem, error) {
		var w WithheldItem
		err := row.Scan(&w.ID, &w.Source, &w.Title, &w.URL, &w.Reason, &w.CollectedAt, &w.CheckedAt)
		if source, findErr := sources.Find(w.Source); findErr == nil {
			w.Source = source.Name
		}
		return w, err
	})
	if err != nil {
		return err
	}
	view.Withheld, view.WithheldPartial, err = boundWithheld(items)
	return err
}

// boundWithheld keeps the leading items that fit MaxWithheld and
// MaxWithheldBytes, and reports whether any were left out.
func boundWithheld(items []WithheldItem) ([]WithheldItem, bool, error) {
	size := 2 // The enclosing brackets.
	for i, item := range items {
		encoded, err := json.Marshal(item)
		if err != nil {
			return nil, false, err
		}
		size += len(encoded) + 1 // Plus a separating comma.
		if i == MaxWithheld || size > MaxWithheldBytes {
			return items[:i], true, nil
		}
	}
	return items, false, nil
}

func counts(ctx context.Context, tx pgx.Tx, query string) (map[string]int64, error) {
	rows, err := tx.Query(ctx, query)
	if err != nil {
		return nil, err
	}
	result := map[string]int64{}
	var key string
	var n int64
	_, err = pgx.ForEachRow(rows, []any{&key, &n}, func() error {
		result[key] = n
		return nil
	})
	return result, err
}

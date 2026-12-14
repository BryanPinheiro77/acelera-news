package articles

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/platform/database"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/sources"
	"github.com/jackc/pgx/v5"
)

type KEVValidators struct {
	ETag         string
	LastModified string
}

func (v KEVValidators) Validate() error {
	if v.ETag != "" {
		tag := strings.TrimPrefix(v.ETag, "W/")
		if len(v.ETag) > 512 || len(tag) < 2 || tag[0] != '"' || tag[len(tag)-1] != '"' {
			return errors.New("invalid KEV ETag")
		}
		for _, c := range tag[1 : len(tag)-1] {
			if c < 0x21 || c > 0x7e || c == '"' {
				return errors.New("invalid KEV ETag")
			}
		}
	}
	if v.LastModified != "" {
		if _, err := http.ParseTime(v.LastModified); err != nil || len(v.LastModified) > 128 {
			return errors.New("invalid KEV Last-Modified")
		}
	}
	return nil
}

type KEVState struct {
	Version    string
	Released   time.Time
	Hash       []byte
	Validators KEVValidators
	CheckedAt  time.Time
}

func (s Store) LoadKEVState(ctx context.Context) (KEVState, bool, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	return loadKEVState(ctx, s.Pool, false)
}

type kevQuerier interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}

func loadKEVState(ctx context.Context, q kevQuerier, lock bool) (KEVState, bool, error) {
	query := `SELECT catalog_version,released_at,snapshot_hash,etag,last_modified,checked_at FROM kev_catalog_state WHERE source_id='cisa-kev'`
	if lock {
		query += " FOR UPDATE"
	}
	var state KEVState
	err := q.QueryRow(ctx, query).Scan(&state.Version, &state.Released, &state.Hash, &state.Validators.ETag, &state.Validators.LastModified, &state.CheckedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return KEVState{}, false, nil
	}
	if err != nil {
		return KEVState{}, false, database.WithContextCause(ctx, errors.New("KEV state unavailable"))
	}
	return state, true, nil
}

// kevTransaction shares the existing source lock, but never performs HTTP or
// enables a source. Tests explicitly configure the otherwise unadmitted row.
func (s Store) kevTransaction(ctx context.Context, fn func(context.Context, pgx.Tx) error) error {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return database.WithContextCause(ctx, errors.New("KEV transaction unavailable"))
	}
	defer func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = tx.Rollback(cleanup)
	}()
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('collection:cisa-kev',0))`); err != nil {
		return database.WithContextCause(ctx, errors.New("KEV source lock unavailable"))
	}
	var feed, website, permission, scope string
	if err := tx.QueryRow(ctx, `SELECT feed_url,website_url,permission_url,content_scope FROM sources WHERE id='cisa-kev' FOR SHARE`).Scan(&feed, &website, &permission, &scope); err != nil || feed != sources.KEVFeedURL || website != sources.KEVWebsiteURL || permission != sources.KEVPermissionURL || scope != "metadata_and_summary" {
		return database.WithContextCause(ctx, errors.New("KEV source configuration denied"))
	}
	if err := fn(ctx, tx); err != nil {
		return database.WithContextCause(ctx, err)
	}
	if err := tx.Commit(ctx); err != nil {
		return database.WithContextCause(ctx, errors.New("KEV commit unconfirmed"))
	}
	return nil
}

// SaveKEVCatalog applies only a complete validated snapshot. The release clock
// orders snapshots; an equal-time conflicting body is refused, not last-wins.
// A commit error is ambiguous: reload state before deciding to repeat an action.
func (s Store) SaveKEVCatalog(ctx context.Context, catalog KEVCatalog, validators KEVValidators, at time.Time) (Counts, error) {
	if err := ctx.Err(); err != nil {
		return Counts{}, err
	}
	if catalog.Validate() != nil || validators.Validate() != nil || at.IsZero() {
		return Counts{}, errors.New("invalid KEV catalog transaction")
	}
	released, _ := time.Parse(time.RFC3339Nano, catalog.Released)
	if released.After(at.Add(24 * time.Hour)) {
		return Counts{}, errors.New("future KEV catalog")
	}
	hash := catalog.digest()
	present := make([]string, 0, catalog.Count)
	for _, record := range catalog.Records {
		present = append(present, record.CVEID)
	}
	var counts Counts
	err := s.kevTransaction(ctx, func(ctx context.Context, tx pgx.Tx) error {
		previous, exists, err := loadKEVState(ctx, tx, true)
		if err != nil {
			return err
		}
		if exists && (at.Before(previous.CheckedAt) || released.Before(previous.Released) || released.Equal(previous.Released) && !bytes.Equal(hash, previous.Hash)) {
			return errors.New("stale or conflicting KEV catalog")
		}
		rows, err := tx.Query(ctx, `SELECT a.id,a.source_entry_id,a.content_hash,m.metadata,m.listed,a.content_version,m.content_version,m.content_hash FROM articles a LEFT JOIN kev_advisories m ON m.article_id=a.id
		WHERE a.source_id='cisa-kev' AND (m.listed OR m.article_id IS NULL OR a.source_entry_id=ANY($1::text[])) FOR UPDATE OF a`, present)
		if err != nil {
			return errors.New("KEV candidates unavailable")
		}
		type stored struct {
			id     int64
			hash   []byte
			record KEVRecord
			listed bool
		}
		existing := make(map[string]stored)
		storedBytes := 0
		for rows.Next() {
			var value stored
			var id string
			var payload []byte
			var version, metadataVersion int
			var metadataHash []byte
			if rows.Scan(&value.id, &id, &value.hash, &payload, &value.listed, &version, &metadataVersion, &metadataHash) != nil || json.Unmarshal(payload, &value.record) != nil || value.record.Validate() != nil || value.record.CVEID != id || version != metadataVersion || !bytes.Equal(value.hash, metadataHash) || !bytes.Equal(value.hash, kevContentHash(value.record, value.listed)) {
				rows.Close()
				return errors.New("KEV metadata unavailable")
			}
			existing[id] = value
			storedBytes += len(payload)
			if len(existing) > 2*MaxKEVRecords || storedBytes > 4*MaxKEVBytes {
				rows.Close()
				return errors.New("KEV stored catalog exceeds bounds")
			}
		}
		rows.Close()
		if rows.Err() != nil {
			return errors.New("KEV candidates unavailable")
		}
		for _, record := range catalog.Records {
			old := existing[record.CVEID]
			contentHash := kevContentHash(record, true)
			if old.id != 0 && bytes.Equal(contentHash, old.hash) {
				counts.Unchanged++
			} else {
				if err := saveKEVRecord(ctx, tx, old.id, record, true, at, catalog.Version, released); err != nil {
					return err
				}
				if old.id == 0 {
					counts.Inserted++
				} else {
					counts.Updated++
				}
			}
			delete(existing, record.CVEID)
		}
		for _, old := range existing {
			if old.listed {
				if err := saveKEVRecord(ctx, tx, old.id, old.record, false, at, catalog.Version, released); err != nil {
					return err
				}
				counts.Updated++
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE articles SET last_seen_at=GREATEST(last_seen_at,$2) WHERE source_id='cisa-kev' AND source_entry_id=ANY($1::text[])`, present, at); err != nil {
			return errors.New("KEV observations unavailable")
		}
		if _, err := tx.Exec(ctx, `UPDATE kev_advisories SET last_catalog_version=$2,last_catalog_released_at=$3 WHERE cve_id=ANY($1::text[])`, present, catalog.Version, released); err != nil {
			return errors.New("KEV provenance persistence failed")
		}
		if _, err := tx.Exec(ctx, `INSERT INTO kev_catalog_state(source_id,catalog_version,released_at,snapshot_hash,etag,last_modified,checked_at) VALUES('cisa-kev',$1,$2,$3,$4,$5,$6)
		ON CONFLICT(source_id) DO UPDATE SET catalog_version=EXCLUDED.catalog_version,released_at=EXCLUDED.released_at,snapshot_hash=EXCLUDED.snapshot_hash,etag=EXCLUDED.etag,last_modified=EXCLUDED.last_modified,checked_at=GREATEST(kev_catalog_state.checked_at,EXCLUDED.checked_at)`, catalog.Version, released, hash, validators.ETag, validators.LastModified, at); err != nil {
			return errors.New("KEV state persistence failed")
		}
		_, err = tx.Exec(ctx, `INSERT INTO collection_runs(source_id,started_at,status,fetched,inserted,updated,unchanged) VALUES('cisa-kev',$1,'completed',$2,$3,$4,$5)`, at, catalog.Count, counts.Inserted, counts.Updated, counts.Unchanged)
		if err != nil {
			return errors.New("KEV run persistence failed")
		}
		return nil
	})
	if err != nil {
		return Counts{}, err
	}
	return counts, nil
}

func saveKEVRecord(ctx context.Context, tx pgx.Tx, id int64, record KEVRecord, listed bool, at time.Time, catalogVersion string, released time.Time) error {
	item := kevCandidate(record)
	hash := kevContentHash(record, listed)
	if id == 0 {
		if err := tx.QueryRow(ctx, `INSERT INTO articles(source_id,source_entry_id,original_url,title,summary,author,original_language,collected_at,last_seen_at,content_hash)
		VALUES('cisa-kev',$1,$2,$3,$4,$5,$6,$7,$7,$8) RETURNING id`, item.ExternalID, item.URL, item.Title, item.Summary, item.Author, item.Language, at, hash).Scan(&id); err != nil {
			return errors.New("KEV candidate insertion failed")
		}
	} else {
		if _, err := tx.Exec(ctx, `UPDATE articles SET title=$2,summary=$3,content_hash=$4,content_version=content_version+1 WHERE id=$1`, id, item.Title, item.Summary, hash); err != nil {
			return errors.New("KEV candidate revision failed")
		}
	}
	payload, err := json.Marshal(record)
	if err != nil {
		return errors.New("KEV metadata unavailable")
	}
	if _, err := tx.Exec(ctx, `INSERT INTO kev_advisories(article_id,cve_id,content_version,content_hash,listed,metadata,last_catalog_version,last_catalog_released_at)
	SELECT id,$2,content_version,content_hash,$3,$4::jsonb,$5,$6 FROM articles WHERE id=$1
	ON CONFLICT(article_id) DO UPDATE SET content_version=EXCLUDED.content_version,content_hash=EXCLUDED.content_hash,listed=EXCLUDED.listed,metadata=EXCLUDED.metadata`, id, record.CVEID, listed, string(payload), catalogVersion, released); err != nil {
		return errors.New("KEV metadata persistence failed")
	}
	if _, err := tx.Exec(ctx, `INSERT INTO article_discovery(article_id,content_version,content_hash,content_type,topics)
	SELECT id,content_version,content_hash,'security-advisory',ARRAY['security']::text[] FROM articles WHERE id=$1
	ON CONFLICT(article_id) DO UPDATE SET content_version=EXCLUDED.content_version,content_hash=EXCLUDED.content_hash,content_type=EXCLUDED.content_type,topics=EXCLUDED.topics`, id); err != nil {
		return errors.New("KEV classification failed")
	}
	return nil
}

// ConfirmKEVNotModified refreshes check time only against the exact committed
// snapshot and validators used for a conditional request. It never changes articles.
func (s Store) ConfirmKEVNotModified(ctx context.Context, expected KEVState, validators KEVValidators, at time.Time) error {
	if len(expected.Hash) != 32 || expected.Validators == (KEVValidators{}) || expected.Validators.Validate() != nil || validators.Validate() != nil || at.IsZero() {
		return errors.New("invalid KEV conditional confirmation")
	}
	return s.kevTransaction(ctx, func(ctx context.Context, tx pgx.Tx) error {
		current, exists, err := loadKEVState(ctx, tx, true)
		if err != nil {
			return err
		}
		if !exists || at.Before(current.CheckedAt) || current.Version != expected.Version || !current.Released.Equal(expected.Released) || !bytes.Equal(current.Hash, expected.Hash) || current.Validators != expected.Validators {
			return errors.New("stale KEV conditional response")
		}
		if _, err := tx.Exec(ctx, `UPDATE kev_catalog_state SET etag=$1,last_modified=$2,checked_at=GREATEST(checked_at,$3) WHERE source_id='cisa-kev'`, validators.ETag, validators.LastModified, at); err != nil {
			return errors.New("KEV conditional persistence failed")
		}
		return nil
	})
}

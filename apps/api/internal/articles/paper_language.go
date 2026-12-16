package articles

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/paperlanguage"
	"github.com/jackc/pgx/v5"
)

// PaperLanguageRepair identifies an exact corrected snapshot. The caller owns
// publication and translation enqueue in the same transaction.
type PaperLanguageRepair struct {
	Language string `json:"language"`
	Version  int    `json:"version"`
	Hash     []byte `json:"-"`
	Changed  bool   `json:"changed"`
}

// RepairPaperLanguageInTransaction only enriches an und primary-source paper
// that is still published, unmodified and bound to its complete stored metadata.
// It never fetches text, changes a known language or restores a withdrawal.
// Apply invalidates the old snapshot through the normal database trigger; the
// caller must republish/enqueue before committing, or roll back everything.
func RepairPaperLanguageInTransaction(ctx context.Context, tx pgx.Tx, id int64, apply bool) (PaperLanguageRepair, error) {
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('collection:arxiv',0))`); err != nil {
		return PaperLanguageRepair{}, errors.New("paper language lock unavailable")
	}
	var item Candidate
	var payload, hash []byte
	var version int
	err := tx.QueryRow(ctx, `SELECT a.source_entry_id,a.original_url,a.title,a.summary,a.author,a.original_language,
		a.published_at,a.source_updated_at,a.content_version,a.content_hash,m.metadata
		FROM articles a JOIN paper_metadata m ON m.article_id=a.id AND m.content_version=a.content_version AND m.content_hash=a.content_hash
		JOIN article_discovery d ON d.article_id=a.id AND d.content_version=a.content_version AND d.content_hash=a.content_hash AND d.content_type='paper'
		JOIN sources s ON s.id=a.source_id
		WHERE a.id=$1 AND a.source_id='arxiv' AND a.original_language='und'
		AND a.publication_status='published' AND a.evidence_status='passed' AND a.withheld_reason='primary_source'
		AND a.display_summary=a.summary AND s.content_scope='metadata_and_summary'
		FOR UPDATE OF a,m,d`, id).Scan(&item.ExternalID, &item.URL, &item.Title, &item.Summary, &item.Author, &item.Language,
		&item.Published, &item.Updated, &version, &hash, &payload)
	if errors.Is(err, pgx.ErrNoRows) {
		return PaperLanguageRepair{}, nil
	}
	if err != nil {
		return PaperLanguageRepair{}, errors.New("paper language input unavailable")
	}
	var metadata ResearchMetadata
	if json.Unmarshal(payload, &metadata) != nil || ValidateResearch(metadata) != nil || item.ExternalID != metadata.ID || item.URL != "https://arxiv.org/abs/"+metadata.ID {
		return PaperLanguageRepair{}, errors.New("invalid paper language input")
	}
	item.Research = &metadata
	body, err := candidateHashBody(item)
	if err != nil {
		return PaperLanguageRepair{}, err
	}
	oldHash := sha256.Sum256(body)
	if !bytes.Equal(oldHash[:], hash) {
		return PaperLanguageRepair{}, errors.New("paper language snapshot mismatch")
	}
	language := paperlanguage.Detect(item.Title + " " + metadata.Abstract)
	result := PaperLanguageRepair{Language: language, Version: version, Hash: hash}
	if language == "und" || !apply {
		return result, nil
	}
	item.Language = language
	body, err = candidateHashBody(item)
	if err != nil {
		return PaperLanguageRepair{}, err
	}
	newHash := sha256.Sum256(body)
	err = tx.QueryRow(ctx, `UPDATE articles SET original_language=$2,content_hash=$3,content_version=content_version+1,
		language_evidence='arxiv_function_words_v1' WHERE id=$1 RETURNING content_version`, id, language, newHash[:]).Scan(&result.Version)
	if err != nil {
		return PaperLanguageRepair{}, errors.New("paper language correction unavailable")
	}
	if _, err = tx.Exec(ctx, `UPDATE paper_metadata SET content_version=$2,content_hash=$3 WHERE article_id=$1`, id, result.Version, newHash[:]); err != nil {
		return PaperLanguageRepair{}, errors.New("paper metadata correction unavailable")
	}
	if _, err = tx.Exec(ctx, `UPDATE article_discovery SET content_version=$2,content_hash=$3 WHERE article_id=$1`, id, result.Version, newHash[:]); err != nil {
		return PaperLanguageRepair{}, errors.New("paper discovery correction unavailable")
	}
	result.Hash = newHash[:]
	result.Changed = true
	return result, nil
}

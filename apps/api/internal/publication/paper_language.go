package publication

import (
	"context"
	"fmt"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/articles"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/platform/database"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/readinglanguage"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/sources"
	"github.com/jackc/pgx/v5"
)

// RepairPaperLanguage applies only a detected-language correction to an already
// published primary-source paper. Correction, snapshot bindings, publication
// events and translation intents commit together; no provider is called.
// Dry runs return the inferred language without changing any row.
func (s *Store) RepairPaperLanguage(ctx context.Context, id int64, apply bool) (articles.PaperLanguageRepair, error) {
	if err := s.gate(); err != nil {
		return articles.PaperLanguageRepair{}, err
	}
	if id < 1 {
		return articles.PaperLanguageRepair{}, ErrInvalid
	}
	if !sources.ReadingPermissions(sources.ArxivSourceID, "metadata_and_summary", readinglanguage.TitleSummary).Translate {
		return articles.PaperLanguageRepair{}, ErrDisabled
	}
	var result articles.PaperLanguageRepair
	err := s.transaction(ctx, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		result, err = articles.RepairPaperLanguageInTransaction(ctx, tx, id, apply)
		if err != nil || !result.Changed {
			return database.WithContextCause(ctx, err)
		}
		_, err = s.publishPrimary(ctx, tx, id, result.Version, result.Hash, fmt.Sprintf("paper-language:%d-v%d", id, result.Version))
		return database.WithContextCause(ctx, err)
	})
	if err != nil {
		return articles.PaperLanguageRepair{}, err
	}
	return result, nil
}

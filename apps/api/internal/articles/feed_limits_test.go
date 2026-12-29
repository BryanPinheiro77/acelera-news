package articles_test

import (
	"testing"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/articles"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/translation"
)

// The feed must accept every summary the translation contract can store.
func TestFeedAcceptsEveryStoredTranslationLength(t *testing.T) {
	if articles.MaxTranslatedSummaryRunes != translation.MaxTranslatedSummaryRunes {
		t.Fatalf("feed limit %d, translation limit %d", articles.MaxTranslatedSummaryRunes, translation.MaxTranslatedSummaryRunes)
	}
}

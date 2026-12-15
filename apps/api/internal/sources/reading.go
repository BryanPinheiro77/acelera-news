package sources

import "github.com/BryanPinheiro77/acelera-news/apps/api/internal/readinglanguage"

// ReadingPermissions rechecks the current code admission and stored scope on
// every read. Admitted sources allow linked titles and summaries, never full
// mirrors. ADR 0044: their title and summary may also be shown machine-
// translated, labelled as such, beside a link to the original.
func ReadingPermissions(sourceID, storedScope string, scope readinglanguage.Scope) readinglanguage.Permissions {
	if _, err := Find(sourceID); err != nil || storedScope != "metadata_and_summary" {
		return readinglanguage.Permissions{}
	}
	return readinglanguage.Permissions{ReadOriginal: scope == readinglanguage.TitleOnly || scope == readinglanguage.TitleSummary,
		Translate: scope == readinglanguage.TitleSummary}
}

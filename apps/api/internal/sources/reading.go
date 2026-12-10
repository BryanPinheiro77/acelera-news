package sources

import "github.com/BryanPinheiro77/acelera-news/apps/api/internal/readinglanguage"

// ReadingPermissions rechecks the current code admission and stored scope on
// every read. InfoQ permits linked summaries, not full mirrors or translations.
func ReadingPermissions(sourceID, storedScope string, scope readinglanguage.Scope) readinglanguage.Permissions {
	if _, err := Find(sourceID); err != nil || storedScope != "metadata_and_summary" {
		return readinglanguage.Permissions{}
	}
	return readinglanguage.Permissions{ReadOriginal: scope == readinglanguage.TitleOnly || scope == readinglanguage.TitleSummary}
}

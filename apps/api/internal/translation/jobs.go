package translation

import (
	"math"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/readinglanguage"
	"golang.org/x/text/language"
)

// JobCandidate must come from trusted backend publication state and fresh source
// admission. Planning neither authenticates this metadata nor persists work.
type JobCandidate struct {
	Snapshot          readinglanguage.Snapshot
	PublicationStatus string
	EvidenceStatus    string
	Permissions       readinglanguage.Permissions
}

// PlanJobs selects the accepted initial locales, excluding the original language
// family. Returned keys are intents, not attempts or authorization to dispatch.
// A future enqueue transaction must reload publication/version/rights itself.
func PlanJobs(candidate JobCandidate) ([]readinglanguage.TranslationKey, error) {
	snapshot := candidate.Snapshot
	if snapshot.Scope != readinglanguage.TitleSummary || snapshot.ContentVersion > math.MaxInt32 ||
		!text(snapshot.OriginalLanguage, 64, true) {
		return nil, ErrInput
	}
	original, err := language.Parse(snapshot.OriginalLanguage)
	if err != nil {
		return nil, ErrInput
	}
	base, _, _ := original.Raw()
	if base.String() == "und" {
		return nil, ErrInput // Unknown language must not become an inferred default.
	}
	var keys []readinglanguage.TranslationKey
	for _, target := range []readinglanguage.Locale{readinglanguage.Portuguese, readinglanguage.English, readinglanguage.Spanish} {
		key, err := readinglanguage.NewTranslationKey(snapshot, target)
		if err != nil {
			return nil, ErrInput
		}
		plan, err := readinglanguage.Resolve(snapshot, readinglanguage.NewPreferences(string(target)), candidate.Permissions, nil)
		if err != nil {
			return nil, ErrInput
		}
		if candidate.PublicationStatus == "published" && candidate.EvidenceStatus == "passed" &&
			plan.Reason == readinglanguage.TranslationMissing {
			keys = append(keys, key)
		}
	}
	return keys, nil
}

package translation

import (
	"math"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/readinglanguage"
	"golang.org/x/text/language"
)

// PlanJobs selects the accepted initial locales, excluding the original language
// family. Returned keys are intents, not attempts or authorization to dispatch.
// Admission belongs to the repository, which must reload publication/version and
// source rights in its enqueue transaction before calling this pure selector.
func PlanJobs(snapshot readinglanguage.Snapshot) ([]readinglanguage.TranslationKey, error) {
	if (snapshot.Scope != readinglanguage.TitleSummary && snapshot.Scope != readinglanguage.ResearchAbstract) || snapshot.ContentVersion > math.MaxInt32 ||
		!text(snapshot.OriginalLanguage, 64, true) {
		return nil, ErrInput
	}
	original, err := language.Parse(snapshot.OriginalLanguage)
	if err != nil {
		return nil, ErrInput
	}
	base, _, _ := original.Raw()
	switch base.String() {
	case "und", "mis", "mul", "zxx":
		return nil, ErrInput // No single identified source language to translate.
	}
	var keys []readinglanguage.TranslationKey
	for _, target := range []readinglanguage.Locale{readinglanguage.Portuguese, readinglanguage.English, readinglanguage.Spanish} {
		key, err := readinglanguage.NewTranslationKey(snapshot, target)
		if err != nil {
			return nil, ErrInput
		}
		// Resolve supplies the existing language-family rule only. These flags do
		// not establish actual source rights; this function has no admission input.
		plan, err := readinglanguage.Resolve(snapshot, readinglanguage.NewPreferences(string(target)), readinglanguage.Permissions{ReadOriginal: true, ReadAbstract: true, Translate: true, TranslateAbstract: true}, nil)
		if err != nil {
			return nil, ErrInput
		}
		if plan.Reason == readinglanguage.TranslationMissing {
			keys = append(keys, key)
		}
	}
	return keys, nil
}

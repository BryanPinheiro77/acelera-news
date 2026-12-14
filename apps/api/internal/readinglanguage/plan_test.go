package readinglanguage_test

import (
	"fmt"
	"testing"

	rl "github.com/BryanPinheiro77/acelera-news/apps/api/internal/readinglanguage"
)

// Synthetic identity only: no publisher data, body, provider or database.
func snapshot() rl.Snapshot {
	return rl.Snapshot{ArticleID: 7, ContentVersion: 1, ContentHash: [32]byte{1}, OriginalLanguage: "en", Scope: rl.TitleSummary}
}

var admitted = rl.Permissions{ReadOriginal: true, Translate: true}

func resolve(t *testing.T, s rl.Snapshot, p rl.Preferences, rights rl.Permissions, tr *rl.Translation) rl.Plan {
	t.Helper()
	plan, err := rl.Resolve(s, p, rights, tr)
	if err != nil {
		t.Fatal(err)
	}
	return plan
}

func descriptor(t *testing.T, s rl.Snapshot, target rl.Locale, status rl.TranslationStatus) *rl.Translation {
	t.Helper()
	key, err := rl.NewTranslationKey(s, target)
	if err != nil {
		t.Fatal(err)
	}
	return &rl.Translation{Key: key, Status: status, Kind: rl.Machine}
}

func target(t *testing.T, prefs rl.Preferences, id int64) rl.Plan {
	t.Helper()
	s := snapshot()
	s.ArticleID = id
	return resolve(t, s, prefs, admitted, nil)
}

func TestPreferenceCombinationsAndTabIsolation(t *testing.T) {
	locales := []rl.Locale{rl.Portuguese, rl.English, rl.Spanish}
	for _, platform := range locales {
		for _, override := range locales {
			t.Run(fmt.Sprintf("%s/%s", platform, override), func(t *testing.T) {
				base := rl.NewPreferences(string(platform))
				changed, err := base.WithArticle(7, string(override))
				if err != nil {
					t.Fatal(err)
				}
				if got := target(t, changed, 7); got.TargetLanguage != string(override) || got.PreferenceOrigin != rl.ArticleOverride {
					t.Fatalf("article override: %+v", got)
				}
				if changed.Platform() != platform || target(t, changed, 8).TargetLanguage != string(platform) || target(t, base, 7).TargetLanguage != string(platform) {
					t.Fatal("override changed platform, another publication, or original value")
				}
				removed, err := changed.WithArticle(7, "")
				if err != nil || target(t, removed, 7).PreferenceOrigin != rl.PlatformDefault {
					t.Fatal("clearing exception did not restore platform default")
				}
				same, err := changed.WithPlatform(string(platform))
				if err != nil || target(t, same, 7).PreferenceOrigin != rl.ArticleOverride {
					t.Fatal("reselecting same platform cleared the exception")
				}
				for _, next := range locales {
					if next == platform {
						continue
					}
					reset, err := changed.WithPlatform(string(next))
					if err != nil {
						t.Fatal(err)
					}
					if got := target(t, reset, 7); got.TargetLanguage != string(next) || got.PreferenceOrigin != rl.PlatformDefault {
						t.Fatalf("new platform retained old exception: %+v", got)
					}
				}
				if target(t, rl.NewPreferences(string(platform)), 7).PreferenceOrigin != rl.PlatformDefault {
					t.Fatal("new tab inherited an override")
				}
			})
		}
	}
}

func TestFallbackAndInvalidOverrides(t *testing.T) {
	for _, raw := range []string{"", "fr", "EN", "es,en;q=0.9", "original"} {
		if rl.NewPreferences(raw).Platform() != rl.Portuguese {
			t.Fatalf("invalid platform %q did not fall back", raw)
		}
		if _, err := rl.NewPreferences("en").WithPlatform(raw); err == nil {
			t.Fatalf("explicit invalid platform change %q was accepted", raw)
		}
	}
	var zero rl.Preferences
	if target(t, zero, 7).TargetLanguage != string(rl.Portuguese) {
		t.Fatal("zero value has no safe default")
	}
	for _, item := range []struct {
		id    int64
		value string
	}{{0, "en"}, {-1, "es"}, {7, "fr"}, {7, "EN"}, {7, " en"}} {
		if _, err := zero.WithArticle(item.id, item.value); err == nil {
			t.Fatalf("accepted invalid override: %+v", item)
		}
	}
}

func TestOriginalChoiceAndLanguageFamilies(t *testing.T) {
	for _, example := range []struct {
		source string
		target rl.Locale
	}{{"en-US", rl.English}, {"pt-PT", rl.Portuguese}, {"es-AR", rl.Spanish}} {
		s := snapshot()
		s.OriginalLanguage = example.source
		got := resolve(t, s, rl.NewPreferences(string(example.target)), rl.Permissions{ReadOriginal: true}, nil)
		if got.Status != rl.Original || got.DisplayLanguage != example.source || got.Reason != rl.SameLanguage || got.TranslationLabelRequired {
			t.Fatalf("same-family original mislabeled as translation: %+v", got)
		}
	}
	s := snapshot()
	s.OriginalLanguage = "fr"
	prefs, err := rl.NewPreferences("es").WithArticle(7, rl.OriginalChoice)
	if err != nil {
		t.Fatal(err)
	}
	got := resolve(t, s, prefs, admitted, nil)
	if got.Status != rl.Original || got.DisplayLanguage != "fr" || got.PreferenceOrigin != rl.ArticleOverride || prefs.Platform() != rl.Spanish {
		t.Fatalf("explicit original outside interface locales failed: %+v", got)
	}
	for _, unknown := range []string{"", "und", "und-Latn"} {
		s.OriginalLanguage = unknown
		got := resolve(t, s, rl.NewPreferences("en"), admitted, nil)
		if got.Status != rl.Unavailable || got.DisplayLanguage != "" {
			t.Fatalf("unknown original inferred as English: %+v", got)
		}
	}
}

func TestTranslationStatesNeverSilentlySubstituteOriginal(t *testing.T) {
	s, prefs := snapshot(), rl.NewPreferences("pt-BR")
	missing := resolve(t, s, prefs, admitted, nil)
	if missing.Status != rl.Unavailable || missing.Reason != rl.TranslationMissing || !missing.OriginalAvailable || missing.DisplayLanguage != "" {
		t.Fatalf("missing translation pretends to be ready/pending/original: %+v", missing)
	}
	for _, example := range []struct {
		input  rl.TranslationStatus
		output rl.ReadingStatus
	}{{rl.TranslationQueued, rl.Queued}, {rl.TranslationPending, rl.Pending}, {rl.TranslationUnavailable, rl.Unavailable}, {rl.TranslationFailed, rl.Failed}} {
		got := resolve(t, s, prefs, admitted, descriptor(t, s, rl.Portuguese, example.input))
		if got.Status != example.output || got.DisplayLanguage != "" || !got.OriginalAvailable || got.TranslationLabelRequired {
			t.Fatalf("non-ready translation exposed display content: %+v", got)
		}
	}
	for _, kind := range []rl.TranslationKind{rl.Machine, rl.Human} {
		tr := descriptor(t, s, rl.Portuguese, rl.TranslationReady)
		tr.Kind = kind
		got := resolve(t, s, prefs, admitted, tr)
		if got.Status != rl.Translated || got.DisplayLanguage != "pt-BR" || !got.TranslationLabelRequired || got.TranslationKind != kind {
			t.Fatalf("ready translation missing target/provenance/label: %+v", got)
		}
	}
}

func TestEveryTranslationBindingDimensionMustMatch(t *testing.T) {
	s, prefs := snapshot(), rl.NewPreferences("pt-BR")
	mutations := map[string]func(*rl.TranslationKey){
		"publication":       func(k *rl.TranslationKey) { k.ArticleID++ },
		"version":           func(k *rl.TranslationKey) { k.ContentVersion++ },
		"content":           func(k *rl.TranslationKey) { k.ContentHash[0]++ },
		"scope":             func(k *rl.TranslationKey) { k.Scope = rl.FullText },
		"original language": func(k *rl.TranslationKey) { k.OriginalLanguage = "en-US" },
		"target":            func(k *rl.TranslationKey) { k.Target = rl.Spanish },
	}
	for name, mutate := range mutations {
		t.Run(name, func(t *testing.T) {
			for _, status := range []rl.TranslationStatus{rl.TranslationReady, rl.TranslationPending, rl.TranslationFailed} {
				tr := descriptor(t, s, rl.Portuguese, status)
				mutate(&tr.Key)
				got := resolve(t, s, prefs, admitted, tr)
				if got.Status != rl.Unavailable || got.Reason != rl.TranslationMismatch || got.DisplayLanguage != "" {
					t.Fatalf("mismatched descriptor was reused: %+v", got)
				}
			}
		})
	}
}

func TestFreshPermissionsOverrideCachedReadiness(t *testing.T) {
	s, prefs := snapshot(), rl.NewPreferences("pt-BR")
	for _, scope := range []rl.Scope{rl.TitleOnly, rl.TitleSummary, rl.FullText} {
		s.Scope = scope
		tr := descriptor(t, s, rl.Portuguese, rl.TranslationReady)
		got := resolve(t, s, prefs, rl.Permissions{}, tr)
		if got.OriginalAvailable || got.Status != rl.Unavailable || got.Reason != rl.OriginalNotAdmitted || got.DisplayLanguage != "" {
			t.Fatalf("unadmitted scope became readable: %+v", got)
		}
		got = resolve(t, s, prefs, rl.Permissions{ReadOriginal: true}, tr)
		if !got.OriginalAvailable || got.Reason != rl.TranslationNotAdmitted || got.DisplayLanguage != "" {
			t.Fatalf("cached translation bypassed revocation: %+v", got)
		}
	}
	for _, choice := range []string{"en", rl.OriginalChoice} {
		originalPreference, err := prefs.WithArticle(7, choice)
		if err != nil {
			t.Fatal(err)
		}
		got := resolve(t, snapshot(), originalPreference, rl.Permissions{}, nil)
		if got.Status != rl.Unavailable || got.Reason != rl.OriginalNotAdmitted || got.OriginalAvailable {
			t.Fatalf("original choice bypassed admission: %+v", got)
		}
	}
}

func TestMalformedSnapshotsTargetsAndDescriptorsFailClosed(t *testing.T) {
	for _, mutate := range []func(*rl.Snapshot){
		func(s *rl.Snapshot) { s.ArticleID = 0 }, func(s *rl.Snapshot) { s.ContentVersion = 0 },
		func(s *rl.Snapshot) { s.ContentHash = [32]byte{} }, func(s *rl.Snapshot) { s.Scope = "unknown" },
		func(s *rl.Snapshot) { s.OriginalLanguage = "%%%" },
	} {
		s := snapshot()
		mutate(&s)
		if _, err := rl.Resolve(s, rl.NewPreferences("en"), admitted, nil); err == nil {
			t.Fatal("accepted malformed snapshot")
		}
		if _, err := rl.NewTranslationKey(s, rl.English); err == nil {
			t.Fatal("key accepted malformed snapshot")
		}
	}
	s := snapshot()
	if _, err := rl.NewTranslationKey(s, rl.Locale("fr")); err == nil {
		t.Fatal("accepted unsupported target")
	}
	tr := descriptor(t, s, rl.Portuguese, rl.TranslationReady)
	tr.Kind = ""
	if _, err := rl.Resolve(s, rl.NewPreferences("pt-BR"), admitted, tr); err == nil {
		t.Fatal("ready translation has no provenance kind")
	}
	tr.Status = "not-a-state"
	if _, err := rl.Resolve(s, rl.NewPreferences("pt-BR"), admitted, tr); err == nil {
		t.Fatal("accepted invalid descriptor status")
	}
}

func TestAbstractRequiresOwnPermissionsAndKnownLanguage(t *testing.T) {
	snapshot := rl.Snapshot{ArticleID: 1, ContentVersion: 1, ContentHash: [32]byte{1}, OriginalLanguage: "en", Scope: rl.ResearchAbstract}
	preferences := rl.NewPreferences("pt-BR")
	permissions := rl.Permissions{ReadOriginal: true, ReadAbstract: true, Translate: true}
	plan, err := rl.Resolve(snapshot, preferences, permissions, nil)
	if err != nil || plan.Reason != rl.TranslationNotAdmitted || !plan.OriginalAvailable {
		t.Fatal(plan, err)
	}
	permissions.TranslateAbstract = true
	plan, err = rl.Resolve(snapshot, preferences, permissions, nil)
	if err != nil || plan.Reason != rl.TranslationMissing {
		t.Fatal(plan, err)
	}
	snapshot.OriginalLanguage = "und"
	plan, err = rl.Resolve(snapshot, preferences, permissions, nil)
	if err != nil || plan.Reason != rl.TranslationNotAdmitted {
		t.Fatal(plan, err)
	}
}

package translation

import (
	"crypto/sha256"
	"errors"
	"math"
	"reflect"
	"testing"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/readinglanguage"
)

func jobSnapshot() readinglanguage.Snapshot {
	return readinglanguage.Snapshot{ArticleID: 42, ContentVersion: 1, ContentHash: sha256.Sum256([]byte("synthetic job source")), OriginalLanguage: "en", Scope: readinglanguage.TitleSummary}
}

func TestPlanJobsTargetsAndVersionIdentity(t *testing.T) {
	for _, tc := range []struct {
		original string
		want     []readinglanguage.Locale
	}{
		{"pt-BR", []readinglanguage.Locale{readinglanguage.English, readinglanguage.Spanish}},
		{"pt-PT", []readinglanguage.Locale{readinglanguage.English, readinglanguage.Spanish}},
		{"en-US", []readinglanguage.Locale{readinglanguage.Portuguese, readinglanguage.Spanish}},
		{"es-AR", []readinglanguage.Locale{readinglanguage.Portuguese, readinglanguage.English}},
		{"fr", []readinglanguage.Locale{readinglanguage.Portuguese, readinglanguage.English, readinglanguage.Spanish}},
	} {
		t.Run(tc.original, func(t *testing.T) {
			snapshot := jobSnapshot()
			snapshot.OriginalLanguage = tc.original
			keys, err := PlanJobs(snapshot)
			if err != nil || len(keys) != len(tc.want) {
				t.Fatalf("keys=%v error=%v", keys, err)
			}
			for i, key := range keys {
				if key.Snapshot != snapshot || key.Target != tc.want[i] {
					t.Fatalf("lost snapshot or wrong target: %+v", key)
				}
			}
			again, err := PlanJobs(snapshot)
			if err != nil || !reflect.DeepEqual(keys, again) {
				t.Fatal("repeated planning changed work identity", err)
			}
			snapshot.ContentVersion++
			snapshot.ContentHash = sha256.Sum256([]byte("synthetic corrected source"))
			corrected, err := PlanJobs(snapshot)
			if err != nil || corrected[0] == keys[0] || corrected[0].Snapshot != snapshot {
				t.Fatal("corrected source reused old work identity", err)
			}
			keys[0].Target = "invalid"
			if again[0].Target != tc.want[0] {
				t.Fatal("separate plans share mutable keys")
			}
		})
	}
}

func TestPlanJobsRejectsInvalidSnapshots(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*readinglanguage.Snapshot)
	}{
		{"article", func(s *readinglanguage.Snapshot) { s.ArticleID = 0 }},
		{"version", func(s *readinglanguage.Snapshot) { s.ContentVersion = 0 }},
		{"sql version overflow", func(s *readinglanguage.Snapshot) { s.ContentVersion = math.MaxInt32 + 1 }},
		{"hash", func(s *readinglanguage.Snapshot) { s.ContentHash = [32]byte{} }},
		{"missing language", func(s *readinglanguage.Snapshot) { s.OriginalLanguage = "" }},
		{"unknown language", func(s *readinglanguage.Snapshot) { s.OriginalLanguage = "und" }},
		{"unknown with region", func(s *readinglanguage.Snapshot) { s.OriginalLanguage = "und-US" }},
		{"uncoded language", func(s *readinglanguage.Snapshot) { s.OriginalLanguage = "mis" }},
		{"multiple languages", func(s *readinglanguage.Snapshot) { s.OriginalLanguage = "mul" }},
		{"no linguistic content", func(s *readinglanguage.Snapshot) { s.OriginalLanguage = "zxx" }},
		{"invalid language", func(s *readinglanguage.Snapshot) { s.OriginalLanguage = "not a language" }},
		{"unadmitted full text", func(s *readinglanguage.Snapshot) { s.Scope = readinglanguage.FullText }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			snapshot := jobSnapshot()
			tc.change(&snapshot)
			keys, err := PlanJobs(snapshot)
			if !errors.Is(err, ErrInput) || len(keys) != 0 {
				t.Fatalf("invalid identity planned work: %v / %v", keys, err)
			}
		})
	}
}

package translation

import (
	"crypto/sha256"
	"errors"
	"math"
	"reflect"
	"testing"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/readinglanguage"
)

func jobCandidate() JobCandidate {
	return JobCandidate{
		Snapshot: readinglanguage.Snapshot{ArticleID: 42, ContentVersion: 1,
			ContentHash: sha256.Sum256([]byte("synthetic job source")), OriginalLanguage: "en", Scope: readinglanguage.TitleSummary},
		PublicationStatus: "published", EvidenceStatus: "passed",
		Permissions: readinglanguage.Permissions{ReadOriginal: true, Translate: true},
	}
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
			candidate := jobCandidate()
			candidate.Snapshot.OriginalLanguage = tc.original
			keys, err := PlanJobs(candidate)
			if err != nil || len(keys) != len(tc.want) {
				t.Fatalf("keys=%v error=%v", keys, err)
			}
			for i, key := range keys {
				if key.Snapshot != candidate.Snapshot || key.Target != tc.want[i] {
					t.Fatalf("lost snapshot or wrong target: %+v", key)
				}
			}
			again, err := PlanJobs(candidate)
			if err != nil || !reflect.DeepEqual(keys, again) {
				t.Fatal("repeated planning changed work identity", err)
			}
			candidate.Snapshot.ContentVersion++
			candidate.Snapshot.ContentHash = sha256.Sum256([]byte("synthetic corrected source"))
			corrected, err := PlanJobs(candidate)
			if err != nil || corrected[0] == keys[0] || corrected[0].Snapshot != candidate.Snapshot {
				t.Fatal("corrected source reused old work identity", err)
			}
			keys[0].Target = "invalid"
			if again[0].Target != tc.want[0] {
				t.Fatal("separate plans share mutable keys")
			}
		})
	}
}

func TestPlanJobsWithholdsUnadmittedWork(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*JobCandidate)
	}{
		{"withheld", func(c *JobCandidate) { c.PublicationStatus = "withheld" }},
		{"withdrawn", func(c *JobCandidate) { c.PublicationStatus = "withdrawn" }},
		{"unknown visibility", func(c *JobCandidate) { c.PublicationStatus = "" }},
		{"failed evidence", func(c *JobCandidate) { c.EvidenceStatus = "failed" }},
		{"unknown evidence", func(c *JobCandidate) { c.EvidenceStatus = "" }},
		{"no reading rights", func(c *JobCandidate) { c.Permissions.ReadOriginal = false }},
		{"no translation rights", func(c *JobCandidate) { c.Permissions.Translate = false }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			candidate := jobCandidate()
			tc.change(&candidate)
			keys, err := PlanJobs(candidate)
			if err != nil || len(keys) != 0 {
				t.Fatalf("ineligible source planned work: %v / %v", keys, err)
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
		{"invalid language", func(s *readinglanguage.Snapshot) { s.OriginalLanguage = "not a language" }},
		{"unadmitted full text", func(s *readinglanguage.Snapshot) { s.Scope = readinglanguage.FullText }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			candidate := jobCandidate()
			tc.change(&candidate.Snapshot)
			keys, err := PlanJobs(candidate)
			if !errors.Is(err, ErrInput) || len(keys) != 0 {
				t.Fatalf("invalid identity planned work: %v / %v", keys, err)
			}
		})
	}
}

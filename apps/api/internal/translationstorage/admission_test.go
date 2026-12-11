package translationstorage

import (
	"testing"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/readinglanguage"
)

func TestStoreAdmissionForJobEnqueue(t *testing.T) {
	for _, tc := range []struct {
		name, status, evidence string
		read, translate, want  bool
	}{
		{"admitted", "published", "passed", true, true, true},
		{"withheld", "withheld", "passed", true, true, false},
		{"withdrawn", "withdrawn", "passed", true, true, false},
		{"unknown visibility", "", "passed", true, true, false},
		{"failed evidence", "published", "failed", true, true, false},
		{"unknown evidence", "published", "", true, true, false},
		{"no reading rights", "published", "passed", false, true, false},
		{"no translation rights", "published", "passed", true, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := New(nil)
			store.admit = func(source, storedScope string, scope readinglanguage.Scope) readinglanguage.Permissions {
				if source != "synthetic" || storedScope != "metadata_and_summary" || scope != readinglanguage.TitleSummary {
					t.Fatal("source admission received wrong identity/scope")
				}
				return readinglanguage.Permissions{ReadOriginal: tc.read, Translate: tc.translate}
			}
			article := currentArticle{key: keyFixture().Snapshot, source: "synthetic", scope: "metadata_and_summary", status: tc.status, evidence: tc.evidence}
			if store.admitted(article) != tc.want {
				t.Fatal("repository admission accepted ineligible work or rejected eligible work")
			}
		})
	}
}

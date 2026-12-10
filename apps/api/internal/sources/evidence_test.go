package sources

import "testing"

func TestOfficialEvidenceLocations(t *testing.T) {
	for _, tc := range []struct{ project, url, kind string }{
		{"go", "https://go.dev/doc/devel/release", "release_history"},
		{"go", "https://GO.DEV/doc/go1.26#runtime", "release_notes"},
		{"postgresql", "https://www.postgresql.org/docs/release/", "release_index"},
		{"postgresql", "https://www.postgresql.org/docs/release/18.0/", "release_notes"},
		{"postgresql", "https://www.postgresql.org/docs/release/9.6.24/", "release_notes"},
		{"kubernetes", "https://kubernetes.io/releases/notes/", "release_index"},
		{"kubernetes", "https://kubernetes.io/docs/reference/using-api/feature-gates/", "feature_reference"},
		{"kubernetes", "https://github.com/kubernetes/kubernetes/blob/master/CHANGELOG/CHANGELOG-1.37.md", "release_notes"},
	} {
		t.Run(tc.url, func(t *testing.T) {
			target, err := EvidenceFor(tc.project, tc.url)
			if err != nil || target.Project != tc.project || target.DocumentType != tc.kind || target.RegistryVersion != EvidenceRegistryVersion {
				t.Fatalf("got %+v %v", target, err)
			}
			if _, err := EvidenceFor("unrelated-project", tc.url); err == nil {
				t.Fatal("project mismatch accepted")
			}
		})
	}
}

func TestEvidenceRejectsHostAndPathBypasses(t *testing.T) {
	for _, raw := range []string{
		"http://go.dev/doc/go1.26", "https://go.dev.attacker.invalid/doc/go1.26",
		"https://user@go.dev/doc/go1.26", "https://go.dev:443/doc/go1.26",
		"https://go.dev./doc/go1.26", "https://go.dev/blog/arbitrary", "https://go.dev/doc/go1.26/extra",
		"https://go.dev/doc/go1.26?redirect=https://attacker.invalid", "https://go.dev/doc/go1.26?",
		"https://go.dev/doc/../doc/go1.26", "https://go.dev//doc/go1.26", "https://go.dev/doc/%67o1.26",
		"https://127.0.0.1/doc/go1.26", "https://localhost/doc/go1.26",
		"https://github.com/attacker/kubernetes/blob/master/CHANGELOG/CHANGELOG-1.37.md",
		"https://github.com/kubernetes/kubernetes/issues/1",
		"https://github.com/kubernetes/kubernetes/blob/attacker/CHANGELOG/CHANGELOG-1.37.md",
		"https://www.postgresql.org/docs/release/18.0/../../arbitrary/",
		"https://v1-36.docs.kubernetes.io/releases/notes/",
		" https://go.dev/doc/go1.26", "https://go.dev/doc/go1.26 ",
	} {
		t.Run(raw, func(t *testing.T) {
			if _, err := FindEvidence(raw); err == nil {
				t.Fatal("unadmitted location accepted")
			}
		})
	}
}

func TestEvidenceRegistryDoesNotChangeNewsSourceAdmission(t *testing.T) {
	if _, err := Find("kubernetes"); err == nil {
		t.Fatal("evidence source became a news collector")
	}
	if _, err := FindEvidence("https://www.infoq.com/news/synthetic/"); err == nil {
		t.Fatal("report became its own primary evidence")
	}
}

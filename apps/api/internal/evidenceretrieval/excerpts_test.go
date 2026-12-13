package evidenceretrieval

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/sources"
)

func sectionFixture(project, url string, kind sectionKind) (Policy, excerptDocument) {
	policy, observed := fixture()
	policy.AllowsExcerpt = func(sources.EvidenceTarget, string) bool { return true }
	observed.RequestedURL = url
	observed.FinalURL = url
	const text = "Synthetic change applies only in the documented mode."
	const heading = "Synthetic document heading\n"
	section := extractedSection{
		kind: kind, id: "synthetic-change", version: "1.26", start: len(heading), end: len(heading) + len(text),
		projectOwned: true, complete: true,
		rights: excerptRights{license: ccByLicense, attribution: "Synthetic project attribution"},
	}
	return policy, excerptDocument{project: project, observation: observed, text: heading + text, sections: []extractedSection{section}}
}

func postgresFixture() (Policy, excerptDocument) {
	policy, doc := sectionFixture("postgresql", "https://www.postgresql.org/docs/release/18.7/", postgresMigration)
	doc.sections[0].version = "18.7"
	doc.sections[0].rights = excerptRights{
		license: postgresLicense, attribution: "Synthetic PostgreSQL attribution",
		canonicalDoc: "https://www.postgresql.org/docs/18/release-18-7.html",
		notice:       "Synthetic complete notice for this test only.",
	}
	return policy, doc
}

func TestPrepareExcerptPreservesTextContextAndNoticeInMemory(t *testing.T) {
	policy, doc := postgresFixture()
	prepared, err := prepareExcerpts(policy, []excerptDocument{doc})
	if err != nil || len(prepared) != 1 {
		t.Fatalf("prepare returned %d excerpts, %v", len(prepared), err)
	}
	got, original := prepared[0], doc.sections[0]
	originalText := doc.text[original.start:original.end]
	if got.text != originalText || strings.Contains(got.text, "heading") || got.notice != original.rights.notice ||
		got.reference.SectionID != original.id || got.reference.Version != original.version ||
		got.reference.License != postgresLicense || got.reference.CanonicalDoc != original.rights.canonicalDoc ||
		got.reference.Provenance.ExcerptSHA256 != sha256.Sum256([]byte(originalText)) {
		t.Fatal("prepared excerpt lost context, source identity or notice")
	}
	record, err := json.Marshal(got.reference)
	if err != nil {
		t.Fatal(err)
	}
	for _, forbidden := range []string{got.text, got.notice} {
		if strings.Contains(string(record), forbidden) {
			t.Fatal("metadata projection contains an excerpt or full notice")
		}
	}
	if !strings.Contains(string(record), doc.observation.FinalURL) {
		t.Fatal("metadata projection lost the observed URL")
	}
	policy.AllowsExcerpt = func(sources.EvidenceTarget, string) bool { return false }
	if err := got.snapshot.Revalidate(policy, got.text); !errors.Is(err, ErrPermission) {
		t.Fatalf("revoked rights returned %v", err)
	}
}

func TestPrepareExcerptSourceBoundary(t *testing.T) {
	for _, tc := range []struct {
		name    string
		project string
		url     string
		kind    sectionKind
		adjust  func(*extractedSection)
		want    error
	}{
		{"Go version note", "go", documentURL, goChange, nil, nil},
		{"Go release history", "go", "https://go.dev/doc/devel/release", goReleaseEntry,
			func(s *extractedSection) { s.dateKind = plannedRelease }, nil},
		{"Go release history without date kind", "go", "https://go.dev/doc/devel/release", goReleaseEntry, nil, errSection},
		{"wrong Go section", "go", documentURL, goReleaseEntry, nil, errSection},
		{"incomplete caveat", "go", documentURL, goChange, func(s *extractedSection) { s.complete = false }, errSection},
		{"third party content", "go", documentURL, goChange, func(s *extractedSection) { s.projectOwned = false }, errSection},
		{"missing attribution", "go", documentURL, goChange, func(s *extractedSection) { s.rights.attribution = "" }, errRightsRecord},
		{"invalid document range", "go", documentURL, goChange, func(s *extractedSection) { s.end++ }, errSection},
		{"PostgreSQL index", "postgresql", "https://www.postgresql.org/docs/release/", postgresChange, nil, errLinkOnly},
		{"Kubernetes index", "kubernetes", "https://kubernetes.io/releases/notes/", kubernetesScheduleRow, nil, errLinkOnly},
		{"Kubernetes actual date", "kubernetes", "https://kubernetes.io/releases/patch-releases/", kubernetesScheduleRow,
			func(s *extractedSection) { s.dateKind = actualRelease }, nil},
		{"Kubernetes unknown date kind", "kubernetes", "https://kubernetes.io/releases/patch-releases/", kubernetesScheduleRow, nil, errSection},
		{"Kubernetes feature", "kubernetes", "https://kubernetes.io/docs/reference/using-api/feature-gates/", kubernetesFeatureRow, nil, nil},
		{"Kubernetes incomplete row", "kubernetes", "https://kubernetes.io/docs/reference/using-api/feature-gates/", kubernetesFeatureRow,
			func(s *extractedSection) { s.complete = false }, errSection},
		{"Kubernetes deprecated API", "kubernetes", "https://kubernetes.io/docs/reference/using-api/deprecation-guide/", kubernetesDeprecation, nil, nil},
		{"mutable upstream changelog", "kubernetes", "https://github.com/kubernetes/kubernetes/blob/master/CHANGELOG/CHANGELOG-1.36.md",
			kubernetesFeatureRow, nil, errLinkOnly},
		{"reader content is separate", "go", "https://www.infoq.com/news/example/", goChange, nil, ErrLocation},
	} {
		t.Run(tc.name, func(t *testing.T) {
			policy, doc := sectionFixture(tc.project, tc.url, tc.kind)
			if tc.adjust != nil {
				tc.adjust(&doc.sections[0])
			}
			got, err := prepareExcerpts(policy, []excerptDocument{doc})
			if !errors.Is(err, tc.want) || (tc.want == nil && len(got) != 1) || (tc.want != nil && got != nil) {
				t.Fatalf("prepare returned %d excerpts with %v, expected %v", len(got), err, tc.want)
			}
			if tc.want == nil && got[0].reference.DateKind != doc.sections[0].dateKind {
				t.Fatal("schedule label changed during preparation")
			}
		})
	}
}

func TestPrepareExcerptRejectsIncompletePostgreSQLRights(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*extractedSection)
	}{
		{"missing notice", func(s *extractedSection) { s.rights.notice = "" }},
		{"unverified archive material", func(s *extractedSection) { s.rights.canonicalDoc = "" }},
		{"another release's licensed chapter", func(s *extractedSection) {
			s.rights.canonicalDoc = "https://www.postgresql.org/docs/18/release-18-6.html"
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			policy, doc := postgresFixture()
			tc.change(&doc.sections[0])
			if got, err := prepareExcerpts(policy, []excerptDocument{doc}); got != nil || !errors.Is(err, errRightsRecord) {
				t.Fatalf("prepare returned %d excerpts with %v", len(got), err)
			}
		})
	}
}

func TestPrepareExcerptCapsCanonicalDocumentAcrossSelection(t *testing.T) {
	policy, first := sectionFixture("go", documentURL, goChange)
	section := first.sections[0]
	text := strings.Repeat("á", 600)
	first.text = text
	section.start, section.end = 0, len(text)
	first.sections = []extractedSection{section, section}
	second := first
	second.observation.RequestedURL = "https://GO.dev/doc/go1.26#details"
	second.sections = []extractedSection{section}
	got, err := prepareExcerpts(policy, []excerptDocument{first, second})
	if err != nil || len(got) != 3 || got[0].text != text {
		t.Fatalf("exact limit returned %d excerpts, %v", len(got), err)
	}
	if got, err := prepareExcerpts(policy, []excerptDocument{first, second, second}); got != nil || !errors.Is(err, errExcerptLimit) {
		t.Fatalf("repeated document returned %d excerpts, %v", len(got), err)
	}
	second.text += "á"
	second.sections[0].end = len(second.text)
	if got, err := prepareExcerpts(policy, []excerptDocument{first, second}); got != nil || !errors.Is(err, errExcerptLimit) {
		t.Fatalf("oversized excerpt was not refused atomically: %d, %v", len(got), err)
	}
}

func TestPrepareExcerptsRespectsVerificationInputLimit(t *testing.T) {
	var documents []excerptDocument
	policy, _ := fixture()
	policy.AllowsExcerpt = func(sources.EvidenceTarget, string) bool { return true }
	for i := 20; i < 23; i++ {
		_, doc := sectionFixture("go", fmt.Sprintf("https://go.dev/doc/go1.%d", i), goChange)
		section := doc.sections[0]
		doc.sections = []extractedSection{section, section, section}
		documents = append(documents, doc)
	}
	if got, err := prepareExcerpts(policy, documents); got != nil || !errors.Is(err, errExcerptLimit) {
		t.Fatalf("nine inputs returned %d excerpts, %v", len(got), err)
	}
	documents[2].sections = documents[2].sections[:2]
	if got, err := prepareExcerpts(policy, documents); err != nil || len(got) != 8 {
		t.Fatalf("eight inputs returned %d excerpts, %v", len(got), err)
	}
}

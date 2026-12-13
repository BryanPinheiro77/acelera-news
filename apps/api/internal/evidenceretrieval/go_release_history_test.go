package evidenceretrieval

import (
	"crypto/sha256"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/sources"
)

const goHistoryURL = "https://go.dev/doc/devel/release"
const syntheticGoHistory = `<!doctype html>
<main id="main-content">
<article class="Doc Article">
<h1>Release History</h1>
<h2 id="go1.99.0">go1.99.0 (released 2026-10-02)</h2>
<p>See notes for the synthetic major release.</p>
<h3 id="go1.99.minor">Minor revisions</h3>
<p id="go1.99.1">go1.99.1 (released 2026-11-01) fixes <code>example</code>.
 The fix only applies in fixture mode.</p>
<p id="go1.99.2">go1.99.2 (planned for 2027-01-01) will change the example default.</p>
</article>
</main>`

func TestGoHistoryFixturePreparesDatedEntries(t *testing.T) {
	fetcher := directFixture(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/doc/devel/release" {
			t.Errorf("unexpected fixture request: %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = io.WriteString(w, syntheticGoHistory)
	})
	fetcher.allowFetch = func(target sources.EvidenceTarget) bool { return target.URL == goHistoryURL }
	doc, err := fetcher.fetch(t.Context(), "go", goHistoryURL)
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		version string
		text    string
		kind    releaseDateKind
	}{
		{"1.99.1", "go1.99.1 (released 2026-11-01) fixes example. The fix only applies in fixture mode.", actualRelease},
		{"1.99.2", "go1.99.2 (planned for 2027-01-01) will change the example default.", plannedRelease},
	} {
		t.Run(test.version, func(t *testing.T) {
			entryID := "go" + test.version
			selection, err := extractGoHistoryEntry(doc, historyApproval(syntheticGoHistory, entryID))
			if err != nil {
				t.Fatal(err)
			}
			policy, _ := fixture()
			policy.Now = doc.observation.ObservedAt
			policy.AllowsExcerpt = func(target sources.EvidenceTarget, text string) bool {
				return target.URL == goHistoryURL && text == test.text
			}
			results, err := prepareExcerpts(policy, []excerptDocument{selection})
			if err != nil || len(results) != 1 {
				t.Fatalf("prepared %d items, error %v", len(results), err)
			}
			item := results[0]
			ref := item.reference
			if item.text != test.text || ref.SectionID != entryID || ref.Version != test.version ||
				ref.DateKind != test.kind || ref.Provenance.ExcerptSHA256 != sha256.Sum256([]byte(test.text)) ||
				ref.Provenance.Final.URL != goHistoryURL || !ref.Provenance.PublishedAt.IsZero() {
				t.Fatalf("unexpected history excerpt: %q, %+v", item.text, ref)
			}
		})
	}
}

func TestGoHistoryRejectsUnsupportedEntries(t *testing.T) {
	for _, test := range []struct {
		name, entryID, old, replacement string
		want                            error
	}{
		{"major heading", "go1.99.0", "", "", errSection},
		{"missing entry", "go1.99.3", "", "", errSection},
		{"ambiguous entry", "go1.99.1", `id="go1.99.2"`, `id="go1.99.1"`, errSection},
		{"version mismatch", "go1.99.1", "go1.99.1 (released", "go1.99.2 (released", errSection},
		{"invalid date", "go1.99.1", "2026-11-01", "2026-11-31", errSection},
		{"unknown release status", "go1.99.1", "released 2026-11-01", "expected on 2026-11-01", errSection},
		{"mismatched title", "go1.99.1", "<h1>Release History", "<h1>Other history", errSection},
		{"hidden entry", "go1.99.1", `<p id="go1.99.1"`, `<p hidden id="go1.99.1"`, errSection},
		{"truncated caveat", "go1.99.1", "fixture mode", strings.Repeat("x", maxExcerptRunes), errExcerptLimit},
	} {
		t.Run(test.name, func(t *testing.T) {
			body := strings.Replace(syntheticGoHistory, test.old, test.replacement, 1)
			_, observed := fixture()
			observed.RequestedURL, observed.FinalURL = goHistoryURL, goHistoryURL
			doc := directDocument{observation: observed, mediaType: "text/html", body: body}
			result, err := extractGoHistoryEntry(doc, historyApproval(body, test.entryID))
			if !errors.Is(err, test.want) || len(result.sections) != 0 {
				t.Fatalf("got %v and %d sections, want %v and no sections", err, len(result.sections), test.want)
			}
		})
	}

	_, observed := fixture()
	observed.RequestedURL, observed.FinalURL = goHistoryURL, goHistoryURL
	doc := directDocument{observation: observed, mediaType: "text/html",
		body: strings.Replace(syntheticGoHistory, "fixture mode", "changed mode", 1)}
	if _, err := extractGoHistoryEntry(doc, historyApproval(syntheticGoHistory, "go1.99.1")); !errors.Is(err, ErrPermission) {
		t.Fatalf("changed page returned %v, want %v", err, ErrPermission)
	}
}

func historyApproval(body, id string) goHistoryApproval {
	return goHistoryApproval{
		goHTMLApproval: goHTMLApproval{
			url: goHistoryURL, bodyDigest: sha256.Sum256([]byte(body)),
			rights: excerptRights{license: ccByLicense, attribution: "Synthetic Go project attribution"},
		},
		entryID: id,
	}
}

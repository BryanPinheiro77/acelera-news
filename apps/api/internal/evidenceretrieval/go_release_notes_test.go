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

const syntheticGoRelease = `<!doctype html>
<main id="main-content">
<article class="Doc Article">
<h1>Go 1.26 Release Notes</h1>
<div id="nav" class="TOC"></div>
<h2 id="tools">Tools</h2>
<pre><code>synthetic example code</code></pre>
<p>The <code>example</code> switch reports progress &amp; stops early.
 It is only available in <em>fixture mode</em>.</p>
<p>Other modes remain unchanged.</p>
<h3 id="other-tools">Other tools</h3>
<p>A different synthetic change.</p>
</article>
</main>`

func TestGoReleaseFixturePreparesApprovedParagraph(t *testing.T) {
	fetcher := directFixture(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = io.WriteString(w, syntheticGoRelease)
	})
	doc, err := fetcher.fetch(t.Context(), "go", documentURL)
	if err != nil {
		t.Fatal(err)
	}
	selection, err := extractGoReleaseParagraph(doc, syntheticApproval(syntheticGoRelease))
	if err != nil {
		t.Fatal(err)
	}

	const want = "The example switch reports progress & stops early. It is only available in fixture mode."
	policy, _ := fixture()
	policy.Now = doc.observation.ObservedAt
	policy.AllowsExcerpt = func(target sources.EvidenceTarget, text string) bool {
		return target.URL == documentURL && text == want
	}
	prepared, err := prepareExcerpts(policy, []excerptDocument{selection})
	if err != nil {
		t.Fatal(err)
	}
	if len(prepared) != 1 {
		t.Fatalf("got %d excerpts, want 1", len(prepared))
	}
	item := prepared[0]
	ref := item.reference
	if item.text != want || ref.SectionID != "tools" || ref.Version != "1.26" ||
		ref.License != ccByLicense || ref.Attribution != "Synthetic Go project attribution" ||
		ref.Provenance.ExcerptSHA256 != sha256.Sum256([]byte(want)) || ref.Provenance.Final.URL != documentURL {
		t.Fatalf("unexpected excerpt: %q, %+v", item.text, ref)
	}
}

func TestGoReleaseParagraphRejectsUnsupportedSelections(t *testing.T) {
	for _, test := range []struct {
		name   string
		change func(*directDocument, *goParagraphApproval)
		want   error
	}{
		{"release history", func(d *directDocument, _ *goParagraphApproval) {
			d.observation.FinalURL = "https://go.dev/doc/devel/release"
		}, errLinkOnly},
		{"other source", func(d *directDocument, _ *goParagraphApproval) {
			d.observation.FinalURL = "https://www.postgresql.org/docs/release/18.0/"
		}, ErrLocation},
		{"plain text", func(d *directDocument, _ *goParagraphApproval) { d.mediaType = "text/plain" }, errResponse},
		{"different approved URL", func(_ *directDocument, a *goParagraphApproval) {
			a.url = "https://go.dev/doc/go1.25"
		}, ErrPermission},
		{"surrounding text changed", func(d *directDocument, _ *goParagraphApproval) {
			d.body = strings.Replace(d.body, "Other modes remain unchanged.", "Other modes are excluded.", 1)
		}, ErrPermission},
		{"mismatched version", approveFixtureEdit("Go 1.26 Release Notes", "Go 1.25 Release Notes"), errSection},
		{"wrong main", approveFixtureEdit("main-content", "different-content"), errSection},
		{"duplicate heading", approveFixtureEdit(`id="other-tools"`, `id="tools"`), errSection},
		{"missing heading", func(_ *directDocument, a *goParagraphApproval) { a.headingID = "missing" }, errSection},
		{"paragraph across heading boundary", func(_ *directDocument, a *goParagraphApproval) { a.paragraph = 2 }, errSection},
		{"nested in quoted content", approveFixtureEdit("<p>The", "<blockquote><p>The"), errSection},
		{"excluded inline content", approveFixtureEdit("<em>fixture mode</em>", "<q>fixture mode</q>"), errSection},
		{"hidden text", approveFixtureEdit("<em>fixture mode</em>", "<em hidden>fixture mode</em>"), errSection},
		{"significant spaces in inline code", approveFixtureEdit("<code>example</code>", `<code>"a  b"</code>`), errSection},
		{"nonbreaking space in inline code", approveFixtureEdit("<code>example</code>", `<code>"a&nbsp;b"</code>`), errSection},
		{"over budget without truncation", approveFixtureEdit("reports progress", strings.Repeat("é", maxExcerptRunes+1)), errExcerptLimit},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, observed := fixture()
			doc := directDocument{observation: observed, mediaType: "text/html", body: syntheticGoRelease}
			approval := syntheticApproval(doc.body)
			test.change(&doc, &approval)
			if result, err := extractGoReleaseParagraph(doc, approval); !errors.Is(err, test.want) || len(result.sections) != 0 {
				t.Fatalf("selection=%+v error=%v, want %v and no selection", result, err, test.want)
			}
		})
	}
}

func syntheticApproval(body string) goParagraphApproval {
	return goParagraphApproval{
		goHTMLApproval: goHTMLApproval{
			url: documentURL, bodyDigest: sha256.Sum256([]byte(body)),
			rights: excerptRights{license: ccByLicense, attribution: "Synthetic Go project attribution"},
		},
		headingID: "tools",
	}
}

func approveFixtureEdit(old, replacement string) func(*directDocument, *goParagraphApproval) {
	return func(doc *directDocument, approval *goParagraphApproval) {
		doc.body = strings.Replace(doc.body, old, replacement, 1)
		approval.bodyDigest = sha256.Sum256([]byte(doc.body))
	}
}

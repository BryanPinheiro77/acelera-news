package evidenceretrieval

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/sources"
)

// A synthetic LaTeXML page: sections in arXiv's markup, with math, nested
// subsections and sections an explanation leaves out.
func syntheticPaper(sizes map[string]int) string {
	var b strings.Builder
	b.WriteString(`<html><body><nav>Menu</nav><article class="ltx_document"><div class="ltx_abstract">Abstract text.</div>`)
	for i, title := range []string{"1 Introduction", "2 Related Work", "3 Method", "4 Experiments", "5 Conclusion", "Appendix A Proofs"} {
		b.WriteString(`<section id="S` + string(rune('1'+i)) + `" class="ltx_section"><h2 class="ltx_title ltx_title_section">` + title + `</h2>`)
		b.WriteString(`<p>` + title + ` prose <math><mi>x</mi><mo>=</mo><mn>42</mn></math> more.</p>`)
		b.WriteString(`<section class="ltx_subsection"><h3>Sub</h3><p>` + strings.Repeat(title+" detail. ", sizes[title]) + `</p></section></section>`)
	}
	b.WriteString(`</article></body></html>`)
	return b.String()
}

func TestPaperTextSelectsExplainingSections(t *testing.T) {
	text := paperText(syntheticPaper(map[string]int{"1 Introduction": 10, "3 Method": 10, "4 Experiments": 10, "5 Conclusion": 2}))
	for _, want := range []string{"## 1 Introduction", "## 3 Method", "## 4 Experiments", "## 5 Conclusion", "Sub"} {
		if !strings.Contains(text, want) {
			t.Fatalf("missing %q in %q", want, text)
		}
	}
	for _, unwanted := range []string{"Related Work", "Appendix", "Menu", "42", "Abstract text"} {
		if strings.Contains(text, unwanted) {
			t.Fatalf("kept %q", unwanted)
		}
	}
	if strings.Index(text, "## 3 Method") > strings.Index(text, "## 4 Experiments") {
		t.Fatal("document order lost")
	}
	if paperText("<html><body><p>No sections.</p></body></html>") != "" {
		t.Fatal("a page without sections produced text")
	}
}

// When the budget runs short, results and the conclusion win over method.
func TestPaperTextPrefersResultsWithinTheBound(t *testing.T) {
	text := paperText(syntheticPaper(map[string]int{"1 Introduction": 400, "3 Method": 400, "4 Experiments": 400, "5 Conclusion": 400}))
	if !strings.Contains(text, "## 4 Experiments") || !strings.Contains(text, "## 5 Conclusion") || strings.Contains(text, "## 3 Method") {
		t.Fatalf("selection: %.300q", text)
	}
	if n := len([]rune(text)); n > MaxPaperRunes {
		t.Fatalf("%d runes", n)
	}
}

func TestPaperRefusesOtherPagesBeforeFetching(t *testing.T) {
	m := NewMaterialReader()
	for _, url := range []string{"https://arxiv.org/abs/2612.00001", "https://example.invalid/html/x", "https://arxiv.org/html/2612.00001v1/other", "http://arxiv.org/html/2612.00001v1"} {
		if _, err := m.Paper(context.Background(), url); err != errNotPaperPage {
			t.Errorf("%s: %v", url, err)
		}
	}
}

func TestGateSpacesRequestsAndStopsOnCancel(t *testing.T) {
	g := newGate(50 * time.Millisecond)
	start := time.Now()
	for range 2 {
		if err := g.wait(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	if elapsed := time.Since(start); elapsed < 50*time.Millisecond {
		t.Fatalf("second request after %v", elapsed)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if g.wait(ctx) == nil {
		t.Fatal("canceled wait returned")
	}
}

// The gate covers every direct reader of arXiv, not only paper pages: an
// evidence read right after a paper read waits too (PR Reviewer, #174).
func TestEveryDirectArxivReadSharesTheGate(t *testing.T) {
	saved := arxivGate
	t.Cleanup(func() { arxivGate = saved })
	arxivGate = newGate(150 * time.Millisecond)
	serve := func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write([]byte("Synthetic page."))
	}
	paper := directFixtureHosts(t, []string{"arxiv.org", "example.org"}, serve)
	evidence := directFixtureHosts(t, []string{"arxiv.org", "example.org"}, serve)
	for _, f := range []*directFetcher{&paper, &evidence} {
		f.allowFetch = func(sources.EvidenceTarget) bool { return true }
	}
	start := time.Now()
	if _, err := paper.fetch(t.Context(), StoryProject, "https://arxiv.org/html/2612.00001v1"); err != nil {
		t.Fatal(err)
	}
	if _, err := evidence.fetch(t.Context(), StoryProject, "https://example.org/other"); err != nil || time.Since(start) > 100*time.Millisecond {
		t.Fatalf("another host waited: %v %v", err, time.Since(start))
	}
	if _, err := evidence.fetch(t.Context(), StoryProject, "https://arxiv.org/abs/2612.00002"); err != nil {
		t.Fatal(err)
	}
	if elapsed := time.Since(start); elapsed < 150*time.Millisecond {
		t.Fatalf("second arXiv read after %v", elapsed)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := paper.fetch(ctx, StoryProject, "https://arxiv.org/abs/2612.00003"); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled wait: %v", err)
	}
}

// A caller queued behind another's wait gives up as soon as it is canceled.
func TestGateQueuedCallerObservesCancellation(t *testing.T) {
	g := newGate(400 * time.Millisecond)
	if err := g.wait(context.Background()); err != nil {
		t.Fatal(err)
	}
	go func() { _ = g.wait(context.Background()) }() // Holds the turn for about 400 ms.
	time.Sleep(20 * time.Millisecond)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	start := time.Now()
	if err := g.wait(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("queued wait: %v", err)
	}
	if elapsed := time.Since(start); elapsed > 200*time.Millisecond {
		t.Fatalf("cancellation observed after %v", elapsed)
	}
}

package evidenceretrieval

import (
	"context"
	"strings"
	"testing"
	"time"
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
	g := &gate{interval: 50 * time.Millisecond}
	start := time.Now()
	if g.wait(context.Background()) != nil || g.wait(context.Background()) != nil {
		t.Fatal("wait failed")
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

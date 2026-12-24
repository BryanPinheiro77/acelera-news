package evidenceretrieval

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/pdftext"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/sources"
)

const (
	sbcPage     = "https://sol.sbc.org.br/index.php/sbseg/article/view/44300"
	sbcDownload = "https://sol.sbc.org.br/index.php/sbseg/article/download/44300/41000"
	sbcGalley   = "https://sol.sbc.org.br/index.php/sbseg/article/view/44300/41000"
)

// fakePDFText stands in for cmd/pdftext: it echoes a fixed text when stdin
// is a PDF, so these tests cover fetching, not PDFium.
func fakePDFText(t *testing.T) pdftext.Runner {
	t.Helper()
	path := filepath.Join(t.TempDir(), "pdftext")
	script := "#!/bin/sh\nhead -c 5 | grep -q '%PDF-' && printf 'Paper text from the PDF.'\n"
	if err := os.WriteFile(path, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	return pdftext.Runner{Path: path}
}

// pdfReader is a MaterialReader whose fetchers reach handler for hosts.
func pdfReader(t *testing.T, hosts []string, handler http.HandlerFunc) MaterialReader {
	t.Helper()
	savedArxiv, savedSBC := arxivGate, sbcGate
	t.Cleanup(func() { arxivGate, sbcGate = savedArxiv, savedSBC })
	arxivGate, sbcGate = newGate(time.Millisecond), newGate(time.Millisecond)
	story := directFixtureHosts(t, hosts, handler)
	pdf := directFixtureHosts(t, hosts, handler)
	story.allowFetch = func(target sources.EvidenceTarget) bool { return target.Project == StoryProject }
	pdf.allowFetch = story.allowFetch
	story.maxBytes, pdf.maxBytes = 2<<20, pdftext.MaxPDFBytes
	pdf.pdf = true
	return MaterialReader{story: story, pdf: pdf, pdftext: fakePDFText(t)}
}

// sol mimics SOL: the article page starts a session and declares the PDF,
// and the download serves it only within that session, from the galley page.
func sol(t *testing.T, pdfURL string, download http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		switch "https://" + r.Host + r.URL.Path {
		case sbcPage:
			http.SetCookie(w, &http.Cookie{Name: "OJSSID", Value: "session-1"})
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(`<html><head><meta name="citation_pdf_url" content="` + pdfURL + `"></head><body>Article</body></html>`))
		case sbcDownload:
			download(w, r)
		default:
			t.Errorf("unexpected request %s", r.URL)
			http.NotFound(w, r)
		}
	}
}

func servePDF(w http.ResponseWriter, r *http.Request) {
	cookie, err := r.Cookie("OJSSID")
	if err != nil || cookie.Value != "session-1" || r.Referer() != sbcGalley || r.Header.Get("Accept") != "application/pdf" {
		http.Redirect(w, r, sbcPage, http.StatusFound) // What SOL does outside a session.
		return
	}
	w.Header().Set("Content-Type", "application/pdf")
	_, _ = w.Write([]byte("%PDF-1.5\nsynthetic"))
}

func TestPaperReadsAnSBCPDFWithinItsSession(t *testing.T) {
	m := pdfReader(t, []string{"sol.sbc.org.br"}, sol(t, sbcDownload, servePDF))
	if text, err := m.Paper(t.Context(), sbcPage); err != nil || text != "Paper text from the PDF." {
		t.Fatalf("%q %v", text, err)
	}
}

// Papers SBC publishes through Springer redirect away; the record stands alone.
func TestPaperRefusesAnSBCRedirect(t *testing.T) {
	m := pdfReader(t, []string{"sol.sbc.org.br"}, sol(t, sbcDownload, func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "https://doi.org/10.1007/x", http.StatusFound)
	}))
	if _, err := m.Paper(t.Context(), sbcPage); !errors.Is(err, ErrRedirect) {
		t.Fatalf("%v", err)
	}
}

// The page's declared PDF must be this article's download on SOL.
func TestPaperRefusesAnotherDeclaredPDF(t *testing.T) {
	for _, declared := range []string{"", "https://evil.example/paper.pdf", "https://sol.sbc.org.br/index.php/sbseg/article/download/99999/41000",
		"https://sol.sbc.org.br/index.php/other/article/download/44300/41000", "http://sol.sbc.org.br/index.php/sbseg/article/download/44300/41000"} {
		m := pdfReader(t, []string{"sol.sbc.org.br"}, sol(t, declared, func(w http.ResponseWriter, _ *http.Request) {
			t.Errorf("%q: downloaded", declared)
		}))
		if _, err := m.Paper(t.Context(), sbcPage); !errors.Is(err, errNotPaperPage) {
			t.Errorf("%q: %v", declared, err)
		}
	}
}

func TestPDFFetcherRequiresAPDF(t *testing.T) {
	for name, reply := range map[string]http.HandlerFunc{
		"html": func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte("<html>Login</html>"))
		},
		"no magic": func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/pdf")
			_, _ = w.Write([]byte("<html>Login</html>"))
		},
		"too large": func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/pdf")
			_, _ = w.Write([]byte("%PDF-1.5\n"))
			_, _ = w.Write(make([]byte, pdftext.MaxPDFBytes))
		},
	} {
		m := pdfReader(t, []string{"arxiv.org"}, reply)
		if _, err := m.Paper(t.Context(), "https://arxiv.org/pdf/2611.13217v3"); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestPaperReadsAnArxivPDF(t *testing.T) {
	m := pdfReader(t, []string{"arxiv.org"}, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/pdf/2611.13217v3" {
			t.Errorf("unexpected %s", r.URL)
		}
		w.Header().Set("Content-Type", "application/pdf")
		_, _ = w.Write([]byte("%PDF-1.7\nsynthetic"))
	})
	if text, err := m.Paper(t.Context(), "https://arxiv.org/pdf/2611.13217v3"); err != nil || text != "Paper text from the PDF." {
		t.Fatalf("%q %v", text, err)
	}
}

// Without the child binary, PDF papers are refused before any request.
func TestPDFPapersNeedTheReader(t *testing.T) {
	m := pdfReader(t, []string{"arxiv.org", "sol.sbc.org.br"}, func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("fetched %s", r.URL)
	})
	m.pdftext = pdftext.Runner{}
	for _, url := range []string{"https://arxiv.org/pdf/2611.13217v3", sbcPage} {
		if _, err := m.Paper(context.Background(), url); !errors.Is(err, errNoPDFReader) {
			t.Errorf("%s: %v", url, err)
		}
	}
}

func TestMetaContentReadsTheHead(t *testing.T) {
	page := `<html><head><meta content="a" name="other"><meta name="citation_pdf_url" content="https://x/y"></head>` +
		`<body><meta name="citation_pdf_url" content="https://late"></body></html>`
	if got := metaContent(page, "citation_pdf_url"); got != "https://x/y" {
		t.Fatalf("%q", got)
	}
	if got := metaContent(`<html><body><meta name="citation_pdf_url" content="https://late"></body></html>`, "citation_pdf_url"); got != "" {
		t.Fatalf("body meta: %q", got)
	}
}

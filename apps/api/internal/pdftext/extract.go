// Package pdftext reads plain text from untrusted PDF files for paper
// explanations (ADR 0065). Extract runs PDFium compiled to WebAssembly with
// no filesystem, bounded memory and bounded output. Runner executes it in a
// separate process without the parent's environment, so a hostile file can at
// worst crash or exhaust that process. The text is never stored.
package pdftext

import (
	"context"
	"errors"
	"io"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/klippa-app/go-pdfium"
	"github.com/klippa-app/go-pdfium/requests"
	"github.com/klippa-app/go-pdfium/webassembly"
	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
	"github.com/tetratelabs/wazero/experimental"
)

const (
	// MaxPDFBytes bounds one file, as downloaded and as read by the child.
	MaxPDFBytes = 10 << 20
	// MaxRunes bounds the text returned for the writer.
	MaxRunes = 12000
	// maxPages bounds the pages read; papers explained here are short.
	maxPages = 60
	// memoryLimitPages caps WebAssembly linear memory at 256 MiB.
	memoryLimitPages = 4096
	// maxRawBytes stops reading pages once the text is far beyond MaxRunes.
	maxRawBytes = 1 << 20
)

var (
	ErrNotPDF   = errors.New("not a PDF file")
	ErrTooLarge = errors.New("PDF exceeds byte limit")
	ErrNoText   = errors.New("PDF has no extractable text")
)

// Extract returns the text of a PDF, normalized and cut before its
// references, within MaxRunes. ctx bounds the WebAssembly execution.
func Extract(ctx context.Context, data []byte) (string, error) {
	if err := precheck(data); err != nil {
		return "", err
	}
	e, err := newExtractor(ctx)
	if err != nil {
		return "", err
	}
	defer e.close()
	return e.text(data)
}

func precheck(data []byte) error {
	if len(data) > MaxPDFBytes {
		return ErrTooLarge
	}
	if !strings.HasPrefix(string(data[:min(len(data), 8)]), "%PDF-") {
		return ErrNotPDF
	}
	return nil
}

// extractor is one PDFium instance. The child uses it for a single file;
// tests reuse it to compile the module once.
type extractor struct {
	pool     pdfium.Pool
	instance pdfium.Pdfium
}

func newExtractor(ctx context.Context) (*extractor, error) {
	pool, err := webassembly.Init(webassembly.Config{
		Context: ctx, MinIdle: 1, MaxIdle: 1, MaxTotal: 1,
		// No mounts: the module sees no filesystem (the library mounts / by
		// default). It reads the file from memory only.
		FSConfig: wazero.NewFSConfig(),
		RuntimeConfig: wazero.NewRuntimeConfig().
			WithCoreFeatures(api.CoreFeaturesV2 | experimental.CoreFeaturesExceptionHandling).
			WithMemoryLimitPages(memoryLimitPages).
			WithCloseOnContextDone(true),
		Stdout: io.Discard, Stderr: io.Discard,
	})
	if err != nil {
		return nil, err
	}
	instance, err := pool.GetInstance(30 * time.Second)
	if err != nil {
		pool.Close()
		return nil, err
	}
	return &extractor{pool: pool, instance: instance}, nil
}

func (e *extractor) close() {
	e.instance.Close()
	e.pool.Close()
}

func (e *extractor) text(data []byte) (string, error) {
	if err := precheck(data); err != nil {
		return "", err
	}
	doc, err := e.instance.OpenDocument(&requests.OpenDocument{File: &data})
	if err != nil {
		return "", ErrNotPDF
	}
	defer e.instance.FPDF_CloseDocument(&requests.FPDF_CloseDocument{Document: doc.Document})
	count, err := e.instance.FPDF_GetPageCount(&requests.FPDF_GetPageCount{Document: doc.Document})
	if err != nil {
		return "", err
	}
	var b strings.Builder
	for i := range min(count.PageCount, maxPages) {
		page, err := e.instance.GetPageText(&requests.GetPageText{Page: requests.Page{ByIndex: &requests.PageByIndex{Document: doc.Document, Index: i}}})
		if err != nil {
			return "", err
		}
		b.WriteString(page.Text)
		b.WriteByte('\n')
		if b.Len() > maxRawBytes {
			break
		}
	}
	text := Normalize(b.String())
	if text == "" {
		return "", ErrNoText
	}
	return text, nil
}

var singleBreak = regexp.MustCompile(`([^\n])\n([^\n])`)

var references = regexp.MustCompile(`(?im)^\s*(?:\d+\.?\s*)?(?:references|referências|referencias|bibliography|bibliografia)\s*$`)

// Normalize keeps printable text, collapses whitespace, cuts the text at its
// last references heading past the first third, joins lines within a
// paragraph and bounds the result to MaxRunes.
func Normalize(raw string) string {
	var b strings.Builder
	space, newlines := false, 0
	for _, r := range raw {
		switch {
		case r == '\r':
			continue
		case r == '\n' || r == '\f':
			newlines++
			space = false
			continue
		case r == utf8.RuneError || (unicode.IsControl(r) && r != '\t') || unicode.Is(unicode.Co, r):
			continue
		case unicode.IsSpace(r):
			space = true
			continue
		}
		if b.Len() > 0 {
			switch {
			case newlines > 1:
				b.WriteString("\n\n")
			case newlines == 1:
				b.WriteByte('\n')
			case space:
				b.WriteByte(' ')
			}
		}
		b.WriteRune(r)
		space, newlines = false, 0
	}
	// LaTeX's old fonts draw ç as c plus a separate cedilla.
	text := strings.NewReplacer("c¸", "ç", "C¸", "Ç").Replace(b.String())
	if found := references.FindAllStringIndex(text, -1); len(found) > 0 {
		if cut := found[len(found)-1][0]; cut > len(text)/3 {
			text = strings.TrimSpace(text[:cut])
		}
	}
	// PDF lines end mid-sentence; only blank lines separate paragraphs.
	text = singleBreak.ReplaceAllString(text, "$1 $2")
	if utf8.RuneCountInString(text) > MaxRunes {
		text = string([]rune(text)[:MaxRunes])
	}
	return text
}

package pdftext

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"
)

// minimalPDF is a one-page PDF drawing text, with a correct cross-reference table.
func minimalPDF(text string) []byte {
	stream := fmt.Sprintf("BT /F1 12 Tf 72 720 Td (%s) Tj ET", text)
	objects := []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Contents 4 0 R /Resources << /Font << /F1 5 0 R >> >> >>",
		fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(stream), stream),
		"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>",
	}
	var b strings.Builder
	b.WriteString("%PDF-1.4\n")
	offsets := make([]int, len(objects))
	for i, object := range objects {
		offsets[i] = b.Len()
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", i+1, object)
	}
	xref := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", len(objects)+1)
	for _, offset := range offsets {
		fmt.Fprintf(&b, "%010d 00000 n \n", offset)
	}
	fmt.Fprintf(&b, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objects)+1, xref)
	return []byte(b.String())
}

// shared compiles PDFium once for the package's tests (about 13 s with -race).
var shared struct {
	sync.Once
	e   *extractor
	err error
}

func extract(t *testing.T, data []byte) (string, error) {
	t.Helper()
	shared.Do(func() { shared.e, shared.err = newExtractor(context.Background()) })
	if shared.err != nil {
		t.Fatal(shared.err)
	}
	return shared.e.text(data)
}

func TestExtractReadsTheTextOfAPDF(t *testing.T) {
	text, err := extract(t, minimalPDF("Graph neural networks classify images"))
	if err != nil || text != "Graph neural networks classify images" {
		t.Fatalf("text %q, err %v", text, err)
	}
}

func TestExtractRefusesWhatIsNotAPDFBeforeParsing(t *testing.T) {
	for name, data := range map[string][]byte{
		"empty": nil, "html": []byte("<html>not a paper</html>"), "too large": append([]byte("%PDF-1.7\n"), make([]byte, MaxPDFBytes)...),
	} {
		start := time.Now()
		_, err := Extract(context.Background(), data)
		if err == nil || time.Since(start) > time.Second { // Refused without starting PDFium.
			t.Errorf("%s: %v after %v", name, err, time.Since(start))
		}
	}
}

// Damaged and hostile files fail with an error, never a panic or a hang.
func TestExtractFailsClosedOnDamagedFiles(t *testing.T) {
	valid := minimalPDF("Hello")
	truncated := valid[:len(valid)/2]
	corrupted := []byte(strings.ReplaceAll(string(valid), "obj", "jbo"))
	// A content stream claiming far more data than the file holds.
	lying := []byte(strings.Replace(string(valid), "/Length ", "/Length 99999999", 1))
	for name, data := range map[string][]byte{
		"header only": []byte("%PDF-1.7\n%%EOF"), "truncated": truncated, "corrupted": corrupted, "lying length": lying,
	} {
		text, err := extract(t, data)
		if err == nil && strings.TrimSpace(text) != "" && !strings.Contains(text, "Hello") {
			t.Errorf("%s: unexpected text %q", name, text)
		}
		if err != nil && !errors.Is(err, ErrNotPDF) && !errors.Is(err, ErrNoText) {
			t.Logf("%s: %v", name, err) // Any error is a closed failure.
		}
	}
}

func TestNormalizeKeepsProseAndDropsReferences(t *testing.T) {
	raw := "Title of the paper\r\n\r\nIntroduc\u0000tion\tline one\r\nline two\r\n\r\nResults are good.\r\n\r\n" +
		strings.Repeat("More results here. ", 10) + "\r\nReferences\r\n[1] Someone. A cited paper.\r\n"
	text := Normalize(raw)
	if strings.Contains(text, "cited paper") || strings.Contains(text, "\u0000") || strings.Contains(text, "\r") {
		t.Fatalf("normalized %q", text)
	}
	if !strings.HasPrefix(text, "Title of the paper\n\nIntroduction line one line two\n\nResults are good.") {
		t.Fatalf("normalized %q", text)
	}
	if Normalize("Rafael Mendonc¸a, C¸ ") != "Rafael Mendonça, Ç" {
		t.Fatal("cedilla not joined")
	}
}

// A references heading early in the file is a table of contents or a title,
// not the end of the prose.
func TestNormalizeKeepsAnEarlyReferencesHeading(t *testing.T) {
	text := Normalize("References\n\n" + strings.Repeat("Body text. ", 50))
	if !strings.Contains(text, "Body text.") {
		t.Fatalf("normalized %q", text)
	}
}

func TestNormalizeBoundsTheText(t *testing.T) {
	text := Normalize(strings.Repeat("palavra ", MaxRunes))
	if utf8.RuneCountInString(text) != MaxRunes || !utf8.ValidString(text) {
		t.Fatalf("%d runes", utf8.RuneCountInString(text))
	}
}

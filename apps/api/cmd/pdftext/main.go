// Command pdftext reads one untrusted PDF from stdin and writes its text to
// stdout (ADR 0065). The worker runs it as a separate process per file.
package main

import (
	"os"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/pdftext"
)

func main() {
	os.Exit(pdftext.RunChild(os.Stdin, os.Stdout))
}

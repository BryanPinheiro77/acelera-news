package pdftext

import (
	"context"
	"io"
	"runtime/debug"
	"time"
)

// Child limits. The CPU limit is enforced by the kernel where supported.
const (
	childCPUSeconds  = 30
	childMemoryLimit = 512 << 20 // Go's soft limit; WebAssembly memory has its own cap.
)

// RunChild is the child's main: it reads one PDF from stdin and writes its
// text to stdout. It returns the process exit code.
func RunChild(stdin io.Reader, stdout io.Writer) int {
	limitCPU(childCPUSeconds)
	debug.SetMemoryLimit(childMemoryLimit)
	data, err := io.ReadAll(io.LimitReader(stdin, MaxPDFBytes+1))
	if err != nil || len(data) > MaxPDFBytes {
		return 2
	}
	ctx, cancel := context.WithTimeout(context.Background(), DefaultTimeout-5*time.Second)
	defer cancel()
	text, err := Extract(ctx, data)
	if err != nil {
		return 1
	}
	if _, err := io.WriteString(stdout, text); err != nil {
		return 1
	}
	return 0
}

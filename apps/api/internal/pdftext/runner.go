package pdftext

import (
	"bytes"
	"context"
	"errors"
	"os/exec"
	"time"
	"unicode/utf8"
)

// ErrUnavailable covers every failure of the child: a missing binary, a
// crash, a timeout, oversized output or invalid text. Callers fall back to
// the record alone.
var ErrUnavailable = errors.New("PDF text unavailable")

// DefaultTimeout bounds one child, including WebAssembly compilation.
const DefaultTimeout = 30 * time.Second

// maxOutputBytes bounds what the parent reads back: MaxRunes of UTF-8.
const maxOutputBytes = 4 * MaxRunes

// Runner extracts text in a child process running Path (cmd/pdftext).
type Runner struct {
	Path    string
	Timeout time.Duration
}

// Text sends a PDF to a fresh child and returns its text. The child gets an
// empty environment, so no secret reaches it, and is killed at the timeout.
func (r Runner) Text(ctx context.Context, pdf []byte) (string, error) {
	if r.Path == "" || len(pdf) > MaxPDFBytes {
		return "", ErrUnavailable
	}
	timeout := r.Timeout
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, r.Path)
	cmd.Env = []string{} // Not nil: nil would inherit the parent's environment.
	cmd.Dir = "/"
	cmd.Stdin = bytes.NewReader(pdf)
	out := &limitedBuffer{limit: maxOutputBytes}
	cmd.Stdout = out
	cmd.WaitDelay = time.Second
	if err := cmd.Run(); err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil && !errors.Is(ctxErr, context.DeadlineExceeded) {
			return "", ctxErr // The caller's cancellation, not the child's.
		}
		return "", ErrUnavailable
	}
	if out.exceeded || !utf8.Valid(out.buf.Bytes()) || out.buf.Len() == 0 {
		return "", ErrUnavailable
	}
	return out.buf.String(), nil
}

// limitedBuffer keeps at most limit bytes and records an overflow. The buffer
// is a field, not embedded, so io.Copy cannot bypass Write through ReadFrom.
type limitedBuffer struct {
	buf      bytes.Buffer
	limit    int
	exceeded bool
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	if b.buf.Len()+len(p) > b.limit {
		b.exceeded = true
		return 0, errors.New("output limit exceeded")
	}
	return b.buf.Write(p)
}

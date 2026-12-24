package pdftext

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func script(t *testing.T, body string) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("shell scripts")
	}
	path := filepath.Join(t.TempDir(), "child")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body+"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestRunnerReturnsTheChildText(t *testing.T) {
	text, err := Runner{Path: script(t, "cat >/dev/null; printf 'paper text'")}.Text(context.Background(), []byte("%PDF-1.7"))
	if err != nil || text != "paper text" {
		t.Fatalf("%q %v", text, err)
	}
}

// The child must not see the worker's database URL or provider key.
func TestRunnerGivesTheChildNoEnvironment(t *testing.T) {
	t.Setenv("DEEPSEEK_API_KEY", "secret-for-test")
	text, err := Runner{Path: script(t, "cat >/dev/null; /usr/bin/env; printf end")}.Text(context.Background(), []byte("%PDF-1.7"))
	if err != nil || strings.Contains(text, "secret-for-test") || strings.Contains(text, "DEEPSEEK") {
		t.Fatalf("%q %v", text, err)
	}
}

func TestRunnerFailsClosed(t *testing.T) {
	for name, body := range map[string]string{
		"crash":        "exit 3",
		"no output":    "cat >/dev/null",
		"too much":     "cat >/dev/null; head -c 100000 /dev/zero | tr '\\0' a",
		"invalid utf8": "cat >/dev/null; printf '\\377\\376'",
	} {
		if _, err := (Runner{Path: script(t, body)}).Text(context.Background(), []byte("%PDF-1.7")); !errors.Is(err, ErrUnavailable) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := (Runner{}).Text(context.Background(), []byte("%PDF-1.7")); !errors.Is(err, ErrUnavailable) {
		t.Errorf("no binary: %v", err)
	}
	if _, err := (Runner{Path: "/bin/cat"}).Text(context.Background(), make([]byte, MaxPDFBytes+1)); !errors.Is(err, ErrUnavailable) {
		t.Errorf("oversized input: %v", err)
	}
}

func TestRunnerKillsASlowChild(t *testing.T) {
	start := time.Now()
	_, err := Runner{Path: script(t, "exec sleep 30"), Timeout: 200 * time.Millisecond}.Text(context.Background(), nil)
	if !errors.Is(err, ErrUnavailable) || time.Since(start) > 5*time.Second {
		t.Fatalf("%v after %v", err, time.Since(start))
	}
}

func TestRunnerReportsTheCallersCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := (Runner{Path: script(t, "exec sleep 30")}).Text(ctx, nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("%v", err)
	}
}

// The real child binary reads a PDF end to end.
func TestChildBinaryExtractsAPDF(t *testing.T) {
	if testing.Short() {
		t.Skip("builds cmd/pdftext")
	}
	binary := filepath.Join(t.TempDir(), "pdftext")
	build := exec.Command("go", "build", "-o", binary, "../../cmd/pdftext")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	runner := Runner{Path: binary}
	text, err := runner.Text(context.Background(), minimalPDF("Paper about graph networks"))
	if err != nil || text != "Paper about graph networks" {
		t.Fatalf("%q %v", text, err)
	}
	if _, err := runner.Text(context.Background(), []byte("%PDF-1.7\ngarbage")); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("garbage: %v", err)
	}
}

package main

import (
	"io"
	"testing"
)

func TestInvalidCutoffStopsBeforeDatabaseAccess(t *testing.T) {
	t.Setenv("DATABASE_URL", "invalid synthetic database must not be accessed")
	for _, args := range [][]string{nil, {"-cutoff", "invalid"}, {"-cutoff", "2026-12-21T12:00:00Z", "unexpected"}} {
		if err := run(args, io.Discard); err == nil || err.Error() != "valid -cutoff is required; no positional arguments" {
			t.Fatal(args, err)
		}
	}
}

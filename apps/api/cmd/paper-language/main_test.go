package main

import "testing"

func TestRejectUnboundedOrUnexpectedBatchBeforeDatabaseAccess(t *testing.T) {
	t.Setenv("DATABASE_URL", "invalid synthetic URL must never be used")
	for _, args := range [][]string{{"-limit", "0"}, {"-limit", "151"}, {"-after-id", "-1"}, {"unexpected"}} {
		if err := run(args); err == nil || err.Error() != "invalid paper language batch arguments" {
			t.Fatalf("%v: %v", args, err)
		}
	}
}

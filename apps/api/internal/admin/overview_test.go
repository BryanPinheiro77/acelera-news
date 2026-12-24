package admin

import (
	"encoding/json"
	"testing"
)

func TestBoundWithheldStopsAtCountAndReportsPartial(t *testing.T) {
	items := make([]WithheldItem, MaxWithheld+1)
	kept, partial, err := boundWithheld(items)
	if err != nil || !partial || len(kept) != MaxWithheld {
		t.Fatalf("kept=%d partial=%v err=%v", len(kept), partial, err)
	}
	kept, partial, err = boundWithheld(items[:MaxWithheld])
	if err != nil || partial || len(kept) != MaxWithheld {
		t.Fatalf("kept=%d partial=%v err=%v", len(kept), partial, err)
	}
	encoded, _ := json.Marshal(kept)
	if len(encoded) > MaxWithheldBytes {
		t.Fatalf("encoded %d bytes", len(encoded))
	}
}

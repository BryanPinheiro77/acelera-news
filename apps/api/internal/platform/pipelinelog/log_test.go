package pipelinelog

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"
	"time"
)

func TestRecordUsesOnlyControlledLabels(t *testing.T) {
	var output bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&output, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	hostile := "postgres://private:secret@example.invalid/article-body"
	Record(ctx, hostile, hostile, time.Now().Add(-time.Second))
	Record(ctx, "collection", ErrorOutcome(fmt.Errorf("%s: %w", hostile, context.Canceled)), time.Now())
	Record(ctx, "provider_finish", ErrorOutcome(errors.New(hostile)), time.Now())
	Record(ctx, "verification", "source_attributed", time.Now())

	if strings.Contains(output.String(), hostile) {
		t.Fatal("untrusted fields reached structured logs")
	}
	decoder := json.NewDecoder(&output)
	for _, want := range [][2]string{{"other", "other"}, {"collection", "canceled"}, {"provider_finish", "failed"}, {"verification", "source_attributed"}} {
		var event map[string]any
		if err := decoder.Decode(&event); err != nil {
			t.Fatal(err)
		}
		if len(event) != 6 || event["stage"] != want[0] || event["outcome"] != want[1] ||
			event["msg"] != "pipeline operation" || event["duration_ms"] == nil {
			t.Fatalf("unexpected structured event: %v", event)
		}
	}
}

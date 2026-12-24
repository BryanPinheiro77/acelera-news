package publication

import (
	"bytes"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"testing"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/evidenceretrieval"
)

func TestCheckFailureLogNamesTheStageAndBoundsTheError(t *testing.T) {
	var out bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&out, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })

	search := errors.New("DeepSeek request failed: invalid_response " + strings.Repeat("é", 400))
	logCheckFailure(7, "attempt-1", "retrieval_failure", retrievalStage(search, false), search)
	logCheckFailure(8, "attempt-2", "retrieval_failure", retrievalStage(evidenceretrieval.ErrNoEvidence, true), evidenceretrieval.ErrNoEvidence)

	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 2 {
		t.Fatalf("got %d log lines", len(lines))
	}
	var first, second map[string]any
	if json.Unmarshal([]byte(lines[0]), &first) != nil || json.Unmarshal([]byte(lines[1]), &second) != nil {
		t.Fatal("log lines are not JSON")
	}
	if first["level"] != "WARN" || first["stage"] != "retrieve" || first["article_id"] != float64(7) || first["reason"] != "retrieval_failure" {
		t.Fatalf("operational failure: %v", first)
	}
	if detail := first["error"].(string); len([]rune(detail)) != 300 || !strings.HasPrefix(detail, "DeepSeek request failed: invalid_response") {
		t.Fatalf("error detail not bounded: %d runes", len([]rune(detail)))
	}
	if second["level"] != "INFO" || second["stage"] != "no_evidence" {
		t.Fatalf("no evidence: %v", second)
	}
}

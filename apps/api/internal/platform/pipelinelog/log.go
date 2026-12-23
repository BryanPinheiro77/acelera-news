// Package pipelinelog records operation outcomes using bounded log attributes.
package pipelinelog

import (
	"context"
	"errors"
	"log/slog"
	"time"
)

func ErrorOutcome(err error) string {
	switch {
	case err == nil:
		return "completed"
	case errors.Is(err, context.Canceled):
		return "canceled"
	case errors.Is(err, context.DeadlineExceeded):
		return "timeout"
	default:
		return "failed"
	}
}

// Record emits only fixed labels and elapsed time. It never accepts or
// serializes the source, request, result, error, or context values.
func Record(ctx context.Context, stage, outcome string, started time.Time) {
	switch stage {
	case "collection", "verification", "publication", "translation", "provider_reserve", "provider_finish":
	default:
		stage = "other"
	}
	switch outcome {
	case "completed", "published", "withheld", "withdrawn", "refused", "ignored", "reused", "ready",
		"failed", "budget_denied", "halted", "uncertain", "canceled", "timeout", "out_of_scope", "source_attributed":
	default:
		outcome = "other"
	}
	slog.LogAttrs(ctx, slog.LevelInfo, "pipeline operation",
		slog.String("stage", stage), slog.String("outcome", outcome), slog.Int64("duration_ms", time.Since(started).Milliseconds()))
}

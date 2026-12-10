package verificationhistory_test

import (
	"bytes"
	"sync"
	"testing"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/articles"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/verification"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/verificationhistory"
)

func TestImmutableCaptureAndRetryAfterArticleChange(t *testing.T) {
	s, ctx, id, candidate := fixture(t)
	c, err := s.Begin(ctx, "capture", id, versions())
	must(t, err)
	if c.Input.ContentVersion != 1 || c.Input.Title != candidate.Title || len(c.ContentHash) != 32 || c.OriginalURL != candidate.URL || c.SourceID != "infoq" || c.PublishedAt != nil || c.PolicyVersion != verification.PolicyVersion {
		t.Fatal("capture lost input/provenance/version metadata")
	}
	snapshot, err := c.Input.SnapshotID()
	must(t, err)
	if c.InputSnapshot != snapshot {
		t.Fatal("capture is not bound to the displayed metadata")
	}
	candidate.Title = "Synthetic new capture version."
	_, err = (articles.Store{Pool: s.Pool}).Save(ctx, "infoq", []articles.Candidate{candidate}, time.Now().UTC(), 0, 0)
	must(t, err)
	old, err := s.Begin(ctx, "capture", id, versions())
	must(t, err)
	if old.Input != c.Input || !bytes.Equal(old.ContentHash, c.ContentHash) || !old.CapturedAt.Equal(c.CapturedAt) {
		t.Fatal("replayed capture changed its input")
	}
	fresh, err := s.Begin(ctx, "fresh-capture", id, versions())
	must(t, err)
	if fresh.Input.ContentVersion != 2 || fresh.InputSnapshot == c.InputSnapshot {
		t.Fatal("new attempt did not capture the new version")
	}
	v := versions()
	v.AssessmentPrompt = "synthetic-other-prompt"
	_, err = s.Begin(ctx, "capture", id, v)
	want(t, err, verificationhistory.ErrConflict)
	for _, query := range []string{
		`UPDATE verification_attempts SET title=title`,
		`DELETE FROM verification_attempts`,
		`TRUNCATE verification_attempts,verification_results`,
	} {
		if _, err := s.Pool.Exec(ctx, query); err == nil {
			t.Fatal("capture mutation allowed")
		}
	}
}

func TestConcurrentInputCaptureIsSingleUse(t *testing.T) {
	s, ctx, id, _ := fixture(t)
	results := make(chan error, 12)
	var wg sync.WaitGroup
	for range 12 {
		wg.Go(func() { _, err := s.Begin(ctx, "shared-input", id, versions()); results <- err })
	}
	wg.Wait()
	close(results)
	for err := range results {
		must(t, err)
	}
	var count int
	must(t, s.Pool.QueryRow(ctx, `SELECT count(*) FROM verification_attempts`).Scan(&count))
	if count != 1 {
		t.Fatal("concurrent capture created multiple inputs")
	}
}

package collection

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/articles"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/sources"
)

type recordingRepository struct{ saved, failed bool }

func (*recordingRepository) AdmitSource(context.Context, sources.Source) error { return nil }
func (r *recordingRepository) Save(_ context.Context, _ string, items []articles.Candidate, _ time.Time, _, _ int) (articles.Counts, error) {
	r.saved = true
	return articles.Counts{Inserted: len(items)}, nil
}
func (r *recordingRepository) RecordFailure(context.Context, string, time.Time) error {
	r.failed = true
	return nil
}

func TestCollectionDryRunAndFailureRecording(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/failure" {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write([]byte(rssFixture))
	}))
	defer server.Close()
	source, _ := sources.Find("infoq")
	source.FeedURL = server.URL
	fetcher := Fetcher{Client: server.Client()}
	report, err := Collect(context.Background(), source, fetcher, nil)
	if err != nil || !report.DryRun || report.Accepted != 1 || report.Published != 0 || report.Counts != nil {
		t.Fatalf("dry run: %+v %v", report, err)
	}
	repository := &recordingRepository{}
	report, err = Collect(context.Background(), source, fetcher, repository)
	if err != nil || !repository.saved || report.DryRun || report.Counts.Inserted != 1 {
		t.Fatalf("collection: %+v %v", report, err)
	}
	source.FeedURL = server.URL + "/failure"
	repository = &recordingRepository{}
	if _, err := Collect(context.Background(), source, fetcher, repository); err == nil || !repository.failed || repository.saved {
		t.Fatal("fetch failure did not leave a failed run without saving candidates")
	}
}

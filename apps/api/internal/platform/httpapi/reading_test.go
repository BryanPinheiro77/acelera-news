package httpapi

import (
	"context"
	"errors"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/articles"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/reading"
)

func TestReadingHTTPBoundary(t *testing.T) {
	for _, tc := range []struct {
		path string
		err  error
		code int
	}{
		{"/v1/articles/1/reading?language=en&choice=original", nil, 200},
		{"/v1/articles/1/reading", articles.ErrNotFound, 404},
		{"/v1/articles/1/reading", reading.ErrPreference, 400},
		{"/v1/articles/1/reading", errors.New("secret connection"), 503},
		{"/v1/articles/0/reading", nil, 400},
		{"/v1/articles/nope/reading", nil, 400},
		{"/v1/articles/1/reading?scope=full_text", nil, 400},
		{"/v1/articles/1/reading?language=en&language=es", nil, 400},
	} {
		t.Run(tc.path+strconv.Itoa(tc.code), func(t *testing.T) {
			h := NewHandler(nil, nil, func(ctx context.Context, id int64, platform, choice string) (reading.Document, error) {
				deadline, ok := ctx.Deadline()
				if !ok || time.Until(deadline) > 2*time.Second || id != 1 {
					t.Fatal("unbounded or invalid read")
				}
				return reading.Document{ID: 1}, tc.err
			})
			r := httptest.NewRecorder()
			h.ServeHTTP(r, httptest.NewRequest("GET", tc.path, nil))
			if r.Code != tc.code || r.Header().Get("Cache-Control") != "no-store" || strings.Contains(r.Body.String(), "secret") {
				t.Fatalf("%d %s", r.Code, r.Body.String())
			}
		})
	}
}

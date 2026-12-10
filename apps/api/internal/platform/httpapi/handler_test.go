package httpapi

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestLivenessDoesNotDependOnDatabase(t *testing.T) {
	handler := NewHandler(func(context.Context) error {
		t.Fatal("liveness must not query the database")
		return nil
	}, nil, nil)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", response.Code)
	}
}

func TestReadiness(t *testing.T) {
	for _, test := range []struct {
		name     string
		err      error
		wantCode int
		wantBody string
	}{
		{"connected", nil, http.StatusOK, `{"status":"ready"}`},
		{"disconnected", errors.New("sensitive connection details"), http.StatusServiceUnavailable, `{"status":"unavailable"}`},
	} {
		t.Run(test.name, func(t *testing.T) {
			handler := NewHandler(func(ctx context.Context) error {
				deadline, ok := ctx.Deadline()
				if !ok || time.Until(deadline) > 2*time.Second {
					t.Fatal("database check must have a bounded deadline")
				}
				return test.err
			}, nil, nil)
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/readyz", nil))
			if response.Code != test.wantCode || strings.TrimSpace(response.Body.String()) != test.wantBody {
				t.Fatalf("got %d %s, want %d %s", response.Code, response.Body.String(), test.wantCode, test.wantBody)
			}
			if response.Header().Get("Content-Type") != "application/json" {
				t.Fatal("readiness response must be JSON")
			}
		})
	}
}

func TestReadinessPropagatesCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	handler := NewHandler(func(ctx context.Context) error { return ctx.Err() }, nil, nil)
	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/readyz", nil).WithContext(ctx)
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", response.Code)
	}
}

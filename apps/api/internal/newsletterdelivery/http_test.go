package newsletterdelivery

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHTTPRejectsUnsafeConsentAndGETHasNoSideEffects(t *testing.T) {
	handler := Handler(New(nil, nil, ""), "https://fixture.invalid")
	for _, tc := range []struct {
		method, path, origin, body string
		status                     int
	}{
		{"GET", "confirm", "", "", 405},
		{"POST", "subscribe", "https://evil.invalid", `{"email":"r@fixture.invalid","consent":true}`, 403},
		{"POST", "subscribe", "https://fixture.invalid", `{"email":"r@fixture.invalid","consent":false}`, 400},
		{"POST", "subscribe", "https://fixture.invalid", `{"email":"r@fixture.invalid","email":"q@fixture.invalid","consent":true}`, 400},
		{"POST", "subscribe", "https://fixture.invalid", `{"email":"r@fixture.invalid","consent":true,"extra":true}`, 400},
		{"POST", "subscribe", "https://fixture.invalid", `{"email":"r@fixture.invalid","consent":true}`, 503},
		{"POST", "confirm", "https://fixture.invalid", `{"token":null}`, 400},
		{"POST", "unsubscribe", "https://fixture.invalid", `{"token":"bad"}`, 400},
	} {
		r := httptest.NewRequest(tc.method, "/v1/newsletter/"+tc.path, strings.NewReader(tc.body))
		r.Header.Set("Origin", tc.origin)
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != tc.status {
			t.Fatal(tc.path, tc.body, w.Code, w.Body.String())
		}
	}
	r := httptest.NewRequest(http.MethodGet, "/v1/newsletter/status", nil)
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, r)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"enabled":false`) {
		t.Fatal("disabled status missing")
	}
}

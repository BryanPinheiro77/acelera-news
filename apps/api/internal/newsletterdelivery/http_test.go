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

func TestGlobalSubscriptionLimiterRemainsIndependentOfAddress(t *testing.T) {
	handler := Handler(New(nil, nil, ""), "https://fixture.invalid")
	for n := range 62 {
		email := "first@fixture.invalid"
		if n%2 == 1 {
			email = "other@fixture.invalid"
		}
		r := httptest.NewRequest("POST", "/v1/newsletter/subscribe", strings.NewReader(`{"email":"`+email+`","consent":true}`))
		r.Header.Set("Origin", "https://fixture.invalid")
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		want := 503
		if n >= 60 {
			want = 429
		}
		if w.Code != want {
			t.Fatal(n, w.Code)
		}
		if n >= 60 && w.Header().Get("Retry-After") != "60" {
			t.Fatal("global limit lost retry delay")
		}
	}
}

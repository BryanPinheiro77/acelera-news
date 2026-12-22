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

// SITE_URL may end in a slash; browsers send the bare origin.
func TestHandlerAcceptsTheCanonicalSiteOrigin(t *testing.T) {
	for _, configured := range []string{"https://fixture.invalid/", "https://fixture.invalid", "https://FIXTURE.invalid", "https://fixture.invalid:443/"} {
		handler := Handler(New(nil, nil, ""), configured)
		for origin, want := range map[string]int{"https://fixture.invalid": 503, "https://fixture.invalid/": 403, "https://foreign.invalid": 403} {
			r := httptest.NewRequest("POST", "/v1/newsletter/subscribe", strings.NewReader(`{"email":"reader@fixture.invalid","consent":true}`))
			r.Header.Set("Origin", origin)
			r.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, r)
			if w.Code != want {
				t.Fatalf("configured %q, origin %q: %d, want %d", configured, origin, w.Code, want)
			}
		}
	}
}

func TestSiteOriginMatchesBrowserOrigins(t *testing.T) {
	for raw, want := range map[string]string{
		"https://Site.Fixture.Invalid/":      "https://site.fixture.invalid",
		"https://site.fixture.invalid:443":   "https://site.fixture.invalid",
		"https://site.fixture.invalid:8443/": "https://site.fixture.invalid:8443",
		"https://[::1]/":                     "https://[::1]",
		"https://[2001:DB8::1]:8443":         "https://[2001:db8::1]:8443",
		"https://[::1]:443/":                 "https://[::1]",
	} {
		if got, err := siteOrigin(raw); err != nil || got != want {
			t.Fatalf("%s: %q %v", raw, got, err)
		}
	}
}

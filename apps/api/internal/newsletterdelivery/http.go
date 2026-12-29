package newsletterdelivery

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"sync"
	"time"
	"unicode/utf8"
)

// Handler exposes only consent actions, never edition preparation or sending.
// The global limiter is bounded memory and complements durable address/day caps.
func Handler(s *Service, origin string) http.Handler {
	// Browsers send the bare origin; SITE_URL may end in a slash.
	if canonical, err := siteOrigin(origin); err == nil {
		origin = canonical
	}
	var mu sync.Mutex
	window := time.Now()
	requests := 0
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/newsletter/status", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(struct {
			Enabled bool `json:"enabled"`
		}{s.Enabled()})
	})
	for _, action := range []string{"subscribe", "confirm", "unsubscribe"} {
		mux.HandleFunc("POST /v1/newsletter/"+action, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "no-store")
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Referrer-Policy", "no-referrer")
			fail := func(status int, code string) {
				w.WriteHeader(status)
				_ = json.NewEncoder(w).Encode(map[string]string{"error": code})
			}
			if origin == "" || r.Header.Get("Origin") != origin {
				fail(403, "invalid_origin")
				return
			}
			mu.Lock()
			if time.Since(window) >= time.Minute {
				window = time.Now()
				requests = 0
			}
			requests++
			limited := requests > 60
			mu.Unlock()
			if limited {
				w.Header().Set("Retry-After", "60")
				fail(429, "rate_limited")
				return
			}
			media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
			if err != nil || media != "application/json" {
				fail(415, "invalid_content_type")
				return
			}
			raw, err := io.ReadAll(io.LimitReader(r.Body, 2049))
			if err != nil || len(raw) > 2048 || !utf8.Valid(raw) {
				fail(400, "invalid_request")
				return
			}
			fields, err := requestFields(raw)
			if err != nil {
				fail(400, "invalid_request")
				return
			}
			var token, email string
			var consent bool
			if action == "subscribe" {
				if len(fields) != 2 || json.Unmarshal(fields["email"], &email) != nil || json.Unmarshal(fields["consent"], &consent) != nil || !consent {
					fail(400, "invalid_request")
					return
				}
				if _, err = NormalizeEmail(email); err != nil {
					fail(400, "invalid_request")
					return
				}
				err = s.Subscribe(r.Context(), email, consent)
				// A valid request is not a promise that mail was sent. Limits and
				// operational outcomes must not disclose whether this address was
				// already active. The pre-lookup global limiter remains separate.
				if err != nil && !errors.Is(err, ErrDisabled) && !errors.Is(err, ErrInvalid) {
					err = nil
				}
			} else {
				if len(fields) != 1 || json.Unmarshal(fields["token"], &token) != nil {
					fail(400, "invalid_request")
					return
				}
				if _, err = tokenHash(token); err != nil {
					fail(400, "invalid_token")
					return
				}
				if action == "confirm" {
					err = s.Confirm(r.Context(), token)
				} else {
					err = s.Unsubscribe(r.Context(), token)
				}
			}
			switch {
			case err == nil:
				w.WriteHeader(http.StatusAccepted)
				_, _ = w.Write([]byte(`{"status":"accepted"}`))
			case errors.Is(err, ErrToken):
				fail(400, "invalid_token")
			case errors.Is(err, ErrLimit):
				w.Header().Set("Retry-After", "60")
				fail(429, "rate_limited")
			default:
				fail(503, "unavailable")
			}
		})
	}
	return mux
}

func requestFields(raw []byte) (map[string]json.RawMessage, error) {
	d := json.NewDecoder(bytes.NewReader(raw))
	start, err := d.Token()
	if err != nil || start != json.Delim('{') {
		return nil, ErrInvalid
	}
	fields := map[string]json.RawMessage{}
	for d.More() {
		name, err := d.Token()
		if err != nil {
			return nil, ErrInvalid
		}
		key, ok := name.(string)
		if !ok || fields[key] != nil {
			return nil, ErrInvalid
		}
		var value json.RawMessage
		if d.Decode(&value) != nil || bytes.Equal(value, []byte("null")) {
			return nil, ErrInvalid
		}
		fields[key] = value
	}
	if _, err = d.Token(); err != nil || d.Decode(new(any)) != io.EOF {
		return nil, ErrInvalid
	}
	return fields, nil
}

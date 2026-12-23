package admin

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/platform/httpapi"
)

// Handler serves /v1/admin/ for the Next.js server only: the API port is not
// published (ADR 0038), and the session token travels in Authorization, never
// in a cookie, so a browser cannot replay it here. A disabled panel is 404.
func Handler(auth Auth, overview func(context.Context) (Overview, error)) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/admin/login", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Password string `json:"password"`
		}
		decoder := json.NewDecoder(io.LimitReader(r.Body, 2048))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&body); err != nil || body.Password == "" {
			fail(w, http.StatusBadRequest, "invalid_request")
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()
		token, err := auth.Login(ctx, ClientKey(r.Header.Get(httpapi.ClientHeader)), body.Password)
		if err != nil {
			failure(w, err)
			return
		}
		write(w, http.StatusOK, struct {
			Token string `json:"token"`
		}{token})
	})
	mux.HandleFunc("POST /v1/admin/logout", func(w http.ResponseWriter, r *http.Request) {
		if err := auth.Logout(r.Context(), bearer(r)); err != nil {
			failure(w, err)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("GET /v1/admin/overview", func(w http.ResponseWriter, r *http.Request) {
		if err := auth.Authorize(r.Context(), bearer(r)); err != nil {
			failure(w, err)
			return
		}
		view, err := overview(r.Context())
		if err != nil {
			failure(w, ErrUnavailable)
			return
		}
		write(w, http.StatusOK, view)
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !auth.Enabled() {
			fail(w, http.StatusNotFound, "not_found")
			return
		}
		mux.ServeHTTP(w, r)
	})
}

// bearer returns the token of a "Bearer" Authorization header, or "" for any
// other scheme or a bare value, which Authorize refuses.
func bearer(r *http.Request) string {
	token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok {
		return ""
	}
	return token
}

func failure(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrInvalid), errors.Is(err, ErrUnauthorized):
		fail(w, http.StatusUnauthorized, "unauthorized")
	case errors.Is(err, ErrLimited):
		w.Header().Set("Retry-After", "900")
		fail(w, http.StatusTooManyRequests, "rate_limited")
	case errors.Is(err, ErrDisabled):
		fail(w, http.StatusNotFound, "not_found")
	default:
		fail(w, http.StatusServiceUnavailable, "unavailable")
	}
}

func fail(w http.ResponseWriter, code int, message string) {
	write(w, code, struct {
		Error string `json:"error"`
	}{message})
}

func write(w http.ResponseWriter, code int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(value)
}

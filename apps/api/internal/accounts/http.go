package accounts

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"
)

// Handler is for the private Next.js-to-Go boundary. Browser cookies are handled by Next.js.
func (s *Service) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/accounts/register", func(w http.ResponseWriter, r *http.Request) {
		if s.mailer == nil {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("POST /v1/accounts/register", s.registerHTTP)
	mux.HandleFunc("POST /v1/accounts/verify", s.verifyHTTP)
	mux.HandleFunc("POST /v1/accounts/login", s.loginHTTP)
	mux.HandleFunc("POST /v1/accounts/logout", s.logoutHTTP)
	mux.HandleFunc("POST /v1/accounts/password/request-reset", s.requestResetHTTP)
	mux.HandleFunc("POST /v1/accounts/password/reset", s.resetPasswordHTTP)
	mux.HandleFunc("POST /v1/accounts/password/change", s.changePasswordHTTP)
	mux.HandleFunc("POST /v1/accounts/delete", s.deleteAccountHTTP)
	mux.HandleFunc("GET /v1/accounts/session", s.sessionHTTP)
	mux.HandleFunc("POST /v1/accounts/session", s.refreshHTTP)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if !s.clients.allow(w, r) {
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()
		select {
		case s.work <- struct{}{}:
			defer func() { <-s.work }()
		default:
			writeStatus(w, errLimited, 0)
			return
		}
		mux.ServeHTTP(w, r.WithContext(ctx))
	})
}

func decode(w http.ResponseWriter, r *http.Request, dest any) bool {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192))
	decoder.DisallowUnknownFields()
	if decoder.Decode(dest) != nil || decoder.Decode(new(any)) != io.EOF {
		writeStatus(w, errInvalid, 0)
		return false
	}
	return true
}

func writeStatus(w http.ResponseWriter, err error, success int) {
	switch {
	case err == nil:
		w.WriteHeader(success)
	case errors.Is(err, errInvalid):
		w.WriteHeader(http.StatusBadRequest)
	case errors.Is(err, errDenied):
		w.WriteHeader(http.StatusUnauthorized)
	case errors.Is(err, errBreached):
		w.WriteHeader(http.StatusUnprocessableEntity)
	case errors.Is(err, errLimited):
		w.Header().Set("Retry-After", "60")
		w.WriteHeader(http.StatusTooManyRequests)
	case errors.Is(err, errDisabled):
		w.WriteHeader(http.StatusNotFound)
	default:
		w.WriteHeader(http.StatusServiceUnavailable)
	}
}

func writeJSON(w http.ResponseWriter, data map[string]string) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(data)
}

func bearer(r *http.Request) string {
	scheme, token, ok := strings.Cut(r.Header.Get("Authorization"), " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") {
		return ""
	}
	return token
}

func (s *Service) registerHTTP(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Email  string `json:"email"`
		Locale string `json:"locale"`
	}
	if decode(w, r, &input) {
		writeStatus(w, s.register(r.Context(), input.Email, input.Locale), http.StatusAccepted)
	}
}

func (s *Service) verifyHTTP(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Token    string `json:"token"`
		Password string `json:"password"`
	}
	if decode(w, r, &input) {
		writeStatus(w, s.verifyEmail(r.Context(), input.Token, input.Password), http.StatusNoContent)
	}
}

func (s *Service) loginHTTP(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if !decode(w, r, &input) {
		return
	}
	token, err := s.login(r.Context(), input.Email, input.Password)
	if err != nil {
		writeStatus(w, err, 0)
		return
	}
	writeJSON(w, map[string]string{"token": token})
}

func (s *Service) sessionHTTP(w http.ResponseWriter, r *http.Request) {
	email, err := s.session(r.Context(), bearer(r))
	if err != nil {
		writeStatus(w, err, 0)
		return
	}
	// writeJSON(w, map[string]string{"email": email})
	payload := map[string]string{"email": email}
	if s.canEraseNewsletter() {
		payload["newsletterErasure"] = "available"
	}
	writeJSON(w, payload)
}

func (s *Service) refreshHTTP(w http.ResponseWriter, r *http.Request) {
	writeStatus(w, s.refresh(r.Context(), bearer(r)), http.StatusNoContent)
}

func (s *Service) logoutHTTP(w http.ResponseWriter, r *http.Request) {
	writeStatus(w, s.logout(r.Context(), bearer(r)), http.StatusNoContent)
}

func (s *Service) requestResetHTTP(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Email  string `json:"email"`
		Locale string `json:"locale"`
	}
	if decode(w, r, &input) {
		writeStatus(w, s.requestPasswordReset(r.Context(), input.Email, input.Locale), http.StatusAccepted)
	}
}

func (s *Service) resetPasswordHTTP(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Token    string `json:"token"`
		Password string `json:"password"`
	}
	if decode(w, r, &input) {
		writeStatus(w, s.resetPassword(r.Context(), input.Token, input.Password), http.StatusNoContent)
	}
}

func (s *Service) changePasswordHTTP(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Current  string `json:"currentPassword"`
		Password string `json:"password"`
	}
	if !decode(w, r, &input) {
		return
	}
	token, err := s.changePassword(r.Context(), bearer(r), input.Current, input.Password)
	if err != nil {
		writeStatus(w, err, 0)
		return
	}
	writeJSON(w, map[string]string{"token": token})
}

func (s *Service) deleteAccountHTTP(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Current     string `json:"currentPassword"`
		Confirm     bool   `json:"confirm"`
		Unsubscribe bool   `json:"unsubscribeNewsletter"`
	}
	if decode(w, r, &input) {
		writeStatus(w, s.deleteAccount(r.Context(), bearer(r), input.Current, input.Confirm, input.Unsubscribe), http.StatusNoContent)
	}
}

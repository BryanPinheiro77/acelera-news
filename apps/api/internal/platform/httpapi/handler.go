package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/articles"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/readinglanguage"
)

type databaseCheck func(context.Context) error

func NewHandler(check databaseCheck, list articleList, read articleRead, discovery ...articleDiscovery) http.Handler {
	var find articleDiscovery
	if len(discovery) > 0 {
		find = discovery[0]
	}
	return NewLocalizedHandler(check, list, read, find, nil, 0)
}

func NewLocalizedHandler(check databaseCheck, list articleList, read articleRead, find articleDiscovery, localized articleLocalization, maxConcurrentReads int) http.Handler {
	var slots readSlots
	var clients *clientLimiter
	// A configured server (maxConcurrentReads > 0) also limits each client
	// (issue #56); handler fixtures keep neither gate.
	if maxConcurrentReads > 0 {
		slots = make(readSlots, maxConcurrentReads)
		clients = newClientLimiter(time.Now)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/articles", clients.limit(func(w http.ResponseWriter, r *http.Request) {
		if len(r.URL.RawQuery) > maxReadQueryBytes {
			respond(w, http.StatusBadRequest, "invalid_query")
			return
		}
		query, err := url.ParseQuery(r.URL.RawQuery)
		if err != nil {
			respond(w, http.StatusBadRequest, "invalid_query")
			return
		}
		for key := range query {
			if key != "limit" && key != "before" && key != "area" && key != "topic" && key != "cursor" && key != "language" && key != "q" && key != "order" {
				respond(w, http.StatusBadRequest, "invalid_query")
				return
			}
		}
		var locale readinglanguage.Locale
		if query.Has("language") {
			values := query["language"]
			if len(values) != 1 {
				respond(w, http.StatusBadRequest, "invalid_query")
				return
			}
			preferences, err := readinglanguage.NewPreferences("").WithPlatform(values[0])
			if err != nil {
				respond(w, http.StatusBadRequest, "invalid_query")
				return
			}
			if localized == nil {
				respond(w, http.StatusServiceUnavailable, "unavailable")
				return
			}
			locale = preferences.Platform()
		}
		if query.Has("area") || query.Has("topic") || query.Has("cursor") || query.Has("q") || query.Has("order") {
			browse := find
			if locale != "" {
				browse = func(ctx context.Context, limit int, before articles.Position, filter articles.Filter) ([]articles.Article, error) {
					return localized(ctx, limit, before, filter, locale)
				}
			}
			discoveryHandler(browse, locale, slots, query)(w, r)
			return
		}
		load := list
		if locale != "" {
			load = func(ctx context.Context, limit int, before int64) ([]articles.Article, error) {
				return localized(ctx, limit, articles.Position{ID: before}, articles.Filter{}, locale)
			}
		}
		articleHandler(load, locale, slots, query)(w, r)
	}))
	mux.HandleFunc("GET /v1/articles/{id}/reading", clients.limit(readingHandler(read, slots)))
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		respond(w, http.StatusOK, "ok")
	})
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if err := check(ctx); err != nil {
			respond(w, http.StatusServiceUnavailable, "unavailable")
			return
		}
		respond(w, http.StatusOK, "ready")
	})
	return mux
}

func respond(w http.ResponseWriter, code int, status string) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(struct {
		Status string `json:"status"`
	}{Status: status})
}

package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"time"
)

type databaseCheck func(context.Context) error

func NewHandler(check databaseCheck, list articleList, read articleRead, discovery ...articleDiscovery) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/articles", func(w http.ResponseWriter, r *http.Request) {
		query, err := url.ParseQuery(r.URL.RawQuery)
		if err != nil || len(r.URL.RawQuery) > 2048 {
			respond(w, http.StatusBadRequest, "invalid_query")
			return
		}
		for key := range query {
			if key != "limit" && key != "before" && key != "area" && key != "topic" && key != "cursor" {
				respond(w, http.StatusBadRequest, "invalid_query")
				return
			}
		}
		if query.Has("area") || query.Has("topic") || query.Has("cursor") {
			var find articleDiscovery
			if len(discovery) > 0 {
				find = discovery[0]
			}
			discoveryHandler(find)(w, r)
			return
		}
		articleHandler(list)(w, r)
	})
	mux.HandleFunc("GET /v1/articles/{id}/reading", readingHandler(read))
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

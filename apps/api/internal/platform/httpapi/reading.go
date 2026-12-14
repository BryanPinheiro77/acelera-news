package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/articles"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/reading"
)

type articleRead func(context.Context, int64, string, string) (reading.Document, error)

func readingHandler(read articleRead, slots readSlots) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil || id < 1 {
			respond(w, 400, "invalid_id")
			return
		}
		if len(r.URL.RawQuery) > maxReadQueryBytes {
			respond(w, http.StatusBadRequest, "invalid_query")
			return
		}
		query, err := url.ParseQuery(r.URL.RawQuery)
		if err != nil {
			respond(w, 400, "invalid_query")
			return
		}
		for key, values := range query {
			if (key != "language" && key != "choice") || len(values) != 1 {
				respond(w, 400, "invalid_query")
				return
			}
		}
		platform := query.Get("language")
		if !query.Has("language") {
			platform = "pt-BR"
		}
		if read == nil {
			respond(w, 503, "unavailable")
			return
		}
		if !slots.acquire(w, r) {
			return
		}
		defer slots.release()
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		document, err := read(ctx, id, platform, query.Get("choice"))
		if errors.Is(err, reading.ErrPreference) {
			respond(w, 400, "invalid_preference")
			return
		}
		if errors.Is(err, articles.ErrNotFound) {
			respond(w, 404, "not_found")
			return
		}
		if err != nil {
			respond(w, 503, "unavailable")
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		_ = json.NewEncoder(w).Encode(document)
	}
}

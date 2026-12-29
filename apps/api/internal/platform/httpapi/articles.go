package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/articles"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/readinglanguage"
)

type articleList func(context.Context, int, int64) ([]articles.Article, error)
type articleLocalization func(context.Context, int, articles.Position, articles.Filter, readinglanguage.Locale) ([]articles.Article, error)

func articleHandler(list articleList, locale readinglanguage.Locale, slots readSlots, query url.Values) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		limit := 20
		if value := query.Get("limit"); value != "" {
			parsed, err := strconv.Atoi(value)
			if err != nil || parsed < 1 || parsed > 50 {
				respond(w, http.StatusBadRequest, "invalid_limit")
				return
			}
			limit = parsed
		}
		var before int64
		if value := query.Get("before"); value != "" {
			parsed, err := strconv.ParseInt(value, 10, 64)
			if err != nil || parsed < 1 {
				respond(w, http.StatusBadRequest, "invalid_cursor")
				return
			}
			before = parsed
		}
		if list == nil {
			respond(w, http.StatusServiceUnavailable, "unavailable")
			return
		}
		if !slots.acquire(w, r) {
			return
		}
		defer slots.release()
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		items, err := list(ctx, limit+1, before)
		if err != nil {
			respond(w, http.StatusServiceUnavailable, "unavailable")
			return
		}
		var next *string
		if len(items) > limit {
			items = items[:limit]
			cursor := strconv.FormatInt(items[len(items)-1].ID, 10)
			next = &cursor
		}
		if items == nil {
			items = []articles.Article{}
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		_ = json.NewEncoder(w).Encode(struct {
			Items  []articles.Article     `json:"items"`
			Next   *string                `json:"next_before"`
			Locale readinglanguage.Locale `json:"reading_language,omitempty"`
		}{items, next, locale})
	}
}

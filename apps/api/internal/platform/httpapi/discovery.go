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

type articleDiscovery func(context.Context, int, int64, articles.Filter) ([]articles.Article, error)

func discoveryHandler(list articleDiscovery, locale readinglanguage.Locale, slots readSlots, values url.Values) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		query, err := parseDiscoveryQuery(values)
		if err != "" {
			respond(w, http.StatusBadRequest, err)
			return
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
		items, loadErr := list(ctx, query.limit+1, query.before, query.filter)
		if loadErr != nil {
			respond(w, http.StatusServiceUnavailable, "unavailable")
			return
		}
		var next *string
		if len(items) > query.limit {
			items = items[:query.limit]
			cursor := articles.EncodeCursor(query.filter, items[len(items)-1].ID)
			next = &cursor
		}
		if items == nil {
			items = []articles.Article{}
		}
		// Every retained row can continue a trimmed refresh window without the
		// browser synthesizing opaque cursors or skipping unread older rows.
		for i := range items {
			items[i].CursorAfter = articles.EncodeCursor(query.filter, items[i].ID)
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		_ = json.NewEncoder(w).Encode(struct {
			Items  []articles.Article     `json:"items"`
			Legacy *string                `json:"next_before"`
			Next   *string                `json:"next_cursor"`
			Locale readinglanguage.Locale `json:"reading_language,omitempty"`
		}{Items: items, Next: next, Locale: locale})
	}
}

type discoveryQuery struct {
	limit  int
	before int64
	filter articles.Filter
}

func parseDiscoveryQuery(values url.Values) (discoveryQuery, string) {
	result := discoveryQuery{limit: 20}
	var err error
	for key, entries := range values {
		if key != "topic" && key != "area" && key != "cursor" && key != "limit" && key != "language" && key != "q" {
			return result, "invalid_query"
		}
		if key != "topic" && (len(entries) != 1 || entries[0] == "") {
			return result, "invalid_query"
		}
	}
	if raw := values.Get("limit"); raw != "" {
		limit, err := strconv.Atoi(raw)
		if err != nil || limit < 1 || limit > 50 {
			return result, "invalid_limit"
		}
		result.limit = limit
	}
	result.filter, err = articles.AreaFilter(values.Get("area"), values["topic"])
	if err != nil {
		return result, "invalid_filter"
	}
	if values.Has("q") {
		if result.filter, err = result.filter.WithSearch(values.Get("q")); err != nil {
			return result, "invalid_search"
		}
	}
	result.before, err = articles.DecodeCursor(result.filter, values.Get("cursor"))
	if err != nil {
		return result, "invalid_cursor"
	}
	return result, ""
}

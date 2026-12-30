package httpapi

import (
	"net/http"
	"strconv"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/platform/clientlimit"
)

// Public reading limits per client (issue #56). A reader polls the feed once a
// minute and bursts while scrolling or opening stories; shared networks (mobile
// CGNAT, offices) put many readers behind one address, hence the headroom.
const (
	ClientRatePerMinute = 120
	ClientBurst         = 60
)

// ClientHeader is kept for callers that set the reader's address.
const ClientHeader = clientlimit.Header

type clientLimiter struct{ *clientlimit.Limiter }

func newClientLimiter(now func() time.Time) *clientLimiter {
	return &clientLimiter{clientlimit.New(ClientRatePerMinute, ClientBurst, now)}
}

// limit wraps a public reading handler with the per-client limit.
func (l *clientLimiter) limit(next http.HandlerFunc) http.HandlerFunc {
	if l == nil {
		return next
	}
	return func(w http.ResponseWriter, r *http.Request) {
		if ok, wait := l.Allow(clientlimit.Key(r)); !ok {
			w.Header().Set("Retry-After", strconv.Itoa(clientlimit.RetryAfter(wait)))
			respond(w, http.StatusTooManyRequests, "rate_limited")
			return
		}
		next(w, r)
	}
}

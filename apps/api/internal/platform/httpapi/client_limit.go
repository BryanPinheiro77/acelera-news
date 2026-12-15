package httpapi

import (
	"math"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"sync"
	"time"
)

// Public reading limits per client (issue #56). A reader polls the feed once a
// minute and bursts while scrolling or opening stories; shared networks (mobile
// CGNAT, offices) put many readers behind one address, hence the headroom.
const (
	ClientRatePerMinute = 120
	ClientBurst         = 60
	// maxTrackedClients bounds memory; idle full buckets are dropped first.
	maxTrackedClients = 100_000
)

// ClientHeader carries the reader's address from the Next.js server, which
// takes it from Caddy's X-Forwarded-For. The API port is not published, so
// only the web container can set it (ADR 0038). Without it, the TCP peer is
// the client, as in local development.
const ClientHeader = "X-Acelera-Client"

type bucket struct {
	tokens float64
	seen   time.Time
}

// clientLimiter is a per-process token bucket per client. One API replica
// runs on the VPS, so no shared store is needed.
type clientLimiter struct {
	mu      sync.Mutex
	now     func() time.Time
	rate    float64 // Tokens per second.
	burst   float64
	clients map[string]*bucket
}

func newClientLimiter(now func() time.Time) *clientLimiter {
	return &clientLimiter{now: now, rate: ClientRatePerMinute / 60.0, burst: ClientBurst, clients: map[string]*bucket{}}
}

// allow takes one token for key, or reports how long until one is available.
func (l *clientLimiter) allow(key string) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	b, ok := l.clients[key]
	if !ok {
		if len(l.clients) >= maxTrackedClients {
			l.sweep(now)
		}
		b = &bucket{tokens: l.burst, seen: now}
		l.clients[key] = b
	}
	b.tokens = math.Min(l.burst, b.tokens+now.Sub(b.seen).Seconds()*l.rate)
	b.seen = now
	if b.tokens >= 1 {
		b.tokens--
		return true, 0
	}
	return false, time.Duration((1 - b.tokens) / l.rate * float64(time.Second))
}

// sweep drops buckets that have refilled completely: forgetting them changes
// nothing. If every client is active, the oldest half is dropped, which only
// ever grants extra tokens and never blocks a reader.
func (l *clientLimiter) sweep(now time.Time) {
	refill := time.Duration(l.burst / l.rate * float64(time.Second))
	for key, b := range l.clients {
		if now.Sub(b.seen) >= refill {
			delete(l.clients, key)
		}
	}
	if len(l.clients) < maxTrackedClients {
		return
	}
	for key := range l.clients {
		if len(l.clients) < maxTrackedClients/2 {
			return
		}
		delete(l.clients, key)
	}
}

// clientKey groups IPv4 by address and IPv6 by /64, the block a single
// household or device usually holds. Invalid header values fall back to the
// TCP peer, so a malformed header cannot mint fresh buckets.
func clientKey(r *http.Request) string {
	if raw := r.Header.Get(ClientHeader); raw != "" {
		if addr, err := netip.ParseAddr(raw); err == nil {
			return keyFor(addr)
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	if addr, err := netip.ParseAddr(host); err == nil {
		return keyFor(addr)
	}
	return "unknown"
}

func keyFor(addr netip.Addr) string {
	addr = addr.Unmap()
	if addr.Is6() {
		prefix, _ := addr.Prefix(64)
		return prefix.String()
	}
	return addr.String()
}

// limit wraps a public reading handler with the per-client limit.
func (l *clientLimiter) limit(next http.HandlerFunc) http.HandlerFunc {
	if l == nil {
		return next
	}
	return func(w http.ResponseWriter, r *http.Request) {
		ok, wait := l.allow(clientKey(r))
		if !ok {
			seconds := int(math.Ceil(wait.Seconds()))
			if seconds < 1 {
				seconds = 1
			}
			w.Header().Set("Retry-After", strconv.Itoa(seconds))
			respond(w, http.StatusTooManyRequests, "rate_limited")
			return
		}
		next(w, r)
	}
}

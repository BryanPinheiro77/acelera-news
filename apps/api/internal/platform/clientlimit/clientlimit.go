// Package clientlimit holds per-client token buckets in process memory
// (issues #56 and #235). One API replica runs on the VPS (ADR 0038), so no
// shared store is needed, and no address is written to the database.
package clientlimit

import (
	"math"
	"net"
	"net/http"
	"net/netip"
	"sync"
	"time"
)

// Header carries the reader's address from the Next.js server, which takes it
// from Caddy's X-Forwarded-For. The API port is not published, so only the web
// container can set it (ADR 0038). Without it, the TCP peer is the client, as
// in local development.
const Header = "X-Acelera-Client"

// maxTracked bounds memory per limiter; idle full buckets are dropped first.
const maxTracked = 100_000

type bucket struct {
	tokens float64
	seen   time.Time
}

// Limiter is a token bucket per client key.
type Limiter struct {
	mu      sync.Mutex
	now     func() time.Time
	rate    float64 // Tokens per second.
	burst   float64
	clients map[string]*bucket
}

// New returns a limiter that refills perMinute tokens a minute up to burst.
func New(perMinute, burst float64, now func() time.Time) *Limiter {
	return &Limiter{now: now, rate: perMinute / 60, burst: burst, clients: map[string]*bucket{}}
}

// Allow takes one token for key, or reports how long until one is available.
func (l *Limiter) Allow(key string) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	b, ok := l.clients[key]
	if !ok {
		if len(l.clients) >= maxTracked {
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

// RetryAfter rounds a wait up to whole seconds, at least one.
func RetryAfter(wait time.Duration) int {
	return max(1, int(math.Ceil(wait.Seconds())))
}

// sweep drops buckets that have refilled completely: forgetting them changes
// nothing. If every client is active, the oldest half is dropped, which only
// ever grants extra tokens and never blocks a reader.
func (l *Limiter) sweep(now time.Time) {
	refill := time.Duration(l.burst / l.rate * float64(time.Second))
	for key, b := range l.clients {
		if now.Sub(b.seen) >= refill {
			delete(l.clients, key)
		}
	}
	if len(l.clients) < maxTracked {
		return
	}
	for key := range l.clients {
		if len(l.clients) < maxTracked/2 {
			return
		}
		delete(l.clients, key)
	}
}

// Key groups IPv4 by address and IPv6 by /64, the block a single household or
// device usually holds. Invalid header values fall back to the TCP peer, so a
// malformed header cannot mint fresh buckets.
func Key(r *http.Request) string {
	if raw := r.Header.Get(Header); raw != "" {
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

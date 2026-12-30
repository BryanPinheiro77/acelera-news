package clientlimit

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestClientLimiterBurstRefillAndRetryAfter(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	l := New(120, 60, func() time.Time { return now })
	for i := range 60 {
		if ok, _ := l.Allow("a"); !ok {
			t.Fatalf("request %d of the burst refused", i+1)
		}
	}
	ok, wait := l.Allow("a")
	if ok || wait != 500*time.Millisecond {
		t.Fatalf("burst exceeded: ok=%v wait=%v", ok, wait)
	}
	if ok, _ := l.Allow("b"); !ok {
		t.Fatal("another client shares the first client's bucket")
	}
	now = now.Add(time.Minute) // 120 tokens, capped at the burst.
	for range 60 {
		if ok, _ := l.Allow("a"); !ok {
			t.Fatal("bucket did not refill")
		}
	}
	if ok, _ := l.Allow("a"); ok {
		t.Fatal("refill exceeded the burst")
	}
}

func TestClientKeyGroupsIPv6AndRejectsForgedValues(t *testing.T) {
	request := func(header, remote string) *http.Request {
		r := httptest.NewRequest(http.MethodGet, "/v1/articles", nil)
		r.RemoteAddr = remote
		if header != "" {
			r.Header.Set(Header, header)
		}
		return r
	}
	for _, c := range []struct{ header, remote, want string }{
		{"203.0.113.7", "10.0.0.2:5000", "203.0.113.7"},
		{"2001:db8:1:2:aaaa::1", "10.0.0.2:5000", "2001:db8:1:2::/64"},
		{"2001:db8:1:2:bbbb::9", "10.0.0.2:5000", "2001:db8:1:2::/64"},
		{"::ffff:203.0.113.7", "10.0.0.2:5000", "203.0.113.7"},
		{"not-an-ip", "10.0.0.2:5000", "10.0.0.2"},
		{"", "198.51.100.4:443", "198.51.100.4"},
	} {
		if got := Key(request(c.header, c.remote)); got != c.want {
			t.Fatalf("%q via %q: got %q want %q", c.header, c.remote, got, c.want)
		}
	}
}

func TestSweepKeepsMemoryBounded(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	l := New(120, 60, func() time.Time { return now })
	for i := range maxTracked + 10 {
		l.Allow(string(rune(i)) + "k")
	}
	if len(l.clients) > maxTracked {
		t.Fatalf("tracked %d clients", len(l.clients))
	}
}

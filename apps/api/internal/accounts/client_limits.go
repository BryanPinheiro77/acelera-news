package accounts

import (
	"net/http"
	"strconv"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/platform/clientlimit"
)

// Per-client limits (#235), on top of the global per-operation budgets. They
// slow one address down without locking any account: a login that fails for
// someone else's address costs that address nothing.
const (
	// Email-sending requests: a burst of 3, then one every 10 minutes.
	emailRequestsPerMinute = 0.1
	emailRequestBurst      = 3
	// Sign-in, code redemption and password changes: 10 a minute.
	credentialRequestsPerMinute = 10
	credentialRequestBurst      = 10
)

type clientLimits struct {
	email, credential *clientlimit.Limiter
}

func newClientLimits(now func() time.Time) *clientLimits {
	return &clientLimits{
		email:      clientlimit.New(emailRequestsPerMinute, emailRequestBurst, now),
		credential: clientlimit.New(credentialRequestsPerMinute, credentialRequestBurst, now),
	}
}

// limiterFor returns the bucket a route draws from; session reads, refresh
// and logout are not limited per client.
func (c *clientLimits) limiterFor(r *http.Request) *clientlimit.Limiter {
	if c == nil || r.Method != http.MethodPost {
		return nil
	}
	switch r.URL.Path {
	case "/v1/accounts/register", "/v1/accounts/password/request-reset":
		return c.email
	case "/v1/accounts/login", "/v1/accounts/verify", "/v1/accounts/password/reset",
		"/v1/accounts/password/change", "/v1/accounts/delete":
		return c.credential
	}
	return nil
}

// allow answers 429 with Retry-After when the client's bucket is empty.
func (c *clientLimits) allow(w http.ResponseWriter, r *http.Request) bool {
	limiter := c.limiterFor(r)
	if limiter == nil {
		return true
	}
	ok, wait := limiter.Allow(clientlimit.Key(r))
	if !ok {
		w.Header().Set("Retry-After", strconv.Itoa(clientlimit.RetryAfter(wait)))
		w.WriteHeader(http.StatusTooManyRequests)
	}
	return ok
}

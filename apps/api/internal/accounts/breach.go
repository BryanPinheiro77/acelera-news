package accounts

import (
	"bufio"
	"context"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"
)

// errBreached refuses a new password that appears in known breaches (#235).
var errBreached = errors.New("password found in known breaches")

// BreachChecker reports whether a password appears in known breaches.
type BreachChecker interface {
	Breached(ctx context.Context, password string) (bool, error)
}

// WithBreachCheck refuses new passwords that a checker reports as breached.
// Without one, only the length rule applies.
func (s *Service) WithBreachCheck(checker BreachChecker) *Service {
	s.breach = checker
	return s
}

// checkNewPassword fails open: a slow or unavailable checker never blocks a
// sign-up, reset or change.
func (s *Service) checkNewPassword(ctx context.Context, password string) error {
	if s.breach == nil {
		return nil
	}
	checkCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	breached, err := s.breach.Breached(checkCtx, password)
	if err != nil {
		slog.Warn("breached password check unavailable; accepting the password")
		return nil
	}
	if breached {
		return errBreached
	}
	return nil
}

// PwnedPasswords queries the Have I Been Pwned range API with k-anonymity:
// only the first five hex characters of the SHA-1 leave the server, and
// padding hides the size of the answer.
type PwnedPasswords struct {
	endpoint string
	client   *http.Client
}

func NewPwnedPasswords() *PwnedPasswords {
	return &PwnedPasswords{endpoint: "https://api.pwnedpasswords.com/range/", client: &http.Client{
		Timeout:       2 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

func (p *PwnedPasswords) Breached(ctx context.Context, password string) (bool, error) {
	sum := sha1.Sum([]byte(password))
	digest := strings.ToUpper(hex.EncodeToString(sum[:]))
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, p.endpoint+digest[:5], nil)
	if err != nil {
		return false, err
	}
	request.Header.Set("Add-Padding", "true")
	request.Header.Set("User-Agent", "acelera-news-accounts")
	response, err := p.client.Do(request)
	if err != nil {
		return false, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return false, errors.New("breached password range unavailable")
	}
	// A padded range has roughly 800 to 1,000 lines of 35 hex characters plus a count.
	scanner := bufio.NewScanner(io.LimitReader(response.Body, 1<<20))
	for scanner.Scan() {
		suffix, count, ok := strings.Cut(strings.TrimSpace(scanner.Text()), ":")
		// Padding entries have a count of 0.
		if ok && strings.EqualFold(suffix, digest[5:]) && count != "0" {
			return true, nil
		}
	}
	return false, scanner.Err()
}

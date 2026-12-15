// Package evidenceretrieval separates directly retrieved documents from
// evidence eligibility. It does not assign a factual verdict.
package evidenceretrieval

import (
	"crypto/sha256"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/sources"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/verification"
)

const PolicyVersion = "direct-no-redirect-v1"

var (
	ErrPolicy     = errors.New("invalid evidence retrieval policy")
	ErrOrigin     = errors.New("evidence origin not observed directly")
	ErrLocation   = errors.New("evidence location not admitted")
	ErrRedirect   = errors.New("evidence redirects are not allowed")
	ErrTime       = errors.New("invalid evidence timestamps")
	ErrExpired    = errors.New("evidence observation expired")
	ErrRun        = errors.New("evidence belongs to another verification run")
	ErrExcerpt    = errors.New("invalid or changed evidence excerpt")
	ErrPermission = errors.New("evidence excerpt is not permitted")
)

type Origin uint8

const DirectOrigin Origin = 1

// Observation comes from the backend transport, never from model output. An
// unknown or provider-managed origin cannot be represented as DirectOrigin.
// Source dates are optional and use the zero value when absent.
type Observation struct {
	Origin       Origin
	RequestedURL string
	FinalURL     string
	Redirects    int
	ObservedAt   time.Time
	PublishedAt  time.Time
	ModifiedAt   time.Time
}

// Policy is supplied by the current verification run. AllowsExcerpt is a
// local rights decision over the exact text. Missing permission denies use.
type Policy struct {
	RunID         string
	Now           time.Time
	MaxAge        time.Duration
	AllowsExcerpt func(sources.EvidenceTarget, string) bool
}

type Reference struct {
	RunID         string
	PolicyVersion string
	Requested     sources.EvidenceTarget
	Final         sources.EvidenceTarget
	ObservedAt    time.Time
	PublishedAt   time.Time
	ModifiedAt    time.Time
	ExpiresAt     time.Time
	ExcerptSHA256 [sha256.Size]byte
}

// Deadline applies a current age limit without extending the original expiry.
func (r Reference) Deadline(maxAge time.Duration) time.Time {
	if current := r.ObservedAt.Add(maxAge); current.Before(r.ExpiresAt) {
		return current
	}
	return r.ExpiresAt
}

// Snapshot retains metadata and the digest of the permitted excerpt.
// The zero value cannot be revalidated as evidence.
type Snapshot struct{ reference Reference }

func (s Snapshot) Reference() Reference { return s.reference }

// Capture checks an origin observed by a trusted caller and binds the exact
// excerpt. The snapshot conveys retrieval eligibility for further assessment.
func Capture(policy Policy, project string, observed Observation, excerpt string) (Snapshot, error) {
	if err := policy.validate(); err != nil {
		return Snapshot{}, err
	}
	if observed.Origin != DirectOrigin || observed.FinalURL == "" {
		return Snapshot{}, ErrOrigin
	}
	if project == StoryProject {
		return Snapshot{}, ErrLocation // The article itself never counts as evidence.
	}
	if observed.Redirects != 0 {
		return Snapshot{}, ErrRedirect
	}
	requested, err := targetFor(project, observed.RequestedURL)
	if err != nil {
		return Snapshot{}, ErrLocation
	}
	final, err := targetFor(project, observed.FinalURL)
	if err != nil {
		return Snapshot{}, ErrLocation
	}
	if requested != final {
		return Snapshot{}, ErrRedirect
	}
	if !validTime(observed.ObservedAt) || observed.ObservedAt.After(policy.Now) ||
		(!observed.PublishedAt.IsZero() && !validTime(observed.PublishedAt)) ||
		(!observed.ModifiedAt.IsZero() && !validTime(observed.ModifiedAt)) {
		return Snapshot{}, ErrTime
	}
	expiresAt := observed.ObservedAt.Add(policy.MaxAge)
	if !validTime(expiresAt) {
		return Snapshot{}, ErrTime
	}
	if !policy.Now.Before(expiresAt) {
		return Snapshot{}, ErrExpired
	}
	if !validExcerpt(excerpt) {
		return Snapshot{}, ErrExcerpt
	}
	if !policy.AllowsExcerpt(final, excerpt) {
		return Snapshot{}, ErrPermission
	}
	return Snapshot{reference: Reference{
		RunID: policy.RunID, PolicyVersion: PolicyVersion,
		Requested: requested, Final: final, ObservedAt: observed.ObservedAt.UTC(),
		PublishedAt: observed.PublishedAt.UTC(), ModifiedAt: observed.ModifiedAt.UTC(),
		ExpiresAt: expiresAt.UTC(), ExcerptSHA256: sha256.Sum256([]byte(excerpt)),
	}}, nil
}

// Revalidate checks current admission, permission and age before assessment or
// publication. A new policy may shorten the lifetime but cannot extend it.
func (s Snapshot) Revalidate(policy Policy, excerpt string) error {
	if err := policy.validate(); err != nil {
		return err
	}
	ref := s.reference
	if ref.PolicyVersion != PolicyVersion {
		return ErrOrigin
	}
	if policy.RunID != ref.RunID {
		return ErrRun
	}
	if policy.Now.Before(ref.ObservedAt) {
		return ErrTime
	}
	if !policy.Now.Before(ref.Deadline(policy.MaxAge)) {
		return ErrExpired
	}
	// Capture requires both canonical targets to be equal. One registry
	// lookup rechecks that target and its original policy metadata.
	target, err := targetFor(ref.Final.Project, ref.Final.URL)
	if err != nil || target != ref.Final {
		return ErrLocation
	}
	if !validExcerpt(excerpt) || sha256.Sum256([]byte(excerpt)) != ref.ExcerptSHA256 {
		return ErrExcerpt
	}
	if !policy.AllowsExcerpt(target, excerpt) {
		return ErrPermission
	}
	return nil
}

func (p Policy) validate() error {
	if len(p.RunID) > 64 || strings.TrimSpace(p.RunID) == "" || !validTime(p.Now) || p.MaxAge <= 0 {
		return ErrPolicy
	}
	if p.AllowsExcerpt == nil {
		return ErrPermission
	}
	return nil
}

func validTime(t time.Time) bool {
	return !t.IsZero() && t.UTC().Year() >= 1 && t.UTC().Year() <= 9999
}

func validExcerpt(text string) bool {
	const max = verification.MaxEvidenceTextRunes
	return len(text) <= max*utf8.UTFMax && utf8.ValidString(text) &&
		utf8.RuneCountInString(text) <= max && strings.TrimSpace(text) != ""
}

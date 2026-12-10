// Package verificationhistory persists immutable offline verification history.
// It does not call a provider, publish, or certify the truth of an article.
package verificationhistory

import (
	"errors"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/verification"
)

var (
	ErrInvalid     = errors.New("invalid verification history input")
	ErrUnavailable = errors.New("verification history storage unavailable")
	ErrNotFound    = errors.New("verification history input not found")
	ErrConflict    = errors.New("verification attempt already has different history")
)

type Versions struct {
	ExtractionPrompt string
	AssessmentPrompt string
	Model            string
}

type Capture struct {
	AttemptID          string
	Input              verification.ExtractionInput
	ContentHash        []byte
	InputSnapshot      string
	Versions           Versions
	CapturedAt         time.Time
	SourceID           string
	OriginalURL        string
	OriginalLanguage   string
	PublishedAt        *time.Time
	ExtractionContract string
	AssessmentContract string
	PolicyVersion      string
}

type Result struct {
	AttemptID       string
	RequestSnapshot *string
	PolicyOutcome   string
	Reason          string
	Applicability   string
	ObservedVersion int
	CompletedAt     time.Time
}

func token(s string, version bool) bool {
	if len(s) < 1 || len(s) > 128 {
		return false
	}
	for _, r := range s {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_' || r == '-' || version && r == '.') {
			return false
		}
	}
	return true
}

func (v Versions) valid() bool {
	return token(v.ExtractionPrompt, true) && token(v.AssessmentPrompt, true) && token(v.Model, true)
}

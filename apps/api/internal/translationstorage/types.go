package translationstorage

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/translation"
	"math"
	"strings"
	"unicode/utf8"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/reading"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/readinglanguage"
)

var (
	ErrInvalid     = errors.New("invalid translation input")
	ErrConflict    = errors.New("translation request conflicts with stored history")
	ErrNotFound    = errors.New("translation input not found")
	ErrNotAdmitted = errors.New("translation scope is not admitted")
	ErrStale       = errors.New("translation snapshot is stale")
	ErrPending     = errors.New("translation attempt is pending")
	ErrReady       = errors.New("translation is already ready")
	ErrUncertain   = errors.New("uncertain translation requires explicit recovery policy")
	ErrUnavailable = errors.New("translation storage unavailable")
)

type Attempt struct {
	ID        int64
	RequestID string
	Key       readinglanguage.TranslationKey
}

// Created alone identifies newly persisted domain work, never permission to
// call a provider. Replays must not dispatch again; the spend ledger is separate.
type BeginResult struct {
	Attempt Attempt
	Created bool
	// Original is captured under the admission/version transaction only for a
	// newly created attempt. Replays return no source text or dispatch authority.
	Original reading.Text
}

type Provenance struct{ Provider, Model, PromptVersion string }

type Completion struct {
	Outcome    string
	Reason     string
	Kind       readinglanguage.TranslationKind
	Text       *reading.Text
	Provenance Provenance
}

// CompletionResult never returns stored text. A replay reports its immutable
// historical outcome; only Lookup can decide current reading eligibility.
type CompletionResult struct {
	AttemptID       int64
	Outcome, Reason string
	Replay          bool
}

func token(value string, dots bool) bool {
	if len(value) < 1 || len(value) > 128 {
		return false
	}
	for _, r := range value {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_' || r == '-' || dots && r == '.') {
			return false
		}
	}
	return true
}

func validKey(key readinglanguage.TranslationKey) bool {
	if (key.Scope != readinglanguage.TitleSummary && key.Scope != readinglanguage.ResearchAbstract) || key.ContentVersion > math.MaxInt32 || key.OriginalLanguage == "" || len(key.OriginalLanguage) > 64 {
		return false
	}
	_, err := readinglanguage.NewTranslationKey(key.Snapshot, key.Target)
	return err == nil
}

func (p Provenance) valid() bool {
	return p == (Provenance{}) || token(p.Provider, true) && token(p.Model, true) && token(p.PromptVersion, true)
}

func validText(text *reading.Text) bool {
	return text != nil && text.Abstract == "" && utf8.ValidString(text.Title) && utf8.ValidString(text.Summary) &&
		!strings.ContainsRune(text.Title, 0) && !strings.ContainsRune(text.Summary, 0) && strings.TrimSpace(text.Title) != "" &&
		utf8.RuneCountInString(text.Title) <= 500 && utf8.RuneCountInString(text.Summary) <= translation.MaxTranslatedSummaryRunes
}

func (c Completion) fingerprint() ([32]byte, error) {
	if !c.Provenance.valid() {
		return [32]byte{}, ErrInvalid
	}
	switch c.Outcome {
	case "ready":
		if c.Reason != "translation_completed" || !(validText(c.Text) || validScopedText(c.Text, readinglanguage.ResearchAbstract)) {
			return [32]byte{}, ErrInvalid
		}
		if c.Kind == readinglanguage.Machine {
			if c.Provenance == (Provenance{}) {
				return [32]byte{}, ErrInvalid
			}
		} else if c.Kind != readinglanguage.Human || c.Provenance != (Provenance{}) {
			return [32]byte{}, ErrInvalid
		}
	case "failed":
		if c.Text != nil || c.Kind != "" {
			return [32]byte{}, ErrInvalid
		}
		switch c.Reason {
		case "provider_failure", "invalid_output", "budget_denied", "uncertain_execution":
		default:
			return [32]byte{}, ErrInvalid
		}
	case "canceled":
		if c.Reason != "canceled" || c.Text != nil || c.Kind != "" {
			return [32]byte{}, ErrInvalid
		}
	default:
		return [32]byte{}, ErrInvalid
	}
	data, err := json.Marshal(c)
	if err != nil {
		return [32]byte{}, ErrInvalid
	}
	return sha256.Sum256(data), nil
}

func validScopedText(value *reading.Text, scope readinglanguage.Scope) bool {
	if scope == readinglanguage.TitleSummary {
		return validText(value)
	}
	return scope == readinglanguage.ResearchAbstract && value != nil && value.Title == "" && value.Summary == "" &&
		utf8.ValidString(value.Abstract) && !strings.ContainsRune(value.Abstract, 0) && strings.TrimSpace(value.Abstract) != "" && utf8.RuneCountInString(value.Abstract) <= 32000 && len(value.Abstract) <= 32<<10
}

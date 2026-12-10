// Package readinglanguage defines offline reading-language rules. It neither
// translates content nor grants source permissions, publishes, or persists state.
package readinglanguage

import (
	"errors"
	"maps"
)

type Locale string

const (
	Portuguese     Locale = "pt-BR"
	English        Locale = "en"
	Spanish        Locale = "es"
	OriginalChoice        = "original"
)

func supported(value string) bool {
	return value == string(Portuguese) || value == string(English) || value == string(Spanish)
}

// Preferences is an immutable value for one tab. A future adapter must carry it
// per tab, not put these overrides in an account, global store, or preference cookie.
type Preferences struct {
	platform  Locale
	overrides map[int64]string
}

func NewPreferences(platform string) Preferences {
	if !supported(platform) {
		platform = string(Portuguese)
	}
	return Preferences{platform: Locale(platform)}
}

func (p Preferences) Platform() Locale {
	if !supported(string(p.platform)) {
		return Portuguese
	}
	return p.platform
}

// WithPlatform clears all article exceptions only when the effective locale changes.
func (p Preferences) WithPlatform(platform string) (Preferences, error) {
	if !supported(platform) {
		return Preferences{}, errors.New("unsupported platform language")
	}
	next := NewPreferences(platform)
	if next.Platform() == p.Platform() {
		next.overrides = maps.Clone(p.overrides)
	}
	return next, nil
}

// WithArticle sets a supported target or OriginalChoice. Empty choice removes the
// exception. It returns a new value and never changes the platform preference.
func (p Preferences) WithArticle(articleID int64, choice string) (Preferences, error) {
	if articleID < 1 || (choice != "" && choice != OriginalChoice && !supported(choice)) {
		return Preferences{}, errors.New("invalid article language preference")
	}
	next := Preferences{platform: p.Platform(), overrides: maps.Clone(p.overrides)}
	if next.overrides == nil {
		next.overrides = make(map[int64]string)
	}
	if choice == "" {
		delete(next.overrides, articleID)
	} else {
		next.overrides[articleID] = choice
	}
	return next, nil
}

func (p Preferences) choice(articleID int64) (string, PreferenceOrigin) {
	if value, exists := p.overrides[articleID]; exists {
		return value, ArticleOverride
	}
	return string(p.Platform()), PlatformDefault
}

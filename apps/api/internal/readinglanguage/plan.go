package readinglanguage

import (
	"errors"

	"golang.org/x/text/language"
)

type Scope string

const (
	TitleOnly        Scope = "title"
	TitleSummary     Scope = "title_summary"
	FullText         Scope = "full_text"
	ResearchAbstract Scope = "research_abstract"
)

// Snapshot identifies exactly the content/scope a future trusted reader loads.
// Hash is the stored content fingerprint, not a model-supplied claim of identity.
type Snapshot struct {
	ArticleID        int64
	ContentVersion   int64
	ContentHash      [32]byte
	OriginalLanguage string
	Scope            Scope
}

// Permissions applies to this snapshot's scope and must be freshly supplied by
// trusted backend source admission. This package does not establish those rights.
type Permissions struct {
	ReadOriginal bool
	// ReadAbstract admits original research reading; TranslateAbstract is separate.
	ReadAbstract      bool
	TranslateAbstract bool
	Translate         bool
}

// TranslationKey prevents reuse across publications, versions, content, scopes,
// source-language metadata or targets. It is a domain key, not a database schema.
type TranslationKey struct {
	Snapshot
	Target Locale
}

type TranslationStatus string

const (
	TranslationReady       TranslationStatus = "ready"
	TranslationQueued      TranslationStatus = "queued"
	TranslationPending     TranslationStatus = "pending"
	TranslationUnavailable TranslationStatus = "unavailable"
	TranslationFailed      TranslationStatus = "failed"
)

type TranslationKind string

const (
	Machine TranslationKind = "machine"
	Human   TranslationKind = "human"
)

// Translation is a supplied descriptor. Pending never creates or schedules a job;
// Ready never proves translation quality or that a content body is present.
type Translation struct {
	Key    TranslationKey
	Status TranslationStatus
	Kind   TranslationKind
}

type PreferenceOrigin string

const (
	PlatformDefault PreferenceOrigin = "platform"
	ArticleOverride PreferenceOrigin = "article_override"
)

type ReadingStatus string

const (
	Original    ReadingStatus = "original"
	Translated  ReadingStatus = "translated"
	Queued      ReadingStatus = "queued"
	Pending     ReadingStatus = "pending"
	Unavailable ReadingStatus = "unavailable"
	Failed      ReadingStatus = "failed"
)

type Reason string

const (
	OriginalRequested       Reason = "original_requested"
	SameLanguage            Reason = "same_language"
	OriginalNotAdmitted     Reason = "original_not_admitted"
	TranslationNotAdmitted  Reason = "translation_not_admitted"
	TranslationMissing      Reason = "translation_missing"
	TranslationMismatch     Reason = "translation_mismatch"
	TranslationWaiting      Reason = "translation_queued"
	TranslationInProgress   Reason = "translation_pending"
	TranslationNotAvailable Reason = "translation_unavailable"
	TranslationError        Reason = "translation_failed"
	TranslationMatched      Reason = "translation_matched"
)

type Plan struct {
	Status           ReadingStatus
	Reason           Reason
	PreferenceOrigin PreferenceOrigin
	TargetLanguage   string
	DisplayLanguage  string
	OriginalLanguage string
	// OriginalAvailable concerns in-app content for this scope, not the source URL.
	OriginalAvailable        bool
	TranslationLabelRequired bool
	TranslationKind          TranslationKind
}

func sourceTag(snapshot Snapshot) (language.Tag, error) {
	if snapshot.ArticleID < 1 || snapshot.ContentVersion < 1 || snapshot.ContentHash == ([32]byte{}) {
		return language.Und, errors.New("invalid reading snapshot identity")
	}
	if snapshot.Scope != TitleOnly && snapshot.Scope != TitleSummary && snapshot.Scope != FullText && snapshot.Scope != ResearchAbstract {
		return language.Und, errors.New("invalid reading scope")
	}
	if snapshot.OriginalLanguage == "" {
		return language.Und, nil
	}
	tag, err := language.Parse(snapshot.OriginalLanguage)
	if err != nil {
		return language.Und, errors.New("invalid original language")
	}
	return tag, nil
}

func NewTranslationKey(snapshot Snapshot, target Locale) (TranslationKey, error) {
	if _, err := sourceTag(snapshot); err != nil {
		return TranslationKey{}, err
	}
	if !supported(string(target)) {
		return TranslationKey{}, errors.New("unsupported translation target")
	}
	return TranslationKey{Snapshot: snapshot, Target: target}, nil
}

// Resolve plans a read from trusted supplied metadata only. It does not fetch,
// enqueue, spend, expose text, or bypass publication checks. Unavailable targets
// have no display language: originals remain an explicit alternative, not a
// silent substitute labeled as the requested translation.
func Resolve(snapshot Snapshot, preferences Preferences, permissions Permissions, translation *Translation) (Plan, error) {
	original, err := sourceTag(snapshot)
	if err != nil {
		return Plan{}, err
	}
	choice, origin := preferences.choice(snapshot.ArticleID)
	target := choice
	if choice == OriginalChoice {
		target = original.String()
	}
	plan := Plan{Status: Unavailable, PreferenceOrigin: origin, TargetLanguage: target,
		OriginalLanguage: original.String(), OriginalAvailable: permissions.ReadOriginal}
	if snapshot.Scope == ResearchAbstract {
		permissions.ReadOriginal = permissions.ReadOriginal && permissions.ReadAbstract
		permissions.Translate = permissions.TranslateAbstract && KnownLanguage(snapshot.OriginalLanguage)
		plan.OriginalAvailable = permissions.ReadOriginal
	}
	if !permissions.ReadOriginal {
		plan.Reason = OriginalNotAdmitted
		return plan, nil
	}
	if choice == OriginalChoice {
		plan.Status, plan.Reason, plan.DisplayLanguage = Original, OriginalRequested, original.String()
		return plan, nil
	}
	targetTag, err := language.Parse(target)
	if err != nil {
		return Plan{}, errors.New("invalid reading target")
	}
	originalBase, _, _ := original.Raw() // Raw never guesses a likely language for "und".
	targetBase, _, _ := targetTag.Raw()
	if originalBase.String() != "und" && originalBase == targetBase {
		plan.Status, plan.Reason, plan.DisplayLanguage = Original, SameLanguage, original.String()
		return plan, nil
	}
	if !permissions.Translate {
		plan.Reason = TranslationNotAdmitted
		return plan, nil
	}
	if translation == nil {
		plan.Reason = TranslationMissing
		return plan, nil
	}
	key, err := NewTranslationKey(snapshot, Locale(target))
	if err != nil {
		return Plan{}, err
	}
	if translation.Key != key {
		plan.Reason = TranslationMismatch
		return plan, nil
	}
	switch translation.Status {
	case TranslationReady:
		if translation.Kind != Machine && translation.Kind != Human {
			return Plan{}, errors.New("invalid translation provenance kind")
		}
		plan.Status, plan.Reason, plan.DisplayLanguage = Translated, TranslationMatched, target
		plan.TranslationLabelRequired, plan.TranslationKind = true, translation.Kind
	case TranslationQueued:
		plan.Status, plan.Reason = Queued, TranslationWaiting
	case TranslationPending:
		plan.Status, plan.Reason = Pending, TranslationInProgress
	case TranslationUnavailable:
		plan.Reason = TranslationNotAvailable
	case TranslationFailed:
		plan.Status, plan.Reason = Failed, TranslationError
	default:
		return Plan{}, errors.New("invalid translation status")
	}
	return plan, nil
}

// KnownLanguage rejects absent or non-single-language metadata without guessing.
func KnownLanguage(value string) bool {
	tag, err := language.Parse(value)
	if err != nil {
		return false
	}
	base, _, _ := tag.Raw()
	switch base.String() {
	case "und", "mul", "mis", "zxx":
		return false
	}
	return true
}

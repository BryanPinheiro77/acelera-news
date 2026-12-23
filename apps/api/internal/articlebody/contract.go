// Package articlebody writes and stores an AI-written body for a published news
// story (ADR 0058): the model retells the story in its own words from the
// story page or, when that page is unreadable, from the pages the check
// confirmed. Only the written prose and the URLs it came from are stored.
package articlebody

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"io"
	"net/url"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	PromptVersion    = "article-body-v3"
	MinParagraphs    = 3
	MaxParagraphs    = 8
	MaxParagraphRune = 1500
	// MaxBodyRunes keeps the body within the 24,000-byte database bound even
	// for four-byte characters.
	MaxBodyRunes = 6000
	// MaxMaterialBytes keeps one request under the provider input bound
	// (providerbudget.MaxInputTokens counts one token per byte).
	MaxMaterialBytes = 24000
	MaxMaterials     = 4
	MaxResponseBytes = 48 << 10
)

const (
	RoleOriginal      = "original"
	RoleCorroborating = "corroborating"
	// RoleRetelling is this story's body already written in another
	// language: the only material for the story's own language, so the model
	// never rewrites the publisher's text in its own language (ADR 0058).
	RoleRetelling = "retelling"
)

// Languages are the bodies written for each story, in this order, so every
// story gets the platform default before the other locales.
var Languages = []string{"pt-BR", "en", "es"}

//go:embed prompt.txt
var Prompt string

//go:embed response.schema.json
var ResponseSchema string

var (
	ErrRequest  = errors.New("invalid article body request")
	ErrResponse = errors.New("invalid article body response")
	// ErrNotSent marks a provider refusal known to precede sending, such as a
	// budget limit or a busy ledger. Uncertain sends never carry it.
	ErrNotSent = errors.New("article body request refused before sending")
)

// Material is untrusted page text for one call. It is never persisted.
type Material struct {
	Role string `json:"role"`
	URL  string `json:"url"`
	Text string `json:"text"`
}

type Request struct {
	Version    string     `json:"version"`
	Language   string     `json:"language"`
	Title      string     `json:"title"`
	Summary    string     `json:"summary"`
	SourceName string     `json:"source_name"`
	Materials  []Material `json:"materials"`
}

type Response struct {
	Insufficient bool     `json:"insufficient"`
	Paragraphs   []string `json:"paragraphs"`
}

func supportedLanguage(language string) bool {
	for _, l := range Languages {
		if l == language {
			return true
		}
	}
	return false
}

func (r Request) Validate() error {
	if r.Version != PromptVersion || !supportedLanguage(r.Language) || !text(r.Title, 1, 500) ||
		!text(r.Summary, 0, 1300) || !text(r.SourceName, 1, 200) || len(r.Materials) < 1 || len(r.Materials) > MaxMaterials {
		return ErrRequest
	}
	total := 0
	for i, m := range r.Materials {
		if (m.Role != RoleOriginal && m.Role != RoleCorroborating && m.Role != RoleRetelling) || (m.Role == RoleOriginal && i != 0) ||
			(m.Role == RoleRetelling && len(r.Materials) != 1) ||
			!httpsURL(m.URL) || !text(m.Text, 1, MaxMaterialBytes) {
			return ErrRequest
		}
		total += len(m.Text)
	}
	if total > MaxMaterialBytes {
		return ErrRequest
	}
	return nil
}

// Decode accepts only the schema's fields and bounded paragraphs of prose.
func Decode(r io.Reader) (Response, error) {
	body, err := io.ReadAll(io.LimitReader(r, MaxResponseBytes+1))
	if err != nil || len(body) > MaxResponseBytes {
		return Response{}, ErrResponse
	}
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.DisallowUnknownFields()
	var raw struct {
		Insufficient *bool    `json:"insufficient"`
		Paragraphs   []string `json:"paragraphs"`
	}
	if err := decoder.Decode(&raw); err != nil || raw.Insufficient == nil || decoder.More() {
		return Response{}, ErrResponse
	}
	response := Response{Insufficient: *raw.Insufficient}
	if response.Insufficient {
		if len(raw.Paragraphs) != 0 {
			return Response{}, ErrResponse
		}
		return response, nil
	}
	if len(raw.Paragraphs) < MinParagraphs || len(raw.Paragraphs) > MaxParagraphs {
		return Response{}, ErrResponse
	}
	total := 0
	for _, p := range raw.Paragraphs {
		p = strings.TrimSpace(p)
		if !text(p, 1, MaxParagraphRune) || strings.ContainsAny(p, "<>") {
			return Response{}, ErrResponse
		}
		total += utf8.RuneCountInString(p)
		response.Paragraphs = append(response.Paragraphs, p)
	}
	if total > MaxBodyRunes {
		return Response{}, ErrResponse
	}
	return response, nil
}

// text requires valid UTF-8 without control characters (newlines and tabs
// aside) and a rune count within bounds.
func text(value string, min, max int) bool {
	if !utf8.ValidString(value) {
		return false
	}
	n := utf8.RuneCountInString(value)
	if n < min || n > max || (min > 0 && strings.TrimSpace(value) == "") {
		return false
	}
	for _, r := range value {
		if unicode.IsControl(r) && r != '\n' && r != '\t' {
			return false
		}
	}
	return true
}

func httpsURL(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && len(raw) <= 4096 && u.Scheme == "https" && u.Host != "" && u.User == nil
}

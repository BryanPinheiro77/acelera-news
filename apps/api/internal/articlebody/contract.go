// Package articlebody writes and stores an AI-written body for a published news
// story (ADR 0058): the model retells the story in its own words from the
// story page or, when that page is unreadable, from the pages the check
// confirmed. Papers and security advisories get an explanation instead
// (ADR 0064), written from the source's record and, for papers, the paper's
// own text. Only the written prose and the URLs it came from are stored.
package articlebody

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"io"
	"net/url"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	PromptVersion    = "article-body-v4"
	ExplainerVersion = "explainer-v1"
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
	// RoleRecord is a paper's or advisory's own record: the abstract and
	// listing, or the KEV catalog entry. RolePaper is the paper's own text.
	RoleRecord = "record"
	RolePaper  = "paper"
)

// Kinds of written text. News gets a retelling; papers and advisories an
// explanation in four parts (Parts), whose headings the reader localizes.
const (
	KindNews     = "news"
	KindPaper    = "paper"
	KindAdvisory = "advisory"
)

// Review states sent for papers.
const (
	ReviewPeerReviewed = "peer_reviewed"
	ReviewUnknown      = "unknown"
)

// Parts are the explanation's sections, stored as 1 to 4 in this order.
var Parts = []string{"what", "details", "impact", "closing"}

// Languages are the bodies written for each story, in this order, so every
// story gets the platform default before the other locales.
var Languages = []string{"pt-BR", "en", "es"}

//go:embed prompt.txt
var Prompt string

//go:embed response.schema.json
var ResponseSchema string

//go:embed explainer_prompt.txt
var ExplainerPrompt string

//go:embed explainer.schema.json
var ExplainerSchema string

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
	Version    string `json:"version"`
	Kind       string `json:"kind,omitempty"`
	Language   string `json:"language"`
	Title      string `json:"title"`
	Summary    string `json:"summary"`
	SourceName string `json:"source_name"`
	Review     string `json:"review,omitempty"`
	// Avoid is a passage the previous answer copied from the materials; the
	// model writes again without it (issue #175).
	Avoid     string     `json:"avoid,omitempty"`
	Materials []Material `json:"materials"`
}

// Response holds the written paragraphs. Sections, for explanations only,
// gives each paragraph's part (1 to 4, see Parts).
type Response struct {
	Insufficient bool
	Paragraphs   []string
	Sections     []int
}

// Prompt returns the instructions and response schema for the request's version.
func (r Request) Prompt() (string, string) {
	if r.Version == ExplainerVersion {
		return ExplainerPrompt, ExplainerSchema
	}
	return Prompt, ResponseSchema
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
	if !supportedLanguage(r.Language) || !text(r.Title, 1, 500) ||
		!text(r.Summary, 0, 1300) || !text(r.SourceName, 1, 200) || !text(r.Avoid, 0, 1000) || len(r.Materials) < 1 || len(r.Materials) > MaxMaterials {
		return ErrRequest
	}
	switch {
	case r.Version == PromptVersion && r.Kind == "" && r.Review == "":
	case r.Version == ExplainerVersion && r.Kind == KindPaper && (r.Review == ReviewPeerReviewed || r.Review == ReviewUnknown):
	case r.Version == ExplainerVersion && r.Kind == KindAdvisory && r.Review == "":
	default:
		return ErrRequest
	}
	total := 0
	for i, m := range r.Materials {
		if !r.allowed(i, m.Role) || (m.Role == RoleRetelling && len(r.Materials) != 1) ||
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

// allowed reports whether role may appear at position i. News starts with its
// story page or corroborating pages; an explanation with its record,
// followed for papers by the paper's own text. Either may be a retelling.
func (r Request) allowed(i int, role string) bool {
	switch role {
	case RoleRetelling:
		return true
	case RoleOriginal:
		return r.Version == PromptVersion && i == 0
	case RoleCorroborating:
		return r.Version == PromptVersion
	case RoleRecord:
		return r.Version == ExplainerVersion && i == 0
	case RolePaper:
		return r.Version == ExplainerVersion && r.Kind == KindPaper && i == 1
	}
	return false
}

// DecodeFor decodes a response under the request's version.
func DecodeFor(version string, r io.Reader) (Response, error) {
	if version == ExplainerVersion {
		return DecodeExplainer(r)
	}
	return Decode(r)
}

// MaxPartParagraphs bounds each explanation part, as the prompt asks.
const MaxPartParagraphs = 2

// DecodeExplainer accepts four parts in order, each present with 1 or 2
// bounded paragraphs of prose.
func DecodeExplainer(r io.Reader) (Response, error) {
	body, err := io.ReadAll(io.LimitReader(r, MaxResponseBytes+1))
	if err != nil || len(body) > MaxResponseBytes {
		return Response{}, ErrResponse
	}
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.DisallowUnknownFields()
	var raw struct {
		Insufficient *bool `json:"insufficient"`
		Paragraphs   []struct {
			Part string `json:"part"`
			Text string `json:"text"`
		} `json:"paragraphs"`
	}
	if err := decoder.Decode(&raw); err != nil || raw.Insufficient == nil || decoder.More() {
		return Response{}, ErrResponse
	}
	if *raw.Insufficient {
		if len(raw.Paragraphs) != 0 {
			return Response{}, ErrResponse
		}
		return Response{Insufficient: true}, nil
	}
	if len(raw.Paragraphs) < len(Parts) || len(raw.Paragraphs) > MaxParagraphs {
		return Response{}, ErrResponse
	}
	var response Response
	total, last, inPart := 0, 0, 0
	for _, p := range raw.Paragraphs {
		section := slices.Index(Parts, p.Part) + 1
		text := strings.TrimSpace(p.Text)
		if section == last {
			inPart++
		} else {
			inPart = 1
		}
		if section == 0 || section < last || section > last+1 || inPart > MaxPartParagraphs || !validParagraph(text) {
			return Response{}, ErrResponse
		}
		last = section
		total += utf8.RuneCountInString(text)
		response.Paragraphs = append(response.Paragraphs, text)
		response.Sections = append(response.Sections, section)
	}
	if last != len(Parts) || total > MaxBodyRunes {
		return Response{}, ErrResponse
	}
	return response, nil
}

func validParagraph(p string) bool {
	return text(p, 1, MaxParagraphRune) && !strings.ContainsAny(p, "<>")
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
		if !validParagraph(p) {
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

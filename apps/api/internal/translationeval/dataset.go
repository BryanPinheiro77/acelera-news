// Package translationeval prepares and inspects offline evaluation artifacts.
// It has no provider client, database access or publication/activation authority.
package translationeval

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"unicode/utf8"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/reading"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/readinglanguage"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/translation"
)

//go:embed fixtures/cases.json
var fixture []byte

const Version = "translation-eval-v1"
const MaxArtifactBytes = 2 << 20
const MinimumNaturalnessPercent = 95

var ErrArtifact = errors.New("invalid or mismatched translation evaluation artifact")

type Protected struct {
	Field string `json:"field"`
	Text  string `json:"text"`
}
type Case struct {
	ID               string                 `json:"id"`
	OriginalLanguage string                 `json:"original_language"`
	Target           readinglanguage.Locale `json:"target"`
	Original         reading.Text           `json:"original"`
	Reference        reading.Text           `json:"reference"`
	Protected        []Protected            `json:"protected"`
	Expectations     []string               `json:"expectations"`
}
type Dataset struct {
	Version   string `json:"version"`
	Synthetic bool   `json:"synthetic"`
	Cases     []Case `json:"cases"`
}

func Digest(data []byte) string { hash := sha256.Sum256(data); return hex.EncodeToString(hash[:]) }
func readJSON(reader io.Reader, out any) error {
	if reader == nil {
		return ErrArtifact
	}
	data, err := io.ReadAll(io.LimitReader(reader, MaxArtifactBytes+1))
	if err != nil || len(data) > MaxArtifactBytes || !utf8.Valid(data) {
		return ErrArtifact
	}
	tokens := json.NewDecoder(bytes.NewReader(data))
	if uniqueValue(tokens, 0) != nil {
		return ErrArtifact
	}
	if _, err := tokens.Token(); err != io.EOF {
		return ErrArtifact
	}
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if d.Decode(out) != nil || d.Decode(new(any)) != io.EOF {
		return ErrArtifact
	}
	return nil
}

// Artifact metadata must not be ambiguous even when inner response bodies will
// later be checked by the translation decoder. Bound nesting before decoding.
func uniqueValue(d *json.Decoder, depth int) error {
	if depth > 32 {
		return ErrArtifact
	}
	token, err := d.Token()
	if err != nil {
		return ErrArtifact
	}
	switch token {
	case json.Delim('{'):
		seen := map[string]bool{}
		for d.More() {
			key, err := d.Token()
			if err != nil {
				return ErrArtifact
			}
			name, ok := key.(string)
			if !ok || !canonicalField(name) || seen[name] {
				return ErrArtifact
			}
			seen[name] = true
			if uniqueValue(d, depth+1) != nil {
				return ErrArtifact
			}
		}
		end, err := d.Token()
		if err != nil || end != json.Delim('}') {
			return ErrArtifact
		}
	case json.Delim('['):
		for d.More() {
			if uniqueValue(d, depth+1) != nil {
				return ErrArtifact
			}
		}
		end, err := d.Token()
		if err != nil || end != json.Delim(']') {
			return ErrArtifact
		}
	case json.Delim('}'), json.Delim(']'):
		return ErrArtifact
	}
	return nil
}

// Every artifact field uses lower-case ASCII snake_case. encoding/json also
// accepts case-insensitive (including Unicode-folded) aliases for struct tags;
// rejecting those spellings before decoding prevents logical duplicate fields.
// Source/model text remains a value, never a field name governed by this rule.
func canonicalField(name string) bool {
	if name == "" {
		return false
	}
	for _, r := range name {
		if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '_') {
			return false
		}
	}
	return true
}

func Load() (Dataset, error) {
	var d Dataset
	if readJSON(bytes.NewReader(fixture), &d) != nil || d.Version != Version || !d.Synthetic || len(d.Cases) != 24 {
		return Dataset{}, ErrArtifact
	}
	seen := map[string]bool{}
	pairs := map[string]int{}
	for i, c := range d.Cases {
		if c.ID == "" || seen[c.ID] || len(c.Expectations) == 0 {
			return Dataset{}, ErrArtifact
		}
		seen[c.ID] = true
		r := request(c, i)
		if _, err := r.InputID(); err != nil {
			return Dataset{}, ErrArtifact
		}
		if _, err := translation.Decode(bytes.NewReader(referenceResponse(c, r)), r); err != nil {
			return Dataset{}, ErrArtifact
		}
		for _, p := range c.Protected {
			original, ok := field(c.Original, p.Field)
			ref, _ := field(c.Reference, p.Field)
			if !ok || p.Text == "" || strings.Count(original, p.Text) == 0 || strings.Count(original, p.Text) != strings.Count(ref, p.Text) {
				return Dataset{}, ErrArtifact
			}
		}
		source := strings.Split(c.OriginalLanguage, "-")[0]
		pairs[source+":"+string(c.Target)]++
	}
	for _, pair := range []string{"en:pt-BR", "en:es", "pt:en", "pt:es", "es:en", "es:pt-BR"} {
		if pairs[pair] != 4 {
			return Dataset{}, ErrArtifact
		}
	}
	return d, nil
}

// CaseRequest is one frozen case as the translation request a provider sees.
type CaseRequest struct {
	CaseID  string
	Request translation.Request
}

// CaseRequests returns the frozen corpus in order, for a bounded pilot run.
func CaseRequests() ([]CaseRequest, error) {
	d, err := Load()
	if err != nil {
		return nil, err
	}
	out := make([]CaseRequest, len(d.Cases))
	for i, c := range d.Cases {
		out[i] = CaseRequest{CaseID: c.ID, Request: request(c, i)}
	}
	return out, nil
}

func request(c Case, i int) translation.Request {
	data, _ := json.Marshal(c.Original)
	hash := sha256.Sum256(data)
	return translation.Request{Key: readinglanguage.TranslationKey{Snapshot: readinglanguage.Snapshot{ArticleID: int64(i + 1), ContentVersion: 1, ContentHash: hash, OriginalLanguage: c.OriginalLanguage, Scope: readinglanguage.TitleSummary}, Target: c.Target}, Original: c.Original}
}
func field(t reading.Text, name string) (string, bool) {
	switch name {
	case "title":
		return t.Title, true
	case "summary":
		return t.Summary, true
	}
	return "", false
}
func referenceResponse(c Case, r translation.Request) []byte {
	id, _ := r.InputID()
	b, _ := json.Marshal(map[string]string{"contract_version": translation.Version, "input_id": id, "target_language": string(c.Target), "title": c.Reference.Title, "summary": c.Reference.Summary})
	return b
}

type Input struct {
	CaseID  string              `json:"case_id"`
	Payload translation.Payload `json:"payload"`
}
type Plan struct {
	Version              string  `json:"version"`
	DatasetSHA256        string  `json:"dataset_sha256"`
	PromptSHA256         string  `json:"prompt_sha256"`
	SchemaSHA256         string  `json:"schema_sha256"`
	Synthetic            bool    `json:"synthetic"`
	ProviderCallsEnabled bool    `json:"provider_calls_enabled"`
	Inputs               []Input `json:"inputs"`
}

func Prepare(prompt []byte) (Plan, error) {
	d, err := Load()
	if err != nil || len(bytes.TrimSpace(prompt)) == 0 || len(prompt) > 64<<10 {
		return Plan{}, ErrArtifact
	}
	p := Plan{Version: Version, DatasetSHA256: Digest(fixture), PromptSHA256: Digest(prompt), SchemaSHA256: Digest([]byte(translation.ResponseSchema)), Synthetic: true}
	for i, c := range d.Cases {
		payload, err := request(c, i).Payload()
		if err != nil {
			return Plan{}, err
		}
		p.Inputs = append(p.Inputs, Input{CaseID: c.ID, Payload: payload})
	}
	return p, nil
}

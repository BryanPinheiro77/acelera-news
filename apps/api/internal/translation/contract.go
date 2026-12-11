// Package translation defines a provider-neutral title/summary generation
// contract. It cannot call a model, start work, grant rights or publish content.
package translation

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"math"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/reading"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/readinglanguage"
)

const Version = "translation-v1"
const MaxResponseBytes = 32 << 10

// ResponseSchema describes structure, not a provider adoption or language-quality
// evaluation. A future adapter must retain Go decoding even with native schemas.
//
//go:embed response.schema.json
var ResponseSchema string

var ErrInput = errors.New("invalid translation generation input")
var ErrOutput = errors.New("invalid translation generation output")

// Request must be built from trusted admitted original text by a future backend
// caller. A hash binds supplied data, but cannot establish its truth or rights.
type Request struct {
	// RequestID is backend attempt identity, excluded from payload and InputID.
	// Execute sets it after repository admission; it is never model/browser input.
	RequestID string `json:"-"`
	Key       readinglanguage.TranslationKey
	Original  reading.Text
}

// Payload contains only source text, language targets and an opaque input ID.
// There are no tools, executable instructions, permissions or model selectors.
type Payload struct {
	ContractVersion  string `json:"contract_version"`
	InputID          string `json:"input_id"`
	OriginalLanguage string `json:"original_language"`
	TargetLanguage   string `json:"target_language"`
	Title            string `json:"title"`
	Summary          string `json:"summary"`
}

// Result is validated text, not a complete/ready write or a quality certificate.
// Provider/model/prompt provenance and machine labeling remain backend-owned.
type Result struct {
	InputID string
	Target  readinglanguage.Locale
	Text    reading.Text
}

func text(value string, max int, required bool) bool {
	return utf8.ValidString(value) && !strings.ContainsRune(value, 0) && utf8.RuneCountInString(value) <= max && (!required || strings.TrimSpace(value) != "")
}

func (r Request) InputID() (string, error) {
	if r.Key.Scope != readinglanguage.TitleSummary || r.Key.ContentVersion > math.MaxInt32 || !text(r.Key.OriginalLanguage, 64, true) ||
		!text(r.Original.Title, 500, true) || !text(r.Original.Summary, 1000, false) {
		return "", ErrInput
	}
	if _, err := readinglanguage.NewTranslationKey(r.Key.Snapshot, r.Key.Target); err != nil {
		return "", ErrInput
	}
	preferences := readinglanguage.NewPreferences(string(r.Key.Target))
	plan, err := readinglanguage.Resolve(r.Key.Snapshot, preferences, readinglanguage.Permissions{ReadOriginal: true, Translate: true}, nil)
	// Resolve is used only for language-family matching, not permission admission.
	if err != nil || plan.Status == readinglanguage.Original {
		return "", ErrInput
	}
	data, err := json.Marshal(struct {
		Version  string
		Key      readinglanguage.TranslationKey
		Original reading.Text
	}{Version, r.Key, r.Original})
	if err != nil {
		return "", ErrInput
	}
	hash := sha256.Sum256(data)
	return hex.EncodeToString(hash[:]), nil
}

func (r Request) Payload() (Payload, error) {
	id, err := r.InputID()
	if err != nil {
		return Payload{}, err
	}
	return Payload{Version, id, r.Key.OriginalLanguage, string(r.Key.Target), r.Original.Title, r.Original.Summary}, nil
}

// Decode checks a flat, bounded, complete JSON object. Duplicate/unknown fields,
// nulls, trailing data, invalid UTF-8 and mismatched inputs/targets fail closed.
// Valid structure does not prove semantic fidelity, language or factual accuracy.
func Decode(reader io.Reader, request Request) (Result, error) {
	id, err := request.InputID()
	if err != nil {
		return Result{}, ErrInput
	}
	if reader == nil {
		return Result{}, ErrOutput
	}
	data, err := io.ReadAll(io.LimitReader(reader, MaxResponseBytes+1))
	if err != nil || len(data) > MaxResponseBytes || !utf8.Valid(data) || !unicodeEscapes(data) {
		return Result{}, ErrOutput
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	first, err := decoder.Token()
	if err != nil || first != json.Delim('{') {
		return Result{}, ErrOutput
	}
	values := make(map[string]string, 5)
	for decoder.More() {
		key, err := decoder.Token()
		if err != nil {
			return Result{}, ErrOutput
		}
		name, ok := key.(string)
		if !ok {
			return Result{}, ErrOutput
		}
		switch name {
		case "contract_version", "input_id", "target_language", "title", "summary":
		default:
			return Result{}, ErrOutput
		}
		if _, exists := values[name]; exists {
			return Result{}, ErrOutput
		}
		var value *string
		if err := decoder.Decode(&value); err != nil || value == nil {
			return Result{}, ErrOutput
		}
		values[name] = *value
	}
	last, err := decoder.Token()
	if err != nil || last != json.Delim('}') || len(values) != 5 {
		return Result{}, ErrOutput
	}
	if _, err := decoder.Token(); err != io.EOF {
		return Result{}, ErrOutput
	}
	if values["contract_version"] != Version || values["input_id"] != id || values["target_language"] != string(request.Key.Target) ||
		!text(values["title"], 500, true) || !text(values["summary"], 1000, false) {
		return Result{}, ErrOutput
	}
	// Missing original summary is not permission to invent one during translation.
	if request.Original.Summary == "" && values["summary"] != "" {
		return Result{}, ErrOutput
	}
	return Result{InputID: id, Target: request.Key.Target, Text: reading.Text{Title: values["title"], Summary: values["summary"]}}, nil
}

// encoding/json replaces unpaired UTF-16 surrogate escapes with U+FFFD. Reject
// them before decoding instead of silently accepting a changed translation.
func unicodeEscapes(data []byte) bool {
	for i := 0; i < len(data); i++ {
		if data[i] != '\\' {
			continue
		}
		i++
		if i >= len(data) {
			return false
		}
		if data[i] != 'u' {
			continue
		}
		if i+4 >= len(data) {
			return false
		}
		value, err := strconv.ParseUint(string(data[i+1:i+5]), 16, 16)
		if err != nil {
			return false
		}
		i += 4
		if value >= 0xD800 && value <= 0xDBFF {
			if i+6 >= len(data) || data[i+1] != '\\' || data[i+2] != 'u' {
				return false
			}
			low, err := strconv.ParseUint(string(data[i+3:i+7]), 16, 16)
			if err != nil || low < 0xDC00 || low > 0xDFFF {
				return false
			}
			i += 6
		} else if value >= 0xDC00 && value <= 0xDFFF {
			return false
		}
	}
	return true
}

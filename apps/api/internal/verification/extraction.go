package verification

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"unicode/utf8"
)

const ExtractionVersion = "extraction-v2"

//go:embed extraction.schema.json
var ExtractionSchema string

// ExtractionInput contains only the versioned text displayed by our reader.
// It provides neither evidence nor authority to execute tools or publish.
type ExtractionInput struct {
	ArticleID      int64  `json:"article_id"`
	ContentVersion int    `json:"content_version"`
	Title          string `json:"title"`
	Summary        string `json:"summary"`
}

type Extraction struct {
	ContractVersion string  `json:"contract_version"`
	ContentSnapshot string  `json:"content_snapshot"`
	Claims          []Claim `json:"claims"`
}

func (input ExtractionInput) SnapshotID() (string, error) {
	if input.ArticleID < 1 || input.ContentVersion < 1 || !textWithin(input.Title, 500, true) || !textWithin(input.Summary, 1000, false) {
		return "", errors.New("invalid extraction input")
	}
	body, err := json.Marshal(struct {
		Version string          `json:"contract_version"`
		Input   ExtractionInput `json:"input"`
	}{ExtractionVersion, input})
	if err != nil {
		return "", errors.New("invalid extraction input")
	}
	hash := sha256.Sum256(body)
	return hex.EncodeToString(hash[:]), nil
}

// DecodeExtraction binds an untrusted manifest to exact input text and verifies
// every span using the existing Request rules. Coverage is structural, not proof
// that every semantic proposition has been extracted as a separate claim.
func DecodeExtraction(reader io.Reader, input ExtractionInput) (Extraction, error) {
	snapshot, err := input.SnapshotID()
	if err != nil {
		return Extraction{}, err
	}
	body, err := io.ReadAll(io.LimitReader(reader, MaxResponseBytes+1))
	if err != nil || len(body) > MaxResponseBytes || !utf8.Valid(body) {
		return Extraction{}, errors.New("invalid extraction body")
	}
	decoder := json.NewDecoder(bytes.NewReader(body))
	if err := uniqueJSON(decoder, 0); err != nil {
		return Extraction{}, errors.New("invalid extraction JSON")
	}
	if _, err := decoder.Token(); err != io.EOF {
		return Extraction{}, errors.New("extraction has trailing JSON")
	}
	if err := exactKeys(body, "contract_version", "content_snapshot", "claims"); err != nil {
		return Extraction{}, err
	}
	var wire struct {
		Version  string            `json:"contract_version"`
		Snapshot string            `json:"content_snapshot"`
		Claims   []json.RawMessage `json:"claims"`
	}
	if err := json.Unmarshal(body, &wire); err != nil || wire.Version != ExtractionVersion || wire.Snapshot != snapshot || len(wire.Claims) < 1 || len(wire.Claims) > 12 {
		return Extraction{}, errors.New("invalid extraction version, snapshot or claims")
	}
	claims := make([]Claim, 0, len(wire.Claims))
	for _, raw := range wire.Claims {
		if err := exactKeys(raw, "id", "field", "start", "end", "kind", "subject"); err != nil {
			return Extraction{}, err
		}
		var claim Claim
		if err := json.Unmarshal(raw, &claim); err != nil {
			return Extraction{}, errors.New("invalid extraction claim")
		}
		claims = append(claims, claim)
	}
	request := Request{ArticleID: input.ArticleID, ContentVersion: input.ContentVersion, Title: input.Title, Summary: input.Summary, Claims: claims}
	if err := request.Validate(); err != nil {
		return Extraction{}, err
	}
	return Extraction{ContractVersion: ExtractionVersion, ContentSnapshot: snapshot, Claims: claims}, nil
}

// Exact key spelling avoids encoding/json's case-insensitive field matching;
// explicit null values do not satisfy any required extraction field.
func exactKeys(body []byte, keys ...string) error {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(body, &fields); err != nil || len(fields) != len(keys) {
		return errors.New("extraction fields do not match contract")
	}
	for _, key := range keys {
		value, ok := fields[key]
		if !ok || bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
			return errors.New("extraction required field missing")
		}
	}
	return nil
}

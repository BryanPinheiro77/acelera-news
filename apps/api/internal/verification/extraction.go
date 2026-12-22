package verification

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
)

const ExtractionVersion = "extraction-v5"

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
	ContractVersion string         `json:"contract_version"`
	ContentSnapshot string         `json:"content_snapshot"`
	Claims          []Claim        `json:"claims"`
	Classification  Classification `json:"classification"`
}

// Classification is the model's reading of what the story is and which topics
// it covers. Go checks only its shape here; the articles package validates the
// vocabulary before storing it. Technology false withholds the story as out of
// scope before any evidence is retrieved (extraction-v5); type and topics never
// affect verification or publication.
type Classification struct {
	Type       string   `json:"type"`
	Topics     []string `json:"topics"`
	Technology bool     `json:"technology"`
}

const maxClassificationTopics = 3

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
	if err := exactKeys(body, "contract_version", "content_snapshot", "claims", "classification"); err != nil {
		return Extraction{}, err
	}
	var wire struct {
		Version        string            `json:"contract_version"`
		Snapshot       string            `json:"content_snapshot"`
		Claims         []json.RawMessage `json:"claims"`
		Classification json.RawMessage   `json:"classification"`
	}
	if err := json.Unmarshal(body, &wire); err != nil || wire.Version != ExtractionVersion || wire.Snapshot != snapshot || len(wire.Claims) < 1 || len(wire.Claims) > 12 {
		return Extraction{}, errors.New("invalid extraction version, snapshot or claims")
	}
	if err := exactKeys(wire.Classification, "type", "topics", "technology"); err != nil {
		return Extraction{}, errors.New("invalid extraction classification")
	}
	var classification Classification
	if err := json.Unmarshal(wire.Classification, &classification); err != nil || (classification.Type != "news" && classification.Type != "security-advisory") ||
		classification.Topics == nil || len(classification.Topics) > maxClassificationTopics {
		return Extraction{}, errors.New("invalid extraction classification")
	}
	for _, topic := range classification.Topics {
		if topic == "" || len(topic) > 32 {
			return Extraction{}, errors.New("invalid extraction classification")
		}
	}
	claims := make([]Claim, 0, len(wire.Claims))
	// Models copy text reliably but miscount UTF-8 byte offsets, so the
	// manifest carries exact quotes and Go derives the spans. A repeated quote
	// binds to its next occurrence in the same field.
	next := map[string]int{}
	for _, raw := range wire.Claims {
		if err := exactKeys(raw, "id", "field", "quote", "kind", "subject"); err != nil {
			return Extraction{}, err
		}
		var item struct {
			ID      string `json:"id"`
			Field   string `json:"field"`
			Quote   string `json:"quote"`
			Kind    string `json:"kind"`
			Subject string `json:"subject"`
		}
		if err := json.Unmarshal(raw, &item); err != nil {
			return Extraction{}, errors.New("invalid extraction claim")
		}
		text, ok := map[string]string{"title": input.Title, "summary": input.Summary}[item.Field]
		if !ok || strings.TrimSpace(item.Quote) == "" {
			return Extraction{}, errors.New("invalid claim field or quote")
		}
		key := item.Field + "\x00" + item.Quote
		offset := strings.Index(text[next[key]:], item.Quote)
		if offset < 0 {
			return Extraction{}, errors.New("claim quote not found in display text")
		}
		start := next[key] + offset
		next[key] = start + 1
		claims = append(claims, Claim{ID: item.ID, Field: item.Field, Start: start, End: start + len(item.Quote), Kind: item.Kind, Subject: item.Subject})
	}
	request := Request{ArticleID: input.ArticleID, ContentVersion: input.ContentVersion, Title: input.Title, Summary: input.Summary, Claims: claims}
	if err := request.Validate(); err != nil {
		return Extraction{}, err
	}
	return Extraction{ContractVersion: ExtractionVersion, ContentSnapshot: snapshot, Claims: claims, Classification: classification}, nil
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

// EncodeExtraction renders a manifest in the wire format DecodeExtraction
// accepts, deriving each quote from its span. Fixtures and tests use it.
func EncodeExtraction(e Extraction, input ExtractionInput) ([]byte, error) {
	type wireClaim struct {
		ID      string `json:"id"`
		Field   string `json:"field"`
		Quote   string `json:"quote"`
		Kind    string `json:"kind"`
		Subject string `json:"subject"`
	}
	claims := make([]wireClaim, 0, len(e.Claims))
	for _, c := range e.Claims {
		text := map[string]string{"title": input.Title, "summary": input.Summary}[c.Field]
		if c.Start < 0 || c.End > len(text) || c.Start >= c.End {
			return nil, errors.New("claim span outside display text")
		}
		claims = append(claims, wireClaim{c.ID, c.Field, text[c.Start:c.End], c.Kind, c.Subject})
	}
	// Test fixtures that predate classification encode a plain technology
	// news story.
	classification := e.Classification
	if classification.Type == "" {
		classification.Type = "news"
		classification.Technology = true
	}
	if classification.Topics == nil {
		classification.Topics = []string{}
	}
	return json.Marshal(struct {
		Version        string         `json:"contract_version"`
		Snapshot       string         `json:"content_snapshot"`
		Claims         []wireClaim    `json:"claims"`
		Classification Classification `json:"classification"`
	}{e.ContractVersion, e.ContentSnapshot, claims, classification})
}

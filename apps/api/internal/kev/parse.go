// Package kev prepares bounded, offline CISA KEV collection. It never admits
// sources, follows external references or grants publication eligibility.
package kev

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"strconv"
	"time"
	"unicode/utf8"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/articles"
)

func Parse(body []byte, at time.Time) (articles.KEVCatalog, error) {
	if len(body) > articles.MaxKEVBytes || !utf8.Valid(body) || !validUnicodeEscapes(body) || at.IsZero() {
		return articles.KEVCatalog{}, errors.New("invalid KEV body")
	}
	// encoding/json accepts duplicate object keys; reject ambiguity before decoding.
	tokens := json.NewDecoder(bytes.NewReader(body))
	tokens.UseNumber()
	if err := jsonValue(tokens, 0); err != nil {
		return articles.KEVCatalog{}, errors.New("ambiguous KEV JSON")
	}
	if _, err := tokens.Token(); err != io.EOF {
		return articles.KEVCatalog{}, errors.New("trailing KEV JSON")
	}
	var wire struct {
		// The live catalog names itself in "title"; it is accepted, not stored.
		Title    string                `json:"title"`
		Version  string                `json:"catalogVersion"`
		Released string                `json:"dateReleased"`
		Count    *int                  `json:"count"`
		Records  *[]articles.KEVRecord `json:"vulnerabilities"`
	}
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&wire) != nil || wire.Count == nil || wire.Records == nil {
		return articles.KEVCatalog{}, errors.New("invalid KEV document")
	}
	catalog := articles.KEVCatalog{Version: wire.Version, Released: wire.Released, Count: *wire.Count, Records: *wire.Records}
	if catalog.Validate() != nil {
		return articles.KEVCatalog{}, errors.New("invalid KEV snapshot")
	}
	released, _ := time.Parse(time.RFC3339Nano, catalog.Released)
	if released.After(at.Add(24 * time.Hour)) {
		return articles.KEVCatalog{}, errors.New("future KEV release")
	}
	return catalog, nil
}

// encoding/json repairs unpaired UTF-16 escapes with U+FFFD even in a valid
// UTF-8 byte stream. Refuse those before decoding/hashing, while retaining valid
// literal replacement markers, escaped backslashes and supplementary characters.
func validUnicodeEscapes(body []byte) bool {
	for i := 0; i < len(body); i++ {
		if body[i] != '\\' {
			continue
		}
		i++
		if i >= len(body) {
			return false
		}
		if body[i] != 'u' {
			continue
		}
		if i+4 >= len(body) {
			return false
		}
		unit, err := strconv.ParseUint(string(body[i+1:i+5]), 16, 16)
		if err != nil {
			return false
		}
		i += 4
		if unit >= 0xdc00 && unit <= 0xdfff {
			return false
		}
		if unit >= 0xd800 && unit <= 0xdbff {
			if i+6 >= len(body) || body[i+1] != '\\' || body[i+2] != 'u' {
				return false
			}
			low, err := strconv.ParseUint(string(body[i+3:i+7]), 16, 16)
			if err != nil || low < 0xdc00 || low > 0xdfff {
				return false
			}
			i += 6
		}
	}
	return true
}

func jsonValue(d *json.Decoder, depth int) error {
	if depth > 16 {
		return errors.New("excessive JSON depth")
	}
	token, err := d.Token()
	if err != nil {
		return err
	}
	switch token {
	case json.Delim('{'):
		keys := make(map[string]bool)
		for d.More() {
			key, err := d.Token()
			if err != nil {
				return err
			}
			name, ok := key.(string)
			if !ok || keys[name] || !knownField(depth, name) {
				return errors.New("duplicate JSON key")
			}
			keys[name] = true
			if err := jsonValue(d, depth+1); err != nil {
				return err
			}
		}
		_, err = d.Token()
	case json.Delim('['):
		items := 0
		for d.More() {
			items++
			if depth == 1 && items > articles.MaxKEVRecords || depth == 3 && items > 64 {
				return errors.New("oversized KEV JSON array")
			}
			if err := jsonValue(d, depth+1); err != nil {
				return err
			}
		}
		_, err = d.Token()
	}
	return err
}

func knownField(depth int, name string) bool {
	if depth == 0 {
		switch name {
		case "title", "catalogVersion", "dateReleased", "count", "vulnerabilities":
			return true
		}
	}
	if depth == 2 {
		switch name {
		case "cveID", "vendorProject", "product", "vulnerabilityName", "dateAdded", "shortDescription", "requiredAction", "dueDate", "knownRansomwareCampaignUse", "forensicTriage", "notes", "cwes":
			return true
		}
	}
	return false
}

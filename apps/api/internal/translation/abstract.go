package translation

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"math"
	"unicode/utf8"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/reading"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/readinglanguage"
)

func (r Request) abstractInputID() (string, error) {
	if r.Key.ContentVersion > math.MaxInt32 || !readinglanguage.KnownLanguage(r.Key.OriginalLanguage) || !text(r.Key.OriginalLanguage, 64, true) ||
		r.Original.Title != "" || r.Original.Summary != "" || !text(r.Original.Abstract, MaxAbstractCharacters, true) {
		return "", ErrInput
	}
	if _, err := readinglanguage.NewTranslationKey(r.Key.Snapshot, r.Key.Target); err != nil {
		return "", ErrInput
	}
	plan, err := readinglanguage.Resolve(r.Key.Snapshot, readinglanguage.NewPreferences(string(r.Key.Target)), readinglanguage.Permissions{ReadOriginal: true, ReadAbstract: true, TranslateAbstract: true}, nil)
	if err != nil || plan.Status == readinglanguage.Original {
		return "", ErrInput
	}
	data, err := json.Marshal(struct {
		Version  string
		Key      readinglanguage.TranslationKey
		Original reading.Text
	}{AbstractVersion, r.Key, r.Original})
	if err != nil || len(data) > MaxAbstractInputBytes {
		return "", ErrInput
	}
	hash := sha256.Sum256(data)
	return hex.EncodeToString(hash[:]), nil
}

// Abstract responses cannot contain title/summary fields, even if empty.
func decodeAbstract(reader io.Reader, request Request) (Result, error) {
	id, err := request.InputID()
	if err != nil {
		return Result{}, ErrInput
	}
	if reader == nil {
		return Result{}, ErrOutput
	}
	data, err := io.ReadAll(io.LimitReader(reader, MaxResponseBytes+1))
	if err != nil || len(data) > MaxResponseBytes || !utf8.Valid(data) || !json.Valid(data) || !unicodeEscapes(data) {
		return Result{}, ErrOutput
	}
	// Decode string tokens rather than a struct: JSON duplicate keys and nulls
	// must not be repaired or silently accepted by encoding/json.
	d := json.NewDecoder(bytes.NewReader(data))
	if t, e := d.Token(); e != nil || t != json.Delim('{') {
		return Result{}, ErrOutput
	}
	values := map[string]string{}
	for d.More() {
		t, e := d.Token()
		if e != nil {
			return Result{}, ErrOutput
		}
		name, ok := t.(string)
		if !ok {
			return Result{}, ErrOutput
		}
		switch name {
		case "contract_version", "input_id", "target_language", "abstract":
		default:
			return Result{}, ErrOutput
		}
		if _, ok := values[name]; ok {
			return Result{}, ErrOutput
		}
		var v *string
		if d.Decode(&v) != nil || v == nil {
			return Result{}, ErrOutput
		}
		values[name] = *v
	}
	if t, e := d.Token(); e != nil || t != json.Delim('}') || len(values) != 4 {
		return Result{}, ErrOutput
	}
	if _, err := d.Token(); err != io.EOF {
		return Result{}, ErrOutput
	}
	if values["contract_version"] != AbstractVersion || values["input_id"] != id || values["target_language"] != string(request.Key.Target) || !text(values["abstract"], MaxAbstractCharacters, true) {
		return Result{}, ErrOutput
	}
	return Result{InputID: id, Target: request.Key.Target, Text: reading.Text{Abstract: values["abstract"]}}, nil
}

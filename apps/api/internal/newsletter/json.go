package newsletter

import (
	"bytes"
	"encoding/json"
	"io"
	"slices"
	"strconv"
)

// object checks exact spelling and cardinality before struct decoding (which
// would otherwise accept case aliases and silently overwrite duplicate keys).
func object(body []byte, keys []string) (map[string]json.RawMessage, error) {
	decoder := json.NewDecoder(bytes.NewReader(body))
	start, err := decoder.Token()
	if err != nil || start != json.Delim('{') {
		return nil, ErrAssessment
	}
	fields := map[string]json.RawMessage{}
	for decoder.More() {
		token, err := decoder.Token()
		if err != nil {
			return nil, ErrAssessment
		}
		key, ok := token.(string)
		if !ok || !slices.Contains(keys, key) {
			return nil, ErrAssessment
		}
		if _, exists := fields[key]; exists {
			return nil, ErrAssessment
		}
		var value json.RawMessage
		if decoder.Decode(&value) != nil || key != "event" && bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
			return nil, ErrAssessment
		}
		fields[key] = value
	}
	end, err := decoder.Token()
	if err != nil || end != json.Delim('}') || len(fields) != len(keys) {
		return nil, ErrAssessment
	}
	if _, err := decoder.Token(); err != io.EOF {
		return nil, ErrAssessment
	}
	if !unicodeEscapes(body) {
		return nil, ErrAssessment
	}
	return fields, nil
}

// encoding/json repairs unpaired UTF-16 escapes. Reject them before they can
// change a supplied explanation or quote; valid pairs and literal U+FFFD remain.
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
		n, err := strconv.ParseUint(string(data[i+1:i+5]), 16, 16)
		if err != nil {
			return false
		}
		i += 4
		if n >= 0xD800 && n <= 0xDBFF {
			if i+6 >= len(data) || data[i+1] != '\\' || data[i+2] != 'u' {
				return false
			}
			low, err := strconv.ParseUint(string(data[i+3:i+7]), 16, 16)
			if err != nil || low < 0xDC00 || low > 0xDFFF {
				return false
			}
			i += 6
		} else if n >= 0xDC00 && n <= 0xDFFF {
			return false
		}
	}
	return true
}

package articles

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"slices"
)

var ErrCursor = errors.New("invalid discovery cursor")
var ErrClassification = errors.New("invalid or stale classification")

// AreaFilter owns the reading-area mapping; clients supply IDs, never policy.
func AreaFilter(area string, topics []string) (Filter, error) {
	var types []string
	switch area {
	case "":
	case "news":
		types = []string{string(ContentNews), string(ContentSecurityAdvisory)}
	case "papers":
		types = []string{string(ContentPaper)}
	default:
		return Filter{}, ErrFilter
	}
	return NewFilter(topics, types)
}

func NormalizeClassification(value Classification) (Classification, error) {
	if value.Type == "" {
		value.Type = ContentUnknown
	}
	raw := make([]string, len(value.Topics))
	for i, topic := range value.Topics {
		raw[i] = string(topic)
	}
	filter, err := NewFilter(raw, []string{string(value.Type)})
	if err != nil || (value.Type == ContentSecurityAdvisory && !slices.Contains(filter.topics, TopicSecurity)) {
		return Classification{}, ErrClassification
	}
	return Classification{Type: value.Type, Topics: filter.Topics()}, nil
}

type continuation struct {
	Version   int    `json:"v"`
	Before    int64  `json:"before"`
	Selection string `json:"selection"`
}

func filterBinding(filter Filter) string {
	value := struct {
		Topics []Topic
		Types  []ContentType
		Terms  []string `json:",omitempty"`
	}{filter.topics, filter.types, filter.terms}
	body, _ := json.Marshal(value)
	hash := sha256.Sum256(body)
	return hex.EncodeToString(hash[:])
}

// Cursors bind public filters, not authorization or a historical snapshot. They
// are intentionally unsigned; forging a boundary cannot bypass public visibility.
func EncodeCursor(filter Filter, before int64) string {
	body, _ := json.Marshal(continuation{Version: 1, Before: before, Selection: filterBinding(filter)})
	return base64.RawURLEncoding.EncodeToString(body)
}

func DecodeCursor(filter Filter, token string) (int64, error) {
	if token == "" {
		return 0, nil
	}
	if len(token) > 256 {
		return 0, ErrCursor
	}
	body, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil {
		return 0, ErrCursor
	}
	var value continuation
	if json.Unmarshal(body, &value) != nil || value.Version != 1 || value.Before < 1 || value.Selection != filterBinding(filter) || EncodeCursor(filter, value.Before) != token {
		return 0, ErrCursor
	}
	return value.Before, nil
}

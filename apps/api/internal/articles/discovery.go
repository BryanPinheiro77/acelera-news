package articles

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"slices"
	"time"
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

// Position is where a page ends. At is the feed date the API emitted for that
// row when the filter orders by date (ADR 0063); the cursor keeps it, so a later
// edit or withdrawal of the boundary article cannot move the next page.
type Position struct {
	ID int64
	At time.Time
}

// Version 1 continues the ID order; version 2 the date order, with its date.
type continuation struct {
	Version   int    `json:"v"`
	Before    int64  `json:"before"`
	At        int64  `json:"at,omitempty"`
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
func EncodeCursor(filter Filter, before Position) string {
	value := continuation{Version: 1, Before: before.ID, Selection: filterBinding(filter)}
	if filter.byDate {
		value.Version, value.At = 2, before.At.Unix()
	}
	body, _ := json.Marshal(value)
	return base64.RawURLEncoding.EncodeToString(body)
}

// DecodeCursor rejects a cursor from the other order, so a client never mixes
// ID and date positions.
func DecodeCursor(filter Filter, token string) (Position, error) {
	if token == "" {
		return Position{}, nil
	}
	if len(token) > 256 {
		return Position{}, ErrCursor
	}
	body, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil {
		return Position{}, ErrCursor
	}
	var value continuation
	version := 1
	if filter.byDate {
		version = 2
	}
	if json.Unmarshal(body, &value) != nil || value.Version != version || value.Before < 1 || value.Selection != filterBinding(filter) {
		return Position{}, ErrCursor
	}
	position := Position{ID: value.Before}
	if filter.byDate {
		position.At = time.Unix(value.At, 0).UTC()
	}
	if EncodeCursor(filter, position) != token {
		return Position{}, ErrCursor
	}
	return position, nil
}

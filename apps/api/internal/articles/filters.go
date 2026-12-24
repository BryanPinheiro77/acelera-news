package articles

import (
	"errors"
	"slices"
)

type Topic string

const (
	TopicAI          Topic = "ai"
	TopicSecurity    Topic = "security"
	TopicDevelopment Topic = "development"
	TopicScience     Topic = "science"
	TopicOpenSource  Topic = "open-source"
	TopicWeb         Topic = "web"
)

type ContentType string

const (
	ContentUnknown          ContentType = "unknown"
	ContentNews             ContentType = "news"
	ContentPaper            ContentType = "paper"
	ContentSecurityAdvisory ContentType = "security-advisory"
)

var ErrFilter = errors.New("invalid discovery filter")

var topicCatalog = [...]Topic{TopicAI, TopicSecurity, TopicDevelopment, TopicScience, TopicOpenSource, TopicWeb}
var contentTypeCatalog = [...]ContentType{ContentUnknown, ContentNews, ContentPaper, ContentSecurityAdvisory}

// Classification is supplied metadata, not a source-admission or truth verdict.
// A paper's type says nothing about its topics or peer-review status. Missing
// type is unknown; missing topics do not acquire inferred labels.
type Classification struct {
	Type   ContentType
	Topics []Topic
}

// Filter is immutable selection: OR within each dimension, AND between them.
// Empty dimensions impose no restriction. HTTP parsing, publication visibility,
// storage and cursor handling remain outside this offline contract.
type Filter struct {
	topics []Topic
	types  []ContentType
	terms  []string // Folded search words (issue #110).
	byDate bool     // Order by the date cards show (ADR 0063) instead of ID.
}

// ByDate selects the order by the date cards show. Clients ask for it
// explicitly, so clients that expect descending IDs keep receiving them.
func (f Filter) ByDate() Filter {
	f.byDate = true
	return f
}

func (f Filter) OrderedByDate() bool { return f.byDate }

func knownTopic(topic Topic) bool {
	return slices.Contains(topicCatalog[:], topic)
}

func knownContentType(kind ContentType) bool {
	return slices.Contains(contentTypeCatalog[:], kind)
}

// NewFilter accepts canonical locale-independent IDs, never translated UI labels.
// Raw selection counts are bounded by the initial catalog sizes, including repeats.
func NewFilter(topics []string, types []string) (Filter, error) {
	if len(topics) > len(topicCatalog) || len(types) > len(contentTypeCatalog) {
		return Filter{}, ErrFilter
	}
	var filter Filter
	for _, raw := range topics {
		topic := Topic(raw)
		if !knownTopic(topic) {
			return Filter{}, ErrFilter
		}
		filter.topics = append(filter.topics, topic)
	}
	for _, raw := range types {
		kind := ContentType(raw)
		if !knownContentType(kind) {
			return Filter{}, ErrFilter
		}
		filter.types = append(filter.types, kind)
	}
	slices.Sort(filter.topics)
	filter.topics = slices.Compact(filter.topics)
	slices.Sort(filter.types)
	filter.types = slices.Compact(filter.types)
	return filter, nil
}

func (f Filter) Topics() []Topic      { return slices.Clone(f.topics) }
func (f Filter) Types() []ContentType { return slices.Clone(f.types) }

// Matches does not establish visibility, assign topics or inspect source text.
// Ingestion must validate classification separately; invalid types fail closed.
func (f Filter) Matches(item Classification) bool {
	kind := item.Type
	if kind == "" {
		kind = ContentUnknown
	}
	if !knownContentType(kind) {
		return false
	}
	if len(f.types) != 0 && !slices.Contains(f.types, kind) {
		return false
	}
	if len(f.topics) == 0 {
		return true
	}
	for _, topic := range f.topics {
		if slices.Contains(item.Topics, topic) {
			return true
		}
	}
	return false
}

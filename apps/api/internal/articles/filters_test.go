package articles

import (
	"errors"
	"reflect"
	"testing"
)

func TestFiltersCombineTopicsAndContentTypes(t *testing.T) {
	items := []Classification{
		{Type: ContentNews, Topics: []Topic{TopicAI}},
		{Type: ContentNews, Topics: []Topic{TopicWeb}},
		{Type: ContentPaper, Topics: []Topic{TopicSecurity}},
		{Type: ContentPaper, Topics: []Topic{TopicDevelopment, TopicScience}},
		{Type: ContentPaper, Topics: []Topic{TopicAI, TopicSecurity}},
		{Type: ContentSecurityAdvisory, Topics: []Topic{TopicSecurity}},
		{}, // Missing classification stays unknown, never an assumed news item.
	}
	for _, tc := range []struct {
		name   string
		topics []string
		types  []string
		want   []int
	}{
		{"unfiltered", nil, nil, []int{0, 1, 2, 3, 4, 5, 6}},
		{"any topic", []string{"ai", "security"}, nil, []int{0, 2, 4, 5}},
		{"papers across topics", nil, []string{"paper"}, []int{2, 3, 4}},
		{"topic OR then paper AND", []string{"ai", "security"}, []string{"paper"}, []int{2, 4}},
		{"news area includes advisories", nil, []string{"news", "security-advisory"}, []int{0, 1, 5}},
		{"security in news area", []string{"security"}, []string{"news", "security-advisory"}, []int{5}},
		{"security papers", []string{"security"}, []string{"paper"}, []int{2, 4}},
		{"empty result", []string{"web"}, []string{"paper"}, nil},
		{"unknown metadata", nil, []string{"unknown"}, []int{6}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			filter, err := NewFilter(tc.topics, tc.types)
			if err != nil {
				t.Fatal(err)
			}
			var got []int
			for i, item := range items {
				if filter.Matches(item) {
					got = append(got, i)
				}
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("matches=%v, want=%v", got, tc.want)
			}
		})
	}
}

func TestFiltersRejectInvalidRequestsAndMetadata(t *testing.T) {
	tooManyTopics := make([]string, len(topicCatalog)+1)
	for i := range tooManyTopics {
		tooManyTopics[i] = "ai"
	}
	tooManyTypes := make([]string, len(contentTypeCatalog)+1)
	for i := range tooManyTypes {
		tooManyTypes[i] = "news"
	}
	for _, tc := range []struct{ topics, types []string }{
		{topics: []string{"IA"}}, {topics: []string{"unknown"}}, {topics: []string{""}},
		{topics: tooManyTopics},
		{types: []string{"papers"}}, {types: []string{"Paper"}}, {types: []string{""}},
		{types: tooManyTypes},
	} {
		if _, err := NewFilter(tc.topics, tc.types); !errors.Is(err, ErrFilter) {
			t.Fatalf("invalid selection accepted: %+v / %v", tc, err)
		}
	}
	filter, err := NewFilter(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if filter.Matches(Classification{Type: "invented"}) {
		t.Fatal("unrecognized content type matched as valid metadata")
	}
	paper, err := NewFilter([]string{"ai"}, []string{"paper"})
	if err != nil {
		t.Fatal(err)
	}
	if paper.Matches(Classification{Topics: []Topic{TopicAI}}) || paper.Matches(Classification{Type: ContentPaper}) {
		t.Fatal("missing metadata satisfied an explicit filter")
	}
}

func TestFiltersAcceptEntireCatalog(t *testing.T) {
	var topics, types []string
	for _, topic := range topicCatalog {
		topics = append(topics, string(topic))
	}
	for _, kind := range contentTypeCatalog {
		types = append(types, string(kind))
	}
	filter, err := NewFilter(topics, types)
	if err != nil || len(filter.Topics()) != len(topicCatalog) || len(filter.Types()) != len(contentTypeCatalog) {
		t.Fatal("full catalog is not selectable", err)
	}
	for _, topic := range topicCatalog {
		for _, kind := range contentTypeCatalog {
			if !filter.Matches(Classification{Type: kind, Topics: []Topic{topic}}) {
				t.Fatalf("catalog entry cannot match: %s / %s", topic, kind)
			}
		}
	}
}

func TestFiltersCanonicalizeWithoutSharingMutableSelections(t *testing.T) {
	topics := []string{"security", "ai", "security"}
	types := []string{"security-advisory", "news", "news"}
	filter, err := NewFilter(topics, types)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(filter.Topics(), []Topic{TopicAI, TopicSecurity}) ||
		!reflect.DeepEqual(filter.Types(), []ContentType{ContentNews, ContentSecurityAdvisory}) {
		t.Fatal("selection is not canonical and deduplicated")
	}
	topics[0], types[0] = "web", "paper"
	returnedTopics, returnedTypes := filter.Topics(), filter.Types()
	returnedTopics[0], returnedTypes[0] = TopicWeb, ContentPaper
	if !filter.Matches(Classification{Type: ContentNews, Topics: []Topic{TopicAI}}) ||
		filter.Matches(Classification{Type: ContentPaper, Topics: []Topic{TopicWeb}}) {
		t.Fatal("caller mutated an existing filter through input/output slices")
	}
	var zero Filter
	if !zero.Matches(Classification{}) {
		t.Fatal("zero filter unexpectedly excludes unknown metadata")
	}
}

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
	for _, tc := range []struct{ topics, types []string }{
		{topics: []string{"IA"}}, {topics: []string{"unknown"}}, {topics: []string{""}},
		{topics: []string{"ai", "ai", "ai", "ai", "ai", "ai", "ai"}},
		{types: []string{"papers"}}, {types: []string{"Paper"}}, {types: []string{""}},
		{types: []string{"news", "news", "news", "news", "news"}},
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

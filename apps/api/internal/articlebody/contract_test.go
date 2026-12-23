package articlebody

import (
	"encoding/json"
	"strings"
	"testing"
)

func validRequest() Request {
	return Request{Version: PromptVersion, Language: "pt-BR", Title: "Synthetic release", Summary: "Synthetic summary.",
		SourceName: "Synthetic Outlet", Materials: []Material{{Role: RoleOriginal, URL: "https://outlet.invalid/story", Text: "Synthetic story text."}}}
}

func TestRequestValidation(t *testing.T) {
	if err := validRequest().Validate(); err != nil {
		t.Fatal(err)
	}
	cases := map[string]func(*Request){
		"version":       func(r *Request) { r.Version = "other" },
		"language":      func(r *Request) { r.Language = "fr" },
		"empty title":   func(r *Request) { r.Title = " " },
		"no materials":  func(r *Request) { r.Materials = nil },
		"http material": func(r *Request) { r.Materials[0].URL = "http://outlet.invalid/story" },
		"unknown role":  func(r *Request) { r.Materials[0].Role = "other" },
		"original second": func(r *Request) {
			r.Materials = append([]Material{{Role: RoleCorroborating, URL: "https://a.invalid/x", Text: "x"}}, r.Materials...)
		},
		"retelling with page": func(r *Request) {
			r.Materials = append(r.Materials, Material{Role: RoleRetelling, URL: "https://outlet.invalid/story", Text: "x"})
		},
		"control character": func(r *Request) { r.Materials[0].Text = "bad\x00text" },
		"too many": func(r *Request) {
			for len(r.Materials) <= MaxMaterials {
				r.Materials = append(r.Materials, Material{Role: RoleCorroborating, URL: "https://a.invalid/x", Text: "x"})
			}
		},
		"too much text": func(r *Request) {
			r.Materials = []Material{{Role: RoleCorroborating, URL: "https://a.invalid/x", Text: strings.Repeat("a", MaxMaterialBytes/2+1)},
				{Role: RoleCorroborating, URL: "https://b.invalid/x", Text: strings.Repeat("b", MaxMaterialBytes/2+1)}}
		},
	}
	for name, mutate := range cases {
		r := validRequest()
		mutate(&r)
		if r.Validate() == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func paragraphsJSON(paragraphs ...string) string {
	encoded, _ := json.Marshal(map[string]any{"insufficient": false, "paragraphs": paragraphs})
	return string(encoded)
}

func TestDecodeAcceptsBoundedProse(t *testing.T) {
	got, err := Decode(strings.NewReader(paragraphsJSON(" First paragraph. ", "Second paragraph.", "Third paragraph.")))
	if err != nil || got.Insufficient || len(got.Paragraphs) != 3 || got.Paragraphs[0] != "First paragraph." {
		t.Fatalf("%+v %v", got, err)
	}
	got, err = Decode(strings.NewReader(`{"insufficient": true, "paragraphs": []}`))
	if err != nil || !got.Insufficient || len(got.Paragraphs) != 0 {
		t.Fatalf("%+v %v", got, err)
	}
}

func TestDecodeRejectsMalformedOrUnboundedOutput(t *testing.T) {
	long := strings.Repeat("a", MaxParagraphRune+1)
	near := strings.Repeat("b", MaxParagraphRune)
	for name, body := range map[string]string{
		"missing flag":           `{"paragraphs": ["a", "b", "c"]}`,
		"unknown field":          `{"insufficient": false, "paragraphs": ["a", "b", "c"], "title": "x"}`,
		"insufficient with text": `{"insufficient": true, "paragraphs": ["a"]}`,
		"too few":                paragraphsJSON("a", "b"),
		"too many":               paragraphsJSON("a", "b", "c", "d", "e", "f", "g", "h", "i"),
		"long paragraph":         paragraphsJSON(long, "b", "c"),
		"long body":              paragraphsJSON(near, near, near, near, near),
		"markup":                 paragraphsJSON("<script>x</script>", "b", "c"),
		"blank paragraph":        paragraphsJSON(" ", "b", "c"),
		"trailing data":          paragraphsJSON("a", "b", "c") + `{}`,
		"not json":               `paragraphs`,
	} {
		if _, err := Decode(strings.NewReader(body)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestCopiedDetectsLongVerbatimRuns(t *testing.T) {
	source := "The project released version 2.4 today with a new scheduler that reduces latency for every workload on shared clusters, " +
		"according to the maintainers, who said the change was tested for months on production systems before release."
	materials := []Material{{Role: RoleOriginal, URL: "https://outlet.invalid/story", Text: source}}
	// 25 copied words, with different case and punctuation.
	copied := "with a new scheduler that reduces latency for every workload on shared clusters according to the maintainers who said the change was tested for months"
	if !Copied([]string{"Intro. " + strings.ToUpper(copied) + "!"}, materials) {
		t.Fatal("twenty-five copied words were not detected")
	}
	// 24 copied words stay below the guard.
	shorter := "a new scheduler that reduces latency for every workload on shared clusters according to the maintainers who said the change was tested for months"
	if Copied([]string{"Intro. " + shorter + "."}, materials) {
		t.Fatal("twenty-four copied words were flagged")
	}
	if Copied([]string{"Version 2.4 arrived today. Its new scheduler cuts latency on shared clusters for all workloads."}, materials) {
		t.Fatal("a retelling was flagged as copied")
	}
	if Copied([]string{"anything at all"}, nil) {
		t.Fatal("no material cannot be copied")
	}
}

package articlebody

import (
	"encoding/json"
	"fmt"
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
		"long avoid":        func(r *Request) { r.Avoid = strings.Repeat("a", 1001) },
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

func TestExplainerRequestAndResponse(t *testing.T) {
	r := Request{Version: ExplainerVersion, Kind: KindPaper, Review: ReviewUnknown, Language: "es", Title: "Synthetic paper", SourceName: "arXiv",
		Materials: []Material{{Role: RoleRecord, URL: "https://arxiv.org/abs/2612.00001", Text: "Abstract: synthetic."},
			{Role: RolePaper, URL: "https://arxiv.org/html/2612.00001v1", Text: "## 1 Introduction\nSynthetic."}}}
	if err := r.Validate(); err != nil {
		t.Fatal(err)
	}
	if prompt, schema := r.Prompt(); prompt != ExplainerPrompt || schema != ExplainerSchema {
		t.Fatal("explainer prompt")
	}
	for name, mutate := range map[string]func(*Request){
		"news version":    func(r *Request) { r.Version = PromptVersion },
		"no kind":         func(r *Request) { r.Kind = "" },
		"review missing":  func(r *Request) { r.Review = "" },
		"advisory review": func(r *Request) { r.Kind = KindAdvisory },
		"page role":       func(r *Request) { r.Materials[0].Role = RoleOriginal },
		"paper first":     func(r *Request) { r.Materials[0], r.Materials[1] = r.Materials[1], r.Materials[0] },
		"advisory paper":  func(r *Request) { r.Kind, r.Review = KindAdvisory, "" },
		"news with kind": func(r *Request) {
			r.Version, r.Materials = PromptVersion, []Material{{Role: RoleOriginal, URL: "https://a.invalid/x", Text: "x"}}
		},
	} {
		bad := r
		bad.Materials = append([]Material(nil), r.Materials...)
		mutate(&bad)
		if bad.Validate() == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	good := `{"insufficient":false,"paragraphs":[{"part":"what","text":"A."},{"part":"details","text":"B."},{"part":"details","text":"C."},{"part":"impact","text":"D."},{"part":"closing","text":"E."}]}`
	response, err := DecodeExplainer(strings.NewReader(good))
	if err != nil || len(response.Paragraphs) != 5 || fmt.Sprint(response.Sections) != "[1 2 2 3 4]" {
		t.Fatalf("%+v %v", response, err)
	}
	for _, bad := range []string{
		`{"insufficient":false,"paragraphs":[{"part":"what","text":"A."},{"part":"impact","text":"B."},{"part":"details","text":"C."},{"part":"closing","text":"D."}]}`,
		`{"insufficient":false,"paragraphs":[{"part":"what","text":"A."},{"part":"details","text":"B."},{"part":"impact","text":"C."}]}`,
		`{"insufficient":false,"paragraphs":[{"part":"intro","text":"A."},{"part":"details","text":"B."},{"part":"impact","text":"C."},{"part":"closing","text":"D."}]}`,
		`{"insufficient":false,"paragraphs":[{"part":"what","text":"<b>A</b>"},{"part":"details","text":"B."},{"part":"impact","text":"C."},{"part":"closing","text":"D."}]}`,
		`{"insufficient":true,"paragraphs":[{"part":"what","text":"A."}]}`,
		`{"insufficient":false,"paragraphs":["A.","B.","C.","D."]}`,
		`{"insufficient":false,"paragraphs":[{"part":"what","text":"A."},{"part":"what","text":"B."},{"part":"what","text":"C."},{"part":"details","text":"D."},{"part":"impact","text":"E."},{"part":"closing","text":"F."}]}`,
	} {
		if _, err := DecodeExplainer(strings.NewReader(bad)); err == nil {
			t.Errorf("accepted %s", bad)
		}
	}
	if response, err := DecodeFor(ExplainerVersion, strings.NewReader(`{"insufficient":true,"paragraphs":[]}`)); err != nil || !response.Insufficient {
		t.Fatal("insufficient explanation")
	}
	var schema map[string]any
	if json.Unmarshal([]byte(ExplainerSchema), &schema) != nil {
		t.Fatal("explainer schema is not JSON")
	}
}

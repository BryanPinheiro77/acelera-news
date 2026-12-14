package verification

import (
	"encoding/json"
	"strings"
	"testing"
)

func extractionFixture(t *testing.T) (ExtractionInput, string) {
	t.Helper()
	input := ExtractionInput{ArticleID: 1, ContentVersion: 1, Title: "Versão sintética anunciada.", Summary: "Recurso sintético em beta."}
	snapshot, err := input.SnapshotID()
	if err != nil {
		t.Fatal(err)
	}
	response := Extraction{ContractVersion: ExtractionVersion, ContentSnapshot: snapshot, Claims: []Claim{
		{ID: "title-1", Field: "title", Start: 0, End: len(input.Title), Kind: KindSubjectFact, Subject: "Synthetic Labs"},
		{ID: "summary-1", Field: "summary", Start: 0, End: len(input.Summary), Kind: KindSubjectFact, Subject: "Synthetic Labs"},
	}}
	body, err := json.Marshal(response)
	if err != nil {
		t.Fatal(err)
	}
	return input, string(body)
}

func TestExtractionBindsTextVersionAndUTF8Spans(t *testing.T) {
	input, body := extractionFixture(t)
	result, err := DecodeExtraction(strings.NewReader(body), input)
	if err != nil || len(result.Claims) != 2 {
		t.Fatalf("got %+v %v", result, err)
	}
	for _, mutate := range []func(*ExtractionInput){
		func(i *ExtractionInput) { i.ArticleID++ }, func(i *ExtractionInput) { i.ContentVersion++ },
		func(i *ExtractionInput) { i.Title += " Changed." }, func(i *ExtractionInput) { i.Summary += " Changed." },
	} {
		changed := input
		mutate(&changed)
		if _, err := DecodeExtraction(strings.NewReader(body), changed); err == nil {
			t.Fatal("stale extraction accepted")
		}
	}
}

func TestExtractionRejectsInvalidOrPrivilegedResponses(t *testing.T) {
	input, valid := extractionFixture(t)
	for name, body := range map[string]string{
		"missing start":      strings.Replace(valid, `"start":0,`, "", 1),
		"null start":         strings.Replace(valid, `"start":0`, `"start":null`, 1),
		"wrong field casing": strings.Replace(valid, `"field":`, `"FIELD":`, 1),
		"unknown field":      strings.Replace(valid, `"start":0`, `"start":0,"publish":true`, 1),
		"duplicate key":      strings.Replace(valid, `"start":0`, `"start":0,"start":1`, 1),
		"split Unicode":      strings.Replace(valid, `"start":0`, `"start":5`, 1),
		"uncovered title":    strings.Replace(valid, `"start":0`, `"start":8`, 1),
		"duplicate claim":    strings.Replace(valid, `"summary-1"`, `"title-1"`, 1),
		"unsupported field":  strings.Replace(valid, `"summary"`, `"full_article"`, 1),
		"negative span":      strings.Replace(valid, `"start":0`, `"start":-1`, 1),
		"invalid version":    strings.Replace(valid, ExtractionVersion, "future", 1),
		"trailing JSON":      valid + " {}", "markdown": "```json\n" + valid + "\n```",
		"oversized": strings.Repeat(" ", MaxResponseBytes+1), "null": "null",
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := DecodeExtraction(strings.NewReader(body), input); err == nil {
				t.Fatal("invalid extraction accepted")
			}
		})
	}
}

func FuzzDecodeExtraction(f *testing.F) {
	f.Add(`{}`)
	f.Add(`null`)
	input := ExtractionInput{ArticleID: 1, ContentVersion: 1, Title: "Synthetic title."}
	snapshot, err := input.SnapshotID()
	if err != nil {
		f.Fatal(err)
	}
	seed, err := json.Marshal(Extraction{ContractVersion: ExtractionVersion, ContentSnapshot: snapshot, Claims: []Claim{{ID: "title-1", Field: "title", Start: 0, End: len(input.Title), Kind: KindSubjectFact, Subject: "Synthetic Labs"}}})
	if err != nil {
		f.Fatal(err)
	}
	f.Add(string(seed))
	f.Fuzz(func(t *testing.T, body string) {
		input := ExtractionInput{ArticleID: 1, ContentVersion: 1, Title: "Synthetic title."}
		result, err := DecodeExtraction(strings.NewReader(body), input)
		if err == nil {
			r := Request{ArticleID: 1, ContentVersion: 1, Title: input.Title, Claims: result.Claims}
			if r.Validate() != nil {
				t.Fatal("decoder returned invalid spans")
			}
		}
	})
}

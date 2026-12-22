package verification

import (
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
		{ID: "title-1", Field: "title", Start: 0, End: len(input.Title), Kind: KindSubjectFact, Subject: "Versão sintética"},
		{ID: "summary-1", Field: "summary", Start: 0, End: len(input.Summary), Kind: KindGeneralFact},
	}}
	body, err := EncodeExtraction(response, input)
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
		"missing quote":      strings.Replace(valid, `"quote":"Versão sintética anunciada.",`, "", 1),
		"null quote":         strings.Replace(valid, `"quote":"Versão sintética anunciada."`, `"quote":null`, 1),
		"wrong field casing": strings.Replace(valid, `"field":`, `"FIELD":`, 1),
		"unknown field":      strings.Replace(valid, `"kind":"subject_fact"`, `"kind":"subject_fact","publish":true`, 1),
		"legacy offsets":     strings.Replace(valid, `"quote":"Versão sintética anunciada."`, `"start":0,"end":28`, 1),
		"duplicate key":      strings.Replace(valid, `"quote":"Versão sintética anunciada."`, `"quote":"Versão sintética anunciada.","quote":"x"`, 1),
		"paraphrased quote":  strings.Replace(valid, `"quote":"Versão sintética anunciada."`, `"quote":"Versao sintetica anunciada."`, 1),
		"uncovered title":    strings.Replace(valid, `"quote":"Versão sintética anunciada."`, `"quote":"anunciada."`, 1),
		"blank quote":        strings.Replace(valid, `"quote":"Versão sintética anunciada."`, `"quote":"  "`, 1),
		"duplicate claim":    strings.Replace(valid, `"summary-1"`, `"title-1"`, 1),
		"unsupported field":  strings.Replace(valid, `"field":"summary"`, `"field":"full_article"`, 1),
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
	seed, err := EncodeExtraction(Extraction{ContractVersion: ExtractionVersion, ContentSnapshot: snapshot, Claims: []Claim{{ID: "title-1", Field: "title", Start: 0, End: len(input.Title), Kind: KindGeneralFact}}}, input)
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

func TestExtractionDerivesSpansFromQuotes(t *testing.T) {
	input, body := extractionFixture(t)
	result, err := DecodeExtraction(strings.NewReader(body), input)
	if err != nil {
		t.Fatal(err)
	}
	title := result.Claims[0]
	if title.Start != 0 || title.End != len(input.Title) || input.Title[title.Start:title.End] != "Versão sintética anunciada." {
		t.Fatalf("span not derived from the quote: %+v", title)
	}
	// A repeated quote binds to its next occurrence.
	repeated := ExtractionInput{ArticleID: 1, ContentVersion: 1, Title: "Go 1.27. Go 1.27."}
	snapshot, _ := repeated.SnapshotID()
	encoded, _ := EncodeExtraction(Extraction{ContractVersion: ExtractionVersion, ContentSnapshot: snapshot, Claims: []Claim{
		{ID: "a", Field: "title", Start: 0, End: 8, Kind: KindGeneralFact}, {ID: "b", Field: "title", Start: 9, End: 17, Kind: KindGeneralFact},
	}}, repeated)
	got, err := DecodeExtraction(strings.NewReader(string(encoded)), repeated)
	if err != nil || got.Claims[1].Start != 9 {
		t.Fatalf("repeated quote: %+v %v", got, err)
	}
}

func TestExtractionCarriesABoundedClassification(t *testing.T) {
	input, body := extractionFixture(t)
	good := strings.Replace(body, `"classification":{"type":"news","topics":[],"technology":true}`, `"classification":{"type":"security-advisory","topics":["security","web"],"technology":true}`, 1)
	result, err := DecodeExtraction(strings.NewReader(good), input)
	if err != nil || result.Classification.Type != "security-advisory" || strings.Join(result.Classification.Topics, ",") != "security,web" || !result.Classification.Technology {
		t.Fatalf("got %+v %v", result.Classification, err)
	}
	// extraction-v5: a story outside technology says so explicitly.
	outside := strings.Replace(body, `"classification":{"type":"news","topics":[],"technology":true}`, `"classification":{"type":"news","topics":[],"technology":false}`, 1)
	if result, err := DecodeExtraction(strings.NewReader(outside), input); err != nil || result.Classification.Technology {
		t.Fatalf("out of scope: %+v %v", result.Classification, err)
	}
	for _, bad := range []string{
		`"classification":{"type":"paper","topics":[]}`,
		`"classification":{"type":"news","topics":null}`,
		`"classification":{"type":"news"}`,
		`"classification":{"type":"news","topics":["a","b","c","d"]}`,
		`"classification":{"type":"news","topics":[""]}`,
		`"classification":{"type":"news","topics":[],"technology":true,"extra":1}`,
		`"classification":{"type":"news","topics":[]}`,
		`"classification":{"type":"news","topics":[],"technology":"yes"}`,
		`"classification":{"type":"news","topics":[],"technology":null}`,
		`"classification":null`,
	} {
		mutated := strings.Replace(body, `"classification":{"type":"news","topics":[],"technology":true}`, bad, 1)
		if mutated == body {
			t.Fatal("fixture shape changed")
		}
		if _, err := DecodeExtraction(strings.NewReader(mutated), input); err == nil {
			t.Fatalf("accepted %s", bad)
		}
	}
}

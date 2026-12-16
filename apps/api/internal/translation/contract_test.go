package translation

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/reading"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/readinglanguage"
)

func requestFixture() Request {
	return Request{Key: readinglanguage.TranslationKey{Snapshot: readinglanguage.Snapshot{ArticleID: 1, ContentVersion: 1, ContentHash: [32]byte{1}, OriginalLanguage: "en", Scope: readinglanguage.TitleSummary}, Target: readinglanguage.Portuguese}, Original: reading.Text{Title: "Synthetic source title", Summary: "Synthetic source summary"}}
}

func wire(t *testing.T, r Request, title, summary string) string {
	t.Helper()
	id, err := r.InputID()
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(map[string]string{"contract_version": Version, "input_id": id, "target_language": string(r.Key.Target), "title": title, "summary": summary})
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestSyntheticGenerationContractCases(t *testing.T) {
	data, err := os.ReadFile("testdata/synthetic_cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		ID                string                 `json:"id"`
		OriginalLanguage  string                 `json:"original_language"`
		Target            readinglanguage.Locale `json:"target"`
		Title             string                 `json:"title"`
		Summary           string                 `json:"summary"`
		TranslatedTitle   string                 `json:"translated_title"`
		TranslatedSummary string                 `json:"translated_summary"`
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&cases); err != nil {
		t.Fatal(err)
	}
	if len(cases) != 12 {
		t.Fatal("expected twelve explicit synthetic contract cases")
	}
	seen := map[string]bool{}
	for _, tc := range cases {
		if tc.ID == "" || seen[tc.ID] {
			t.Fatal("missing/duplicate fixture ID")
		}
		seen[tc.ID] = true
		t.Run(tc.ID, func(t *testing.T) {
			r := requestFixture()
			r.Key.OriginalLanguage = tc.OriginalLanguage
			r.Key.Target = tc.Target
			r.Original = reading.Text{Title: tc.Title, Summary: tc.Summary}
			before := r
			payload, err := r.Payload()
			if err != nil {
				t.Fatal(err)
			}
			if payload.Title != tc.Title || payload.Summary != tc.Summary || payload.OriginalLanguage != tc.OriginalLanguage {
				t.Fatal("source text/provenance changed during preparation")
			}
			result, err := Decode(strings.NewReader(wire(t, r, tc.TranslatedTitle, tc.TranslatedSummary)), r)
			if err != nil || result.Text.Title != tc.TranslatedTitle || result.Text.Summary != tc.TranslatedSummary || result.Target != tc.Target || result.InputID != payload.InputID {
				t.Fatal("fixture failed contract", err)
			}
			if r != before {
				t.Fatal("original input mutated")
			}
		})
	}
}

func TestInputIdentityBindsEveryKeyAndTextDimension(t *testing.T) {
	r := requestFixture()
	id, err := r.InputID()
	if err != nil {
		t.Fatal(err)
	}
	attempt := r
	attempt.RequestID = "synthetic-new-attempt"
	attemptID, err := attempt.InputID()
	if err != nil || attemptID != id {
		t.Fatal("backend attempt identity changed reusable content identity", err)
	}
	payload, err := attempt.Payload()
	if err != nil {
		t.Fatal(err)
	}
	wire, err := json.Marshal(payload)
	if err != nil || strings.Contains(string(wire), attempt.RequestID) {
		t.Fatal("backend attempt identity leaked to model payload", err)
	}
	for _, change := range []func(*Request){
		func(r *Request) { r.Key.ArticleID++ }, func(r *Request) { r.Key.ContentVersion++ }, func(r *Request) { r.Key.ContentHash[0]++ },
		func(r *Request) { r.Key.OriginalLanguage = "en-GB" }, func(r *Request) { r.Key.Target = readinglanguage.Spanish },
		func(r *Request) { r.Original.Title += " changed" }, func(r *Request) { r.Original.Summary += " changed" },
	} {
		copy := r
		change(&copy)
		other, err := copy.InputID()
		if err != nil || other == id {
			t.Fatal("changed input reused identity", err)
		}
	}
	for _, change := range []func(*Request){
		func(r *Request) { r.Key.Scope = readinglanguage.FullText }, func(r *Request) { r.Key.Target = "fr" }, func(r *Request) { r.Key.ContentVersion = 0 },
		func(r *Request) { r.Key.ContentHash = [32]byte{} }, func(r *Request) { r.Key.OriginalLanguage = "" }, func(r *Request) { r.Key.OriginalLanguage = "pt-PT" },
		func(r *Request) { r.Original.Title = "\t\u00a0" }, func(r *Request) { r.Original.Title = strings.Repeat("é", 501) },
		func(r *Request) { r.Original.Summary = strings.Repeat("é", 1001) }, func(r *Request) { r.Original.Summary = string([]byte{0xff}) }, func(r *Request) { r.Original.Title = "a\x00b" },
	} {
		copy := r
		change(&copy)
		if _, err := copy.Payload(); !errors.Is(err, ErrInput) {
			t.Fatal("invalid/same-language request accepted", err)
		}
	}
}

func TestDecodeRejectsMalformedStaleAndAuthorityFields(t *testing.T) {
	r := requestFixture()
	valid := wire(t, r, "Tradução sintética", "Resumo sintético")
	for name, raw := range map[string]string{
		"unknown field":   strings.TrimSuffix(valid, "}") + `,"publish":true}`,
		"tools":           strings.TrimSuffix(valid, "}") + `,"tool_calls":[]}`,
		"duplicate":       strings.TrimSuffix(valid, "}") + `,"summary":"another"}`,
		"wrong target":    strings.Replace(valid, `"target_language":"pt-BR"`, `"target_language":"es"`, 1),
		"wrong version":   strings.Replace(valid, Version, "translation-v2", 1),
		"wrong input":     strings.Replace(valid, `"input_id":"`, `"input_id":"0`, 1),
		"missing summary": strings.Replace(valid, `"summary":"Resumo sintético",`, "", 1),
		"null":            strings.Replace(valid, `"summary":"Resumo sintético"`, `"summary":null`, 1),
		"nested":          strings.Replace(valid, `"summary":"Resumo sintético"`, `"summary":{}`, 1),
		"trailing":        valid + ` {}`, "array": "[]", "oversized": strings.Repeat(" ", MaxResponseBytes) + valid,
		"invalid UTF8":       strings.Replace(valid, "Resumo sintético", string([]byte{0xff}), 1),
		"unpaired surrogate": strings.Replace(valid, "Resumo sintético", `\ud800`, 1),
		"control":            strings.Replace(valid, "Resumo sintético", `\u0000`, 1),
		"blank title":        strings.Replace(valid, "Tradução sintética", "   ", 1),
		"oversized title":    wire(t, r, strings.Repeat("é", 501), "Summary"),
		"oversized summary":  wire(t, r, "Title", strings.Repeat("é", MaxTranslatedSummaryRunes+1)),
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := Decode(strings.NewReader(raw), r); !errors.Is(err, ErrOutput) {
				t.Fatal("invalid output accepted", err)
			}
		})
	}
	changed := r
	changed.Original.Title += " changed"
	if _, err := Decode(strings.NewReader(valid), changed); !errors.Is(err, ErrOutput) {
		t.Fatal("response reused across changed text")
	}
	empty := r
	empty.Original.Summary = ""
	if _, err := Decode(strings.NewReader(wire(t, empty, "Title", "Invented summary")), empty); !errors.Is(err, ErrOutput) {
		t.Fatal("invented missing summary accepted")
	}
}

type failingReader struct{}

func (failingReader) Read([]byte) (int, error) {
	return 0, errors.New("synthetic private read failure")
}

func TestUnicodeBoundsReaderFailuresAndSchema(t *testing.T) {
	r := requestFixture()
	raw := wire(t, r, strings.Repeat("é", 500), strings.Repeat("á", 1000))
	if _, err := Decode(strings.NewReader(raw), r); err != nil {
		t.Fatal("Unicode character bounds treated as bytes", err)
	}
	raw = strings.Replace(wire(t, r, "Title", "Summary"), "Summary", `\ud83d\ude00`, 1)
	if _, err := Decode(strings.NewReader(raw), r); err != nil {
		t.Fatal("valid surrogate pair rejected", err)
	}
	for _, reader := range []io.Reader{nil, failingReader{}} {
		if _, err := Decode(reader, r); !errors.Is(err, ErrOutput) || strings.Contains(err.Error(), "private") {
			t.Fatal("read failure not controlled", err)
		}
	}
	if !json.Valid([]byte(ResponseSchema)) {
		t.Fatal("response schema is invalid JSON")
	}
}

func FuzzDecode(f *testing.F) {
	r := requestFixture()
	id, _ := r.InputID()
	f.Add(`{"contract_version":"translation-v1","input_id":"` + id + `","target_language":"pt-BR","title":"Synthetic","summary":"Synthetic"}`)
	f.Add(`{"summary":"\ud800"}`)
	f.Fuzz(func(t *testing.T, data string) {
		result, err := Decode(strings.NewReader(data), r)
		if err == nil && (result.Target != r.Key.Target || result.InputID != id || result.Text.Title == "") {
			t.Fatal("successful decode violated identity")
		}
	})
}

// Portuguese and Spanish outputs may exceed the 1,000-character original.
func TestTranslatedSummaryMayRunLongerThanTheOriginal(t *testing.T) {
	r := requestFixture()
	if _, err := Decode(strings.NewReader(wire(t, r, "Title", strings.Repeat("é", 1200))), r); err != nil {
		t.Fatal(err)
	}
}

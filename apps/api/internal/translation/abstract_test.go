package translation

import (
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/reading"
	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/readinglanguage"
)

func abstractRequest() Request {
	r := requestFixture()
	r.Key.Scope = readinglanguage.ResearchAbstract
	r.Original = reading.Text{Abstract: strings.Repeat("Synthetic complete abstract. ", 50) + "We do not claim causality. [7] p=0.04; n=128; E=mc^2."}
	return r
}

func abstractResponse(t *testing.T, r Request, body string) string {
	t.Helper()
	id, err := r.InputID()
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(map[string]string{"contract_version": AbstractVersion, "input_id": id, "target_language": string(r.Key.Target), "abstract": body})
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestAbstractFullInputIdentityAndIsolation(t *testing.T) {
	r := abstractRequest()
	id, err := r.InputID()
	if err != nil {
		t.Fatal(err)
	}
	changed := r
	changed.Original.Abstract += " A change beyond the card excerpt."
	next, _ := changed.InputID()
	if id == next {
		t.Fatal("complete abstract was not bound")
	}
	body := abstractResponse(t, r, "Não afirmamos causalidade. [7] p=0.04; n=128; E=mc^2.")
	result, err := Decode(strings.NewReader(body), r)
	if err != nil || result.Text.Abstract == "" || result.Text.Title != "" || result.Text.Summary != "" {
		t.Fatal(result, err)
	}
	summary := r
	summary.Key.Scope = readinglanguage.TitleSummary
	if _, err := summary.InputID(); !errors.Is(err, ErrInput) {
		t.Fatal("abstract accepted as summary", err)
	}
	if _, err := Decode(strings.NewReader(body), requestFixture()); !errors.Is(err, ErrOutput) {
		t.Fatal("abstract satisfied card translation", err)
	}
	payload, err := r.Payload()
	if err != nil {
		t.Fatal(err)
	}
	data, _ := json.Marshal(payload)
	if strings.Contains(string(data), `"summary"`) || strings.Contains(string(data), `"title"`) || !strings.Contains(string(data), `"abstract"`) {
		t.Fatal("mixed payload scopes")
	}
}

func TestAbstractRejectsUnknownLanguagesAndOversizedCompleteInput(t *testing.T) {
	for _, lang := range []string{"", "und", "und-Latn", "mul", "mis", "zxx"} {
		r := abstractRequest()
		r.Key.OriginalLanguage = lang
		if _, err := r.InputID(); !errors.Is(err, ErrInput) {
			t.Fatalf("admitted %q", lang)
		}
		if _, err := PlanJobs(r.Key.Snapshot); !errors.Is(err, ErrInput) {
			t.Fatalf("planned %q", lang)
		}
	}
	for _, body := range []string{"", strings.Repeat("a", 32001), strings.Repeat("é", 17000), "\xff", "nul\x00"} {
		r := abstractRequest()
		r.Original.Abstract = body
		if _, err := r.InputID(); !errors.Is(err, ErrInput) {
			t.Fatal("invalid/oversized abstract admitted")
		}
	}
	r := abstractRequest()
	r.Key.Target = readinglanguage.English
	if _, err := r.InputID(); !errors.Is(err, ErrInput) {
		t.Fatal("same language translation admitted")
	}
}

func TestAbstractStrictDecoder(t *testing.T) {
	r := abstractRequest()
	valid := abstractResponse(t, r, "Synthetic translated abstract")
	for name, body := range map[string]string{
		"unknown":   strings.Replace(valid, `"abstract":`, `"summary":"", "abstract":`, 1),
		"duplicate": strings.Replace(valid, `"abstract":`, `"abstract":"bad", "abstract":`, 1),
		"target":    strings.Replace(valid, `"pt-BR"`, `"es"`, 1),
		"scope":     strings.Replace(valid, AbstractVersion, Version, 1),
		"null":      strings.Replace(valid, `"Synthetic translated abstract"`, `null`, 1),
		"surrogate": strings.Replace(valid, `Synthetic translated abstract`, `\ud800`, 1),
		"utf8":      strings.Replace(valid, `Synthetic translated abstract`, string([]byte{255}), 1),
		"trailing":  valid + `{}`, "oversize": strings.Repeat(" ", MaxResponseBytes) + valid,
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := Decode(strings.NewReader(body), r); !errors.Is(err, ErrOutput) {
				t.Fatal("accepted", err)
			}
		})
	}
	// Preserve genuine replacement characters, valid surrogate pairs and literal escapes.
	for _, body := range []string{"Genuine �", `Equation \\ud800`, "Musical symbol 𝄞"} {
		if _, err := Decode(strings.NewReader(abstractResponse(t, r, body)), r); err != nil {
			t.Fatal(err)
		}
	}
}

// Authored pairs exercise contract transport, not a model's semantic accuracy.
func TestSyntheticAbstractQualityCases(t *testing.T) {
	data, err := os.ReadFile("testdata/abstract_cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		ID               string `json:"id"`
		OriginalLanguage string `json:"original_language"`
		Target           string `json:"target_language"`
		Original         string `json:"original"`
		Translation      string `json:"translation"`
	}
	if json.Unmarshal(data, &cases) != nil || len(cases) != 6 {
		t.Fatal("invalid synthetic corpus")
	}
	for _, tc := range cases {
		t.Run(tc.ID, func(t *testing.T) {
			r := abstractRequest()
			r.Key.OriginalLanguage = tc.OriginalLanguage
			r.Key.Target = readinglanguage.Locale(tc.Target)
			r.Original.Abstract = tc.Original
			result, err := Decode(strings.NewReader(abstractResponse(t, r, tc.Translation)), r)
			if err != nil || result.Text.Abstract != tc.Translation {
				t.Fatal("authored scientific text changed", err)
			}
		})
	}
}

func BenchmarkAbstractContract(b *testing.B) {
	r := abstractRequest()
	r.Original.Abstract = strings.Repeat("Synthetic scientific abstract. ", 800)
	id, err := r.InputID()
	if err != nil {
		b.Fatal(err)
	}
	body, _ := json.Marshal(map[string]string{"contract_version": AbstractVersion, "input_id": id, "target_language": string(r.Key.Target), "abstract": r.Original.Abstract})
	b.Run("complete_input", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if _, err := r.InputID(); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("strict_response", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if _, err := Decode(strings.NewReader(string(body)), r); err != nil {
				b.Fatal(err)
			}
		}
	})
}

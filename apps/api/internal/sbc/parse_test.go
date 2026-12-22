package sbc

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

var (
	testNow   = time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	testSince = testNow.AddDate(0, 0, -90)
)

type fixture struct {
	number, set, date, language, kind string
	deleted, noLink                   bool
}

// record renders one synthetic OJS oai_dc record shaped like SBC OpenLib's.
func (f fixture) record(event string) string {
	if f.deleted {
		return `<record><header status="deleted"><identifier>oai:sol.sbc.org.br:article/` + f.number + `</identifier></header></record>`
	}
	set, date, language, kind := f.set, f.date, f.language, f.kind
	if set == "" {
		set = "ART"
	}
	if date == "" {
		date = "2026-11-20"
	}
	if language == "" {
		language = "por"
	}
	if kind == "" {
		kind = "info:eu-repo/semantics/article"
	}
	link := "https://sol.sbc.org.br/index.php/" + event + "/article/view/" + f.number
	if f.noLink {
		link = "https://example.test/" + f.number
	}
	return `<record><header><identifier>oai:sol.sbc.org.br:article/` + f.number + `</identifier><setSpec>` + event + `:` + set + `</setSpec></header>
<metadata><oai_dc:dc xmlns:oai_dc="http://www.openarchives.org/OAI/2.0/oai_dc/" xmlns:dc="http://purl.org/dc/elements/1.1/">
<dc:title xml:lang="pt-BR"> Artigo sintético ` + f.number + `</dc:title>
<dc:title xml:lang="en-US"> Synthetic paper ` + f.number + `</dc:title>
<dc:creator>Silva, Ana Fictícia</dc:creator>
<dc:creator>Souza, Bruno</dc:creator>
<dc:description xml:lang="pt-BR">&lt;p&gt;Resumo   sintético &amp;amp; fictício.&lt;/p&gt;</dc:description>
<dc:description xml:lang="en-US">Synthetic abstract.</dc:description>
<dc:date>` + date + `</dc:date>
<dc:type>` + kind + `</dc:type>
<dc:type>info:eu-repo/semantics/publishedVersion</dc:type>
<dc:identifier>` + link + `</dc:identifier>
<dc:identifier>10.5753/` + event + `.2026.` + f.number + `</dc:identifier>
<dc:language>` + language + `</dc:language>
</oai_dc:dc></metadata></record>`
}

func page(event, token string, fixtures ...fixture) []byte {
	var records strings.Builder
	for _, f := range fixtures {
		records.WriteString(f.record(event))
	}
	if token != "" {
		token = `<resumptionToken completeListSize="250" cursor="0">` + token + `</resumptionToken>`
	}
	return []byte(`<?xml version="1.0" encoding="UTF-8"?><OAI-PMH xmlns="http://www.openarchives.org/OAI/2.0/"><ListRecords>` + records.String() + token + `</ListRecords></OAI-PMH>`)
}

func TestParseKeepsPapersInTheirOwnLanguage(t *testing.T) {
	body := page("sbseg", "next", fixture{number: "101"}, fixture{number: "102", language: "eng", date: "2026-10-01"})
	got, err := Parse(body, "sbseg", testSince, testNow)
	if err != nil || len(got.Items) != 2 || got.Rejected != 0 || got.Token != "next" {
		t.Fatalf("%+v %v", got, err)
	}
	pt, en := got.Items[0], got.Items[1]
	if pt.ExternalID != "article/101" || pt.URL != "https://sol.sbc.org.br/index.php/sbseg/article/view/101" || pt.Language != "pt-BR" ||
		pt.Title != "Artigo sintético 101" || pt.Summary != "Resumo sintético & fictício." || pt.Author != "Ana Fictícia Silva, Bruno Souza" ||
		!pt.Published.Equal(time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC)) || pt.Research != nil {
		t.Fatalf("Portuguese paper: %+v", pt)
	}
	if en.Language != "en" || en.Title != "Synthetic paper 102" || en.Summary != "Synthetic abstract." {
		t.Fatalf("English paper: %+v", en)
	}
}

func TestParseSkipsOpeningsOldAndDeletedRecordsAndRejectsBadOnes(t *testing.T) {
	body := page("eniac", "",
		fixture{number: "1", set: "PREF"},        // foreword
		fixture{number: "2", set: "ABT"},         // opening
		fixture{number: "3", date: "2026-01-10"}, // before the window
		fixture{number: "4", deleted: true},      // withdrawn by the repository
		fixture{number: "5", kind: "info:eu-repo/semantics/other"},
		fixture{number: "6", language: "spa"},
		fixture{number: "7", noLink: true},
		fixture{number: "8", date: "2027-01-01"},     // in the future
		fixture{number: "09"},                        // not a canonical number
		fixture{number: "10"}, fixture{number: "10"}, // repeated
		fixture{number: "11", set: "SHORT"},
	)
	got, err := Parse(body, "eniac", testSince, testNow)
	if err != nil || len(got.Items) != 2 || got.Rejected != 5 || got.Duplicates != 1 || got.Token != "" {
		t.Fatalf("%+v %v", got, err)
	}
	if got.Items[0].ExternalID != "article/10" || got.Items[1].ExternalID != "article/11" {
		t.Fatalf("kept: %+v", got.Items)
	}
}

func TestParseBoundsAndRepositoryErrors(t *testing.T) {
	empty := []byte(`<?xml version="1.0"?><OAI-PMH xmlns="http://www.openarchives.org/OAI/2.0/"><error code="noRecordsMatch">none</error></OAI-PMH>`)
	if got, err := Parse(empty, "sbbd", testSince, testNow); err != nil || len(got.Items) != 0 || got.Token != "" {
		t.Fatalf("no records: %+v %v", got, err)
	}
	refused := []byte(`<?xml version="1.0"?><OAI-PMH xmlns="http://www.openarchives.org/OAI/2.0/"><error code="badResumptionToken">x</error></OAI-PMH>`)
	if _, err := Parse(refused, "sbbd", testSince, testNow); err == nil {
		t.Fatal("repository error accepted")
	}
	many := make([]fixture, MaxPageRecords+1)
	for i := range many {
		many[i] = fixture{number: fmt.Sprint(i + 1)}
	}
	for name, body := range map[string][]byte{
		"oversized": []byte(strings.Repeat("x", MaxPageBytes+1)),
		"too many":  page("sbbd", "", many...),
		"invalid":   []byte("<html>not OAI</html>"),
		"encoding":  {0xff, 0xfe},
	} {
		if _, err := Parse(body, "sbbd", testSince, testNow); err == nil {
			t.Fatalf("%s page accepted", name)
		}
	}
}

func TestParseTruncatesLongAbstracts(t *testing.T) {
	body := strings.Replace(string(page("sbes", "", fixture{number: "1"})), "Resumo   sintético &amp;amp; fictício.", strings.Repeat("ç", summaryLimit+50), 1)
	got, err := Parse([]byte(body), "sbes", testSince, testNow)
	if err != nil || len(got.Items) != 1 || len([]rune(got.Items[0].Summary)) != summaryLimit {
		t.Fatalf("%+v %v", got, err)
	}
}

func TestParseFollowsTheAbstractWhenTheRecordLanguageIsWrong(t *testing.T) {
	english := "This paper is about the analysis of data that we collected for an evaluation with these methods and our results are shown in this work."
	body := strings.Replace(string(page("eniac", "", fixture{number: "1"})), "&lt;p&gt;Resumo   sintético &amp;amp; fictício.&lt;/p&gt;", english, 1)
	got, err := Parse([]byte(body), "eniac", testSince, testNow)
	if err != nil || len(got.Items) != 1 || got.Items[0].Language != "en" || got.Items[0].Summary != english {
		t.Fatalf("%+v %v", got, err)
	}
}

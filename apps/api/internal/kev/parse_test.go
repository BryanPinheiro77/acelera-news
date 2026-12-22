package kev

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/articles"
)

func syntheticCatalog() articles.KEVCatalog {
	return articles.KEVCatalog{Version: "synthetic-v1", Released: "2026-12-01T12:00:00Z", Count: 1, Records: []articles.KEVRecord{{CVEID: "CVE-2026-99990001", Vendor: "Fictional vendor", Product: "Synthetic product", Name: "Synthetic vulnerability", DateAdded: "2026-12-01", Description: "Synthetic source description.", RequiredAction: "Synthetic action; consult the fictional vendor.", DueDate: "2026-12-20", RansomwareUse: "Unknown", ForensicTriage: "No", Notes: "Synthetic reference https://example.com/remediation; never fetch this text.", CWEs: []string{"CWE-999999"}}}}
}

func encodeCatalog(t *testing.T, c articles.KEVCatalog) []byte {
	t.Helper()
	body, err := json.Marshal(c)
	if err != nil {
		t.Fatal(err)
	}
	return body
}

func TestOriginalMetadataAndCatalogDates(t *testing.T) {
	c := syntheticCatalog()
	at := time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC)
	got, err := Parse(encodeCatalog(t, c), at)
	if err != nil || got.Version != c.Version || got.Records[0].Notes != c.Records[0].Notes || got.Records[0].DateAdded != "2026-12-01" || got.Records[0].RansomwareUse != "Unknown" || got.Records[0].ForensicTriage != "No" {
		t.Fatalf("catalog=%+v err=%v", got, err)
	}
	c.Records[0].RansomwareUse = "future-source-value"
	c.Records[0].ForensicTriage = ""
	c.Records[0].CWEs = nil
	if _, err := Parse(encodeCatalog(t, c), at); err != nil {
		t.Fatal("optional/unknown assertions should remain raw, not become certainty", err)
	}
}

// The live cisagov/kev-data catalog starts with a "title" field and lists
// record keys in this order. Values are synthetic.
const liveShapeCatalog = `{"title":"CISA Catalog of Known Exploited Vulnerabilities","catalogVersion":"2026.12.18","dateReleased":"2026-12-18T19:46:51.5617Z","count":1,"vulnerabilities":[{"cveID":"CVE-2026-99990001","vendorProject":"Fictional vendor","product":"Synthetic product","vulnerabilityName":"Synthetic vulnerability","dateAdded":"2026-12-18","shortDescription":"Synthetic source description.","requiredAction":"Synthetic action.","dueDate":"2027-01-08","knownRansomwareCampaignUse":"Unknown","forensicTriage":"No","notes":"Synthetic note.","cwes":["CWE-999999"]}]}`

func TestAcceptLiveCatalogShape(t *testing.T) {
	at := time.Date(2026, 12, 19, 0, 0, 0, 0, time.UTC)
	got, err := Parse([]byte(liveShapeCatalog), at)
	if err != nil || got.Version != "2026.12.18" || len(got.Records) != 1 || got.Records[0].CVEID != "CVE-2026-99990001" {
		t.Fatalf("catalog=%+v err=%v", got, err)
	}
	for name, raw := range map[string]string{
		"duplicate title":  strings.Replace(liveShapeCatalog, `"catalogVersion":`, `"title":"Other","catalogVersion":`, 1),
		"non-string title": strings.Replace(liveShapeCatalog, `"title":"CISA Catalog of Known Exploited Vulnerabilities"`, `"title":{"publish":true}`, 1),
		"title in record":  strings.Replace(liveShapeCatalog, `"cveID":`, `"title":"Synthetic","cveID":`, 1),
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := Parse([]byte(raw), at); err == nil {
				t.Fatal("accepted unsafe catalog")
			}
		})
	}
}

func TestUnicodeEscapesPreserveOriginalText(t *testing.T) {
	c := syntheticCatalog()
	body := string(encodeCatalog(t, c))
	at := time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC)
	for _, escape := range []string{`"\ud800"`, `"\udc00"`, `"\ud800x"`, `"\ud800\ud800"`} {
		invalid := strings.Replace(body, `"Synthetic source description."`, escape, 1)
		if _, err := Parse([]byte(invalid), at); err == nil {
			t.Errorf("accepted unpaired Unicode escape %s", escape)
		}
	}
	paired := strings.Replace(body, `"Synthetic source description."`, `"\ud83d\ude80"`, 1)
	got, err := Parse([]byte(paired), at)
	if err != nil || got.Records[0].Description != "🚀" {
		t.Fatalf("valid Unicode pair damaged: %+v %v", got, err)
	}
	c.Records[0].Description = `Synthetic literal \ud800, a supplied replacement marker � and Unicode 🚀.`
	got, err = Parse(encodeCatalog(t, c), at)
	if err != nil || got.Records[0].Description != c.Records[0].Description {
		t.Fatal("valid literal text changed", err)
	}
}

func TestRefuseIncompleteAmbiguousAndOversizedSnapshots(t *testing.T) {
	at := time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC)
	body := string(encodeCatalog(t, syntheticCatalog()))
	for name, raw := range map[string]string{
		"missing count":                    strings.Replace(body, `"count":1,`, "", 1),
		"wrong count":                      strings.Replace(body, `"count":1`, `"count":2`, 1),
		"null records":                     strings.Replace(body, body[strings.Index(body, `"vulnerabilities":`):], `"vulnerabilities":null}`, 1),
		"unknown field":                    strings.Replace(body, `"catalogVersion":`, `"publish":true,"catalogVersion":`, 1),
		"duplicate key":                    strings.Replace(body, `"count":1`, `"count":1,"count":1`, 1),
		"case alias":                       strings.Replace(body, `"count":1`, `"Count":1`, 1),
		"case duplicate":                   strings.Replace(body, `"count":1`, `"count":1,"COUNT":2`, 1),
		"duplicate nested key":             strings.Replace(body, `"product":`, `"product":"ignored","product":`, 1),
		"trailing":                         body + `{}`,
		"wrong CVE":                        strings.Replace(body, "CVE-2026-99990001", "CVE-2026-1", 1),
		"null required":                    strings.Replace(body, `"vendorProject":"Fictional vendor"`, `"vendorProject":null`, 1),
		"unknown per record":               strings.Replace(body, `"product":`, `"severity":10,"product":`, 1),
		"record case alias":                strings.Replace(body, `"product":`, `"Product":`, 1),
		"invalid date":                     strings.Replace(body, "2026-12-01", "2026-02-30", 1),
		"invalid UTF8":                     body + string([]byte{0xff}),
		"oversized":                        strings.Repeat(" ", articles.MaxKEVBytes+1),
		"too deep":                         strings.Repeat("[", 18) + "0" + strings.Repeat("]", 18),
		"bounded before record allocation": `{"catalogVersion":"synthetic","dateReleased":"2026-12-01T12:00:00Z","count":10001,"vulnerabilities":[` + strings.Repeat(`{},`, articles.MaxKEVRecords) + `{}]}`,
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := Parse([]byte(raw), at); err == nil {
				t.Fatal("accepted unsafe catalog")
			}
		})
	}
	for name, mutate := range map[string]func(*articles.KEVCatalog){
		"duplicate CVE": func(c *articles.KEVCatalog) { c.Records = append(c.Records, c.Records[0]); c.Count = 2 },
		"conflicting CVE": func(c *articles.KEVCatalog) {
			c.Records = append(c.Records, c.Records[0])
			c.Records[1].Description = "Synthetic conflicting description"
			c.Count = 2
		},
		"oversized field":                   func(c *articles.KEVCatalog) { c.Records[0].RequiredAction = strings.Repeat("x", 16001) },
		"added after release":               func(c *articles.KEVCatalog) { c.Records[0].DateAdded = "2026-12-02" },
		"future catalog":                    func(c *articles.KEVCatalog) { c.Released = "2026-12-05T00:00:00Z" },
		"unrepresentable release precision": func(c *articles.KEVCatalog) { c.Released = "2026-12-01T12:00:00.123456789Z" },
		"invalid CWE":                       func(c *articles.KEVCatalog) { c.Records[0].CWEs = []string{"not-a-cwe"} },
		"too many records": func(c *articles.KEVCatalog) {
			c.Records = make([]articles.KEVRecord, articles.MaxKEVRecords+1)
			c.Count = len(c.Records)
		},
	} {
		t.Run(name, func(t *testing.T) {
			c := syntheticCatalog()
			mutate(&c)
			if _, err := Parse(encodeCatalog(t, c), at); err == nil {
				t.Fatal("accepted invalid catalog")
			}
		})
	}
	c := syntheticCatalog()
	c.Count, c.Records = 0, []articles.KEVRecord{}
	if _, err := Parse(encodeCatalog(t, c), at); err != nil {
		t.Fatal("explicit complete empty catalog is valid", err)
	}
}

func FuzzParse(f *testing.F) {
	body, _ := json.Marshal(syntheticCatalog())
	f.Add(body)
	f.Fuzz(func(t *testing.T, body []byte) {
		catalog, err := Parse(body, time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC))
		if err == nil && catalog.Validate() != nil {
			t.Fatal("parse returned invalid catalog")
		}
	})
}

func BenchmarkParseSynthetic1000(b *testing.B) {
	c := syntheticCatalog()
	record := c.Records[0]
	c.Count = 1000
	c.Records = make([]articles.KEVRecord, c.Count)
	for i := range c.Records {
		c.Records[i] = record
		c.Records[i].CVEID = fmt.Sprintf("CVE-2026-%08d", 90000000+i)
	}
	body, err := json.Marshal(c)
	if err != nil {
		b.Fatal(err)
	}
	at := time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC)
	b.ReportAllocs()
	b.SetBytes(int64(len(body)))
	b.ResetTimer()
	for range b.N {
		if _, err := Parse(body, at); err != nil {
			b.Fatal(err)
		}
	}
}

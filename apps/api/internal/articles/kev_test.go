package articles_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/articles"
)

func largeTypedKEVCatalog(count int) articles.KEVCatalog {
	text := strings.Repeat("x", 16000)
	c := articles.KEVCatalog{Version: "synthetic-large", Released: "2026-12-01T12:00:00Z", Count: count, Records: make([]articles.KEVRecord, count)}
	for i := range c.Records {
		c.Records[i] = articles.KEVRecord{CVEID: fmt.Sprintf("CVE-2026-%08d", 90000000+i), Vendor: "Fictional vendor", Product: "Synthetic product", Name: "Synthetic vulnerability", DateAdded: "2026-11-30", Description: text, RequiredAction: text, Notes: text, DueDate: "2026-12-20"}
	}
	return c
}

func TestKEVCatalogEncodedBudget(t *testing.T) {
	for _, size := range []int{1, 170, 200} {
		c := largeTypedKEVCatalog(size)
		if err := c.Records[0].Validate(); err != nil {
			t.Fatal("individual record is not valid", err)
		}
		if err := c.Validate(); (err != nil) != (size == 200) {
			t.Fatalf("catalog size %d: %v", size, err)
		}
	}
}

func BenchmarkRejectOversizedTypedKEVCatalog(b *testing.B) {
	c := largeTypedKEVCatalog(200)
	if err := c.Records[0].Validate(); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		if err := c.Validate(); err == nil {
			b.Fatal("accepted oversized typed catalog")
		}
	}
}

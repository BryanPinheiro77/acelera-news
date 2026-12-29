package providerbudget

import (
	"math"
	"testing"
	"time"
)

func TestPriceBookRequiresKnownBoundedContract(t *testing.T) {
	now := time.Now()
	b := PriceBook{Version: PriceVersion, ReviewedAt: now, ValidUntil: now.Add(time.Hour)}
	q, err := b.Quote("assess", "deepseek-flash", 1000, 4096)
	if err != nil || q.maximum != 5_215_200 || !q.valid("assess", now) {
		t.Fatalf("bad quote: %+v %v", q, err)
	}
	for _, tc := range []struct {
		model         string
		input, output int64
	}{
		{"other", 1000, 4096}, {"deepseek-flash", math.MaxInt64, 4096}, {"deepseek-flash", 1000, 4097}, {"deepseek-flash", 0, 4096},
	} {
		if _, err := b.Quote("assess", tc.model, tc.input, tc.output); err == nil {
			t.Fatal("unsupported billing contract accepted")
		}
	}
	if q.valid("assess", b.ValidUntil) || q.valid("fetch", now) || q.valid("assess", now.Add(-time.Second)) {
		t.Fatal("invalid price window/operation accepted")
	}
	q.maximum--
	if q.valid("assess", now) {
		t.Fatal("tampered quote accepted")
	}
	b.ValidUntil = now.Add(25 * time.Hour)
	if _, err := b.Quote("search", "", 0, 0); err == nil {
		t.Fatal("price review valid indefinitely")
	}
}

func TestTranslationQuoteUsesModelBoundsAndSameRates(t *testing.T) {
	now := time.Now()
	b := PriceBook{Version: PriceVersion, ReviewedAt: now, ValidUntil: now.Add(time.Hour)}
	q, err := b.Quote("translate", "deepseek-flash", 1000, 4096)
	if err != nil || q.maximum != 5_215_200 || !q.valid("translate", now) || q.valid("assess", now) {
		t.Fatal("translation quote not operation-bound", err)
	}
	for _, model := range []string{"", "unsupported"} {
		if _, err := b.Quote("translate", model, 1000, 4096); err == nil {
			t.Fatal("unsupported translation model priced")
		}
	}
	if _, err := b.Quote("translate", "deepseek-flash", MaxInputTokens+1, 4096); err == nil {
		t.Fatal("unbounded translation input priced")
	}
}

// ADR 0058: article writing is priced like the other model calls.
func TestWriteQuoteUsesModelBoundsAndSameRates(t *testing.T) {
	now := time.Now()
	b := PriceBook{Version: PriceVersion, ReviewedAt: now, ValidUntil: now.Add(time.Hour)}
	q, err := b.Quote("write", "deepseek-flash", 1000, 4096)
	if err != nil || q.maximum != 5_215_200 || !q.valid("write", now) || q.valid("translate", now) {
		t.Fatal("write quote not operation-bound", err)
	}
	if _, err := b.Quote("write", "", 0, 0); err == nil {
		t.Fatal("write priced without model bounds")
	}
}

func TestProductionPriceReviewLastsThirtyDays(t *testing.T) {
	reviewed := time.Now().UTC()
	month := PriceBook{Version: PriceVersion, ReviewedAt: reviewed, ValidUntil: reviewed.Add(ProductionPriceValidity)}
	if _, err := month.Quote("extract", "deepseek-flash", 100, 100); err == nil {
		t.Fatal("a 30-day review was accepted outside production")
	}
	month.Production = true
	q, err := month.Quote("extract", "deepseek-flash", 100, 100)
	if err != nil || !q.valid("extract", reviewed.Add(29*24*time.Hour)) || q.valid("extract", reviewed.Add(31*24*time.Hour)) {
		t.Fatal("production review validity", err)
	}
	month.ValidUntil = reviewed.Add(ProductionPriceValidity + time.Hour)
	if _, err := month.Quote("extract", "deepseek-flash", 100, 100); err == nil {
		t.Fatal("a review longer than 30 days was accepted")
	}
}

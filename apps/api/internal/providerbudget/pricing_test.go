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

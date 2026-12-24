package articles

import (
	"slices"
	"strings"
	"testing"
)

func TestSearchTermsFoldBoundAndDeduplicate(t *testing.T) {
	for raw, want := range map[string][]string{
		"":                           nil,
		"   ":                        nil,
		"Kubernetes":                 {"kubernetes"},
		"Segurança  VAZAMENTO":       {"seguranca", "vazamento"},
		"go 1.27":                    {"go", "27"},
		"AI ai Ai":                   {"ai"},
		"C++ a Linux":                {"linux"},
		"ação, ônibus! ñandú":        {"acao", "onibus", "nandu"},
		"kubernetes/k8s — postgres?": {"kubernetes", "k8s", "postgres"},
	} {
		got, err := searchTerms(raw)
		if err != nil || !slices.Equal(got, want) {
			t.Fatalf("%q: got %v %v want %v", raw, got, err, want)
		}
	}
	for _, raw := range []string{"a", "+ + +", strings.Repeat("x", MaxSearchRunes+1), "um dois tres quatro cinco seis sete", "\xff\xfe"} {
		if _, err := searchTerms(raw); err == nil {
			t.Fatalf("%q accepted", raw)
		}
	}
}

func TestCursorsBindTheSearch(t *testing.T) {
	base, _ := AreaFilter("news", nil)
	k8s, err := base.WithSearch("kubernetes")
	if err != nil {
		t.Fatal(err)
	}
	cursor := EncodeCursor(k8s, Position{ID: 40})
	if _, err := DecodeCursor(base, cursor); err == nil {
		t.Fatal("a search cursor continued an unfiltered feed")
	}
	other, _ := base.WithSearch("postgres")
	if _, err := DecodeCursor(other, cursor); err == nil {
		t.Fatal("a cursor continued a different search")
	}
	if before, err := DecodeCursor(k8s, cursor); err != nil || before.ID != 40 {
		t.Fatal(before, err)
	}
	// Feeds without a search keep their existing cursors.
	if EncodeCursor(base, Position{ID: 7}) != EncodeCursor(Filter{types: base.types}, Position{ID: 7}) {
		t.Fatal("unsearched cursor changed")
	}
}

package articles

import (
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Search bounds (issue #110). A query is a few words; every word must appear
// in the displayed title or summary, or in their translation for the reader.
const (
	MaxSearchRunes = 100
	MaxSearchTerms = 6
	minTermRunes   = 2
)

var ErrSearch = errors.New("invalid search")

// foldFrom and foldTo fold accents the same way in Go and in SQL translate(),
// so "seguranca" finds "segurança" and "kubernetes" finds "Kubernetes".
const (
	foldFrom = "áàâãäåéèêëíìîïóòôõöúùûüçñýÿ"
	foldTo   = "aaaaaaeeeeiiiiooooouuuucnyy"
)

var folding = func() map[rune]rune {
	from, to := []rune(foldFrom), []rune(foldTo)
	m := make(map[rune]rune, len(from))
	for i := range from {
		m[from[i]] = to[i]
	}
	return m
}()

func fold(s string) string {
	return strings.Map(func(r rune) rune {
		r = unicode.ToLower(r)
		if f, ok := folding[r]; ok {
			return f
		}
		return r
	}, s)
}

// searchTerms splits a reader's query into folded words of letters and digits.
// An empty query means no search; a query with no usable word is invalid.
func searchTerms(raw string) ([]string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	if !utf8.ValidString(raw) || utf8.RuneCountInString(raw) > MaxSearchRunes {
		return nil, ErrSearch
	}
	words := strings.FieldsFunc(fold(raw), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	var terms []string
	for _, word := range words {
		if utf8.RuneCountInString(word) < minTermRunes || contains(terms, word) {
			continue
		}
		terms = append(terms, word)
	}
	if len(terms) == 0 || len(terms) > MaxSearchTerms {
		return nil, ErrSearch
	}
	return terms, nil
}

func contains(list []string, value string) bool {
	for _, item := range list {
		if item == value {
			return true
		}
	}
	return false
}

// WithSearch returns the filter narrowed to a reader's search words.
func (f Filter) WithSearch(raw string) (Filter, error) {
	terms, err := searchTerms(raw)
	if err != nil {
		return Filter{}, err
	}
	f.terms = terms
	return f, nil
}

// SearchTerms are the folded words this filter requires.
func (f Filter) SearchTerms() []string { return append([]string(nil), f.terms...) }

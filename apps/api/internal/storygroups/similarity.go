// Package storygroups finds near-duplicate stories that different sources
// published about the same event (issue #212, ADR 0067). Stage 1 compares
// the Portuguese title and summary of published news with TF-IDF weighted
// cosine similarity: rare words such as company or product names weigh
// more than common ones such as "dados" or "IA".
package storygroups

import (
	"math"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// Threshold is the lowest similarity that groups two stories. On ten days of
// production news (2026-12-24) every pair at or above it was the same event,
// and the first unrelated pair scored 0.32. Missing a duplicate costs less
// than hiding a different story.
const Threshold = 0.35

// titleWeight counts title words more than summary words: a title names the
// event, while summaries share background vocabulary.
const titleWeight = 2

// stopwords are frequent Portuguese words, plus a few English ones left in
// untranslated titles, that carry no event identity.
var stopwords = func() map[string]bool {
	words := strings.Fields(`a o as os um uma uns umas de do da dos das em no na nos nas por para pra com sem
		e ou que se sua seu suas seus ao aos e sao foi ser como mais mas sobre entre apos ate pelo pela pelos pelas
		novo nova novos novas diz afirma segundo ja agora pode podem tem ter nao tambem isso esta este essa esse
		the of and to in for on with an is are by from at as its it this that`)
	m := make(map[string]bool, len(words))
	for _, w := range words {
		m[w] = true
	}
	return m
}()

// Tokens folds accents and case, splits on anything but letters and digits,
// drops stopwords and one-letter words, and strips a plural "s" from longer
// words so "ataques" matches "ataque". A dot, comma or hyphen between two
// digits stays inside the word, so versions such as "6.2" and identifiers
// such as "2026-12345" remain whole.
func Tokens(text string) []string {
	words := split(text)
	out := words[:0]
	for _, w := range words {
		if len([]rune(w)) < 2 || stopwords[w] {
			continue
		}
		if len(w) > 4 && strings.HasSuffix(w, "s") && !strings.ContainsFunc(w, unicode.IsDigit) {
			w = w[:len(w)-1]
		}
		out = append(out, w)
	}
	return out
}

// split folds accents and case and splits on anything but letters and
// digits, keeping a dot, comma or hyphen between two digits.
func split(text string) []string {
	var b strings.Builder
	for _, r := range norm.NFD.String(text) {
		if unicode.Is(unicode.Mn, r) {
			continue
		}
		b.WriteRune(unicode.ToLower(r))
	}
	folded := []rune(b.String())
	var words []string
	start := -1
	for i, r := range folded {
		inner := (r == '.' || r == ',' || r == '-') && i > 0 && i+1 < len(folded) &&
			unicode.IsDigit(folded[i-1]) && unicode.IsDigit(folded[i+1])
		if unicode.IsLetter(r) || unicode.IsDigit(r) || (inner && start >= 0) {
			if start < 0 {
				start = i
			}
			continue
		}
		if start >= 0 {
			words = append(words, string(folded[start:i]))
			start = -1
		}
	}
	if start >= 0 {
		words = append(words, string(folded[start:]))
	}
	return words
}

// cveID matches CVE identifiers anywhere in a story's text.
var cveID = regexp.MustCompile(`(?i)\bcve-\d{4}-\d{4,}\b`)

// magnitudes follow a quantity.
var magnitudes = map[string]bool{"mil": true, "milhao": true, "milhoes": true, "bilhao": true, "bilhoes": true,
	"trilhao": true, "trilhoes": true, "thousand": true, "million": true, "millions": true, "billion": true, "billions": true}

// Identifiers are the words that name one specific thing: the title's words
// with digits, such as a version, a model number or a year, and every CVE
// identifier in the title or summary. Quantities are left out, because
// reports round them differently: decimal commas ("2,45") and numbers before
// a magnitude ("26 milhões"). Stories whose identifiers differ are different
// events however alike their words read (see conflicts).
func Identifiers(title, summary string) []string {
	var ids []string
	// Unlike Tokens, one-digit numbers count: "Llama 3" and "Llama 4" differ.
	words := split(title)
	for i, w := range words {
		quantity := strings.Contains(w, ",") || (i+1 < len(words) && magnitudes[words[i+1]])
		if strings.ContainsFunc(w, unicode.IsDigit) && !quantity {
			ids = append(ids, w)
		}
	}
	for _, id := range cveID.FindAllString(title+" "+summary, -1) {
		ids = append(ids, strings.ToLower(id))
	}
	return ids
}

// conflicts reports whether each side names an identifier the other lacks:
// "GPT-6.2" against "GPT-6.3", or two different CVEs. One side naming more,
// such as a version the other title omits, is no conflict.
func conflicts(a, b []string) bool {
	return missing(a, b) && missing(b, a)
}

func missing(from, in []string) bool {
	for _, x := range from {
		if !slices.Contains(in, x) {
			return true
		}
	}
	return false
}

// Text is a story's comparable text.
type Text struct {
	Title, Summary []string
	// IDs are the story's Identifiers.
	IDs []string
}

// Vectors weighs every story's words by their rarity across the given
// stories and returns unit vectors, in the same order.
func Vectors(texts []Text) []map[string]float64 {
	documents := make(map[string]int)
	for _, t := range texts {
		seen := map[string]bool{}
		for _, w := range append(append([]string{}, t.Title...), t.Summary...) {
			if !seen[w] {
				seen[w] = true
				documents[w]++
			}
		}
	}
	n := float64(len(texts))
	vectors := make([]map[string]float64, len(texts))
	for i, t := range texts {
		v := map[string]float64{}
		for _, w := range t.Title {
			v[w] += titleWeight
		}
		for _, w := range t.Summary {
			v[w]++
		}
		var length float64
		for w, count := range v {
			v[w] = count * (math.Log((n+1)/float64(documents[w]+1)) + 1)
			length += v[w] * v[w]
		}
		length = math.Sqrt(length)
		for w := range v {
			v[w] /= length
		}
		vectors[i] = v
	}
	return vectors
}

// Cosine is the similarity of two unit vectors, from 0 to 1.
func Cosine(a, b map[string]float64) float64 {
	if len(b) < len(a) {
		a, b = b, a
	}
	var sum float64
	for w, x := range a {
		sum += x * b[w]
	}
	return min(sum, 1)
}

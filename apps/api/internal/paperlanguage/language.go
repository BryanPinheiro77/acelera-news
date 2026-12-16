package paperlanguage

import (
	"strings"
	"unicode"
)

// arXiv announcements carry no language. Infer only en/pt/es from distinct
// function words; short, mixed or unsupported text can remain und. This is a
// local heuristic, not source-supplied metadata or a language-quality guarantee.
var functionWords = map[string]map[string]bool{
	"en": set("the of and to in is that for with on are this we by from as be an which our these can at or it"),
	"pt": set("de que para com uma os das dos não em ao pelo pela nos são mais como este esta pode também entre sobre"),
	"es": set("el los las que para con una del por en se es más como este esta puede también entre sobre al"),
}

func set(words string) map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Fields(words) {
		m[w] = true
	}
	return m
}

const (
	minLanguageHits   = 8 // Distinct words: repetition must not increase confidence.
	languageMarginNum = 2 // The winner needs at least twice the runner-up's hits.
)

// Detect returns "en", "pt", "es" or "und".
func Detect(text string) string {
	hits := map[string]int{}
	seen := map[string]bool{}
	for _, word := range strings.FieldsFunc(strings.ToLower(text), func(r rune) bool { return !unicode.IsLetter(r) }) {
		if seen[word] {
			continue
		}
		seen[word] = true
		for lang, words := range functionWords {
			if words[word] {
				hits[lang]++
			}
		}
	}
	best, second := "", 0
	for _, lang := range []string{"en", "pt", "es"} {
		if best == "" || hits[lang] > hits[best] {
			if best != "" {
				second = max(second, hits[best])
			}
			best = lang
		} else {
			second = max(second, hits[lang])
		}
	}
	if hits[best] < minLanguageHits || hits[best] < languageMarginNum*second {
		return "und"
	}
	return best
}

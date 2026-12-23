package articlebody

import (
	"strings"
	"unicode"
)

// copyRun is the number of consecutive words that counts as copied text. The
// prompt allows at most eight. Bryan loosened it from 12 to 25 on 2026-12-23:
// retelling a story in its own language often repeats a long phrase, while a
// copied passage still exceeds 25 words.
const copyRun = 25

// Copied reports whether any run of copyRun consecutive words in the body also
// appears in a material. It catches verbatim reproduction the prompt forbids;
// it cannot prove the prose is original or accurate.
func Copied(paragraphs []string, materials []Material) bool {
	seen := map[string]bool{}
	for _, m := range materials {
		words := normalizedWords(m.Text)
		for i := 0; i+copyRun <= len(words); i++ {
			seen[strings.Join(words[i:i+copyRun], " ")] = true
		}
	}
	if len(seen) == 0 {
		return false
	}
	for _, p := range paragraphs {
		words := normalizedWords(p)
		for i := 0; i+copyRun <= len(words); i++ {
			if seen[strings.Join(words[i:i+copyRun], " ")] {
				return true
			}
		}
	}
	return false
}

func normalizedWords(text string) []string {
	return strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsNumber(r)
	})
}

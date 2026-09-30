package game8

import (
	"strings"
	"unicode"
)

// japaneseTerms translates Japanese text that game8 occasionally leaves
// untranslated in the English guide's data.
var japaneseTerms = map[string]string{
	"砂嵐": "Sandstorm",
}

// englishList cleans a comma-separated list such as "Clear, 砂嵐" so only
// English reaches the UI: known Japanese terms are translated and any other
// Japanese entries are dropped.
func englishList(s string) string {
	parts := strings.Split(s, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if en, ok := japaneseTerms[p]; ok {
			p = en
		}
		if p == "" || hasJapanese(p) {
			continue
		}
		out = append(out, p)
	}
	return strings.Join(out, ", ")
}

func hasJapanese(s string) bool {
	for _, r := range s {
		if unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana) {
			return true
		}
	}
	return false
}

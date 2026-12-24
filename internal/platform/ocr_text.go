package platform

import (
	"strings"
	"unicode"
)

// joinCJK drops the space Windows puts after every Chinese or Japanese
// character it reads.
func joinCJK(s string) string {
	runes := []rune(s)
	var b strings.Builder
	for i, r := range runes {
		if r == ' ' && i > 0 && i+1 < len(runes) && writtenWithoutSpaces(runes[i-1]) && writtenWithoutSpaces(runes[i+1]) {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

func writtenWithoutSpaces(r rune) bool {
	return unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana) ||
		(r >= 0x3000 && r <= 0x303F) || (r >= 0xFF00 && r <= 0xFFEF)
}

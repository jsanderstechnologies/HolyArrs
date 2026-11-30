package releasename

import "strings"

// allLangWords reports whether every "-" or "+" part of s is a language
// word, so "[Hindi-English]" at the end reads as languages too.
func allLangWords(s string) bool {
	parts := strings.FieldsFunc(s, func(r rune) bool { return r == '-' || r == '+' })
	for _, p := range parts {
		if !isLangWord(p) {
			return false
		}
	}
	return len(parts) > 0
}

// subTag says t is a joined subtitle tag such as "swesub" or "nlsubs", so
// "HUN.SWESUB" still reads Hungarian.
func subTag(t string) bool {
	return len(t) > 4 && (strings.HasSuffix(t, "sub") || strings.HasSuffix(t, "subs"))
}

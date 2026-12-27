package app

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// passagePage is an immutable search representation prepared once on the
// document worker. Keystrokes search the folded text without re-normalizing
// every page. The displayed snippet retains original casing.
type passagePage struct {
	text, folded  string
	variableWidth bool
}

func preparePassages(texts []string) []passagePage {
	out := make([]passagePage, len(texts))
	for i, text := range texts {
		normalized := strings.Join(strings.Fields(text), " ")
		// Replace the raw page text (used only for availability checks) with
		// the normalized version to avoid retaining two full copies.
		texts[i] = normalized
		out[i] = newPassage(normalized)
	}
	return out
}

func newPassage(text string) passagePage {
	p := passagePage{text: text, folded: strings.ToLower(text)}
	// Equal total byte counts alone are not sufficient: two width changes
	// in opposite directions could cancel. Detect changed rune widths.
	for _, r := range text {
		if utf8.RuneLen(r) != utf8.RuneLen(unicode.ToLower(r)) {
			p.variableWidth = true
			break
		}
	}
	return p
}

// mapFoldedOffset translates a match boundary when Unicode lowercasing
// changes a codepoint's UTF-8 width (for example Kelvin sign or dotted I).
func (p passagePage) mapFoldedOffset(offset int) int {
	if !p.variableWidth {
		return offset
	}
	pos := 0
	for i, r := range p.text {
		if pos >= offset {
			return i
		}
		pos += utf8.RuneLen(unicode.ToLower(r))
	}
	return len(p.text)
}

func (p passagePage) snippet(foldedQuery string) string {
	i := strings.Index(p.folded, foldedQuery)
	if i < 0 {
		return ""
	}
	lo, hi := p.mapFoldedOffset(i), p.mapFoldedOffset(i+len(foldedQuery))
	start, end := max(0, lo-38), min(len(p.text), hi+70)
	for start > 0 && !utf8.RuneStart(p.text[start]) {
		start--
	}
	for end < len(p.text) && !utf8.RuneStart(p.text[end]) {
		end++
	}
	s := p.text[start:end]
	if start > 0 {
		s = "…" + s
	}
	if end < len(p.text) {
		s += "…"
	}
	return s
}

func snippet(text, query string) string {
	return newPassage(strings.Join(strings.Fields(text), " ")).snippet(strings.ToLower(query))
}

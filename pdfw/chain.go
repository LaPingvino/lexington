// SPDX-License-Identifier: MIT OR GPL-3.0-or-later

package pdfw

import (
	"unicode"
	"unicode/utf8"
)

// Chain is a fallback chain: the fonts tried, in order, for each
// character of a text, then Fallback (a font found for the character,
// such as one on the computer; nil if none is). A character no font has
// is left to the first font (its .notdef glyph).
type Chain struct {
	Fonts    []*FontFile
	Fallback func(r rune) *FontFile
}

// Run is a piece of a text in one font: Text[Start:End].
type Run struct {
	Font       *FontFile
	Start, End int
}

// joins are the characters that stay in the font of the one before them
// when it has them: marks, joiners, variation selectors.
func joins(r rune) bool {
	return unicode.In(r, unicode.Mn, unicode.Me, unicode.Mc) || r == 0x200C || r == 0x200D ||
		r >= 0xFE00 && r <= 0xFE0F || r >= 0xE0100 && r <= 0xE01EF || r >= 0x1F3FB && r <= 0x1F3FF
}

// FontFor is the font of the chain that has r; nil if none has.
func (c *Chain) FontFor(r rune) *FontFile {
	for _, f := range c.Fonts {
		if f != nil && f.Has(r) {
			return f
		}
	}
	if c.Fallback != nil {
		return c.Fallback(r)
	}
	return nil
}

// Runs splits text into runs, each in the first font of the chain that
// has its characters. Spaces and controls go with what is around them.
func (c *Chain) Runs(text string) []Run {
	var out []Run
	var first *FontFile
	if len(c.Fonts) > 0 {
		first = c.Fonts[0]
	}
	var cur *FontFile
	start := 0
	for i, r := range text {
		var f *FontFile
		switch {
		case cur != nil && (joins(r) && cur.Has(r) || unicode.IsSpace(r) && cur.Has(r) || unicode.IsControl(r) || unicode.Is(unicode.Cf, r) && cur.Has(r)):
			f = cur
		default:
			f = c.FontFor(r)
			if f == nil {
				if cur != nil && (joins(r) || unicode.Is(unicode.Cf, r)) {
					f = cur
				} else {
					f = first
				}
			}
		}
		if f != cur && i > start {
			out = append(out, Run{cur, start, i})
			start = i
		}
		cur = f
	}
	if start < len(text) || len(text) == 0 {
		out = append(out, Run{cur, start, len(text)})
	}
	if len(out) == 1 && out[0].Font == nil {
		out[0].Font = first
	}
	return out
}

// firstRune is s's first character.
func firstRune(s string) rune {
	r, _ := utf8.DecodeRuneInString(s)
	return r
}

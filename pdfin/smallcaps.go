package pdfin

import (
	"math"
	"unicode"
	"unicode/utf8"
)

// Small capitals: a word processor sets small caps (Word's, as Hope
// Talks' action and translations are) by drawing the lower-case letters
// as capitals of a smaller size, about four fifths of the text's, in the
// same font. The page shows capitals, but the text has its case: a word
// that starts with a capital at the full size and goes on in the smaller
// one ("Bizima" drawn B-IZIMA) says so. Where a font on a page has such
// words, its capitals at that smaller size are read back in lower case
// (and at the full size). A font that only has smaller capitals for
// whole words (a heading set smaller) has none of them, and is left as
// it is.
const (
	smallCapsMin   = 0.70 // the small capitals' size, as a share of the full size
	smallCapsMax   = 0.86
	smallCapsWords = 3 // words on a page that show the font's small capitals
)

// smallCapitals finds the small capitals among n glyphs (in the order
// printed; at gives a glyph's place, size, text and font) and calls
// lower for each with its full size.
func smallCapitals(n int, at func(i int) (x, y, size float64, s, font string), lower func(i int, full float64)) {
	type key struct {
		font  string
		small int // the small size, in tenths of a point
	}
	words := map[key]int{}
	full := map[key]float64{}
	capital := func(s string) bool {
		r, n := utf8.DecodeRuneInString(s)
		return n == len(s) && unicode.IsUpper(r)
	}
	for i := 1; i < n; i++ {
		ax, ay, as, a, af := at(i - 1)
		bx, by, bs, b, bf := at(i)
		if af != bf || math.Abs(ay-by) > 0.01 || bx <= ax || !capital(a) || !capital(b) || as <= 0 {
			continue
		}
		// the word's start: nothing (or a space) before its capital
		if i >= 2 {
			_, py, _, p, pf := at(i - 2)
			if pf == af && math.Abs(py-ay) <= 0.01 && p != " " && !unicode.IsPunct([]rune(p)[0]) {
				continue
			}
		}
		if r := bs / as; r >= smallCapsMin && r <= smallCapsMax {
			k := key{af, int(math.Round(bs * 10))}
			words[k]++
			full[k] = as
		}
	}
	for i := 0; i < n; i++ {
		_, _, size, s, font := at(i)
		if !capital(s) {
			continue
		}
		k := key{font, int(math.Round(size * 10))}
		if words[k] >= smallCapsWords {
			lower(i, full[k])
		}
	}
}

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
// it is. A small capital that starts a sentence is read as typed too:
// small caps show no capital there, and so a typist may leave it out
// ("DEAR MASTER. SUBSCRIBERS" typed "dear master. subscribers"); a note
// offers the capital (sentenceDoubts).
const (
	smallCapsMin   = 0.70 // the small capitals' size, as a share of the full size
	smallCapsMax   = 0.86
	smallCapsWords = 3 // words on a page that show the font's small capitals
)

// glyphAt gives a glyph's place, in inches from the page's top left, its
// size, text and font.
type glyphAt func(i int) (x, y, size float64, s, font string)

// smallKey is a font's small capitals: the font and their size, in
// tenths of a point.
type smallKey struct {
	font  string
	small int
}

// capital: s is one capital letter.
func capital(s string) bool {
	r, n := utf8.DecodeRuneInString(s)
	return n == len(s) && unicode.IsUpper(r)
}

// smallCapitals finds the small capitals among n glyphs (in the order
// printed) and calls set for each with its full size.
func smallCapitals(n int, at glyphAt, set func(i int, full float64)) {
	words, full := smallSizes(n, at)
	for i := 0; i < n; i++ {
		_, _, size, s, font := at(i)
		if !capital(s) {
			continue
		}
		k := smallKey{font, int(math.Round(size * 10))}
		if words[k] >= smallCapsWords {
			set(i, full[k])
		}
	}
}

// smallSizes counts the words that show a font's small capitals (a
// capital at the full size, the next one smaller), and the full size
// each goes with.
func smallSizes(n int, at glyphAt) (map[smallKey]int, map[smallKey]float64) {
	words := map[smallKey]int{}
	full := map[smallKey]float64{}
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
			k := smallKey{af, int(math.Round(bs * 10))}
			words[k]++
			full[k] = as
		}
	}
	return words, full
}

package pdfin

import (
	"math"
	"strings"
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
// it is. A small capital that starts a sentence (after a full stop, a
// question or exclamation mark in the same font, on its line or the
// line before) keeps its capital, where the text has none: small caps
// show none, and so a typist leaves it out ("DEAR MASTER. SUBSCRIBERS"
// typed "dear master. subscribers").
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
// printed) and calls set for each with its full size, and whether it is
// read in lower case (not at a sentence's start).
func smallCapitals(n int, at glyphAt, set func(i int, full float64, lower bool)) {
	words, full := smallSizes(n, at)
	for i := 0; i < n; i++ {
		_, _, size, s, font := at(i)
		if !capital(s) {
			continue
		}
		k := smallKey{font, int(math.Round(size * 10))}
		if words[k] >= smallCapsWords {
			set(i, full[k], !sentenceStart(i, at))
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

// sentenceStart: glyph i starts a word that starts a sentence: the
// glyph before it in the same font, past spaces, is a full stop (not an
// ellipsis's, nor an abbreviation's: "e.g.", "etc."), a question or an
// exclamation mark, on its line before it or at the end of the line
// above (a column's lines are printed one after another), a blank line
// between or not. After a closing quote or an ellipsis a sentence may go
// on ("“Zamenhof!” trying to call", "human… realizing").
func sentenceStart(i int, at glyphAt) bool {
	p := markBefore(i, at)
	if p < 0 {
		return false
	}
	if _, _, _, s, _ := at(p); s != "." {
		return true
	}
	// the word the full stop ends
	_, py, _, _, _ := at(p)
	var w []string
	for q := p - 1; q >= 0 && q >= p-5; q-- {
		_, qy, _, qs, _ := at(q)
		if math.Abs(qy-py) > 0.01 || qs == " " {
			break
		}
		w = append([]string{qs}, w...)
	}
	word := strings.ToLower(strings.Join(w, ""))
	// (not an ellipsis, an initial, "e.g.", "etc."; a year is a word)
	initial := len([]rune(word)) == 1 && letters(word) == 1
	return word != "" && !strings.Contains(word, ".") && !initial && !abbreviation[word]
}

// markBefore is the full stop, question or exclamation mark glyph i's
// word comes after, in its font, on its line or at the end of the line
// above; -1 if there is none, or i is inside a word.
func markBefore(i int, at glyphAt) int {
	x, y, size, _, font := at(i)
	p := nonSpaceBefore(i, at)
	if p < 0 {
		return -1
	}
	px, py, _, s, pf := at(p)
	if pf != font || len(s) != 1 || !strings.Contains(".!?", s) {
		return -1
	}
	dy := y - py
	same := math.Abs(dy) <= 0.01 && px < x
	above := dy > 0.01 && dy <= 3*size/72*1.5 && px > x // (the line above's end)
	if !same && !above {
		return -1
	}
	return p
}

// nonSpaceBefore is the glyph before glyph i past a few spaces, -1 if i
// is inside a word (the glyph right before it on its line no space) or
// there is none.
func nonSpaceBefore(i int, at glyphAt) int {
	_, y, _, _, _ := at(i)
	if i > 0 {
		if _, py, _, s, _ := at(i - 1); math.Abs(py-y) <= 0.01 && s != " " {
			return -1 // inside a word
		}
	}
	for p := i - 1; p >= 0 && p >= i-4; p-- {
		if _, _, _, s, _ := at(p); s != " " {
			return p
		}
	}
	return -1
}

// abbreviation: words a full stop after does not end a sentence.
var abbreviation = map[string]bool{"etc": true, "vs": true, "cf": true, "dr": true, "mr": true, "mrs": true,
	"ms": true, "st": true, "prof": true, "sr": true, "jr": true}

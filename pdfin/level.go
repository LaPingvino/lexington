package pdfin

import (
	"math"
	"sort"
)

// A scan's pages do not all stand where the others do: a book's left and
// right pages, a typescript copied on both sides of the sheet (Amélie's
// even pages stand 0.4" left of its odd ones). Measured against one
// margin for the whole script, the action of one set of pages is the
// speech of the other's, and the speech stands as deep as the
// parentheticals. levelPages moves each page of a scan to where the
// others stand: its margin to the one most pages have.

// levelBin is how far apart two pages' margins can be and count as the
// same, in inches (a bin and a half either way).
const levelBin = 0.05

// levelPages puts a scan's pages level with each other (only pages of a
// scan or of OCR: a born-digital page stands where it was set).
func levelPages(ls []line) []line {
	pages := map[int][]int{} // a page's lines, by index
	var order []int
	for i, l := range ls {
		if !l.scanned && !l.ocr {
			continue
		}
		if _, ok := pages[l.Page]; !ok {
			order = append(order, l.Page)
		}
		pages[l.Page] = append(pages[l.Page], i)
	}
	if len(order) < 4 {
		return ls
	}
	// each page's own margin; the margin most pages have (to a bin either
	// way) is the reference
	margins := map[int]float64{}
	for _, p := range order {
		if len(pages[p]) < 8 {
			continue
		}
		if m, ok := pageMargin(ls, pages[p]); ok {
			margins[p] = m
		}
	}
	near := func(m float64) []float64 {
		var at []float64
		for _, o := range margins {
			if math.Abs(o-m) <= 1.5*levelBin {
				at = append(at, o)
			}
		}
		return at
	}
	if len(margins) < 4 {
		return ls
	}
	var ref []float64
	for _, p := range order {
		if m, ok := margins[p]; ok {
			if at := near(m); len(at) > len(ref) {
				ref = at
			}
		}
	}
	// pages enough off it, else nothing to level
	sort.Float64s(ref)
	want := ref[len(ref)/2]
	off := 0
	for _, m := range margins {
		if math.Abs(m-want) >= 0.1 {
			off++
		}
	}
	if len(ref) < 3 || off*10 < len(margins) {
		return ls
	}
	for p, m := range margins {
		// a page whose margin is its speech (a page of talk) stands too
		// far off to be moved: more than 0.6"
		d := want - m
		if math.Abs(d) < 0.1 || math.Abs(d) > 0.6 {
			continue
		}
		for _, i := range pages[p] {
			ls[i].Runs = shifted(ls[i].Runs, ls[i].Runs[0].X+d)
			if ls[i].numberAt > 0 {
				ls[i].numberAt += d
			}
			if ls[i].wordsAt > 0 {
				ls[i].wordsAt += d
			}
		}
	}
	return ls
}

// pageMargin is where a page's text starts: the leftmost tenth of an inch
// with two lines or more over an inch long there (a page mostly talk has
// a few lines of action; a speck or a mark in the margin is short).
func pageMargin(ls []line, idx []int) (float64, bool) {
	at := map[int]int{}
	for _, i := range idx {
		if l := ls[i]; l.end()-l.x() >= 1.0 {
			at[int(math.Round(l.x()*10))]++
		}
	}
	best := -1
	for k, c := range at {
		if c >= 2 && (best < 0 || k < best) {
			best = k
		}
	}
	return float64(best) / 10, best >= 0
}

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
// parentheticals. levelPages moves the pages of one side of the sheet to
// where the other side's stand.
//
// It goes by the sides, not by each page's margin: a page's leftmost
// lines are often not its action's (a page of talk, a page whose
// headings' numbers stand left of the action, a scan's specks), and a
// page moved by them would be moved wrong. Over all the pages of a side
// the indents are clear.

// levelBin is the width of an indent's bin, in inches.
const levelBin = 0.05

// indents counts lines by where they start, in bins.
type indents map[int]float64

func indentsOf(ls []line, idx []int) indents {
	h := indents{}
	for _, i := range idx {
		h[int(math.Round(ls[i].x()/levelBin))]++
	}
	return h
}

// overlap is how many of h's lines, moved by bins, stand where ref's do
// (a bin either way counting half).
func (h indents) overlap(ref indents, by int) float64 {
	s := 0.0
	for b, c := range h {
		s += c * (ref[b+by] + (ref[b+by-1]+ref[b+by+1])/2)
	}
	return s
}

// levelSides puts the two sides of a scan's sheets level with each other:
// the shift of 0.2" to 0.6" that lays one side's indents over
// the other's, where it fits them far better than none; each page moves
// that way if it fits the staying side better so.
func levelSides(ls []line) []line {
	var sides [2][]int
	pages := map[int][]int{} // a page's lines, by index
	for i, l := range ls {
		if !l.scanned && !l.ocr {
			continue
		}
		sides[l.Page%2] = append(sides[l.Page%2], i)
		pages[l.Page] = append(pages[l.Page], i)
	}
	count := [2]int{}
	for p := range pages {
		count[p%2]++
	}
	if count[0] < 3 || count[1] < 3 {
		return ls
	}
	// the side with more lines stays; the other moves
	ref := 1
	if len(sides[0]) > len(sides[1]) {
		ref = 0
	}
	h, other := indentsOf(ls, sides[ref]), indentsOf(ls, sides[1-ref])
	by, best := 0, other.overlap(h, 0)
	at := best
	for k := 4; k <= 12; k++ {
		for _, b := range []int{k, -k} {
			if s := other.overlap(h, b); s > best {
				by, best = b, s
			}
		}
	}
	if by == 0 || best < 1.5*at {
		return ls
	}
	d := float64(by) * levelBin
	// each page, of either side, moved where it fits the staying side's
	// better so (the first pages, copied before the sheets were turned,
	// stand alike)
	for _, idx := range pages {
		if centredPage(ls, idx) {
			continue
		}
		if own := indentsOf(ls, idx); own.overlap(h, by) <= own.overlap(h, 0) {
			continue
		}
		for _, i := range idx {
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

// levelPages puts a scan's pages level with each other (only pages of a
// scan or of OCR: a born-digital page stands where it was set): the two
// sides of its sheets (levelSides), then each page that drifted from the
// rest (levelDrift).
func levelPages(ls []line) []line {
	return levelDrift(levelSides(ls))
}

// levelDrift moves each page of a scan that stands up to 0.3" off the
// others (laid crooked on the copier, cropped) to where its indents fit
// those of all the pages far better. A script's columns stand 0.6" apart
// or more, so no page's action is laid over the others' speech.
func levelDrift(ls []line) []line {
	pages := map[int][]int{}
	var all []int
	for i, l := range ls {
		if l.scanned || l.ocr {
			pages[l.Page] = append(pages[l.Page], i)
			all = append(all, i)
		}
	}
	if len(pages) < 4 {
		return ls
	}
	h := indentsOf(ls, all)
	for _, idx := range pages {
		if len(idx) < 8 || centredPage(ls, idx) {
			continue
		}
		own := indentsOf(ls, idx)
		by, best := 0, own.overlap(h, 0)
		at := best
		for k := 2; k <= 6; k++ {
			for _, b := range []int{k, -k} {
				if s := own.overlap(h, b); s > best {
					by, best = b, s
				}
			}
		}
		if by == 0 || best < 1.3*at {
			continue
		}
		d := float64(by) * levelBin
		for _, i := range idx {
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

// centredPage: most of a page's lines are short and centred on one
// middle, nearly each starting at an indent of its own (a title page, a
// cast list): its lines stand where they are, not at a script's indents,
// and moved they are centred no more. (A page of speech, its lines at
// one indent, or of action as wide as the page, is none.)
func centredPage(ls []line, idx []int) bool {
	var mids []float64
	for _, i := range idx {
		mids = append(mids, (ls[i].x()+ls[i].end())/2)
	}
	sort.Float64s(mids)
	mid := mids[len(mids)/2]
	n := 0
	xs := map[int]bool{}
	for _, i := range idx {
		l := ls[i]
		if l.end()-l.x() < 3.5 && math.Abs((l.x()+l.end())/2-mid) < 0.2 {
			n++
			xs[int(math.Round(l.x()*10))] = true
		}
	}
	return n*2 > len(idx) && len(xs)*2 >= n && len(xs) >= 3
}

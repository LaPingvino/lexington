package pdfin

import (
	"math"
	"slices"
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

// wideOf is how long a line of the lines idx must be to count as wide:
// four fifths of the longest lines' length (the tenth longest), which
// action's and headings' lines reach and a speech's column (3.5" of
// 6"), a name or a parenthetical do not, whatever the font; and longer
// than a speech's column is wide (3.6") all the same.
func wideOf(ls []line, idx []int) float64 {
	var ws []float64
	for _, i := range idx {
		ws = append(ws, ls[i].end()-ls[i].x())
	}
	if len(ws) == 0 {
		return math.Inf(1)
	}
	sort.Float64s(ws)
	return max(3.6, 0.8*ws[len(ws)*9/10])
}

// The kinds of line levelling tells apart: a wide line (action, a
// heading), a name (a short line in capitals, as a cue's), the rest.
const (
	otherLine = iota
	wideKind
	nameKind
)

// lineKind is the kind of line l is, wide from wide on.
func lineKind(l line, wide float64) int {
	switch {
	case l.end()-l.x() >= wide:
		return wideKind
	case l.upper() && nameLike(cueName(l.text())):
		return nameKind
	}
	return otherLine
}

// indentKey is a bin of indents for one kind of line.
type indentKey struct {
	bin, kind int
}

// indents counts lines by where they start, in bins, each kind of line
// apart: a script's columns can stand as far apart as a page drifts (an
// inch), and then only what stands in a column tells the action's
// column from the speech's, the speech's from the names'.
type indents map[indentKey]float64

func indentsOf(ls []line, idx []int, wide float64) indents {
	h := indents{}
	for _, i := range idx {
		h[indentKey{int(math.Round(ls[i].x() / levelBin)), lineKind(ls[i], wide)}]++
	}
	return h
}

// overlap is how many of h's lines, moved by bins, stand where ref's of
// their kind do (a bin either way counting half).
func (h indents) overlap(ref indents, by int) float64 {
	s := 0.0
	for k, c := range h {
		at := func(d int) float64 { return ref[indentKey{k.bin + by + d, k.kind}] }
		s += c * (at(0) + (at(-1)+at(1))/2)
	}
	return s
}

// flat is h with its kinds of line not told apart.
func (h indents) flat() indents {
	f := indents{}
	for k, c := range h {
		f[indentKey{bin: k.bin}] += c
	}
	return f
}

// columns is how many columns h's lines stand in: indents an eighth of
// its lines start at (three at least; with the bins beside them), half
// an inch apart.
func (h indents) columns() int {
	f := h.flat()
	least := max(3, h.count()/8)
	var at []int
	for k := range f {
		if f[k]+f[indentKey{bin: k.bin + 1}] >= least && f[k] >= f[indentKey{bin: k.bin - 1}] {
			at = append(at, k.bin)
		}
	}
	sort.Ints(at)
	n := 0
	for k, b := range at {
		if k == 0 || float64(b-at[k-1])*levelBin >= 0.5 {
			n++
		}
	}
	return n
}

// of are h's lines of one kind only.
func (h indents) of(kind int) indents {
	w := indents{}
	for k, c := range h {
		if k.kind == kind {
			w[k] = c
		}
	}
	return w
}

// count is how many lines h holds.
func (h indents) count() float64 {
	n := 0.0
	for _, c := range h {
		n += c
	}
	return n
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
	wide := wideOf(ls, append(slices.Clone(sides[0]), sides[1]...))
	h, other := indentsOf(ls, sides[ref], wide), indentsOf(ls, sides[1-ref], wide)
	by, best := 0, other.overlap(h, 0)
	at := best
	for k := 4; k <= 12; k++ {
		for _, b := range []int{k, -k} {
			if s := other.overlap(h, b); s > best {
				by, best = b, s
			}
		}
	}
	// (the sides apart by their lines' indents alone too, whatever their
	// kinds: a script typed alike throughout is no two-sided scan)
	if by == 0 || best < 1.5*at || other.flat().overlap(h.flat(), by) < 1.5*other.flat().overlap(h.flat(), 0) {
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
		if own := indentsOf(ls, idx, wide); own.overlap(h, by) <= own.overlap(h, 0) {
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

// levelDrift moves each page of a scan that stands up to 1.1" off the
// others (laid crooked on the copier, cropped, copied from another
// copy) to where its indents fit those of all the pages far better. A
// script's columns can stand an inch apart (the-matrix-revolutions):
// only the kinds of line (indents) keep a page's action from being laid
// over the others' speech, and a page moves further than 0.3" only
// where its own action (wide lines, two or more) and its names say so:
// a page of talk could be laid on the action as well as on the speech,
// a page of a song set in on the action (and a page of one column only
// anywhere). Nor does a
// page move where its action fits worse: its speech set further in than
// the others' is the typist's, not the copier's.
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
	wideAt := wideOf(ls, all)
	h := indentsOf(ls, all, wideAt)
	for _, idx := range pages {
		if len(idx) < 8 || centredPage(ls, idx) {
			continue
		}
		own := indentsOf(ls, idx, wideAt)
		wide, names := own.of(wideKind), own.of(nameKind)
		namesHere := names.overlap(h, 0)
		by, best := 0, own.overlap(h, 0)
		at, wideHere := best, wide.overlap(h, 0)
		for k := 2; k <= 22; k++ {
			for _, b := range []int{k, -k} {
				if k > 6 && (wide.count() < 2 || wide.overlap(h, b) < 1.3*wideHere ||
					names.overlap(h, b) <= namesHere || own.columns() < 2) ||
					wide.count() >= 2 && wide.overlap(h, b) < wideHere {
					continue
				}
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

package pdf

import (
	"cmp"
	"slices"
	"sort"
	"strings"

	"github.com/LaPingvino/inquire/direction"
	"github.com/LaPingvino/lexington/lex"
	"github.com/LaPingvino/lexington/rules"
)

// Dual dialogue over pages: a dual dialogue that does not fit on what is
// left of the page breaks there, both columns together, and goes on
// level at the next page's top; one that fits on a page goes over to the
// next whole, one taller than a page starts where it stands when its
// head and each column's first lines fit (dualStarts), as a speech does.
// A row is cut between its lines (as a speech is: after a sentence,
// else between words; a right-to-left row as it reads), a name or a
// parenthetical never left last above the cut; with the pagination's
// More, a column that goes on has (MORE) under it, the two on one line,
// and its head again over the rest (dualAgain): NAME (CONT'D), a name
// printed once (DualNames) printed once again with the opening
// parentheticals under it, and each column's label or its own opening
// parentheticals. The columns are printed a page's part at a time, so
// the PDF never breaks a page within one of them (it would put the other
// column on the next page from where it started).

// dualPiece is a part of a dual dialogue printed in one go: a row both
// columns share (row: the name printed once, a parenthetical across
// both, with what joins it on its line), or the columns' rows, level
// (each column's rows joined as its formats say when printed:
// rules.Set.JoinColumn).
type dualPiece struct {
	row  lex.Line
	cols [2][]lex.Line
	// at: where the columns' rows are from (a merged parenthetical: the
	// row each column had it in; none for what the writer puts in)
	at [2][]rowAt
	// cut: the columns go on on the next page; marks: (MORE) under the
	// columns that go on, on one line
	cut, marks bool
}

// colAt is a place in a column of dual dialogue, among its rows as
// buffered (Tree.DualBuffer): a row, and the words of it printed before
// (a row broken over pages); row -1 for a row the writer put in (a
// label, a name printed once).
type colAt struct{ row, word int }

// noStop is no place.
var noStop = colAt{-1, 0}

func (a colAt) before(b colAt) bool { return a.row < b.row || a.row == b.row && a.word < b.word }

// rowAt is where a column's row is from: its own text, then each row
// printed on its line (lex.Line.Joined).
type rowAt []colAt

// rowsAt are rows n to n+len(rows) of a column as buffered, from: each
// row's place.
func rowsAt(rows []lex.Line, n int) []rowAt {
	out := make([]rowAt, len(rows))
	for i := range rows {
		out[i] = rowAt{{n + i, 0}}
	}
	return out
}

// partsAt is where each part of a row is from (its own text, then the
// rows joined on its line): at, the parts it does not tell none.
func partsAt(r lex.Line, at rowAt) rowAt {
	n := 1 + len(r.Joined())
	out := make(rowAt, 0, n)
	for i := range n {
		if i < len(at) {
			out = append(out, at[i])
		} else {
			out = append(out, noStop)
		}
	}
	return out
}

// groupAt is where each part of rows joined on one line is from (as
// rules.Set.JoinColumn joins them: the blank lines between them left
// out).
func groupAt(rows []lex.Line, at []rowAt) rowAt {
	var out rowAt
	for i, r := range rows {
		if i > 0 && r.Type == lex.TypeEmpty {
			continue
		}
		out = append(out, partsAt(r, at[i])...)
	}
	return out
}

// dualStart is where a page of dual dialogue starts: the first of its
// columns that has rows left, and its first row's place; ok false for
// none (nothing of the dialogue printed before it).
type dualStart struct {
	col int
	at  colAt
	ok  bool
}

func (a dualStart) before(b dualStart) bool {
	return a.col < b.col || a.col == b.col && a.at.before(b.at)
}

// firstLeft is where a dual dialogue goes on from: in its first column
// that has rows left (the rows left of the piece being printed, cur,
// then the pieces after it), its first row's place, as the script has
// them (the first column's rows before the second's).
func firstLeft(cur [2][]rowAt, pieces []dualPiece) dualStart {
	for c := range 2 {
		for _, ra := range cur[c] {
			for _, a := range ra {
				if a.row >= 0 {
					return dualStart{c, a, true}
				}
			}
		}
		for _, pc := range pieces {
			for _, ra := range pc.at[c] {
				for _, a := range ra {
					if a.row >= 0 {
						return dualStart{c, a, true}
					}
				}
			}
		}
	}
	return dualStart{}
}

// holds reports whether a column's rows (at, where they are from) hold
// the place s: s in one of them, or among the rows they span.
func holds(at []rowAt, s colAt) bool {
	first, last := -1, -1
	for _, ra := range at {
		for _, a := range ra {
			if a.row < 0 {
				continue
			}
			if first < 0 || a.row < first {
				first = a.row
			}
			last = max(last, a.row)
			if a.row == s.row && a.word <= s.word {
				return true
			}
		}
	}
	return first >= 0 && first < s.row && s.row <= last
}

// shared: the piece is a row both columns share.
func (pc dualPiece) shared() bool { return pc.row.Type != "" }

// pieces are a plan's parts in the order they print, the rows both
// columns share joined as the rules join them outside dual dialogue
// (NAME (softly) on one line).
func (t *Tree) pieces(p lex.DualPlan) []dualPiece {
	var out []dualPiece
	var head lex.Screenplay
	if p.Name != "" {
		head = append(head, lex.Line{Type: lex.TypeSpeaker, Contents: p.Name})
	}
	for _, c := range p.Common {
		head = append(head, lex.Line{Type: lex.TypeParen, Contents: c})
	}
	out = append(out, t.sharedPieces(head)...)
	if len(p.Labels[0])+len(p.Labels[1]) > 0 {
		pc := dualPiece{cols: p.Labels}
		for c := range 2 { // its cue's extensions put in, then its own rows
			for j := range p.Labels[c] {
				a := rowAt{noStop}
				if j >= p.Exts[c] {
					a = rowAt{{p.LabelAt[c] + j - p.Exts[c], 0}}
				}
				pc.at[c] = append(pc.at[c], a)
			}
		}
		out = append(out, pc)
	}
	for k, seg := range p.Segs {
		var at [2][]rowAt
		if k < len(p.SegAt) {
			at = [2][]rowAt{rowsAt(seg[0], p.SegAt[k][0]), rowsAt(seg[1], p.SegAt[k][1])}
		}
		out = append(out, dualPiece{cols: seg, at: at})
		if k < len(p.Merged) {
			pc := dualPiece{row: lex.Line{Type: lex.TypeParen, Contents: p.Merged[k]}}
			if k+1 < len(p.SegAt) {
				for c := range 2 {
					pc.at[c] = []rowAt{{{p.SegAt[k+1][c] - 1, 0}}}
				}
			}
			out = append(out, pc)
		}
	}
	return out
}

// sharedPieces are rows both columns share, joined as the rules say, a
// piece each.
func (t *Tree) sharedPieces(rows lex.Screenplay) []dualPiece {
	var out []dualPiece
	for _, r := range t.Rules.JoinRows(rows) {
		out = append(out, dualPiece{row: r})
	}
	return out
}

// piecesHeight is how many lines pieces print, their columns width wide.
func (t *Tree) piecesHeight(pieces []dualPiece, width float64) int {
	n := 0
	for _, pc := range pieces {
		if pc.shared() {
			n += t.rowHeight(pc.row)
			continue
		}
		n += max(t.columnHeight(pc.cols[0], width), t.columnHeight(pc.cols[1], width))
	}
	return n
}

// dualFormat is the format a row of a dual dialogue's column prints in,
// and how far it is indented in its column (the dual rules' left
// margins counted from 1").
func (t *Tree) dualFormat(line lex.Line) (rules.Format, float64) {
	f := t.Rules.Get(dualKey(line.Type))
	return f, f.Left - 1.0*t.sc()
}

// dualLines is how many lines a column's row prints in a column width
// wide, the rows joined on its line with it.
func (t *Tree) dualLines(line lex.Line, width float64) int {
	if line.Continued != "" {
		return t.joinedHeight(line, t.columnBox(0, width))
	}
	f, indent := t.dualFormat(line)
	return t.lines(f, line.Contents, width-indent)
}

// columnHeight is how many lines a column's rows print, joined as their
// formats say (rules.Set.JoinColumn).
func (t *Tree) columnHeight(rows []lex.Line, width float64) int {
	n := 0
	joined, _ := t.Rules.JoinColumn(rows)
	for _, r := range joined {
		n += t.dualLines(r, width)
	}
	return n
}

// dualAgain is what a dual dialogue's columns have again over their rest
// after a page break, as a speech has its name again with (CONT'D): its
// standing head only, as PDFWriter.DualContd says, never a stage
// direction one side had for the moment. The name with (CONT'D): printed
// once (with DualNames) as shared, else over each column; with labels
// (the default) also the labels the cues' extensions put over the
// columns ("(English)"); with parens also the opening parentheticals both
// sides had ("(voiceover)"), under the name printed once or over each
// column. An opener one side had alone does not come back, in the
// middle, as a label or under its name. Each row of a column's comes with
// its place in the column's head, to come back only once printed.
func (t *Tree) dualAgain(p lex.DualPlan) (shared []dualPiece, cols [2][]headRow) {
	mode := cmp.Or(t.dualContd, lex.DualContdLabels)
	if p.Shared {
		var head lex.Screenplay
		if p.Name != "" {
			head = append(head, lex.Line{Type: lex.TypeSpeaker, Contents: t.contd(p.Name)})
		}
		if mode == lex.DualContdParens {
			for _, c := range p.Common[:p.Both] {
				head = append(head, lex.Line{Type: lex.TypeParen, Contents: c})
			}
		}
		shared = t.sharedPieces(head)
		if mode != lex.DualContdName {
			for c := range 2 {
				for k, r := range p.Labels[c][:p.Exts[c]] {
					cols[c] = append(cols[c], headRow{r, k})
				}
			}
		}
		return shared, cols
	}
	first := dualHead(p)
	both := 1 // the name, and the openers both columns start with
	if mode == lex.DualContdParens {
		for both < min(len(first[0]), len(first[1])) && lex.SameParen(first[0][both], first[1][both]) {
			both++
		}
	}
	for c := range 2 {
		for k, r := range first[c][:min(both, len(first[c]))] {
			if k == 0 {
				r.Contents = t.contd(r.Contents)
			}
			cols[c] = append(cols[c], headRow{r, k})
		}
	}
	return nil, cols
}

// headRow is a row of a column's head and its place in it.
type headRow struct {
	lex.Line
	at int
}

// dualHead is each column's head as it prints first: with the name once,
// its labels; else its name and the opening parentheticals under it.
func dualHead(p lex.DualPlan) [2][]lex.Line {
	if p.Shared {
		return p.Labels
	}
	first := p.Labels // (merged parentheticals: the name and its openers)
	if len(first[0])+len(first[1]) == 0 && len(p.Segs) > 0 {
		first = p.Segs[0]
	}
	var head [2][]lex.Line
	for c := range 2 {
		k := 0 // the name, then the parentheticals under it
		if len(first[c]) > 0 && first[c][0].Type == lex.TypeSpeaker {
			k = 1
			for k < len(first[c]) && first[c][k].Type == lex.TypeParen {
				k++
			}
		}
		head[c] = first[c][:k]
	}
	return head
}

// firstColumns is the index of the plan's first piece of columns.
func firstColumns(pieces []dualPiece) int {
	for k, pc := range pieces {
		if !pc.shared() {
			return k
		}
	}
	return -1
}

// dualStarts reports whether a dual dialogue starts on what is left of
// the page (room lines) when it does not fit there whole: its head (the
// name printed once, the parentheticals under it, the columns' labels),
// each column's first rows (a name, its parentheticals) with as many of
// its first speech's lines as a speech keeps under its name (two with
// Widows or Keep), and (MORE) under them, as a speech that breaks.
func (t *Tree) dualStarts(p lex.DualPlan, width float64, room int) bool {
	pieces := t.pieces(p)
	head := pieces
	if k := firstColumns(pieces); k >= 0 {
		head = pieces[:k]
	}
	n := t.piecesHeight(head, width)
	n += max(t.columnHeight(p.Labels[0], width), t.columnHeight(p.Labels[1], width))
	if t.pagination.More {
		n++
	}
	r := room - n
	if r < 0 || len(p.Segs) == 0 {
		return r >= 0
	}
	least := 1
	if t.pagination.Widows || t.pagination.Keep {
		least = 2
	}
	for c := range 2 {
		rows := p.Segs[0][c]
		if len(rows) == 0 {
			continue
		}
		joined, _ := t.Rules.JoinColumn(rows)
		need, k := 0, 0
		for ; k < len(joined) && keepsWithNext(lastType(joined[k])); k++ {
			need += t.dualLines(joined[k], width)
		}
		if k < len(joined) {
			need += min(least, t.dualLines(joined[k], width))
		}
		if need > r {
			return false
		}
		if fit, _, _ := t.fitColumn(rows, nil, width, r, true, noStop); len(fit) == 0 {
			return false
		}
	}
	return true
}

// dualPages are a dual dialogue's pieces page by page, as they print
// from where the PDF is (room lines left on the page, fresh: nothing on
// it yet; next lines on each page after a break): the first page's
// empty when it goes over whole (too little room for its head and a
// speech's first lines, dualStarts). A page that the dialogue goes on
// from ends with (MORE) under each column that goes on and has rows on
// it (a piece of marks); the next starts with the head again (dualAgain:
// what of it the column has printed), as ordinary pieces. With each
// page, where it starts (the first page's: none). A page may have to
// start at a place, stops (in order: a locked page's start, Tree.lock):
// the page before it ends there at the latest, however much room is
// left.
//
//nolint:gocyclo,funlen // one walk down the pages, piece by piece
func (t *Tree) dualPages(p lex.DualPlan, width float64, room, next int, fresh bool,
	stops []dualStart) ([][]dualPiece, []dualStart) {
	pieces := t.pieces(p)
	more := t.pagination.More
	reserve := 0 // the line a (MORE) takes
	if more {
		reserve = 1
	}
	againShared, againCols := t.dualAgain(p)
	head := dualHead(p)
	firstCols := firstColumns(pieces)
	var shown [2]int   // how many of each column's head rows are printed
	var onPage [2]bool // each column has rows on the page
	y := 0             // the lines used on the page
	// all of it on what is left of the page: printed as it is (not
	// with a page to start within it)
	whole := t.piecesHeight(pieces, width) <= room && len(stops) == 0
	printed := false // something of the dialogue printed: a break gets (MORE)
	pages := [][]dualPiece{nil}
	starts := []dualStart{{}}
	add := func(pc dualPiece) { pages[len(pages)-1] = append(pages[len(pages)-1], pc) }
	// stop is the place the page must end at, at the latest (none: col -1)
	stop := func() dualStart {
		if len(stops) == 0 {
			return dualStart{col: -1}
		}
		return stops[0]
	}
	stopAt := func(c int) colAt {
		if s := stop(); s.col == c {
			return s.at
		}
		return noStop
	}
	// goesOn: column c has rows in the pieces from k on
	goesOn := func(k, c int) bool {
		for _, pc := range pieces[k:] {
			if !pc.shared() && len(pc.cols[c]) > 0 {
				return true
			}
		}
		return false
	}
	// newPage breaks the page: (MORE) under each column that goes on
	// (cont), and its head again on the next page, which starts at
	// start (the stops it reaches passed)
	newPage := func(cont [2]bool, start dualStart) {
		marks := more && printed
		if marks {
			m := dualPiece{marks: true}
			for c := range 2 {
				if cont[c] && onPage[c] {
					m.cols[c] = []lex.Line{{Type: lex.TypeSpeaker, Contents: t.more()}}
				}
			}
			if len(m.cols[0])+len(m.cols[1]) > 0 {
				add(m)
			}
		}
		if !printed {
			start = dualStart{}
		}
		pages, starts = append(pages, nil), append(starts, start)
		for start.ok && len(stops) > 0 && !start.before(stops[0]) {
			stops = stops[1:]
		}
		room, y, fresh, onPage = next, 0, true, [2]bool{}
		if !marks {
			return
		}
		for _, pc := range againShared {
			add(pc)
			y += t.rowHeight(pc.row)
		}
		var again dualPiece
		h := 0
		for c := range 2 {
			// what of its head the column printed (not a name it has yet
			// to print, over its rest)
			var rows []lex.Line
			for _, r := range againCols[c] {
				if r.at < shown[c] {
					rows = append(rows, r.Line)
				}
			}
			if cont[c] && len(rows) > 0 {
				again.cols[c], onPage[c] = rows, true
				h = max(h, t.columnHeight(rows, width))
			}
		}
		if h > 0 {
			add(again)
			y += h
		}
	}
	// too little room for its head and a speech's first lines: it goes
	// over whole to the next page, from where it breaks as it must
	if !whole && !fresh && !t.dualStarts(p, width, room) {
		newPage([2]bool{}, dualStart{})
	}
	for k, pc := range pieces {
		later := k+1 < len(pieces)
		if pc.shared() { // a row both share: with a line of what follows
			need := t.rowHeight(pc.row)
			if later {
				need += 1 + reserve
			}
			// (a page to start with it)
			at := firstLeft([2][]rowAt{}, pieces[k:k+1])
			atStop := at.ok && len(stops) > 0 && !at.before(stops[0])
			if (!whole && need > room-y || atStop) && !fresh {
				newPage([2]bool{goesOn(k, 0), goesOn(k, 1)}, firstLeft([2][]rowAt{}, pieces[k:]))
			}
			add(pc)
			y += t.rowHeight(pc.row)
			fresh, printed = false, true
			continue
		}
		cols, at := pc.cols, pc.at
		for {
			r := room - y
			var fit, rest [2][]lex.Line
			var restAt [2][]rowAt
			for c := range 2 {
				h := t.columnHeight(cols[c], width)
				s := stopAt(c)
				held := s.row >= 0 && holds(at[c], s)
				if !held && (whole || h <= r-reserve || !later && h <= r) {
					fit[c] = cols[c]
					continue
				}
				if !held {
					s = noStop
				}
				fit[c], rest[c], restAt[c] = t.fitColumn(cols[c], at[c], width, r-reserve, true, s)
			}
			if len(fit[0])+len(fit[1]) == 0 && fresh { // a page's worth: cut anywhere
				for c := range 2 {
					s := stopAt(c)
					if s.row >= 0 && !holds(at[c], s) {
						s = noStop
					}
					fit[c], rest[c], restAt[c] = t.fitColumn(cols[c], at[c], width, r-reserve, false, s)
				}
				if len(fit[0])+len(fit[1]) == 0 { // nothing cuts: as it is
					fit, rest, restAt = cols, [2][]lex.Line{}, [2][]rowAt{}
				}
			}
			// a column with nothing on the page while the other has: both
			// go on on the next
			lone := !fresh && (len(cols[0]) > 0 && len(fit[0]) == 0 || len(cols[1]) > 0 && len(fit[1]) == 0)
			if len(fit[0])+len(fit[1]) == 0 || lone {
				newPage([2]bool{goesOn(k, 0), goesOn(k, 1)}, firstLeft(at, pieces[k+1:]))
				continue
			}
			cut := len(rest[0])+len(rest[1]) > 0
			add(dualPiece{cols: fit, cut: cut})
			fresh, printed = false, true
			for c := range 2 {
				onPage[c] = onPage[c] || len(fit[c]) > 0
				if k == firstCols && shown[c] < len(head[c]) {
					// the rows printed of the piece, its head first
					shown[c] = min(len(head[c]), len(pc.cols[c])-len(rest[c]))
				}
			}
			if !cut {
				y += max(t.columnHeight(fit[0], width), t.columnHeight(fit[1], width))
				break
			}
			newPage([2]bool{len(rest[0]) > 0 || later && goesOn(k+1, 0), len(rest[1]) > 0 || later && goesOn(k+1, 1)},
				firstLeft(restAt, pieces[k+1:]))
			cols, at = rest, restAt
		}
	}
	return pages, starts
}

// printDual prints a dual dialogue's plan from where the PDF is, its
// columns width wide printed by column (the rows of column c from y; the
// y it ends at), page by page as dualPages has it: the columns of a
// piece from the same line, the next piece under the longer of them, a
// piece of marks under the columns that go on, the page broken under
// all of it. Each page it breaks onto starts where the lock has a page
// start in it, if one does (dualStops), and is followed (dualPageStarted).
func (t *Tree) printDual(p lex.DualPlan, width float64, column func(rows []lex.Line, c int, y float64) float64) {
	// the page's foot: the PDF breaks no page within the columns
	auto, margin := t.PDF.GetAutoPageBreak()
	t.PDF.SetAutoPageBreak(false, margin)
	defer t.PDF.SetAutoPageBreak(auto, margin)
	next := t.pageRoom()
	if t.continueds && t.state().inScene { // (the next page's CONTINUED:)
		next -= 2
	}
	y := t.PDF.GetY()
	ends := [2]float64{y, y} // where each column is
	pages, starts := t.dualPages(p, width, t.room(), next, t.atTop(), t.dualStops())
	for n, page := range pages {
		if n > 0 {
			bottom := max(ends[0], ends[1])
			t.PDF.SetY(bottom)
			t.newPageAt(true, bottom) // a (CONTINUED) under the columns
			t.dualPageStarted(starts[n])
			y = t.PDF.GetY()
			ends = [2]float64{y, y}
		}
		for _, pc := range page {
			at := max(ends[0], ends[1])
			switch {
			case pc.shared():
				at += t.printShared(pc.row, at)
				ends = [2]float64{at, at}
				continue
			case pc.marks: // on one line, under the columns that go on
				at = 0
				for c := range 2 {
					if len(pc.cols[c]) > 0 {
						at = max(at, ends[c])
					}
				}
			}
			for c := range 2 {
				if len(pc.cols[c]) > 0 || !pc.marks {
					ends[c] = column(pc.cols[c], c, at)
				}
			}
			if !pc.cut && !pc.marks {
				ends[0], ends[1] = max(ends[0], ends[1]), max(ends[0], ends[1])
			}
		}
	}
	t.PDF.SetY(max(ends[0], ends[1]))
}

// fitColumn parts a column's rows into those that fit in room lines and
// the rest: a row that does not fit cut between its lines where it may
// (dualCut); strict, no name or parenthetical left last above the cut,
// and a paragraph's widows kept as the pagination says. The rest has no
// blank lines before its first. at is where the rows are from (nil: not
// known), restAt where the rest's are. With a place to stop at (stop; row
// -1 none) in the rows, they part there at the latest: what is before it
// fits, or it parts before, as it may.
func (t *Tree) fitColumn(rows []lex.Line, at []rowAt, width float64, room int, strict bool,
	stop colAt) (fit, rest []lex.Line, restAt []rowAt) {
	if at == nil {
		at = make([]rowAt, len(rows))
	}
	var fitAt []rowAt
	used, from := 0, 0 // the lines used, and the rows they hold
	joined, counts := t.Rules.JoinColumn(rows)
	for k, r := range joined {
		h := t.dualLines(r, width)
		to := from + counts[k]
		parts := groupAt(rows[from:to], at[from:to])
		if p, b, ok := t.stopIn(r, parts, stop); ok {
			if b == 0 { // before the row
				fit, rest, fitAt, restAt = rows[:from:from], rows[from:], at[:from:from], at[from:]
				break
			}
			first, second := t.cutAt(r, p, b)
			firstAt, secondAt := cutPartsAt(r, parts, p, b)
			if used+t.dualLines(first, width) > room { // it parts before, as it may
				before, beforeAt := append(rows[:from:from], first), append(at[:from:from], firstAt)
				fit, rest, restAt = t.fitColumn(before, beforeAt, width, room, strict, noStop)
				rest = append(append(rest, second), rows[to:]...)
				restAt = append(append(restAt, secondAt), at[to:]...)
				return fit, rest, restAt
			}
			fit, fitAt = append(rows[:from:from], first), append(at[:from:from], firstAt)
			rest, restAt = append([]lex.Line{second}, rows[to:]...), append([]rowAt{secondAt}, at[to:]...)
			break
		}
		if used+h <= room {
			used, from = used+h, to
			continue
		}
		fit, rest, fitAt, restAt = rows[:from:from], rows[from:], at[:from:from], at[from:]
		if p, b, ok := t.dualCut(r, width, room-used, strict); ok {
			first, second := t.cutAt(r, p, b)
			firstAt, secondAt := cutPartsAt(r, parts, p, b)
			fit, fitAt = append(fit, first), append(fitAt, firstAt)
			rest, restAt = append([]lex.Line{second}, rows[to:]...), append([]rowAt{secondAt}, at[to:]...)
		}
		break
	}
	if rest == nil {
		return rows, nil, nil
	}
	for strict && len(fit) > 0 && keepsWithNext(lastType(fit[len(fit)-1])) {
		n := len(fit) - 1
		rest, restAt = append([]lex.Line{fit[n]}, rest...), append([]rowAt{fitAt[n]}, restAt...)
		fit, fitAt = fit[:n], fitAt[:n]
	}
	for len(rest) > 0 && rest[0].Type == lex.TypeEmpty {
		rest, restAt = rest[1:], restAt[1:]
	}
	if len(fit) == 0 { // nothing printed before it: none skipped either
		return nil, rest, restAt
	}
	return fit, rest, restAt
}

// stopIn is where in a row (parts: where each of its parts is from) the
// place s is: its part, and the byte of that part's text; ok false when
// it is not in it. A place within emphasis is its part's start.
func (t *Tree) stopIn(r lex.Line, parts rowAt, s colAt) (int, int, bool) {
	if s.row < 0 {
		return 0, 0, false
	}
	texts := append(lex.Screenplay{{Type: r.Type, Contents: r.Contents}}, r.Joined()...)
	for p, a := range parts {
		if a.row != s.row || a.word > s.word || p >= len(texts) {
			continue
		}
		text := texts[p].Contents
		b := lex.WordOffset(text, s.word-a.word)
		if b >= len(text) && s.word > a.word {
			continue // past its text: in a part after it
		}
		if withinEmphasis(text[:b]) {
			b = 0
		}
		if b == 0 && p > 0 { // at a part joined on the line: before the row
			return 0, 0, true
		}
		return p, b, true
	}
	return 0, 0, false
}

// cutPartsAt are where the parts of a row cut in its part k at byte b
// (cutAt) are from: the first's, the rest's.
func cutPartsAt(r lex.Line, parts rowAt, k, b int) (rowAt, rowAt) {
	texts := append(lex.Screenplay{{Type: r.Type, Contents: r.Contents}}, r.Joined()...)
	first := slices.Clone(parts[:k+1])
	a := parts[k]
	if a.row >= 0 {
		a.word += len(strings.Fields(texts[k].Contents[:b]))
	}
	return first, append(rowAt{a}, parts[k+1:]...)
}

// cutAt cuts a column's row in its part k at byte b of its text: the
// first part keeping the row's direction, the rest too.
func (t *Tree) cutAt(r lex.Line, k, b int) (lex.Line, lex.Line) {
	first, second := t.splitJoined(r, k, b)
	if k == 0 {
		text := r.Contents
		first.Contents = t.keepDirection(text, first.Contents)
	}
	return first, second
}

// dualCut is where a column's row is cut so that its first part prints
// in n lines (its part, and the byte of that part's text: cutAt): after
// a sentence where it can with the pagination's More, else after the
// last word that fits; never within emphasis. A right-to-left row cuts
// as it reads, each part keeping the row's direction. Strict and with
// Widows, each part keeps two lines.
func (t *Tree) dualCut(r lex.Line, width float64, n int, strict bool) (int, int, bool) {
	// the element cut: the row's last that flows (the speech on a name's
	// line, rules.Format.Join), the rows before it on the part above
	parts := append(lex.Screenplay{{Type: r.Type, Contents: r.Contents}}, r.Joined()...)
	k := len(parts) - 1
	for k >= 0 && !flows(parts[k].Type) {
		k--
	}
	if n < 1 || k < 0 {
		return 0, 0, false
	}
	text := parts[k].Contents
	least := 1
	if strict && t.pagination.Widows {
		least = 2
	}
	fits := func(at int) bool {
		head, tail := strings.TrimSpace(text[:at]), strings.TrimSpace(text[at:])
		if head == "" || tail == "" {
			return false
		}
		first, second := t.splitJoined(r, k, at)
		h := t.dualLines(first, width)
		return h <= n && h >= least && t.dualLines(second, width) >= least
	}
	over := func(at int) bool {
		first, _ := t.splitJoined(r, k, at)
		return t.dualLines(first, width) > n
	}
	at := lastCut(text, t.pagination.More, fits, over)
	if at < 0 {
		return 0, 0, false
	}
	return k, at, true
}

// lastCut is the last place in text a cut may go (cuts) where fits says
// so: after a sentence, if sentences, else after a word (-1: none). The
// part before a cut grows with it: the places where it is too long
// (over) are passed over at once, the rest tried from the last.
func lastCut(text string, sentences bool, fits, over func(at int) bool) int {
	last := func(cands []int) int {
		hi := sort.Search(len(cands), func(k int) bool { return over(cands[k]) }) // the first too long
		for k := hi - 1; k >= 0; k-- {
			if fits(cands[k]) {
				return cands[k]
			}
		}
		return -1
	}
	ends, words := cuts(text)
	if sentences {
		if at := last(ends); at >= 0 {
			return at
		}
	}
	return last(words)
}

// withinEmphasis reports whether text ends within emphasis (an asterisk
// or an underscore left open).
func withinEmphasis(text string) bool {
	return strings.Count(text, "*")%2 != 0 || strings.Count(text, "_")%2 != 0
}

// keepDirection is rest, the end of a row cut in two, marked to read in
// the row's direction if it would not by itself.
func (t *Tree) keepDirection(row, rest string) string {
	if rtl := t.lineRTL(row); t.lineRTL(rest) != rtl {
		mark := direction.LRM
		if rtl {
			mark = direction.RLM
		}
		return string(mark) + rest
	}
	return rest
}

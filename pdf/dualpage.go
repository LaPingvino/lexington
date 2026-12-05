package pdf

import (
	"cmp"
	"sort"
	"strings"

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
	// cut: the columns go on on the next page; marks: (MORE) under the
	// columns that go on, on one line
	cut, marks bool
}

// shared: the piece is a row both columns share.
func (pc dualPiece) shared() bool { return pc.row.Type != "" }

// pieces are a plan's parts in the order they print, the rows both
// columns share joined as the rules join them outside dual dialogue
// (NAME (softly) on one line).
func (t *Tree) pieces(p dualPlan) []dualPiece {
	var out []dualPiece
	var head lex.Screenplay
	if p.name != "" {
		head = append(head, lex.Line{Type: lex.TypeSpeaker, Contents: p.name})
	}
	for _, c := range p.common {
		head = append(head, lex.Line{Type: lex.TypeParen, Contents: c})
	}
	out = append(out, t.sharedPieces(head)...)
	if len(p.labels[0])+len(p.labels[1]) > 0 {
		out = append(out, dualPiece{cols: p.labels})
	}
	for k, seg := range p.segs {
		out = append(out, dualPiece{cols: seg})
		if k < len(p.merged) {
			out = append(out, dualPiece{row: lex.Line{Type: lex.TypeParen, Contents: p.merged[k]}})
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
func (t *Tree) dualAgain(p dualPlan) (shared []dualPiece, cols [2][]headRow) {
	mode := cmp.Or(t.dualContd, lex.DualContdLabels)
	if p.shared {
		var head lex.Screenplay
		if p.name != "" {
			head = append(head, lex.Line{Type: lex.TypeSpeaker, Contents: t.contd(p.name)})
		}
		if mode == lex.DualContdParens {
			for _, c := range p.common[:p.both] {
				head = append(head, lex.Line{Type: lex.TypeParen, Contents: c})
			}
		}
		shared = t.sharedPieces(head)
		if mode != lex.DualContdName {
			for c := range 2 {
				for k, r := range p.labels[c][:p.exts[c]] {
					cols[c] = append(cols[c], headRow{r, k})
				}
			}
		}
		return shared, cols
	}
	first := p.dualHead()
	both := 1 // the name, and the openers both columns start with
	for mode == lex.DualContdParens && both < len(first[0]) && both < len(first[1]) && sameParen(first[0][both], first[1][both]) {
		both++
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
func (p dualPlan) dualHead() [2][]lex.Line {
	if p.shared {
		return p.labels
	}
	first := p.labels // (merged parentheticals: the name and its openers)
	if len(first[0])+len(first[1]) == 0 && len(p.segs) > 0 {
		first = p.segs[0]
	}
	var head [2][]lex.Line
	for c := range 2 {
		k := 0
		for k < len(first[c]) && (k == 0 && first[c][k].Type == lex.TypeSpeaker || k > 0 && first[c][k].Type == lex.TypeParen) {
			k++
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
func (t *Tree) dualStarts(p dualPlan, width float64, room int) bool {
	pieces := t.pieces(p)
	head := pieces
	if k := firstColumns(pieces); k >= 0 {
		head = pieces[:k]
	}
	n := t.piecesHeight(head, width)
	n += max(t.columnHeight(p.labels[0], width), t.columnHeight(p.labels[1], width))
	if t.pagination.More {
		n++
	}
	r := room - n
	if r < 0 || len(p.segs) == 0 {
		return r >= 0
	}
	least := 1
	if t.pagination.Widows || t.pagination.Keep {
		least = 2
	}
	for c := range 2 {
		rows := p.segs[0][c]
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
		if fit, _ := t.fitColumn(rows, width, r, true); len(fit) == 0 {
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
// what of it the column has printed), as ordinary pieces.
//
//nolint:gocyclo,funlen // one walk down the pages, piece by piece
func (t *Tree) dualPages(p dualPlan, width float64, room, next int, fresh bool) [][]dualPiece {
	pieces := t.pieces(p)
	more := t.pagination.More
	reserve := 0 // the line a (MORE) takes
	if more {
		reserve = 1
	}
	againShared, againCols := t.dualAgain(p)
	head := p.dualHead()
	firstCols := firstColumns(pieces)
	var shown [2]int   // how many of each column's head rows are printed
	var onPage [2]bool // each column has rows on the page
	y := 0             // the lines used on the page
	// all of it on what is left of the page: printed as it is
	whole := t.piecesHeight(pieces, width) <= room
	printed := false // something of the dialogue printed: a break gets (MORE)
	pages := [][]dualPiece{nil}
	add := func(pc dualPiece) { pages[len(pages)-1] = append(pages[len(pages)-1], pc) }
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
	// (cont), and its head again on the next page
	newPage := func(cont [2]bool) {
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
		pages = append(pages, nil)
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
		newPage([2]bool{})
	}
	for k, pc := range pieces {
		later := k+1 < len(pieces)
		if pc.shared() { // a row both share: with a line of what follows
			need := t.rowHeight(pc.row)
			if later {
				need += 1 + reserve
			}
			if !whole && need > room-y && !fresh {
				newPage([2]bool{goesOn(k, 0), goesOn(k, 1)})
			}
			add(pc)
			y += t.rowHeight(pc.row)
			fresh, printed = false, true
			continue
		}
		cols := pc.cols
		for {
			r := room - y
			var fit, rest [2][]lex.Line
			for c := range 2 {
				h := t.columnHeight(cols[c], width)
				if whole || h <= r-reserve || !later && h <= r {
					fit[c] = cols[c]
					continue
				}
				fit[c], rest[c] = t.fitColumn(cols[c], width, r-reserve, true)
			}
			if len(fit[0])+len(fit[1]) == 0 && fresh { // a page's worth: cut anywhere
				for c := range 2 {
					fit[c], rest[c] = t.fitColumn(cols[c], width, r-reserve, false)
				}
				if len(fit[0])+len(fit[1]) == 0 { // nothing cuts: as it is
					fit, rest = cols, [2][]lex.Line{}
				}
			}
			// a column with nothing on the page while the other has: both
			// go on on the next
			lone := !fresh && (len(cols[0]) > 0 && len(fit[0]) == 0 || len(cols[1]) > 0 && len(fit[1]) == 0)
			if len(fit[0])+len(fit[1]) == 0 || lone {
				newPage([2]bool{goesOn(k, 0), goesOn(k, 1)})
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
			newPage([2]bool{len(rest[0]) > 0 || later && goesOn(k+1, 0), len(rest[1]) > 0 || later && goesOn(k+1, 1)})
			cols = rest
		}
	}
	return pages
}

// printDual prints a dual dialogue's plan from where the PDF is, its
// columns width wide printed by column (the rows of column c from y; the
// y it ends at), page by page as dualPages has it: the columns of a
// piece from the same line, the next piece under the longer of them, a
// piece of marks under the columns that go on, the page broken under
// all of it.
func (t *Tree) printDual(p dualPlan, width float64, column func(rows []lex.Line, c int, y float64) float64) {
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
	for n, page := range t.dualPages(p, width, t.room(), next, t.atTop()) {
		if n > 0 {
			bottom := max(ends[0], ends[1])
			t.PDF.SetY(bottom)
			t.newPageAt(true, bottom) // a (CONTINUED) under the columns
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
// blank lines before its first.
func (t *Tree) fitColumn(rows []lex.Line, width float64, room int, strict bool) (fit, rest []lex.Line) {
	used, from := 0, 0 // the lines used, and the rows they hold
	joined, counts := t.Rules.JoinColumn(rows)
	for k, r := range joined {
		h := t.dualLines(r, width)
		if used+h <= room {
			used, from = used+h, from+counts[k]
			continue
		}
		fit, rest = rows[:from:from], rows[from:]
		if first, second, ok := t.dualCut(r, width, room-used, strict); ok {
			fit = append(fit, first)
			rest = append([]lex.Line{second}, rows[from+counts[k]:]...)
		}
		break
	}
	if rest == nil {
		return rows, nil
	}
	for strict && len(fit) > 0 && keepsWithNext(lastType(fit[len(fit)-1])) {
		fit, rest = fit[:len(fit)-1], append([]lex.Line{fit[len(fit)-1]}, rest...)
	}
	for len(rest) > 0 && rest[0].Type == lex.TypeEmpty {
		rest = rest[1:]
	}
	if len(fit) == 0 { // nothing printed before it: none skipped either
		return nil, rest
	}
	return fit, rest
}

// dualCut cuts a column's row so that its first part prints in n lines:
// after a sentence where it can with the pagination's More, else after
// the last word that fits; never within emphasis. A right-to-left row
// cuts as it reads, each part keeping the row's direction. Strict and
// with Widows, each part keeps two lines.
func (t *Tree) dualCut(r lex.Line, width float64, n int, strict bool) (lex.Line, lex.Line, bool) {
	// the element cut: the row's last that flows (the speech on a name's
	// line, rules.Format.Join), the rows before it on the part above
	parts := append(lex.Screenplay{{Type: r.Type, Contents: r.Contents}}, r.Joined()...)
	k := len(parts) - 1
	for k >= 0 && !flows(parts[k].Type) {
		k--
	}
	if n < 1 || k < 0 {
		return r, r, false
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
		return r, r, false
	}
	first, second := t.splitJoined(r, k, at)
	if k == 0 {
		first.Contents = t.keepDirection(text, first.Contents)
	}
	return first, second, true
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
		mark := lex.LRM
		if rtl {
			mark = lex.RLM
		}
		return string(mark) + rest
	}
	return rest
}

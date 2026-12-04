package pdf

import (
	"cmp"
	"math"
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
// columns share (its type and text), or the columns' rows, level.
type dualPiece struct {
	typ  lex.ElementType
	text string
	cols [2][]lex.Line
}

// pieces are a plan's parts in the order they print.
func (p dualPlan) pieces() []dualPiece {
	var out []dualPiece
	if p.name != "" {
		out = append(out, dualPiece{typ: lex.TypeSpeaker, text: p.name})
	}
	for _, c := range p.common {
		out = append(out, dualPiece{typ: lex.TypeParen, text: c})
	}
	if len(p.labels[0])+len(p.labels[1]) > 0 {
		out = append(out, dualPiece{cols: p.labels})
	}
	for k, seg := range p.segs {
		out = append(out, dualPiece{cols: seg})
		if k < len(p.merged) {
			out = append(out, dualPiece{typ: lex.TypeParen, text: p.merged[k]})
		}
	}
	return out
}

// dualFormat is the format a row of a dual dialogue's column prints in,
// and how far it is indented in its column (the dual rules' left
// margins counted from 1").
func (t *Tree) dualFormat(line lex.Line) (rules.Format, float64) {
	f := t.Rules.Get(dualKey(line.Type))
	return f, f.Left - 1.0*t.sc()
}

// dualLines is how many lines a column's row prints in a column width
// wide.
func (t *Tree) dualLines(line lex.Line, width float64) int {
	f, indent := t.dualFormat(line)
	return t.lines(f, line.Contents, width-indent)
}

// columnHeight is how many lines a column's rows print.
func (t *Tree) columnHeight(rows []lex.Line, width float64) int {
	n := 0
	for _, r := range rows {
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
		if p.name != "" {
			shared = append(shared, dualPiece{typ: lex.TypeSpeaker, text: t.contd(p.name)})
		}
		if mode == lex.DualContdParens {
			for _, c := range p.common[:p.both] {
				shared = append(shared, dualPiece{typ: lex.TypeParen, text: c})
			}
		}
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
		if pc.typ == "" {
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
	n := 0
	if p.name != "" {
		n += t.height(lex.TypeSpeaker, p.name)
	}
	for _, c := range p.common {
		n += t.height(lex.TypeParen, c)
	}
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
		need, k := 0, 0
		for ; k < len(rows) && keepsWithNext(rows[k].Type); k++ {
			need += t.dualLines(rows[k], width)
		}
		if k < len(rows) {
			need += min(least, t.dualLines(rows[k], width))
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

// printDual prints a dual dialogue's plan from where the PDF is, its
// columns width wide printed by column (the rows of column c from y; the
// y it ends at), breaking the page where it fills up (see above).
//
//nolint:gocyclo,funlen // one walk down the pages, piece by piece
func (t *Tree) printDual(p dualPlan, width float64, column func(rows []lex.Line, c int, y float64) float64) {
	pieces := p.pieces()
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

	// the page's foot: the PDF breaks no page within the columns
	auto, margin := t.PDF.GetAutoPageBreak()
	t.PDF.SetAutoPageBreak(false, margin)
	defer t.PDF.SetAutoPageBreak(auto, margin)
	_, pageH := t.PDF.GetPageSize()
	y := t.PDF.GetY()
	room := func() int { return int(math.Floor((pageH - margin - y + 1e-6) / lineHeight)) }
	// all of it on what is left of the page: printed as it is
	whole := t.planHeight(p, func(_ int, rows []lex.Line) int { return t.columnHeight(rows, width) }) <= room()
	fresh := t.atTop() // nothing on the page yet: what does not fit goes anyway
	printed := false   // something of the dialogue printed: a break gets (MORE)
	// goesOn: column c has rows in the pieces from k on
	goesOn := func(k, c int) bool {
		for _, pc := range pieces[k:] {
			if pc.typ == "" && len(pc.cols[c]) > 0 {
				return true
			}
		}
		return false
	}
	// newPage breaks the page, the columns at ends: (MORE) under each that
	// goes on (cont), on one line, and its head again on the next page
	newPage := func(cont [2]bool, ends [2]float64) {
		marks := more && printed
		bottom := y
		if marks {
			at := y
			for c := range 2 {
				if cont[c] && onPage[c] {
					at = max(at, ends[c])
				}
			}
			for c := range 2 {
				if cont[c] && onPage[c] {
					ends[c] = column([]lex.Line{{Type: lex.TypeSpeaker, Contents: t.more()}}, c, at)
				}
			}
		}
		for c := range 2 {
			bottom = max(bottom, ends[c])
		}
		t.PDF.SetY(bottom)
		if t.printing != nil {
			t.printing.cut(t.PDF)
		}
		t.breaking(true, bottom) // a (CONTINUED) under the columns
		t.PDF.AddPage()
		y, fresh, onPage = t.PDF.GetY(), true, [2]bool{}
		if !marks {
			return
		}
		for _, pc := range againShared {
			y += t.printShared(pc.typ, pc.text, y)
		}
		next := y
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
				next, onPage[c] = max(next, column(rows, c, y)), true
			}
		}
		y = next
	}
	// too little room for its head and a speech's first lines: it goes
	// over whole to the next page, from where it breaks as it must
	if !whole && !fresh && !t.dualStarts(p, width, room()) {
		newPage([2]bool{}, [2]float64{y, y})
	}
	for k, pc := range pieces {
		later := k+1 < len(pieces)
		if pc.typ != "" { // a row both share: with a line of what follows
			need := t.height(pc.typ, pc.text)
			if later {
				need += 1 + reserve
			}
			if !whole && need > room() && !fresh {
				newPage([2]bool{goesOn(k, 0), goesOn(k, 1)}, [2]float64{y, y})
			}
			y += t.printShared(pc.typ, pc.text, y)
			fresh, printed = false, true
			continue
		}
		cols := pc.cols
		for {
			r := room()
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
				newPage([2]bool{goesOn(k, 0), goesOn(k, 1)}, [2]float64{y, y})
				continue
			}
			ends := [2]float64{column(fit[0], 0, y), column(fit[1], 1, y)}
			fresh, printed = false, true
			for c := range 2 {
				onPage[c] = onPage[c] || len(fit[c]) > 0
				if k == firstCols && shown[c] < len(head[c]) {
					// the rows printed of the piece, its head first
					shown[c] = min(len(head[c]), len(pc.cols[c])-len(rest[c]))
				}
			}
			if len(rest[0])+len(rest[1]) == 0 {
				y = max(ends[0], ends[1])
				break
			}
			newPage([2]bool{len(rest[0]) > 0 || later && goesOn(k+1, 0), len(rest[1]) > 0 || later && goesOn(k+1, 1)}, ends)
			cols = rest
		}
	}
	t.PDF.SetY(y)
}

// fitColumn parts a column's rows into those that fit in room lines and
// the rest: a row that does not fit cut between its lines where it may
// (dualCut); strict, no name or parenthetical left last above the cut,
// and a paragraph's widows kept as the pagination says. The rest has no
// blank lines before its first.
func (t *Tree) fitColumn(rows []lex.Line, width float64, room int, strict bool) (fit, rest []lex.Line) {
	used := 0
	for k, r := range rows {
		h := t.dualLines(r, width)
		if used+h <= room {
			used += h
			continue
		}
		fit, rest = rows[:k:k], rows[k:]
		if first, second, ok := t.dualCut(r, width, room-used, strict); ok {
			fit = append(fit, first)
			rest = append([]lex.Line{second}, rows[k+1:]...)
		}
		break
	}
	if rest == nil {
		return rows, nil
	}
	for strict && len(fit) > 0 && keepsWithNext(fit[len(fit)-1].Type) {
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
	if n < 1 || !flows(r.Type) {
		return r, r, false
	}
	f, indent := t.dualFormat(r)
	text := r.Contents
	least := 1
	if strict && t.pagination.Widows {
		least = 2
	}
	fits := func(at int) bool {
		head, tail := strings.TrimSpace(text[:at]), strings.TrimSpace(text[at:])
		if head == "" || tail == "" || withinEmphasis(text[:at]) {
			return false
		}
		k := t.lines(f, head, width-indent)
		return k <= n && k >= least && t.lines(f, tail, width-indent) >= least
	}
	at := lastCut(text, t.pagination.More, fits)
	if at < 0 {
		return r, r, false
	}
	first, second := r, r
	first.Contents = t.keepDirection(text, strings.TrimSpace(text[:at]))
	second.Contents = t.keepDirection(text, strings.TrimSpace(text[at:]))
	return first, second, true
}

// lastCut is the last place in text a cut may go where fits says so:
// after a sentence, if sentences, else after a word (-1: none).
func lastCut(text string, sentences bool, fits func(at int) bool) int {
	at := -1
	if sentences {
		for _, m := range sentenceEnd.FindAllStringIndex(text, -1) {
			if m[1] < len(text) && fits(m[1]) {
				at = m[1]
			}
		}
	}
	if at >= 0 {
		return at
	}
	for i, c := range text {
		if c == ' ' && i > 0 && fits(i+1) {
			at = i + 1
		}
	}
	return at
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

package pdfin

import (
	"math"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/LaPingvino/inquire/pdfread"

	"github.com/LaPingvino/lexington/lex"
)

// A speech in two columns under one name: one name centred over two
// columns side by side, the speech on the left and (as Hope Talks prints
// its translations) the same speech in another language on the right.
// It is read as dual dialogue with the name on both sides (NAME, then
// NAME ^): what the name has under it before the columns (its
// parenthetical, "(IN ESPERANTO)") goes with the first side. A
// parenthetical centred across both columns between their rows goes to
// the first side, or to both as the merge setting says (lex.ParenMerge;
// the two sides are the same character's).

// page is what the columns are found by: the action's margin, the
// page's width, the step between lines, and where the script's speeches
// start (speechAt; 0 not known).
type page struct {
	margin, width, step, speech float64
	// dialog is where most of the script's speech lines start, not its
	// parentheticals (dialogIndent; 0 not known)
	dialog float64
	// paren is where the script's parentheticals stand (parenIndent; 0
	// not known: see parenAt)
	paren float64
	// cols are where the script's right columns start (columnBins), by
	// the twentieth of an inch; nil while they are being found
	cols map[int]bool
}

// columnBins are where the rows of two columns start their right column
// in the script: at a twentieth of an inch that holds at least four such
// rows with another right above or below them (a speech of more than one
// line in two columns), and a quarter of those. A script with speeches in
// two columns has them start at one place throughout; a justified line's
// wide gap, or the gutter an OCR layer leaves in a line here and there,
// falls anywhere, a line at a time.
func columnBins(ls []line, pg page) map[int]bool {
	xs := make([]float64, len(ls))
	for i, l := range ls {
		if x, ok := columnRow(l, pg); ok {
			xs[i] = x
		}
	}
	paired := func(i, j int) bool {
		return j >= 0 && j < len(ls) && xs[j] > 0 && ls[j].Page == ls[i].Page &&
			math.Abs(ls[j].Y-ls[i].Y) <= 1.5*pg.step && math.Abs(xs[j]-xs[i]) < 0.1
	}
	counts := map[int]int{}
	total := 0
	for i, x := range xs {
		if x > 0 && (paired(i, i-1) || paired(i, i+1)) {
			counts[int(math.Round(x*20))]++
			total++
		}
	}
	bins := map[int]bool{}
	for b, n := range counts {
		// (a row a hair off counts with its neighbours)
		if n += counts[b-1] + counts[b+1]; n >= 4 && 4*n >= total {
			bins[b] = true
		}
	}
	return bins
}

// letters counts the letters in s.
func letters(s string) int {
	n := 0
	for _, r := range s {
		if unicode.IsLetter(r) {
			n++
		}
	}
	return n
}

// parenIndent is where most of the script's parentheticals on a line of
// their own start, among those as deep as a speech or deeper and not
// right over two columns (one column's label stands at that column's
// own indent).
func parenIndent(ls []line, margin float64) float64 {
	counts := map[float64]int{}
	for i, l := range ls {
		if i+1 < len(ls) && ls[i+1].columns {
			continue
		}
		if d := l.x() - margin; d >= dialogueFrom && d < nameFrom && parenLine(l.text()) {
			counts[math.Round(l.x()*20)/20]++
		}
	}
	best, n := 0.0, 0
	for x, c := range counts {
		if c > n || c == n && x < best {
			best, n = x, c
		}
	}
	return best
}

// parenAt: a parenthetical starting at x stands where the script's
// parentheticals do, not where a column's own label would: at the indent
// parenIndent found, or, in a script with no parenthetical of its own
// outside two columns (a short one: a speech and its translation under a
// name printed once), as deep as a parenthetical stands, past a speech's
// indent (parenFrom) and short of a name's.
func (pg page) parenAt(x float64) bool {
	if pg.paren > 0 {
		return math.Abs(x-pg.paren) < 0.1
	}
	d := x - pg.margin
	return d >= parenFrom && d < nameFrom
}

// dialogIndent is where most of the script's speech lines start: lines
// at a speech's indent, short of a parenthetical's, that are no
// parenthetical's (speechIndent counts those too).
func dialogIndent(ls []line, margin float64) float64 {
	counts := map[float64]int{}
	for _, l := range ls {
		if d := l.x() - margin; d >= dialogueFrom && d < parenFrom && !strings.HasPrefix(l.text(), "(") {
			counts[math.Round(l.x()*20)/20]++
		}
	}
	best, n := 0.0, 0
	for x, c := range counts {
		if c > n || c == n && x < best {
			best, n = x, c
		}
	}
	return best
}

// speechIndent is where most lines at a speech's indent start: the
// script's speech column.
func speechIndent(ls []line, margin float64) float64 {
	counts := map[float64]int{}
	for _, l := range ls {
		if d := l.x() - margin; d >= dialogueFrom && d < nameFrom {
			counts[math.Round(l.x()*20)/20]++
		}
	}
	best, n := 0.0, 0
	for x, c := range counts {
		if c > n || c == n && x < best {
			best, n = x, c
		}
	}
	return best
}

// splitRow splits a line's runs at a column that starts at x: the runs
// that end before it and those that start at it. ok is false when a run
// stands across it.
func splitRow(l line, x float64) (left, right []run, ok bool) {
	for _, r := range l.Runs {
		switch {
		case r.X >= x-0.1:
			right = append(right, r)
		case r.End <= x-0.2:
			left = append(left, r)
		default:
			return nil, nil, false
		}
	}
	return left, right, true
}

// columnRow: the line is a row of two columns, the right one starting
// past the page's middle well apart from the left (whose lines may reach
// a little past the middle, as Lexington prints dual dialogue). It
// returns where the right column starts.
func columnRow(l line, pg page) (float64, bool) {
	if l.ocr || l.scanned {
		return 0, false // (an OCR's gaps say nothing of columns)
	}
	margin, mid := pg.margin, pg.width/2
	for k := 1; k < len(l.Runs); k++ {
		a, b := l.Runs[k-1], l.Runs[k]
		if b.X < mid-0.05 || a.End > mid+0.4 || b.X-a.End < 0.3 {
			continue
		}
		left, right, ok := splitRow(l, b.X)
		if !ok || len(left) == 0 || len(right) == 0 ||
			letters(pdfread.JoinRuns(left)) < 2 || letters(pdfread.JoinRuns(right)) < 2 {
			continue // (not a stray mark beside a line)
		}
		lt, rt := pdfread.JoinRuns(left), pdfread.JoinRuns(right)
		if openParen(lt) || pg.cols == nil && (parenLine(lt) || parenLine(rt)) ||
			parenLine(lt) && parenLine(rt) || pg.cols != nil && !pg.cols[int(math.Round(b.X*20))] {
			// a parenthetical spread over its line ("(still   holding
			// forth)"), or beside one ("(MORE)   (CONTINUED)"); a gap where
			// the script has no column. (Where its columns are known, a
			// column's own parenthetical beside the other's speech, as a
			// narrow column has it on a line of its own: "(In Arabic)   Allahu
			// Akbar!")
			continue
		}
		// the left column from the margin (or a little in, as Lexington
		// prints dual dialogue's); or short, centred in it or standing at
		// its right, and not a line of a speech spread wide, its gaps all
		// alike (justified, or set with word spacing)
		if left[0].X-margin < dialogueFrom {
			return b.X, true
		}
		edge := b.X - 0.3 // where the left column ends
		short := a.End < b.X-0.5
		centredLeft := math.Abs((left[0].X-margin)-(edge-a.End)) < 0.3
		if pg.speech > 0 && math.Abs(left[0].X-pg.speech) < 0.15 {
			// a speech's line, at the speech's indent (a scan's within a
			// tenth); unless a short one centred in the left column, the
			// right one where the script's columns start (a speech's first
			// row of a few words a side)
			if pg.cols != nil && pg.cols[int(math.Round(b.X*20))] && len(left) == 1 && short && centredLeft {
				return b.X, true
			}
			continue
		}
		if short && !centredLeft {
			continue
		}
		spread := false
		for m := 1; m < len(left); m++ {
			if left[m].X-left[m-1].End >= 0.6*(b.X-a.End) {
				spread = true
			}
		}
		if !spread {
			return b.X, true
		}
	}
	return 0, false
}

// spanningParen: line i starts a parenthetical across both columns
// (the right one at colX), centred or from the margin, on one line or
// more, with a row of both columns after it. One that stands alone
// between two paragraphs of the columns, a blank line before it, is
// both columns' too, wherever it stands ("(AND THEN EXPLAINS)" at the
// margin, short of the right column). It returns where it ends and the
// parenthetical.
func spanningParen(ls []line, i int, colX float64, pg page, alone bool) (int, lex.Line, bool) {
	step := pg.step
	l := ls[i]
	if !parenStart(l.text()) || l.x() >= colX || !alone && !across(l, colX, pg) {
		return i, lex.Line{}, false
	}
	text := l.text()
	j := i + 1
	for ; !strings.HasSuffix(text, ")") && j < len(ls) && ls[j].Page == l.Page && ls[j].Y-ls[j-1].Y <= 1.5*step &&
		ls[j].x() < colX; j++ {
		text = joinWrapped(text, ls[j].text())
	}
	if !strings.HasSuffix(text, ")") || j >= len(ls) || ls[j].Page != l.Page || ls[j].Y-ls[j-1].Y > 2.6*step {
		return i, lex.Line{}, false
	}
	if _, ok := columnStart(ls, j, pg); !ok {
		return i, lex.Line{}, false
	}
	return j, lex.Line{Type: lex.TypeParen, Contents: text}, true
}

// across: a line stands across the columns' gap (the right column at
// colX; centred, as Hope Talks prints it), or at the script's own
// parentheticals' indent (as Lexington prints a merged one,
// -parenmerge), not where the left column's are.
func across(l line, colX float64, pg page) bool {
	return l.end() > colX || pg.parenAt(l.x())
}

// side is a column's text as it is read: its lines (dialogue and
// parentheticals) and where each stands (at, one for each), where its
// text was last (-1 none), and how far the column's rows reach
// (openers).
type side struct {
	lines lex.Screenplay
	at    []colLine
	lastY float64
	reach float64
}

// colLine is where a line of a column stands: its first row's start,
// its last row's end, its rows (none for a line across the column); and
// whether it is speech that starts with a small capital read in lower
// case (run.SmallFirst).
type colLine struct {
	x, end float64
	rows   int
	small  bool
}

func newSide() side { return side{lastY: -1} }

// add puts a row's runs of the column, at y, on the side: a
// parenthetical, the line before it goes on (a wrapped line), or a
// paragraph of its own.
func (s *side) add(rs []run, y, step float64) {
	text := pdfread.JoinRuns(rs)
	if more.MatchString(text) {
		return // (MORE) under a column that goes on, beside the other's last line
	}
	n := len(s.lines)
	open := n > 0 && s.lines[n-1].Type == lex.TypeParen && !strings.Contains(s.lines[n-1].Contents, ")")
	end := rs[len(rs)-1].End
	s.reach = math.Max(s.reach, end)
	switch {
	case parenStart(text) && !open:
		s.lines = append(s.lines, lex.Line{Type: lex.TypeParen, Contents: text})
	case n > 0 && s.lastY >= 0 && y-s.lastY <= 1.5*step && (s.lines[n-1].Type == lex.TypeDialog || open):
		s.lines[n-1].Contents = joinWrapped(s.lines[n-1].Contents, text)
		s.at[n-1].end, s.at[n-1].rows, s.lastY = end, s.at[n-1].rows+1, y
		return
	case parenStart(text):
		s.lines = append(s.lines, lex.Line{Type: lex.TypeParen, Contents: text})
	default:
		s.lines = append(s.lines, lex.Line{Type: lex.TypeDialog, Contents: text})
	}
	small := s.lines[n].Type == lex.TypeDialog && rs[0].SmallFirst
	s.at = append(s.at, colLine{x: rs[0].X, end: end, rows: 1, small: small})
	s.lastY = y
}

// put puts a line on the side that stands across its column (its rows
// not the column's own).
func (s *side) put(l lex.Line) {
	s.lines = append(s.lines, l)
	s.at = append(s.at, colLine{x: -1, end: -1})
}

// openers joins each parenthetical that opens a speech on its line
// ("(In Arabic) Allahu Akbar…") to it: where the column is too narrow
// for the speech's first word beside it, the parenthetical fills a row
// of its own, at the column's start as the speech under it (one of its
// own stands further in, or leaves room).
func (s *side) openers() {
	for k := len(s.lines) - 2; k >= 0; k-- {
		p, d := s.lines[k], s.lines[k+1]
		if p.Type != lex.TypeParen || d.Type != lex.TypeDialog || s.at[k].rows != 1 || !parenLine(p.Contents) ||
			math.Abs(s.at[k].x-s.at[k+1].x) > 0.05 {
			continue
		}
		n, f := utf8.RuneCountInString(p.Contents), strings.Fields(d.Contents)
		if n == 0 || len(f) == 0 {
			continue
		}
		cw := (s.at[k].end - s.at[k].x) / float64(n)
		if s.at[k].end+cw*float64(1+utf8.RuneCountInString(f[0])) <= s.reach+cw/2 {
			continue // (the word would have fitted: a line of its own)
		}
		s.lines[k] = lex.Line{Type: lex.TypeDialog, Contents: p.Contents + " " + d.Contents}
		s.at[k] = colLine{x: s.at[k].x, end: s.at[k+1].end, rows: s.at[k+1].rows + 1, small: s.at[k+1].small}
		s.lines, s.at = slices.Delete(s.lines, k+1, k+2), slices.Delete(s.at, k+1, k+2)
	}
}

// colBlock is a block of a speech's two columns as translationBlock reads
// it: the line after it, each side, and where the left and right
// columns start.
type colBlock struct {
	end   int
	sides [2]side
	cols  [2]float64
}

// lines are each side's lines.
func (b colBlock) lines() [2]lex.Screenplay {
	return [2]lex.Screenplay{b.sides[0].lines, b.sides[1].lines}
}

// translationBlock reads the columns from line i on (the name and what
// is under it already read): the rows of two columns, and the rows of
// one column between them, with their paragraphs. ok is false when line
// i (or the one after it, a left column that starts a line higher) is no
// row of two columns.
func translationBlock(ls []line, i int, pg page, merge lex.ParenMerge) (colBlock, bool) {
	step := pg.step
	b := colBlock{sides: [2]side{newSide(), newSide()}}
	colX, found := columnStart(ls, i, pg)
	if !found {
		return b, false
	}
	j := i
	for ; j < len(ls); j++ {
		l := ls[j]
		near, ended := blockGap(ls, i, j, step)
		if ended {
			break
		}
		// a parenthetical across both columns, with rows after it
		if j > i {
			if end, p, span := spanningParen(ls, j, colX, pg, !near); span {
				b.sides[0].put(p)
				if merge.Merges(true) {
					b.sides[1].put(p)
				}
				b.sides[0].lastY, b.sides[1].lastY = -1, -1
				j = end - 1
				continue
			}
		}
		left, right, ok := splitRow(l, colX)
		if !ok {
			break
		}
		both := len(left) > 0 && len(right) > 0
		// after a blank line, only a row of both columns goes on (a new
		// paragraph of the speech); a row of one column goes on a row
		// right above it
		if !near && !both && !paragraphAt(ls, j, colX, pg) {
			break
		}
		if !b.addRow(left, right, l.Y, pg) {
			break
		}
	}
	if len(b.sides[0].lines) == 0 || len(b.sides[1].lines) == 0 {
		return b, false
	}
	b.sides[0].openers()
	b.sides[1].openers()
	b.end, b.cols[1] = j, colX
	return b, true
}

// blockGap is how line j of a block of columns from line i stands to
// the line above it: near (a line under it, or j the first), or ended
// (on another page, or under more than a blank line: the block is over).
func blockGap(ls []line, i, j int, step float64) (near, ended bool) {
	if j == i {
		return true, false
	}
	gap := ls[j].Y - ls[j-1].Y
	return gap <= 1.5*step, ls[j].Page != ls[j-1].Page || gap > 2.6*step
}

// addRow puts the runs of a row's left and right columns (one may have
// none) at y on the sides, the left column's start (cols[0]) the
// leftmost so far; false, and the row left out, where only the left
// column has runs and they stand where a name does (or what stands in
// the middle): the block is over.
func (b *colBlock) addRow(left, right []run, y float64, pg page) bool {
	if len(left) > 0 {
		if b.cols[0] == 0 || left[0].X < b.cols[0] {
			b.cols[0] = left[0].X
		}
		if len(right) == 0 && left[0].X-pg.margin >= nameFrom-0.05 {
			return false
		}
		b.sides[0].add(left, y, pg.step)
	}
	if len(right) > 0 {
		b.sides[1].add(right, y, pg.step)
	}
	return true
}

// oneColumn reads one column of dual dialogue going on alone at a
// page's top from line i (the other ended on a page before): its lines
// at x, where the column starts (a parenthetical in it a little in), to
// the first that is not, or after a blank line, to one not at x itself.
// Lines at the script's own speech indent, or at the margin, are no
// column's. It returns the line after the column and its side.
func oneColumn(ls []line, i int, x float64, pg page) (int, side) {
	s := newSide()
	j := i
	for ; j < len(ls); j++ {
		l := ls[j]
		if j > i && l.Page != ls[i].Page {
			break
		}
		in := l.x() >= x-0.1 && l.x() < x+0.8 && len(pieces(l)) == 1
		if j == i || l.Y-ls[j-1].Y > 1.5*pg.step {
			in = math.Abs(l.x()-x) < 0.05 && (j == i || l.Y-ls[j-1].Y <= 2.6*pg.step)
		}
		if !in || pg.speech > 0 && math.Abs(l.x()-pg.speech) < 0.05 || math.Abs(l.x()-pg.margin) < 0.1 {
			break
		}
		s.add(l.Runs, l.Y, pg.step)
	}
	return j, s
}

// paragraphAt: line j starts a paragraph of the columns (the right one
// at colX) whose left column starts a line or more above the right one.
func paragraphAt(ls []line, j int, colX float64, pg page) bool {
	x, ok := columnStart(ls, j, pg)
	return ok && math.Abs(x-colX) < 0.1
}

// speechHead is where the speech out ends with starts: its name, with
// only parentheticals (and blank lines) after it; -1 if out does not end
// with a name.
func speechHead(out lex.Screenplay) int {
	for k := len(out) - 1; k >= 0; k-- {
		switch out[k].Type {
		case lex.TypeSpeaker:
			return k
		case lex.TypeParen, lex.TypeEmpty:
		default:
			return -1
		}
	}
	return -1
}

// Where a parenthetical between a name and its two columns sits says
// which side it is: over the left column (starting where its lines do,
// or at the margin, however long), over the right one, or across both (centred over the
// gap, or at the script's parentheticals' indent, as Lexington prints
// one both sides have).
const (
	onLeft = iota
	onRight
	onBoth
)

// openerSide is the side a parenthetical under the name goes to, by its
// printed lines (ls) and where the left and right columns start (cols).
func openerSide(ls []line, cols [2]float64, pg page) int {
	leftX, colX := cols[0], cols[1]
	if len(ls) > 0 && (math.Abs(ls[0].x()-leftX) < 0.1 || ls[0].x()-pg.margin < 0.1) {
		return onLeft
	}
	side := onLeft
	for _, l := range ls {
		switch {
		case l.x() < colX && l.end() > colX,
			// (where the script's parentheticals stand unknown: well in from
			// the left column's own)
			pg.parenAt(l.x()) && (pg.paren > 0 || l.x()-leftX > 0.6 && l.x() < colX-0.1):
			return onBoth
		case l.x() >= colX-0.1:
			side = onRight
		}
	}
	return side
}

// translationDual is the dual dialogue of a name with its parentheticals
// (head, from speechHead) and the two sides of its columns: each of the
// head's parentheticals on the side place gives it (onLeft, onRight,
// onBoth; nil: the first side). Its doubts go on ds as its rows will
// stand in out, from at on.
func translationDual(head lex.Screenplay, sides [2]lex.Screenplay, place []int, exts [2][]string,
	ds doubts, at int) lex.Screenplay {
	var own [2]lex.Screenplay
	for k, h := range head[1:] {
		if h.Type == lex.TypeEmpty {
			continue
		}
		p := onLeft
		if k+1 < len(place) {
			p = place[k+1]
		}
		if p != onRight {
			own[0] = append(own[0], h)
		}
		if p != onLeft {
			own[1] = append(own[1], h)
		}
	}
	name := [2]lex.Line{head[0], {Type: lex.TypeSpeaker, Contents: head[0].Contents}}
	for c := range 2 {
		for _, e := range exts[c] {
			name[c].Contents += " (" + e + ")"
		}
	}
	// an opener over both columns, at the head of the right side's own:
	// it may be the left one's only (lex.DoubtOpenerBoth)
	both := 0
	for k, h := range head[1:] {
		if h.Type == lex.TypeEmpty {
			continue
		}
		if k+1 >= len(place) || place[k+1] != onBoth || both < len(own[1]) && own[1][both] != h {
			break
		}
		both++
	}
	out := lex.Screenplay{{Type: lex.TypeDualOpen}, name[0]}
	out = append(append(out, own[0]...), sides[0]...)
	out = append(out, lex.Line{Type: lex.TypeDualNext}, name[1])
	if both > 0 {
		ds.rows(at+len(out)-1, 1+both, lex.DoubtOpenerBoth,
			"an opening parenthetical centred over both columns, given to both sides; it may be the left one's only",
			lex.Screenplay{{Type: lex.TypeSpeaker, Contents: name[1].Contents + " ^"}})
	}
	out = append(append(out, own[1]...), sides[1]...)
	return append(out, lex.Line{Type: lex.TypeDualClose})
}

// leftFirst is how many lines the left column may start above the
// right one (a speech that is longer in its own language).
const leftFirst = 4

// columnStart: line i starts two columns: it is a row of both, or the
// left column's first line, the right one starting a few lines lower
// (leftFirst) without a gap; or a short speech's two columns right
// under its name (shortColumns). It returns where the right column
// starts.
func columnStart(ls []line, i int, pg page) (float64, bool) {
	if colX, ok := shortColumns(ls, i, pg); ok {
		return colX, true
	}
	margin, step := pg.margin, pg.step
	for k := i; k < len(ls) && k <= i+leftFirst; k++ {
		if k > i && (ls[k].Page != ls[i].Page || ls[k].Y-ls[k-1].Y > 1.5*step) {
			return 0, false
		}
		colX, ok := columnRow(ls[k], pg)
		if !ok {
			continue
		}
		for _, a := range ls[i:k] { // the left column's alone above it (a parenthetical there is the name's)
			if left, right, ok := splitRow(a, colX); !ok || len(right) > 0 || len(left) == 0 || parenStart(a.text()) ||
				left[0].X-margin >= nameFrom-0.05 {
				return 0, false
			}
		}
		return colX, true
	}
	return 0, false
}

// parenPiece: a line of a parenthetical: its first ("(IN ESPERANTO",
// one opening and closing more on the line, "(A)   (B)") or one it goes
// on on, with no parenthesis opened ("not letting him have it)"); not a
// name with its extension ("BIZIMA (V.O.)").
func parenPiece(t string) bool {
	return strings.HasPrefix(t, "(") || strings.HasSuffix(t, ")") && !strings.Contains(t, "(")
}

// shortColumns: line i is the first row of a speech in two columns too
// short for the script's columns to be learnt from (columnBins counts
// rows of more than one line, four of them): a speech and its
// translation of a line or two each. With nothing to compare the row
// with, it has to show it itself: it stands right under a name (and the
// parentheticals under it, no blank line between), the name standing
// over the gap between the columns rather than over one of them; its
// left column is in from the action's margin (not two short lines of
// action) and its right one is words (not a scene's or a page's number);
// and every row of the block parts at the same place. It returns where
// the right column starts.
func shortColumns(ls []line, i int, pg page) (float64, bool) {
	loose := pg
	loose.cols = nil
	l := ls[i]
	colX, ok := columnRow(l, loose)
	if !ok || pg.cols != nil && pg.cols[int(math.Round(colX*20))] {
		return 0, false // (none, or one columnRow finds as it is)
	}
	left, right, _ := splitRow(l, colX)
	// (two columns spread wider than a speech: the left one's words start
	// left of a speech's lines; at the speech's indent, a stray mark
	// before them or not, it is a speech's line with a wide gap, a
	// typescript's or a text layer's)
	words := left[0].X
	for _, r := range left {
		if letters(r.Text) > 0 {
			words = r.X
			break
		}
	}
	if left[0].X-pg.margin < 0.2 || pg.dialog > 0 && words > pg.dialog-0.2 {
		return 0, false
	}
	if rt := pdfread.JoinRuns(right); sceneNumber.MatchString(rt) || pageNumber.MatchString(rt) {
		return 0, false
	}
	// the name above it, over the gap (a blank line under its
	// parenthetical or not; under the name itself, not)
	far := func(k int) bool {
		gap := ls[k+1].Y - ls[k].Y
		return ls[k].Page != l.Page || gap > 2.6*pg.step || gap > 1.5*pg.step && (k < i-1 || !parenPiece(ls[k].text()))
	}
	k := i - 1
	for ; k >= 0 && k >= i-6; k-- {
		if far(k) {
			return 0, false
		}
		t := ls[k].text()
		if !parenPiece(t) {
			break // (not a parenthetical's line)
		}
	}
	if k < 0 || k < i-6 || far(k) {
		return 0, false
	}
	name := ls[k]
	if d := name.x() - pg.margin; !name.upper() || letters(name.text()) < 2 || d < nameFrom || d >= nameTo ||
		name.x() <= left[0].X || name.x() >= colX || sceneNumber.MatchString(name.Runs[0].Text) {
		return 0, false
	}
	// its rows, to the blank line after them; each column may be centred
	// in its room, so the right one starts where the row's leftmost
	// piece there does
	at := colX
	for j := i + 1; j < len(ls) && ls[j].Page == l.Page && ls[j].Y-ls[j-1].Y <= 1.5*pg.step; j++ {
		x := colX
		for _, r := range ls[j].Runs {
			if r.X >= pg.width/2-0.05 && r.X > colX-0.5 && r.X < x {
				x = r.X
			}
		}
		if _, _, ok := splitRow(ls[j], x); !ok {
			return 0, false
		}
		at = min(at, x)
	}
	return at, true
}

// splitWide is the line with its runs split where they have stretches of
// typed spaces as wide as a gutter (run.Wide).
func splitWide(l line) line {
	var rs []run
	for _, r := range l.Runs {
		if len(r.Wide) == 0 {
			rs = append(rs, r)
			continue
		}
		ws := strings.Fields(r.Text)
		piece := r
		piece.Wide = nil
		from := 0
		for _, w := range r.Wide {
			if w.Words <= from || w.Words >= len(ws) {
				continue
			}
			piece.Text, piece.End = strings.Join(ws[from:w.Words], " "), w.End
			rs = append(rs, piece)
			piece.X, piece.SmallFirst, from = w.Start, w.Small, w.Words
		}
		piece.Text, piece.End = strings.Join(ws[from:], " "), r.End
		rs = append(rs, piece)
	}
	l.Runs = rs
	return l
}

// typedColumns splits the lines of two columns set apart with typed
// spaces into their runs (splitWide), where the script has columns (cols):
// a piece from past the page's middle, the one before it ending short
// of the middle's far side, as columnRow has them.
func typedColumns(ls []line, pg page) {
	if len(pg.cols) == 0 {
		return
	}
	mid := pg.width / 2
	for i, l := range ls {
		a := splitWide(l)
		if len(a.Runs) == len(l.Runs) {
			continue
		}
		for k := 1; k < len(a.Runs); k++ {
			if p, r := a.Runs[k-1], a.Runs[k]; r.X >= mid-0.05 && p.End <= mid+0.4 && r.X-p.End >= 0.3 {
				ls[i] = a
				break
			}
		}
	}
}

// dualAt: the element at k is in the dual dialogue out ends with (blank
// lines after it or not). It returns where the dual opens, where its
// second side starts (its DualNext) and where it closes; end is -1 if
// out ends with no dual dialogue, or k is not in it.
func dualAt(out lex.Screenplay, k int) (open, next, end int) {
	end = len(out) - 1
	for end >= 0 && out[end].Type == lex.TypeEmpty {
		end--
	}
	if end < 0 || out[end].Type != lex.TypeDualClose || k > end {
		return 0, 0, -1
	}
	next = -1
	for open = end - 1; open >= 0 && out[open].Type != lex.TypeDualOpen; open-- {
		if out[open].Type == lex.TypeDualNext {
			next = open
		}
	}
	if open < 0 || next < 0 || k < open {
		return 0, 0, -1
	}
	return open, next, end
}

// continueSide puts a side's lines (a speech going on in its column on
// the next page) into out before at, the end of that side: its first
// line goes on the side's last one where that ends in the middle of a
// sentence, or always with cut (the column went on under its name with
// (CONT'D): its row cut at the page's foot). A first line of its own
// after a sentence's end that starts with a small capital read in lower
// case stays so, a note offering the capital. owner and ds move on with
// the rows after it.
func continueSide(out lex.Screenplay, at int, s side, cut bool, owner []int, ds doubts) lex.Screenplay {
	lines := slices.Clone(s.lines)
	if len(lines) == 0 {
		return out
	}
	last := &out[at-1]
	if lines[0].Type == lex.TypeDialog &&
		(last.Type == lex.TypeDialog || last.Type == lex.TypeParen && openParen(last.Contents)) &&
		(cut || !sentenceEnd(last.Contents)) {
		last.Contents = joinWrapped(last.Contents, lines[0].Contents)
		lines = lines[1:]
		rowsInserted(owner, ds, at, len(lines))
	} else {
		rowsInserted(owner, ds, at, len(lines))
		if s.at[0].small && last.Type == lex.TypeDialog && fullStop(last.Contents) {
			smallStart(ds, at, lines[0].Contents,
				"small capitals hide the case; typed in lower case after a sentence's end on the page before")
		}
	}
	return slices.Insert(out, at, lines...)
}

// speechStarts: the first line of speech on a side of a new speech in two
// columns that starts with a small capital read in lower case (a
// typist's "well, then" the page shows as "WELL, THEN") stays as typed;
// a note offers the capital (lex.DoubtSentenceCase), the more so where
// the other side's first starts with one. The block's sides are the dual
// dialogue that opens at k in out.
func speechStarts(out lex.Screenplay, k int, b colBlock, ds doubts) {
	first := func(ls lex.Screenplay) int {
		for e, l := range ls {
			if l.Type == lex.TypeDialog {
				return e
			}
		}
		return -1
	}
	var at, rows [2]int
	open, next, end := dualAt(out, k)
	if end < 0 {
		return
	}
	// (each side's rows: its head's, then its column's, the first speech theirs)
	starts := [2]int{open + 1, next + 1}
	for c, seg := range [2]lex.Screenplay{out[open+1 : next], out[next+1 : end]} {
		at[c], rows[c] = first(b.sides[c].lines), starts[c]+first(seg)
	}
	for c := range 2 {
		e, o := at[c], at[1-c]
		if e < 0 || o < 0 || !b.sides[c].at[e].small {
			continue
		}
		reason := "small capitals hide the case; the speech starts in lower case as typed"
		if r, _ := utf8.DecodeRuneInString(b.sides[1-c].lines[o].Contents); unicode.IsUpper(r) {
			reason = "small capitals hide the case; typed in lower case, where the other column starts with a capital"
		}
		smallStart(ds, rows[c], b.sides[c].lines[e].Contents, reason)
	}
}

// smallStart records on the row k, whose text starts with a small
// capital read in lower case as typed, the doubt that it starts a
// sentence.
func smallStart(ds doubts, k int, text, reason string) {
	if w := firstWord(text); w != "" && w == strings.ToLower(w) {
		ds.add(k, lex.Doubt{Kind: lex.DoubtSentenceCase, Reason: reason, Reading: w, Alternatives: []string{capitalFirst(w)}})
	}
}

// fullStop: text ends with a full stop, a question or an exclamation
// mark, a sentence's end a small capital after it starts a sentence
// from: not an ellipsis, a closing quote, an initial or an abbreviation
// ("etc.").
func fullStop(text string) bool {
	ws := strings.Fields(text)
	if len(ws) == 0 {
		return false
	}
	w := ws[len(ws)-1]
	switch {
	case strings.HasSuffix(w, "!"), strings.HasSuffix(w, "?"):
		return true
	case !strings.HasSuffix(w, "."):
		return false
	}
	word := strings.ToLower(strings.TrimSuffix(w, "."))
	initial := len([]rune(word)) == 1 && letters(word) == 1
	return word != "" && !initial && !strings.Contains(word, ".") && !abbreviation[word]
}

// abbreviation: words a full stop after does not end a sentence.
var abbreviation = map[string]bool{"etc": true, "vs": true, "cf": true, "dr": true, "mr": true, "mrs": true,
	"ms": true, "st": true, "prof": true, "sr": true, "jr": true}

// sentenceEnd: text ends a sentence (its full stop, question or
// exclamation mark, a quote or bracket closed after it or not).
func sentenceEnd(text string) bool {
	t := strings.TrimRight(strings.TrimSpace(text), "\"'’”»)]")
	return strings.HasSuffix(t, ".") || strings.HasSuffix(t, "!") || strings.HasSuffix(t, "?") || strings.HasSuffix(t, "…")
}

// pieces are a line's parts apart from each other (a gap of a third of an
// inch or more between them): a row's two columns, each its own.
func pieces(l line) []string {
	var out []string
	for k, r := range l.Runs {
		if k > 0 && r.X-l.Runs[k-1].End < 0.3 {
			out[len(out)-1] += " " + r.Text
			continue
		}
		out = append(out, r.Text)
	}
	return out
}

// allMore: a line of (MORE)s only, one under each column of dual
// dialogue that goes on.
func allMore(l line) bool {
	ps := pieces(l)
	for _, p := range ps {
		if !more.MatchString(strings.TrimSpace(p)) {
			return false
		}
	}
	return len(ps) > 0
}

// dualGoesOn reads the head of dual dialogue going on at a page's top
// (line i, the first on its page; out ending with the dual dialogue that
// owner[i-1], the element of the line before it, is in): its name again
// with (CONT'D), printed once or over each column, then the lines that
// repeat rows of its head (repeatedHead); its columns follow, both or one
// (the other ended on a page before). It returns the line its columns
// start at, i if this is none, and which side goes on alone (-1 both)
// with where its column starts.
func dualGoesOn(ls []line, i int, out lex.Screenplay, owner []int, pg page) (int, int, float64) {
	open, next, end := dualAt(out, owner[i-1])
	if end < 0 {
		return i, -1, 0
	}
	sides := [2]lex.Screenplay{out[open+1 : next], out[next+1 : end]}
	for _, side := range sides { // each starting with its name
		if len(side) == 0 || side[0].Type != lex.TypeSpeaker {
			return i, -1, 0
		}
	}
	names := map[string]bool{baseName(sides[0][0].Contents): true, baseName(sides[1][0].Contents): true}
	for _, p := range pieces(ls[i]) {
		if !contd.MatchString(p) || !names[baseName(contd.ReplaceAllString(p, ""))] {
			return i, -1, 0
		}
	}
	j := repeatedHead(ls, i, headOf(sides), pg.step)
	switch {
	case j >= len(ls) || ls[j].Page != ls[i].Page:
		return i, -1, 0
	case ls[j].columns:
		return j, -1, 0
	}
	// (one with lines of its own: a speech after its name again is not)
	if c, x := aloneColumn(ls, i, j, owner, open, end, pg.width); c >= 0 {
		if e, _ := oneColumn(ls, j, x, pg); e > j {
			return j, c, x
		}
	}
	return i, -1, 0
}

// aloneColumn is the side (-1 none) whose column line j stands in, one
// column going on alone, and where that column starts: by where the
// columns of the dual dialogue (its elements open to end) stood on the
// pages before line i.
func aloneColumn(ls []line, i, j int, owner []int, open, end int, width float64) (int, float64) {
	cols := [2]float64{math.Inf(1), math.Inf(1)}
	for a := i - 1; a >= 0 && owner[a] >= open && owner[a] <= end; a-- {
		for _, r := range ls[a].Runs {
			c := 0
			if r.X >= width/2-0.05 {
				c = 1
			}
			cols[c] = min(cols[c], r.X)
		}
	}
	for c, x := range cols {
		if math.Abs(ls[j].x()-x) < 0.05 && len(pieces(ls[j])) == 1 {
			return c, x
		}
	}
	return -1, 0
}

// dualHead is each side's head of dual dialogue as printed: its opening
// parentheticals, then its cue's extensions (the labels over the
// columns, with the name once); and how many of each a page's top has
// repeated.
type dualHead struct {
	rows [2][]string
	used [2]int
}

// headOf is the head of the two sides of dual dialogue.
func headOf(sides [2]lex.Screenplay) *dualHead {
	h := &dualHead{}
	for c, side := range sides {
		for _, r := range side[1:] {
			if r.Type != lex.TypeParen {
				break
			}
			h.rows[c] = append(h.rows[c], r.Contents)
		}
		for _, e := range lex.CueExtensions(side[0].Contents) {
			h.rows[c] = append(h.rows[c], "("+strings.TrimSpace(e)+")")
		}
	}
	return h
}

// find is the row of side c, from the ones not repeated yet, p
// repeats; -1 none.
func (h *dualHead) find(c int, p string) int {
	norm := func(s string) string {
		return strings.ToUpper(strings.Join(strings.Fields(strings.ReplaceAll(s, wrapMark, "")), " "))
	}
	for n := h.used[c]; n < len(h.rows[c]); n++ {
		if norm(h.rows[c][n]) == norm(p) {
			return n
		}
	}
	return -1
}

// repeats: the pieces of a line repeat rows of the head, in their order:
// one piece across both columns, a row of each side's (or of the one
// side it stands over) that both have; two, the left side's and the
// right's.
func (h *dualHead) repeats(ps []string) bool {
	switch len(ps) {
	case 1:
		hit := false
		for c := range 2 {
			if n := h.find(c, ps[0]); n >= 0 {
				h.used[c], hit = n+1, true
			}
		}
		return hit
	case 2:
		a, b := h.find(0, ps[0]), h.find(1, ps[1])
		if a < 0 || b < 0 {
			return false
		}
		h.used = [2]int{a + 1, b + 1}
		return true
	}
	return false
}

// repeatedHead is the line after the ones from i+1 on that repeat rows
// of the head (whatever of it the script printed again, as long as each
// repeats one), a parenthetical that wraps joined up with the lines it
// goes on on, each column's with its own.
func repeatedHead(ls []line, i int, h *dualHead, step float64) int {
	same := func(j int) bool { return j < len(ls) && ls[j].Page == ls[i].Page && !ls[j].columns }
	j := i + 1
	for same(j) {
		ps, e := pieces(ls[j]), j+1
		for ; same(e) && slices.ContainsFunc(ps, openParen); e++ {
			qs := pieces(ls[e])
			if len(qs) != len(ps) || ls[e].Y-ls[e-1].Y > 1.5*step {
				break
			}
			for n := range ps {
				ps[n] = joinWrapped(ps[n], qs[n])
			}
		}
		if !h.repeats(ps) {
			break
		}
		j = e
	}
	return j
}

// columnLabels takes the labels out of a name's head (head, out from k,
// with each row's place): a row of two parentheticals, one over each
// column (Lexington's labels, with the name printed once). A pair of
// short ones, a word or two each starting with a capital ("(English)",
// "(V.O.)"), are the two sides' cue extensions, as the writer made them
// labels; others are each side's opening parenthetical. (A script's
// two openers of that kind, one each side, read back as extensions.)
func columnLabels(head lex.Screenplay, place []int, k int, owner []int, ls []line, cols [2]float64) (
	lex.Screenplay, []int, labelPairs) {
	var lab labelPairs
	outHead, outPlace := lex.Screenplay{head[0]}, []int{place[0]}
	for e := 1; e < len(head); e++ {
		var src []line
		for a := range owner {
			if owner[a] == k+e {
				src = append(src, ls[a])
			}
		}
		if head[e].Type == lex.TypeParen {
			if pair, ok := parenPair(src, cols[1]); ok {
				if extLabel(pair[0]) && extLabel(pair[1]) {
					for c := range 2 {
						lab.exts[c] = append(lab.exts[c], strings.TrimSpace(pair[c][1:len(pair[c])-1]))
					}
					continue
				}
				if shortLabel(pair[0]) && shortLabel(pair[1]) {
					lab.openers = append(lab.openers, pair)
				}
				for c := range 2 {
					outHead = append(outHead, lex.Line{Type: lex.TypeParen, Contents: pair[c]})
				}
				outPlace = append(outPlace, onLeft, onRight)
				continue
			}
		}
		outHead, outPlace = append(outHead, head[e]), append(outPlace, place[e])
	}
	return outHead, outPlace, lab
}

// parenPair is the two parentheticals side by side, one over each column
// (the right one starting at colX), that a row of a speech's head was
// printed as (its lines src): one line with a parenthetical on either
// side.
func parenPair(src []line, colX float64) ([2]string, bool) {
	if len(src) != 1 {
		return [2]string{}, false
	}
	left, right, ok := splitRow(src[0], colX)
	if !ok || len(left) == 0 || len(right) == 0 {
		return [2]string{}, false
	}
	pair := [2]string{pdfread.JoinRuns(left), pdfread.JoinRuns(right)}
	return pair, parenLine(pair[0]) && parenLine(pair[1])
}

// labelPairs are the rows of two short parentheticals over a speech's
// columns that columnLabels read: the names' extensions (each side's,
// one of each pair), and those it read as each side's opener that are
// short enough to be extensions too.
type labelPairs struct {
	exts    [2][]string
	openers [][2]string
}

// shortLabel: a parenthetical of a word to three, as a label is.
func shortLabel(p string) bool {
	n := len(strings.Fields(strings.Trim(strings.TrimSpace(p), "()")))
	return n >= 1 && n <= 3
}

// labelDoubts records on dual, a speech in two columns translationDual
// made, the doubt of its labels (lab): read as the names' extensions,
// each side's may open its speech ("BEN (IN DUTCH)" or "BEN" over "(IN
// DUTCH)"); read as openers, they may be the names' extensions. The dual
// dialogue opens at k in out.
func labelDoubts(out lex.Screenplay, k int, lab labelPairs, ds doubts) {
	dual := out[k:]
	cues := dualCues(dual)
	if cues[1] == 0 {
		return
	}
	for c, j := range cues {
		hat := "" // a second speaker's mark
		if c == 1 {
			hat = " ^"
		}
		name := dual[j].Contents
		switch {
		case len(lab.exts[0]) == 1:
			base, ext, ok := strings.Cut(name, " (")
			if !ok || strings.Contains(ext, "(") {
				continue
			}
			ds.rows(k+j, 1, lex.DoubtLabels,
				"two short labels over the columns, read as the names' extensions; they may open the speeches",
				lex.Screenplay{{Type: lex.TypeSpeaker, Contents: base + hat}, {Type: lex.TypeParen, Contents: "(" + ext}})
		case len(lab.exts[0]) == 0 && len(lab.openers) == 1 && j+1 < len(dual) && dual[j+1].Type == lex.TypeParen &&
			dual[j+1].Contents == lab.openers[0][c] && !strings.Contains(name, "("):
			p := strings.TrimSpace(lab.openers[0][c])
			ds.rows(k+j, 2, lex.DoubtLabels,
				"two short labels over the columns, read as the speeches' openers; they may be the names' extensions",
				lex.Screenplay{{Type: lex.TypeSpeaker, Contents: name + " " + strings.ToUpper(p) + hat}})
		}
	}
}

// dualCues are the rows of dual dialogue's (from its opening mark) two
// names, the first and the one after the mark between the columns; 0
// for one not found.
func dualCues(dual lex.Screenplay) [2]int {
	var cues [2]int
	for j, c := 1, 0; j < len(dual) && c < 2; j++ {
		if dual[j].Type == lex.TypeSpeaker && (j == 1 || dual[j-1].Type == lex.TypeDualNext) {
			cues[c] = j
			c++
		}
	}
	return cues
}

// extLabel: a parenthetical that reads as a cue's extension: a word or
// two, the first starting with a capital.
func extLabel(p string) bool {
	in := strings.Fields(strings.Trim(strings.TrimSpace(p), "()"))
	if len(in) == 0 || len(in) > 2 {
		return false
	}
	r := []rune(in[0])
	return unicode.IsUpper(r[0])
}

package pdfin

import (
	"math"
	"slices"
	"strings"
	"unicode"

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
		if !ok || len(left) == 0 || len(right) == 0 || letters(joinRuns(left)) < 2 || letters(joinRuns(right)) < 2 {
			continue // (not a stray mark beside a line)
		}
		if lt, rt := joinRuns(left), joinRuns(right); openParen(lt) || parenLine(lt) || parenLine(rt) ||
			pg.cols != nil && !pg.cols[int(math.Round(b.X*20))] {
			// a parenthetical spread over its line ("(still   holding
			// forth)"), or beside one ("(MORE)   (CONTINUED)"); a gap where
			// the script has no column
			continue
		}
		// the left column from the margin (or a little in, as Lexington
		// prints dual dialogue's); or short, centred in it or standing at
		// its right, and not a line of a speech spread wide, its gaps all
		// alike (justified, or set with word spacing)
		if left[0].X-margin < dialogueFrom {
			return b.X, true
		}
		if pg.speech > 0 && math.Abs(left[0].X-pg.speech) < 0.15 {
			continue // a speech's line, at the speech's indent (a scan's within a tenth)
		}
		edge := b.X - 0.3 // where the left column ends
		if a.End < b.X-0.5 && math.Abs((left[0].X-margin)-(edge-a.End)) >= 0.3 {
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

// translationBlock reads the columns from line i on (the name and what
// is under it already read): the rows of two columns, and the rows of
// one column between them, with their paragraphs. It returns where the
// block ends and each side's lines (dialogue and parentheticals), or
// ok false when line i (or the one after it, a left column that starts
// a line higher) is no row of two columns.
func translationBlock(ls []line, i int, pg page, merge lex.ParenMerge) (int, [2]lex.Screenplay, [2]float64, bool) {
	margin, step := pg.margin, pg.step
	var sides [2]lex.Screenplay
	colX, found := columnStart(ls, i, pg)
	if !found {
		return i, sides, [2]float64{}, false
	}
	var lastY [2]float64 // where each side's text was last, -1 none
	leftX := 0.0         // where the left column's lines start
	lastY[0], lastY[1] = -1, -1
	add := func(c int, rs []run, y float64) {
		text := joinRuns(rs)
		s := &sides[c]
		n := len(*s)
		open := n > 0 && (*s)[n-1].Type == lex.TypeParen && !strings.Contains((*s)[n-1].Contents, ")")
		switch {
		case parenStart(text) && !open:
			*s = append(*s, lex.Line{Type: lex.TypeParen, Contents: text})
		case n > 0 && lastY[c] >= 0 && y-lastY[c] <= 1.5*step && ((*s)[n-1].Type == lex.TypeDialog || open):
			(*s)[n-1].Contents = joinWrapped((*s)[n-1].Contents, text)
		case parenStart(text):
			*s = append(*s, lex.Line{Type: lex.TypeParen, Contents: text})
		default:
			*s = append(*s, lex.Line{Type: lex.TypeDialog, Contents: text})
		}
		lastY[c] = y
	}
	j := i
	for ; j < len(ls); j++ {
		l := ls[j]
		if j > i && l.Page != ls[j-1].Page {
			break
		}
		near := j == i || l.Y-ls[j-1].Y <= 1.5*step
		if j > i && !near && l.Y-ls[j-1].Y > 2.6*step {
			break
		}
		// a parenthetical across both columns, with rows after it
		if j > i {
			if end, p, span := spanningParen(ls, j, colX, pg, !near); span {
				sides[0] = append(sides[0], p)
				if merge.Merges(true) {
					sides[1] = append(sides[1], p)
				}
				lastY[0], lastY[1] = -1, -1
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
		if len(left) > 0 {
			if leftX == 0 || left[0].X < leftX {
				leftX = left[0].X
			}
			if !both && left[0].X-margin >= nameFrom-0.05 {
				break // a name, or what stands in the middle
			}
			add(0, left, l.Y)
		}
		if len(right) > 0 {
			add(1, right, l.Y)
		}
	}
	if len(sides[0]) == 0 || len(sides[1]) == 0 {
		return i, sides, [2]float64{}, false
	}
	return j, sides, [2]float64{leftX, colX}, true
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
// onBoth; nil: the first side).
func translationDual(head lex.Screenplay, sides [2]lex.Screenplay, place []int, exts [2][]string) lex.Screenplay {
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
	out := lex.Screenplay{{Type: lex.TypeDualOpen}, name[0]}
	out = append(append(out, own[0]...), sides[0]...)
	out = append(out, lex.Line{Type: lex.TypeDualNext}, name[1])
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
	if rt := joinRuns(right); sceneNumber.MatchString(rt) || pageNumber.MatchString(rt) {
		return 0, false
	}
	// the name above it, over the gap
	k := i - 1
	for ; k >= 0 && k >= i-6; k-- {
		if ls[k].Page != l.Page || ls[k+1].Y-ls[k].Y > 1.5*pg.step {
			return 0, false
		}
		t := ls[k].text()
		if !parenPiece(t) {
			break // (not a parenthetical's line)
		}
	}
	if k < 0 || k < i-6 || ls[k].Page != l.Page || ls[k+1].Y-ls[k].Y > 1.5*pg.step {
		return 0, false
	}
	name := ls[k]
	if d := name.x() - pg.margin; !name.upper() || letters(name.text()) < 2 || d < nameFrom || d >= nameTo ||
		name.x() <= left[0].X || name.x() >= colX || sceneNumber.MatchString(name.Runs[0].Text) {
		return 0, false
	}
	// its rows, to the blank line after them
	for j := i + 1; j < len(ls) && ls[j].Page == l.Page && ls[j].Y-ls[j-1].Y <= 1.5*pg.step; j++ {
		if _, _, ok := splitRow(ls[j], colX); !ok {
			return 0, false
		}
	}
	return colX, true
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
// (CONT'D): its row cut at the page's foot). It returns out and how many
// lines it added.
func continueSide(out lex.Screenplay, at int, side lex.Screenplay, cut bool) (lex.Screenplay, int) {
	if len(side) == 0 {
		return out, 0
	}
	if last := &out[at-1]; side[0].Type == lex.TypeDialog &&
		(last.Type == lex.TypeDialog || last.Type == lex.TypeParen && openParen(last.Contents)) &&
		(cut || !sentenceEnd(last.Contents)) {
		last.Contents = joinWrapped(last.Contents, side[0].Contents)
		side = side[1:]
	}
	return slices.Insert(out, at, side...), len(side)
}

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
// element k is in): its name again with (CONT'D), printed once or over
// each column, then the lines that repeat rows of its head (its
// columns' labels, its opening parentheticals), whatever of it the
// script printed again, as long as each repeats one; its columns follow.
// It returns the line its columns start at, i if this is none.
func dualGoesOn(ls []line, i int, out lex.Screenplay, k int) int {
	open, next, end := dualAt(out, k)
	if end < 0 {
		return i
	}
	sides := [2]lex.Screenplay{out[open+1 : next], out[next+1 : end]}
	if len(sides[0]) == 0 || len(sides[1]) == 0 || sides[0][0].Type != lex.TypeSpeaker || sides[1][0].Type != lex.TypeSpeaker {
		return i
	}
	names := map[string]bool{baseName(sides[0][0].Contents): true, baseName(sides[1][0].Contents): true}
	ps := pieces(ls[i])
	for _, p := range ps {
		if !contd.MatchString(p) || !names[baseName(contd.ReplaceAllString(p, ""))] {
			return i
		}
	}
	// each side's head as printed: its opening parentheticals, then its
	// cue's extensions (the labels over the columns, with the name once)
	var head [2][]string
	for c, side := range sides {
		for _, r := range side[1:] {
			if r.Type != lex.TypeParen {
				break
			}
			head[c] = append(head[c], r.Contents)
		}
		for _, e := range lex.CueExtensions(side[0].Contents) {
			head[c] = append(head[c], "("+strings.TrimSpace(e)+")")
		}
	}
	norm := func(s string) string { return strings.ToUpper(strings.Join(strings.Fields(s), " ")) }
	// repeats: the line repeats rows of the heads, in their order: one
	// piece across both columns, a row of each side's (or of the one side
	// it stands over) that both have; two, the left side's and the right's
	var used [2]int
	find := func(c int, p string) int {
		for n := used[c]; n < len(head[c]); n++ {
			if norm(head[c][n]) == norm(p) {
				return n
			}
		}
		return -1
	}
	repeats := func(l line) bool {
		ps := pieces(l)
		switch len(ps) {
		case 1:
			hit := false
			for c := range 2 {
				if n := find(c, ps[0]); n >= 0 {
					used[c], hit = n+1, true
				}
			}
			return hit
		case 2:
			a, b := find(0, ps[0]), find(1, ps[1])
			if a < 0 || b < 0 {
				return false
			}
			used = [2]int{a + 1, b + 1}
			return true
		}
		return false
	}
	j := i + 1
	for j < len(ls) && ls[j].Page == ls[i].Page && !ls[j].columns && repeats(ls[j]) {
		j++
	}
	if j >= len(ls) || ls[j].Page != ls[i].Page || !ls[j].columns {
		return i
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
func columnLabels(head lex.Screenplay, place []int, k int, owner []int, ls []line, cols [2]float64) (lex.Screenplay, []int, [2][]string) {
	var exts [2][]string
	outHead, outPlace := lex.Screenplay{head[0]}, []int{place[0]}
	for e := 1; e < len(head); e++ {
		var src []line
		for a := range owner {
			if owner[a] == k+e {
				src = append(src, ls[a])
			}
		}
		if head[e].Type == lex.TypeParen && len(src) == 1 {
			if left, right, ok := splitRow(src[0], cols[1]); ok && len(left) > 0 && len(right) > 0 {
				pair := [2]string{joinRuns(left), joinRuns(right)}
				if parenLine(pair[0]) && parenLine(pair[1]) {
					if extLabel(pair[0]) && extLabel(pair[1]) {
						for c := range 2 {
							exts[c] = append(exts[c], strings.TrimSpace(pair[c][1:len(pair[c])-1]))
						}
						continue
					}
					outHead = append(outHead, lex.Line{Type: lex.TypeParen, Contents: pair[0]}, lex.Line{Type: lex.TypeParen, Contents: pair[1]})
					outPlace = append(outPlace, onLeft, onRight)
					continue
				}
			}
		}
		outHead, outPlace = append(outHead, head[e]), append(outPlace, place[e])
	}
	return outHead, outPlace, exts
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

package pdfin

import (
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

// A typescript's own ways, read before its lines are placed: a scene's
// number on the line above its heading, numbers and shot letters only in
// the right margin, an AV script's picture and sound side by side, dual
// dialogue typed in narrow or staggered columns, and a page's foot that
// comes back on every page.

var (
	// a scene's or shot's number alone on its line: A1, B21a, 12, 12A.
	loneNumber = regexp.MustCompile(`^[A-Z]{0,2}[0-9]{1,3}[A-Za-z]{0,2}\.?$`)
	// a mark in the right margin: a scene's number (1, A.1, 12A, 283X1,
	// 40-A, 157-161) or a shot's letter (A, (a))
	rightMark = regexp.MustCompile(`^(\(?[A-Za-z]\)?|[A-Z]?\.?[0-9]{1,3}([A-Z][0-9]{0,2})?(-[A-Z0-9]{1,3})?)$`)
)

// typescript applies the typescript's ways to its lines.
func typescript(ls []textLine, base int) []textLine {
	ls = avColumns(ls, base)
	ls = typedDual(ls, base)
	ls = rightMarks(ls, base)
	return numbersAbove(ls, base)
}

// upperText: t is in capitals and has a letter.
func upperText(t string) bool { return t == strings.ToUpper(t) && hasLetter(t) }

// numbersAbove folds a scene's number typed alone at the margin, right
// above its heading (a blank line between at most), into the heading, a
// line of its own:
// "A1" / "THE BAKERY YARD" is a heading, numbered A1, INT. or not;
// over CONTINUED, at a page's top, it goes with it. Only in a text that
// numbers three scenes so at least.
func numbersAbove(ls []textLine, base int) []textLine {
	type fold struct{ num, at int } // the number's line, its heading's
	var folds []fold
	for i := range ls {
		if j := headingUnder(ls, i, base); j >= 0 {
			folds = append(folds, fold{i, j})
		}
	}
	if len(folds) < 3 {
		return ls
	}
	drop := map[int]bool{}
	for _, f := range folds {
		drop[f.num] = true
		if textContinued.MatchString(ls[f.at].text()) || ls[f.at].text() == "CONTINUED" {
			drop[f.at] = true
			continue
		}
		ls[f.at].number = strings.TrimSuffix(ls[f.num].runs[0].text, ".")
	}
	return dropLines(ls, drop)
}

// headingUnder is the heading the i-th line numbers, -1 for none: the
// line is a number alone at the margin, the heading a line in capitals
// at the margin right under it (or under a blank line), a line of its
// own (not a paragraph in capitals: a shot's picture, not its heading).
func headingUnder(ls []textLine, i, base int) int {
	l := ls[i]
	if l.blank || len(l.runs) != 1 || l.runs[0].col > base+2 || !loneNumber.MatchString(l.runs[0].text) {
		return -1
	}
	j := i + 1
	if j < len(ls) && ls[j].blank && !ls[j].brk {
		j++
	}
	if j >= len(ls) || !headingLine(ls[j], base) || j+1 < len(ls) && !ls[j+1].blank && !ls[j+1].brk {
		return -1
	}
	return j
}

// headingLine: the line is in capitals at the margin, on its page, and
// has no number yet.
func headingLine(l textLine, base int) bool {
	return !l.blank && !l.brk && l.runs[0].col <= base+2 && upperText(l.text()) && l.number == ""
}

// dropLines are ls but the lines drop names, a page break they had kept.
func dropLines(ls []textLine, drop map[int]bool) []textLine {
	out := make([]textLine, 0, len(ls))
	brk := false
	for i, l := range ls {
		if drop[i] {
			brk = brk || l.brk
			continue
		}
		l.brk = l.brk || brk
		brk = false
		out = append(out, l)
	}
	return out
}

// rightMarks reads the marks a typescript sets only in its right margin,
// in a column of their own (five of them at least, apart from the
// text): a scene's number beside a line in capitals at the margin
// numbers it as a heading (on a FADE IN, the heading under it); a
// shot's letter goes. A mark typed a space after the text (the line ran
// long) is known by its column. Lines numbered on the left too are
// left as they are.
func rightMarks(ls []textLine, base int) []textLine {
	at := markColumn(ls, base)
	if at < 0 {
		return ls
	}
	carry := ""
	for i := range ls {
		l := &ls[i]
		if l.blank {
			continue
		}
		mark := cutMark(l, at)
		t := l.text()
		heading := l.runs[0].col <= base+2 && upperText(t) && l.number == ""
		switch {
		case carry != "" && heading:
			l.number, carry = carry, ""
		case !strings.ContainsAny(mark, "0123456789"):
			carry = "" // (no mark, or a shot's letter)
		case scriptStart.MatchString(t):
			carry = mark // FADE IN: 1 / EXT. BAKERY
		case heading:
			l.number = mark
		}
	}
	return ls
}

// markColumn is the column of the marks in the text's right margin, -1
// for none: where five or more runs of their own stand, a mark each,
// beside text not numbered on the left.
func markColumn(ls []textLine, base int) int {
	cols := map[int]int{}
	for _, l := range ls {
		if n := len(l.runs); n >= 2 && l.runs[n-1].col >= base+45 && rightMark.MatchString(l.runs[n-1].text) &&
			!loneNumber.MatchString(l.runs[0].text) {
			cols[l.runs[n-1].col]++
		}
	}
	if at, n := modeCol(cols); n >= 5 {
		return at
	}
	return -1
}

// modeCol is the column counted most (the leftmost of a tie), and its
// count.
func modeCol(cols map[int]int) (col, n int) {
	for c, k := range cols {
		if k > n || k == n && c < col {
			col, n = c, k
		}
	}
	return col, n
}

// cutMark takes a mark at column at (or a column either side) off the
// line's end and gives it ("" for none): a run of its own, or the last
// word of the line's last run.
func cutMark(l *textLine, at int) string {
	n := len(l.runs)
	if n == 0 || loneNumber.MatchString(strings.Fields(l.runs[0].text)[0]) {
		return ""
	}
	last := &l.runs[n-1]
	if n >= 2 && last.col >= at-1 && last.col <= at+1 && rightMark.MatchString(last.text) {
		mark := last.text
		l.runs = l.runs[:n-1]
		return strings.Trim(mark, "()")
	}
	k := strings.LastIndexByte(last.text, ' ')
	if k < 0 || strings.Contains(last.text, "  ") {
		return ""
	}
	word := last.text[k+1:]
	col := last.end - utf8.RuneCountInString(word)
	if col < at-1 || col > at+1 || !rightMark.MatchString(word) {
		return ""
	}
	last.text, last.end = last.text[:k], col-1
	return strings.Trim(word, "()")
}

// avColumns reads an AV script typed in two columns, the picture at the
// margin in capitals and the sound (names and speeches) far in beside
// it, as the model has one: each paragraph's picture first, then its
// sound, in the sound's own column. Only where eight rows or more have
// both side by side; paragraphs with one column alone stay as they are.
func avColumns(ls []textLine, base int) []textLine {
	side := func(l textLine) bool {
		if len(l.runs) < 2 {
			return false
		}
		last := l.runs[len(l.runs)-1].text
		return l.runs[0].col <= base+2 && upperText(l.runs[0].text) &&
			l.runs[1].col >= base+avSound && letters(last) >= 2 && !rightMark.MatchString(last) &&
			!transition.MatchString(last)
	}
	rows := 0
	for _, l := range ls {
		if side(l) {
			rows++
		}
	}
	// (not a script whose speech stands where a script's does, its
	// headings with a mark or a time typed far right)
	cols, far, near := speechColumns(ls, base)
	sound, most := modeCol(cols)
	if rows < 8 || most == 0 || far <= near {
		return ls
	}
	return eachParagraph(ls, func(p []textLine) []textLine {
		if !slices.ContainsFunc(p, side) {
			return p
		}
		return pictureThenSound(p, base, sound)
	})
}

// speechColumns are where the text's lines of speech (alone on their
// row, not in capitals) start far in, as an AV script's sound does (cols,
// how many: far), and how many start where a script's speech stands.
func speechColumns(ls []textLine, base int) (cols map[int]int, far, near int) {
	cols = map[int]int{}
	for _, l := range ls {
		if len(l.runs) != 1 || upperText(l.runs[0].text) {
			continue
		}
		switch col := l.runs[0].col; {
		case col >= base+avSound:
			cols[col]++
			far++
		case col >= base+5:
			near++
		}
	}
	return cols, far, near
}

// avSound is how far in from the action's margin an AV script's sound
// column starts at the least.
const avSound = 24

// eachParagraph is ls with each paragraph (its lines between blank lines
// and page breaks) as f has it.
func eachParagraph(ls []textLine, f func(p []textLine) []textLine) []textLine {
	var out []textLine
	for i := 0; i < len(ls); {
		if ls[i].blank {
			out = append(out, ls[i])
			i++
			continue
		}
		j := i + 1
		for j < len(ls) && !ls[j].blank && !ls[j].brk {
			j++
		}
		out = append(out, f(ls[i:j])...)
		i = j
	}
	return out
}

// pictureThenSound are an AV paragraph's lines, its picture's (left of
// the sound's column) first, a blank line, then its sound's, set at
// column sound.
func pictureThenSound(p []textLine, base, sound int) []textLine {
	var picture, audio []textLine
	for k, l := range p {
		var left, right []textRun
		for _, r := range l.runs {
			if r.col >= base+avSound {
				r.end, r.col = sound+r.end-r.col, sound
				right = append(right, r)
			} else {
				left = append(left, r)
			}
		}
		if len(left) > 0 {
			picture = append(picture, textLine{runs: left, brk: k == 0 && l.brk})
		}
		if len(right) > 0 {
			a := right[0]
			for _, r := range right[1:] { // (a second run in the column: its text goes on)
				a.text += " " + r.text
				a.end = r.end
			}
			audio = append(audio, textLine{runs: []textRun{a}})
		}
	}
	if len(picture) == 0 {
		audio[0].brk = p[0].brk
		return audio
	}
	if len(audio) == 0 {
		return picture
	}
	return append(append(picture, textLine{blank: true}), audio...)
}

// runningFoot drops a page's last line where it comes back, its words
// with digits aside, at the end of a third of the pages or more (three
// at least): a typescript's date and page typed under its text
// ("1/2/65  b2"), which a PDF's furniture would be.
func runningFoot(pages [][]line) [][]line {
	key := func(l line) string {
		ws := strings.Fields(l.text())
		for i, w := range ws {
			if strings.ContainsAny(w, "0123456789") {
				ws[i] = "#"
			}
		}
		return strings.Join(ws, " ")
	}
	counts := map[string]int{}
	for _, p := range pages {
		if k := key(p[len(p)-1]); strings.Contains(k, "#") {
			counts[k]++
		}
	}
	var out [][]line
	for _, p := range pages {
		if n := counts[key(p[len(p)-1])]; len(p) >= 2 && n >= 3 && n*3 >= len(pages) {
			p = p[:len(p)-1]
		}
		out = append(out, p)
	}
	return out
}

// proseFirst: the first page is a note before the title page (a
// transcriber's, typed at the margin, no heading in it) and the second
// the title page (well in, a credit line in it): they change places,
// the title page first.
func proseFirst(pages [][]line, margin float64, scene *regexp.Regexp) bool {
	if len(pages) < 3 || len(pages[1]) > 30 || len(pages[0]) < 3 {
		return false
	}
	for _, l := range pages[0] {
		if l.x() > margin+0.2 || scene.MatchString(l.text()) || scriptStart.MatchString(l.text()) {
			return false
		}
	}
	in, credit := 0, false
	for _, l := range pages[1] {
		if l.x() >= margin+0.8 {
			in++
		}
		credit = credit || creditLine.MatchString(l.text())
	}
	if in*5 < len(pages[1])*3 || !credit {
		return false
	}
	pages[0], pages[1] = pages[1], pages[0]
	for p := range 2 {
		for i := range pages[p] {
			pages[p][i].Page = p + 1
		}
	}
	return true
}

// dualRightAt is where dual dialogue's right column is moved to start at
// the least, from the action's margin: past the paper's middle, where
// dual dialogue's reading looks for it.
const dualRightAt = 32

// typedDual reads dual dialogue typed side by side: two names on one
// row, or staggered, one column starting a row or three under the
// other's name; each row's runs are the left's or the right's by where
// they stand against the middle between the names. A staggered column
// is moved up to its name's row beside the other's, and the right
// column moved past the paper's middle when it was typed short of it.
func typedDual(ls []textLine, base int) []textLine {
	return eachParagraph(ls, func(p []textLine) []textLine {
		if rows := dualRows(p, base); rows != nil {
			return rows
		}
		return p
	})
}

// dualName: the run is a name, as one stands over a speech.
func dualName(r textRun) bool {
	return upperText(r.text) && len(strings.Fields(r.text)) <= 4 && nameLike(cueName(r.text)) &&
		!transition.MatchString(r.text)
}

// dualRows are a paragraph's rows as dual dialogue's, nil if they are
// none.
func dualRows(b []textLine, base int) []textLine {
	first := b[0].runs[0]
	if len(b) < 2 || !dualName(first) || first.col < base+5 {
		return nil
	}
	other, at := otherName(b, first)
	if other < 0 {
		return nil
	}
	cols := sides(b, (first.col+other)/2)
	// a staggered column starts at its name's row: the rows above it on
	// its side are empty
	if at > 0 {
		k := 0
		if other > first.col {
			k = 1
		}
		if minCol(cols[k][:at]) >= 0 {
			return nil
		}
		cols[k] = cols[k][at:]
	}
	shift := max(0, base+dualRightAt-minCol(cols[1]))
	var rows []textLine
	for k := range max(len(cols[0]), len(cols[1])) {
		var l textLine
		if k < len(cols[0]) {
			l.runs = append(l.runs, cols[0][k]...)
		}
		if k < len(cols[1]) {
			for _, r := range cols[1][k] {
				r.col, r.end = r.col+shift, r.end+shift
				l.runs = append(l.runs, r)
			}
		}
		if len(l.runs) > 0 {
			rows = append(rows, l)
		}
	}
	rows[0].brk = b[0].brk
	return rows
}

// otherName is the column of dual dialogue's second name, beside the
// first on its row or on a row under it, on the other side (at: that
// row); -1 for none.
func otherName(b []textLine, first textRun) (col, at int) {
	if r := b[0].runs; len(r) == 2 && dualName(r[1]) && r[1].col >= first.col+15 {
		return r[1].col, 0
	}
	if len(b[0].runs) != 1 {
		return -1, 0
	}
	for k := 1; k < min(len(b), 4); k++ {
		for n, r := range b[k].runs {
			if dualName(r) && abs(r.col-first.col) >= 15 && (n > 0 || r.col > first.col) {
				return r.col, k
			}
		}
	}
	return -1, 0
}

// sides are each row's runs left of split and right of it.
func sides(b []textLine, split int) [2][][]textRun {
	var cols [2][][]textRun
	for _, l := range b {
		var left, right []textRun
		for _, r := range l.runs {
			if r.col >= split {
				right = append(right, r)
			} else {
				left = append(left, r)
			}
		}
		cols[0], cols[1] = append(cols[0], left), append(cols[1], right)
	}
	return cols
}

// minCol is the leftmost column the rows' runs start at, -1 for none.
func minCol(rows [][]textRun) int {
	lo := -1
	for _, rs := range rows {
		for _, r := range rs {
			if lo < 0 || r.col < lo {
				lo = r.col
			}
		}
	}
	return lo
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

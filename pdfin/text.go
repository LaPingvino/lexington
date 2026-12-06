package pdfin

import (
	"bytes"
	"errors"
	"math"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/encoding/charmap"
	xunicode "golang.org/x/text/encoding/unicode"

	"github.com/LaPingvino/lexington/lex"
)

// A screenplay set out as text (a typescript's .txt, a web archive's
// <pre>) is read as a PDF is: its lines are placed where Courier 12
// prints them, each character a tenth of an inch wide and each line a
// sixth of an inch below the one before, and the same reading tells the
// elements apart by their indents. Its page breaks are its form feeds,
// its rules of dashes between pages and its page numbers.

const (
	charWidth  = 0.1     // Courier 12's, in inches
	textStep   = 1.0 / 6 // a line's height, in inches
	textMargin = 1.5     // where the action's margin is printed
	textTop    = 1.0     // where a page's first line stands
	// a run ends at this many spaces: a scene number beside its heading,
	// a column of dual dialogue, a revision's mark in the margin (two
	// spaces after a full stop are text)
	runGap = 4
)

// cell is a character of a text's line, with the style a web page gives
// it (centre: in a <center>).
type cell struct {
	r                               rune
	bold, italic, underline, centre bool
}

// textRow is a line of the text, its tabs not yet expanded; brk: a page
// break (a form feed) before it.
type textRow struct {
	cells []cell
	brk   bool
}

// plainRows are a text's lines, unstyled: a form feed breaks the page.
func plainRows(s string) []textRow {
	var rows []textRow
	brk := false
	for _, ln := range strings.Split(s, "\n") {
		for {
			before, after, ff := strings.Cut(ln, "\f")
			if strings.TrimSpace(before) != "" || !ff {
				rows = append(rows, textRow{cells: cellsOf(before), brk: brk})
				brk = false
			}
			if !ff {
				break
			}
			brk, ln = true, after
		}
	}
	return rows
}

func cellsOf(s string) []cell {
	cs := make([]cell, 0, len(s))
	for _, r := range s {
		cs = append(cs, cell{r: r})
	}
	return cs
}

// DecodeText is a text file's bytes as a string: UTF-16 by its byte
// order mark (or its zero bytes), UTF-8, else Windows-1252 (an old
// typescript's, a web archive's Latin-1); carriage returns go.
func DecodeText(data []byte) string {
	var s string
	switch {
	case bytes.HasPrefix(data, []byte{0xFF, 0xFE}), bytes.HasPrefix(data, []byte{0xFE, 0xFF}):
		s = decode16(data, xunicode.UseBOM)
	case len(data) >= 4 && data[0] != 0 && data[1] == 0 && data[3] == 0:
		s = decode16(data, xunicode.IgnoreBOM)
	case len(data) >= 4 && data[0] == 0 && data[2] == 0 && data[1] != 0:
		s = decode16BE(data)
	case utf8.Valid(data):
		s = string(bytes.TrimPrefix(data, []byte("\ufeff")))
	default:
		b, err := charmap.Windows1252.NewDecoder().Bytes(data)
		if err != nil {
			b = bytes.ToValidUTF8(data, []byte("\uFFFD"))
		}
		s = string(b)
	}
	s = strings.ReplaceAll(s, "\r\n", "\n")
	return strings.ReplaceAll(s, "\r", "\n")
}

func decode16(data []byte, bom xunicode.BOMPolicy) string {
	b, err := xunicode.UTF16(xunicode.LittleEndian, bom).NewDecoder().Bytes(data)
	if err != nil {
		return string(bytes.ToValidUTF8(data, nil))
	}
	return strings.TrimPrefix(string(b), "\ufeff")
}

func decode16BE(data []byte) string {
	b, err := xunicode.UTF16(xunicode.BigEndian, xunicode.IgnoreBOM).NewDecoder().Bytes(data)
	if err != nil {
		return string(bytes.ToValidUTF8(data, nil))
	}
	return strings.TrimPrefix(string(b), "\ufeff")
}

// expanded is a row's cells with its tabs expanded to stops every tab
// columns.
func expanded(cs []cell, tab int) []cell {
	if !slices.ContainsFunc(cs, func(c cell) bool { return c.r == '\t' || c.r == '\u00a0' }) {
		return cs
	}
	out := make([]cell, 0, len(cs)+8)
	for _, c := range cs {
		switch c.r {
		case '\t':
			for n := tab - len(out)%tab; n > 0; n-- {
				out = append(out, cell{r: ' '})
			}
		case '\u00a0':
			c.r = ' '
			out = append(out, c)
		default:
			out = append(out, c)
		}
	}
	return out
}

// indentOf is how many columns the row's text starts in, its tabs at
// stops every tab columns; -1 for a blank row.
func indentOf(cs []cell, tab int) int {
	col := 0
	for _, c := range cs {
		switch {
		case c.r == '\t':
			col += tab - col%tab
		case c.r == ' ' || c.r == '\u00a0':
			col++
		case unicode.IsSpace(c.r):
		default:
			return col
		}
	}
	return -1
}

// tabWidth is how wide the text's tabs are: where lines indented with
// tabs and spaces both line up with lines indented with only one of
// them (a speech's lines typed "\t\t\t\t\t" and "\t\t\t\t    "), 4 if
// they do so better at stops of 4 than of 8; else 8, as a browser and a
// terminal show them.
func tabWidth(rows []textRow) int {
	best, bestHits := 8, 0
	for _, tab := range []int{8, 4} {
		pure := map[int]int{}
		var mixed []int
		for _, r := range rows {
			col := indentOf(r.cells, tab)
			if col < 0 {
				continue
			}
			tabs, spaces := false, false
		indent:
			for _, c := range r.cells {
				switch c.r {
				case '\t':
					tabs = true
				case ' ', '\u00a0':
					spaces = true
				default:
					break indent
				}
			}
			if tabs && spaces {
				mixed = append(mixed, col)
			} else {
				pure[col]++
			}
		}
		hits := 0
		for _, col := range mixed {
			if pure[col] >= 5 {
				hits++
			}
		}
		if hits > bestHits+bestHits/2 && hits >= 5 {
			best, bestHits = tab, hits
		} else if tab == 8 {
			bestHits = hits
		}
	}
	return best
}

var (
	// a rule between pages: a typescript's line of dashes or equals signs
	pageRule = regexp.MustCompile(`^[-=_]{20,}$|^(- ?){10,}$`)
	// a page's number alone on its line: 12, 12., 12A.
	textPageNumber = regexp.MustCompile(`^\(?(\d{1,3})[A-Z]?\.?\)?$`)
	textMore       = regexp.MustCompile(`^\(\s*MORE\s*\)$|^\(CONTINUED\)$|^CONTINUED\)?$`)
	textContinued  = regexp.MustCompile(`^CONTINUED:`)
	scriptStart    = regexp.MustCompile(`^FADE IN\b|^OPEN ON\b|^FADE UP\b`)
)

// textLine is a row of the text with its text placed: its runs in
// columns (from the text's left edge), whether it is blank.
type textLine struct {
	runs  []textRun
	blank bool
	brk   bool
	// centred: a web page centres it (<center>)
	centred bool
	// number: the scene's number of a heading typed without it beside
	// it (typescript)
	number string
}

type textRun struct {
	col, end int // the columns it starts and ends at
	text     string
	bold     bool
	// closed: its text closed up where it is typed letter by letter ("T H
	// E   E N D"), as a title page's title is read
	closed string
}

// runsOf are the row's runs: its text between gaps of runGap spaces or
// more, each in its columns. A run's characters all bold (a web page's
// <b> around a name or a heading) make it bold; bold, italics and
// underlining of part of it are Fountain's emphasis in its text, as
// underlining of all of it unless it is in capitals (a heading's).
//
// running: the line's underlining runs on from the line before or into
// the next, which are not underlined all through: a sentence's
// emphasis wrapped, not a heading, however it is in capitals.
func runsOf(cs []cell, running bool) []textRun {
	var out []textRun
	i := 0
	for i < len(cs) {
		for i < len(cs) && unicode.IsSpace(cs[i].r) {
			i++
		}
		if i == len(cs) {
			break
		}
		j, spaces := i, 0
		end := i
		for j < len(cs) {
			if unicode.IsSpace(cs[j].r) {
				spaces++
				if spaces >= runGap {
					break
				}
			} else {
				spaces, end = 0, j+1
			}
			j++
		}
		out = append(out, styledRun(cs[i:end], i, running))
		i = end
	}
	return out
}

// styledRun is the run of cs, which starts at column col (running: in
// a sentence's underlining, runsOf).
func styledRun(cs []cell, col int, running bool) textRun {
	r := textRun{col: col, end: col + len(cs)}
	plain := make([]rune, 0, len(cs))
	for _, c := range cs {
		plain = append(plain, c.r)
	}
	text := string(plain)
	caps := text == strings.ToUpper(text) && hasLetter(text) && !running
	allBold := allCells(cs, func(c cell) bool { return c.bold })
	allUnder := allCells(cs, func(c cell) bool { return c.underline })
	r.bold = allBold || allUnder && caps
	// the styles left to write as emphasis: not a bold the run takes
	// all through, nor a heading's underlining
	r.text = strings.Join(strings.Fields(emphasis(cs, !allBold, !allUnder || !caps)), " ")
	if letterSpaced.MatchString(text) && singleSpaced.MatchString(text) && letters(text) >= 4 &&
		r.text == strings.Join(strings.Fields(text), " ") {
		// a title typed letter by letter: "T H E   E N D"
		words := wordGap.Split(strings.TrimSpace(text), -1)
		for i, w := range words {
			words[i] = strings.ReplaceAll(w, " ", "")
		}
		r.closed = strings.Join(words, " ")
	}
	return r
}

// letterSpaced is a run typed letter by letter, a space between its
// letters and more between its words (singleSpaced: two letters a space
// apart in it at least).
var (
	letterSpaced = regexp.MustCompile(`^\pL( \pL)*( {2,}\pL( \pL)*)*$`)
	singleSpaced = regexp.MustCompile(`\pL \pL`)
	wordGap      = regexp.MustCompile(`\s{2,}`)
)

// allCells: f holds for every letter (not space) of cs, of which there
// are some.
func allCells(cs []cell, f func(c cell) bool) bool {
	some := false
	for _, c := range cs {
		if !unicode.IsSpace(c.r) {
			if !f(c) {
				return false
			}
			some = true
		}
	}
	return some
}

// emStyle is a stretch of text's emphasis.
type emStyle struct{ b, i, u bool }

func (s emStyle) open() string {
	return map[bool]string{true: "**"}[s.b] + map[bool]string{true: "*"}[s.i] + map[bool]string{true: "_"}[s.u]
}

func (s emStyle) shut() string {
	return map[bool]string{true: "_"}[s.u] + map[bool]string{true: "*"}[s.i] + map[bool]string{true: "**"}[s.b]
}

// emphasis is cs's text with its styles as Fountain's emphasis (bold
// and underlining only where bold and under say): a space between two
// words in one style stays in it.
func emphasis(cs []cell, bold, under bool) string {
	var b strings.Builder
	var cur emStyle
	styleOf := func(c cell) emStyle { return emStyle{c.bold && bold, c.italic, c.underline && under} }
	for k, c := range cs {
		want := styleOf(c)
		if unicode.IsSpace(c.r) && k+1 < len(cs) && want != styleOf(cs[k+1]) {
			want = emStyle{}
		}
		if want != cur {
			b.WriteString(cur.shut() + want.open())
			cur = want
		}
		b.WriteRune(c.r)
	}
	b.WriteString(cur.shut())
	return b.String()
}

// layoutRows are the text's rows placed: tabs expanded, runs found.
func layoutRows(rows []textRow, tab int) []textLine {
	out := make([]textLine, 0, len(rows))
	for i, r := range rows {
		cs := expanded(r.cells, tab)
		runs := runsOf(cs, underlineRuns(rows, i))
		out = append(out, textLine{runs: runs, blank: len(runs) == 0, brk: r.brk,
			centred: allCells(cs, func(c cell) bool { return c.centre })})
	}
	return out
}

// underlineRuns: the i-th row's underlining runs on from the row right
// above it or into the row right under it, which is not underlined all
// through ("The oven pings... <u>THEN THE</u>" / "<u>KITCHEN GOES
// DARK</u>" / "<u>AT ONCE</u>. Silence.").
func underlineRuns(rows []textRow, i int) bool {
	under := func(c cell) bool { return c.underline }
	edge := func(cs []cell, last bool) bool {
		cs = trimCells(cs)
		if len(cs) == 0 {
			return false
		}
		if last {
			return cs[len(cs)-1].underline
		}
		return cs[0].underline
	}
	if !allCells(rows[i].cells, under) {
		return false
	}
	return i > 0 && !rows[i].brk && edge(rows[i-1].cells, true) && !allCells(rows[i-1].cells, under) ||
		i+1 < len(rows) && !rows[i+1].brk && edge(rows[i+1].cells, false) && !allCells(rows[i+1].cells, under)
}

func (t textLine) text() string {
	parts := make([]string, len(t.runs))
	for i, r := range t.runs {
		parts[i] = r.text
	}
	return strings.Join(parts, " ")
}

// pageBreaks marks where the text's pages break: at a rule of dashes
// (gone), before a page's number alone on its line, after (MORE) and a
// foot's (CONTINUED), before a top's CONTINUED:. Each break is kept
// once, before the blank lines that end its page.
func pageBreaks(ls []textLine, base int) []textLine {
	numbered := pageNumberLines(ls, base)
	var out []textLine
	since := 0 // lines with text since the last break
	brk := func() {
		if since == 0 {
			return
		}
		k := len(out)
		for k > 0 && out[k-1].blank {
			k--
		}
		if k < len(out) {
			out[k].brk = true
		} else {
			out = append(out, textLine{blank: true, brk: true})
		}
		since = 0
	}
	pending := false // (MORE) has ended the page
	for i, l := range ls {
		one := ""
		if len(l.runs) == 1 {
			one = strings.ToUpper(l.runs[0].text)
		}
		switch {
		case pageRule.MatchString(one):
			brk()
			continue
		case l.brk, numbered[i], textContinued.MatchString(one) && since > 3, pending && !l.blank:
			brk()
			pending = false
		}
		l.brk = false
		out = append(out, l)
		if !l.blank {
			since++
		}
		// (not a page's top's CONTINUED, under its rule)
		pending = pending || textMore.MatchString(one) && since > 3
	}
	return out
}

// pageNumberLines are the lines of the text's page numbers: a number
// alone, well in from the margin, a blank line beside it, the numbers
// going up from page to page (three of them at least).
func pageNumberLines(ls []textLine, base int) map[int]bool {
	nums := map[int]bool{}
	last := 0
	for i, l := range ls {
		if len(l.runs) != 1 || l.runs[0].col < base+20 || !besideBlank(ls, i) {
			continue
		}
		m := textPageNumber.FindStringSubmatch(l.runs[0].text)
		if m == nil {
			continue
		}
		if n, err := strconv.Atoi(m[1]); err == nil && (n > last && n <= last+5 || last == 0 && n <= 3) {
			nums[i], last = true, n
		}
	}
	if len(nums) < 3 {
		return nil
	}
	return nums
}

// besideBlank: a blank line (or a page's edge) is before or after the
// line.
func besideBlank(ls []textLine, i int) bool {
	return i == 0 || ls[i-1].blank || ls[i-1].brk || i+1 == len(ls) || ls[i+1].blank
}

// actionColumn is the column the text's action starts at: where most of
// its long lines start (without long lines, the leftmost a few start at).
func actionColumn(ls []textLine) int {
	count := map[int]int{}
	all := map[int]int{}
	for _, l := range ls {
		if l.blank {
			continue
		}
		r := l.runs[0]
		all[r.col]++
		if len([]rune(r.text)) >= 40 {
			count[r.col]++
		}
	}
	if len(count) == 0 {
		// no long lines: the leftmost column a few lines start at
		total := 0
		for _, c := range all {
			total += c
		}
		best := -1
		for col, c := range all {
			if c >= max(2, total/20) && (best < 0 || col < best) {
				best = col
			}
		}
		return max(best, 0)
	}
	best, n := 0, -1
	for col, c := range count {
		if c > n || c == n && col < best {
			best, n = col, c
		}
	}
	return best
}

// textPages are the text's lines as pdfin's lines, page by page, and the
// paper's width: the action's margin 1.5" in, the paper wide enough for
// the longest lines. A first page that runs on into the script (no
// break after the title) breaks before its first heading or FADE IN.
func textPages(ls []textLine, scene *regexp.Regexp) ([][]line, float64) {
	base := actionColumn(ls)
	ls = typescript(pageBreaks(ls, base), base)
	left, width := textGeometry(ls, base)
	x := func(col int) float64 { return left + float64(col-base)*charWidth }
	var pages [][]line
	var page []line
	row := 0
	flush := func() {
		if len(page) > 0 {
			h := math.Max(11, page[len(page)-1].Y+1.0)
			for k := range page {
				page[k].pageH = h
			}
			pages = append(pages, page)
		}
		page, row = nil, 0
	}
	split, each := titleEnd(ls, base, scene)
	var centred []bool    // the first page's lines a web page centres
	var closed [][]string // the first page's runs' texts closed up
	for i, l := range ls {
		if l.brk || i == split {
			flush()
		}
		if !l.blank {
			page = append(page, typedLine(l, len(pages)+1, row, x))
			if len(pages) == 0 {
				centred = append(centred, l.centred || each)
				cs := make([]string, len(l.runs))
				for k, r := range l.runs {
					cs[k] = r.closed
				}
				closed = append(closed, cs)
			}
		}
		if !l.blank || len(page) > 0 {
			row++
		}
	}
	flush()
	closeTitle(pages, closed)
	if proseFirst(pages, x(base), scene) {
		centred = make([]bool, len(pages[0]))
	}
	pages = runningFoot(pages)
	centreTitle(pages, x(base), width, centred)
	return pages, width
}

// textGeometry is where the action's column prints (left, in inches)
// and how wide a page must be for the text's lines as typed: Letter's
// 8.5", or wider for the lines that reach past it (all but the 2%
// furthest).
func textGeometry(ls []textLine, base int) (left, width float64) {
	minCol, ends := base, []int{}
	for _, l := range ls {
		if !l.blank {
			minCol = min(minCol, l.runs[0].col)
			ends = append(ends, l.runs[len(l.runs)-1].end)
		}
	}
	left = math.Max(textMargin, float64(base-minCol)*charWidth+0.5)
	sort.Ints(ends)
	width = 8.5
	if len(ends) > 0 {
		reach := ends[len(ends)*98/100]
		width = math.Max(width, left+float64(reach-base)*charWidth+1.0)
	}
	return left, width
}

// typedLine is a text line placed on page p at row as Courier 12 prints
// it, its scene number (if any) a last run.
func typedLine(l textLine, p, row int, x func(int) float64) line {
	ln := line{Page: p, Y: textTop + float64(row)*textStep, typed: true}
	for _, r := range l.runs {
		ln.Runs = append(ln.Runs, run{X: x(r.col), End: x(r.end), Text: r.text, Bold: r.bold, Size: 12})
	}
	if l.number != "" {
		end := ln.Runs[len(ln.Runs)-1].End
		ln.Runs = append(ln.Runs, run{X: end, End: end, Text: "#" + l.number + "#", Size: 12})
		ln.numbered = true
	}
	return ln
}

// closeTitle closes up a title page's letter-spaced title: the first
// page's runs take their closed-up texts where there is a title page
// (a short first page before the script).
func closeTitle(pages [][]line, closed [][]string) {
	if len(pages) < 2 || len(pages[0]) > 30 {
		return
	}
	for i, cs := range closed {
		for k, c := range cs {
			if c != "" && k < len(pages[0][i].Runs) {
				pages[0][i].Runs[k].Text = c
			}
		}
	}
}

// titleEnd is where a title page ends that no break ends (-1 for
// none): at the script's first heading or FADE IN after lines not at
// the action's margin, or at its first line at the margin after two or
// more well in (not a title page's last details: a break after them,
// or a draft's date with the script's first heading under it). A title typed at the action's
// margin ends after its authors (marginTitle); margin says it was.
func titleEnd(ls []textLine, base int, scene *regexp.Regexp) (end int, margin bool) {
	if end := marginTitle(ls, base, scene); end >= 0 {
		return end, true
	}
	return centredTitleEnd(ls, base, scene), false
}

// centredTitleEnd is where a title page typed well in ends (titleEnd).
func centredTitleEnd(ls []textLine, base int, scene *regexp.Regexp) int {
	in, atMargin := 0, 0 // the lines so far well in, at the margin
	for i, l := range ls {
		if l.brk && in+atMargin > 0 {
			return -1
		}
		if l.blank {
			continue
		}
		col := l.runs[0].col
		switch {
		case nameOverSpeech(ls, i, base):
			return -1 // a name over its speech: the script, no title
		case in+atMargin == 0:
		case scriptLine(l, scene):
			if in == 0 {
				return -1 // the script, from its first line
			}
			return i
		case col <= base+2 && atMargin == 0 && in >= 2 && detailsEnd(ls, i, scene):
			return i
		}
		if col <= base+2 {
			atMargin++
		} else if col >= base+8 {
			in++
		}
	}
	return -1
}

// marginTitle is where a title page typed at the action's margin ends
// (-1 for none), as a typist sets one who does not centre it: from the
// text's first line, at the margin, a few short lines (the title), a
// credit line ("by", "Written by"), then the authors' short lines (one
// blank line between them at most), and a draft's date after them; the
// script starts after them.
func marginTitle(ls []textLine, base int, scene *regexp.Regexp) int {
	sc := lineScanner{ls: ls, short: func(l textLine) bool {
		return len(l.runs) == 1 && utf8.RuneCountInString(l.runs[0].text) <= 50 && !scriptLine(l, scene)
	}}
	first, _ := sc.next()
	if first < 0 || ls[first].runs[0].col > base+2 || !sc.short(ls[first]) || creditLine.MatchString(ls[first].text()) {
		return -1
	}
	// the title's lines, up to the credit
	for n := 1; ; n++ {
		k, blanks := sc.next()
		if k < 0 || n > 4 || blanks >= len(ls) || !sc.short(ls[k]) {
			return -1
		}
		if creditLine.MatchString(ls[k].text()) {
			return sc.authorsEnd()
		}
	}
}

// lineScanner goes through a text's lines with text, from its first.
type lineScanner struct {
	ls    []textLine
	i     int
	short func(l textLine) bool // a title page's line
}

// next is the next line with text, and the blank lines before it (a
// page break as many as a gap); -1 at the end.
func (sc *lineScanner) next() (k, blanks int) {
	for ; sc.i < len(sc.ls); sc.i++ {
		if sc.ls[sc.i].brk && sc.i > 0 {
			blanks = len(sc.ls)
		}
		if !sc.ls[sc.i].blank {
			sc.i++
			return sc.i - 1, blanks
		}
		blanks++
	}
	return -1, 0
}

// authorsEnd is where the authors' lines after a credit line end, and a
// draft's date after them (two blank lines or more before it): the
// line after them, -1 if they are none (or more than four).
func (sc *lineScanner) authorsEnd() int {
	authors, dated := 0, false
	for {
		k, blanks := sc.next()
		if k < 0 {
			return -1
		}
		gap := authors > 0 && blanks >= 2
		l := sc.ls[k]
		switch {
		case gap && blanks < len(sc.ls) && dateLike.MatchString(l.text()) && sc.short(l):
			dated = true
		case dated || gap || !sc.short(l):
			if authors == 0 {
				return -1
			}
			return k
		case authors >= 4:
			return -1
		default:
			authors++
		}
	}
}

// detailsEnd: the i-th line, at the margin under a title page's lines
// well in, ends the title page: no break comes soon after it, and it is
// not a draft's date with the script under it.
func detailsEnd(ls []textLine, i int, scene *regexp.Regexp) bool {
	if breakAhead(ls[i:]) {
		return false
	}
	return !dateLike.MatchString(ls[i].text()) || !scriptAhead(ls[i+1:], scene)
}

// scriptAhead: one of the next three lines with text is a heading or
// FADE IN (the script starts under a title page's last details).
func scriptAhead(ls []textLine, scene *regexp.Regexp) bool {
	n := 0
	for _, l := range ls {
		if l.brk {
			return false
		}
		if l.blank {
			continue
		}
		if scriptLine(l, scene) {
			return true
		}
		if n++; n == 3 {
			return false
		}
	}
	return false
}

// nameOverSpeech: the i-th line is a name over its speech: short, in
// capitals, well in, the line right under it not in capitals, less far
// in but past the action's margin.
func nameOverSpeech(ls []textLine, i, base int) bool {
	l := ls[i]
	if i+1 >= len(ls) || ls[i+1].blank || ls[i+1].brk || len(l.runs) != 1 {
		return false
	}
	t, n := l.runs[0].text, ls[i+1].runs[0]
	return t == strings.ToUpper(t) && hasLetter(t) && len(strings.Fields(t)) <= 4 && l.runs[0].col >= base+12 &&
		n.col < l.runs[0].col && n.col >= base+5 && n.text != strings.ToUpper(n.text)
}

// scriptLine: a scene heading (numbered or not) or FADE IN.
func scriptLine(l textLine, scene *regexp.Regexp) bool {
	t := strings.TrimSpace(l.text())
	if f := strings.Fields(t); len(f) > 1 && marginNumber.MatchString(f[0]) {
		t = strings.Join(f[1:], " ")
	}
	return scene.MatchString(t) || scriptStart.MatchString(strings.ToUpper(t))
}

// breakAhead: a page break comes within four lines, after a title
// page's details at the margin (a draft's date, an agent's address).
func breakAhead(ls []textLine) bool {
	n := 0
	for i, l := range ls {
		if i > 0 && l.brk {
			return true
		}
		if !l.blank {
			if n++; n > 4 {
				return false
			}
		}
	}
	return true
}

// centreTitle centres a title page as it is printed: a typist centres a
// title on the screen (80 columns, or tabs in), not over the action's
// margin. A first page before the script's (30 lines at most), most of
// its lines well in from the action's margin, has them moved so that
// they stand around the paper's middle, as they did around the text's;
// and it is one sheet high. Its lines centred (a web page's <center>,
// a title typed at the margin: centred[i]) are each centred on the
// paper.
func centreTitle(pages [][]line, margin, width float64, centred []bool) {
	if len(pages) < 2 || len(pages[0]) > 30 {
		return
	}
	var mids []float64
	for i, l := range pages[0] {
		if l.x() >= margin+0.8 && !centred[i] {
			mids = append(mids, (l.x()+l.end())/2)
		}
	}
	each := slices.Index(centred, true) >= 0
	if !each && len(mids)*5 < len(pages[0])*3 {
		return
	}
	by := 0.0
	if len(mids) > 0 {
		sort.Float64s(mids)
		by = width/2 - mids[len(mids)/2]
	}
	// and on one sheet: a typescript's blank lines can run it longer
	last := pages[0][len(pages[0])-1].Y
	for i := range pages[0] {
		l := &pages[0][i]
		if last > 10 {
			l.Y = textTop + (l.Y-textTop)*(10-textTop)/(last-textTop)
			l.pageH = 11
		}
		d := by
		if centred[i] {
			d = width/2 - (l.x()+l.end())/2
		}
		for k := range l.Runs {
			l.Runs[k].X += d
			l.Runs[k].End += d
		}
	}
}

// ReadText reads a screenplay set out as text (a typescript saved as
// .txt): its elements told apart by their indents, as in a PDF.
func ReadText(data []byte, opts Options) (lex.Screenplay, []lex.RevisionSet, error) {
	return readRows(plainRows(DecodeText(data)), opts)
}

func readRows(rows []textRow, opts Options) (lex.Screenplay, []lex.RevisionSet, error) {
	ls := layoutRows(rows, tabWidth(rows))
	pages, width := textPages(ls, scenePattern(opts.Scenes))
	if len(pages) == 0 {
		return nil, nil, errNoText
	}
	return classifyWith(opts, document{pages: pages, width: width})
}

var errNoText = errors.New("the file has no text")

// LaidOut tells whether a text is a screenplay set out as on paper (its
// names well in, over speeches less far in), not Fountain: a dozen
// short lines in capitals at least, a fiftieth of its lines, set in a
// column 12 or more past the action's; and nothing only Fountain has (a
// title page's keys, sections, synopses, notes, a boneyard), for
// Fountain may indent its speeches too.
func LaidOut(data []byte) bool {
	text := DecodeText(data)
	if fountainMarks.MatchString(text) {
		return false
	}
	return laidOutRows(plainRows(text))
}

// laidOutRows: the rows are a screenplay set out as on paper (LaidOut).
func laidOutRows(rows []textRow) bool {
	if len(rows) == 0 {
		return false
	}
	ls := layoutRows(rows, tabWidth(rows))
	base := actionColumn(ls)
	names, lines := 0, 0
	for _, l := range ls {
		if l.blank {
			continue
		}
		lines++
		t := l.runs[0].text
		if len(l.runs) == 1 && l.runs[0].col >= base+12 && t == strings.ToUpper(t) && hasLetter(t) &&
			len(strings.Fields(t)) <= 4 && !strings.HasSuffix(t, ":") {
			names++
		}
	}
	return names >= 12 && names*50 >= lines
}

// fountainMarks are what only Fountain has: its title page's first key
// on the first line, a section or synopsis at the margin, a note, a
// boneyard.
var fountainMarks = regexp.MustCompile(`\A\s*(?i:title|credit|author|authors|source|draft date|contact):|` +
	`(?m)^(#{1,6} |= )|\[\[|^/\*`)

package pdf

import (
	"sort"
	"strings"

	"github.com/LaPingvino/inquire/canvas"
	"github.com/LaPingvino/lexington/lex"
	"github.com/LaPingvino/lexington/rules"
)

// A row with rows Continued on its line (rules.Format.Join: a
// parenthetical after the name, the speech after NAME:, a transition at
// the right of the action, a heading's time) is laid out as pieces, each
// on a line of the row: the row's own text wrapped at its margins, then
// each continued row from where the line before it ends (after its
// Separator, at its own Left, or at the right), its next lines at its
// own margins. A row centred or at the right with rows after it is one
// text, centred or at the right as a whole (PIERRE (baissant les yeux)).

// joinPiece is a line's part of a joined row: on which of its lines, from
// where, in what format and font; of which of the row's elements (part:
// 0 the row's own, k its k-th joined row), and whether it is the
// separator before one.
type joinPiece struct {
	line  int
	x     float64
	f     rules.Format
	font  string
	spans []lex.Span
	part  int
	sep   bool
}

// flat reports whether a joined row is printed as one text in a box.
func (t *Tree) flat(row lex.Line, box joinBox) bool {
	f, text, _, _ := box.place(row.Type, row.Contents, true)
	if a := strings.ToUpper(f.Align); a == "C" || a == "R" {
		return true
	}
	// text that is shaped or runs right to left (bidiPrint), the row's
	// or one on its line: printed whole, as linePrint prints it
	for _, c := range append(lex.Screenplay{{Contents: text}}, row.Joined()...) {
		if t.lineRTL(c.Contents) || canvas.NeedsBidi(c.Contents, t.lineRTL(c.Contents)) {
			return true
		}
	}
	return false
}

// joinBox is where a joined row's elements print: each element's format
// (main: the row's own; else a joined row's) with its text as printed,
// and its left and right edges on the page. Key tells boxes apart in
// the heights counted.
type joinBox struct {
	key   string
	place func(typ, text string, main bool) (f rules.Format, printed string, left, right float64)
}

// pageBox is the page's: each element at its format's margins.
func (t *Tree) pageBox() joinBox {
	pageWidth, _ := t.PDF.GetPageSize()
	return joinBox{place: func(typ, text string, main bool) (rules.Format, string, float64, float64) {
		if main {
			f, printed := t.format(typ, text)
			return f, printed, f.Left, pageWidth - f.Right
		}
		f := t.Rules.JoinFormat(typ) // (a heading's time "time")
		return f, strings.TrimSpace(f.Prefix + text + f.Postfix), f.Left, pageWidth - f.Right
	}}
}

// columnBox is a column of dual dialogue's, from start, width wide: each
// element at its dual format's indent in the column (dualFormat), a
// joined one as its dual format joins (rules.Set.ColumnJoinFormat).
func (t *Tree) columnBox(start, width float64) joinBox {
	return joinBox{key: "col", place: func(typ, text string, main bool) (rules.Format, string, float64, float64) {
		f := t.Rules.Get(dualKey(typ))
		if !main {
			f = t.Rules.ColumnJoinFormat(typ)
		} else if f.Prefix == "" && f.Postfix == "" { // NAME: as outside the columns
			base := t.Rules.Get(typ)
			f.Prefix, f.Postfix = base.Prefix, base.Postfix
		}
		indent := f.Left - 1.0*t.sc()
		return f, strings.TrimSpace(f.Prefix + text + f.Postfix), start + indent, start + width
	}}
}

// joinedPieces lays a joined row out in a box (see above): its pieces
// and how many lines it takes.
func (t *Tree) joinedPieces(row lex.Line, box joinBox) ([]joinPiece, int) {
	var out []joinPiece
	f, text, left, right := box.place(row.Type, row.Contents, true)
	font, spans := t.Fonts.spans(f.Font, strings.TrimRight(text, "\r\n"))
	lines := t.wrapLines(f, font, spans, right-left)
	line, end := 0, left
	for k, l := range lines {
		out = append(out, joinPiece{line: k, x: left, f: f, font: font, spans: l})
		line, end = k, left+t.spansWidth(f, font, l)
	}
	if len(lines) == 0 {
		out = append(out, joinPiece{x: left, f: f, font: font})
	}
	for n, c := range row.Joined() {
		part := n + 1
		cf, ctext, cleft, right := box.place(c.Type, c.Contents, false)
		cfont, cspans := t.Fonts.spans(cf.Font, ctext)
		space := t.spansWidth(cf, cfont, []lex.Span{{Text: " "}})
		width := t.spansWidth(cf, cfont, cspans)
		switch cf.Join {
		case rules.JoinRight:
			// its text ends where a right-aligned line's does, a cell's
			// margin short of the right margin (a piece prints a cell's
			// margin in from its x, as every line does)
			inset := 2 * t.PDF.GetCellMargin()
			if end+space+width+inset > right+1e-6 { // a line of its own, at the right
				line++
			}
			for k, l := range t.wrapLines(cf, cfont, cspans, right-cleft) {
				if k > 0 {
					line++
				}
				w := t.spansWidth(cf, cfont, l)
				out = append(out, joinPiece{line: line, x: right - inset - w, f: cf, font: cfont, spans: l, part: part})
			}
			end = right
			continue
		case rules.JoinIndent:
			if end+space <= cleft+1e-6 {
				end = cleft
				break
			}
			fallthrough
		default:
			sep := cf.Separator
			if sep == "" {
				sep = " "
			}
			sepSpans := []lex.Span{{Text: sep}}
			sepWidth := t.spansWidth(cf, cfont, sepSpans)
			if strings.TrimSpace(sep) != "" {
				out = append(out, joinPiece{line: line, x: end, f: cf, font: cfont, spans: sepSpans, part: part, sep: true})
			}
			end += sepWidth
		}
		text := joinPiece{line: line, x: end, f: cf, font: cfont, spans: cspans, part: part}
		var flowed []joinPiece
		flowed, line, end = t.flow(text, cleft, right, space)
		out = append(out, flowed...)
	}
	return out, line + 1
}

// flow lays the text p.spans out from p.x on p.line, within right, its
// next lines at left (a joined row's own margin): its pieces, and the
// line and x it ends at. When not even its first word fits after p.x (a
// space being space wide), it starts on a line of its own at left.
func (t *Tree) flow(p joinPiece, left, right, space float64) ([]joinPiece, int, float64) {
	text := p.spans
	first := t.wrapLines(p.f, p.font, text, right-p.x)
	if len(first) == 0 {
		return nil, p.line, p.x
	}
	// (a word that does not fit is broken within by the wrap: its
	// first line then ends within a word)
	full, n := spansText(text), len(spansText(first[0]))
	whole := n >= len(full) || full[n] == ' ' || full[n] == '\n'
	if p.x > left && (right-p.x < space || strings.TrimSpace(spansText(first[0])) == "" || !whole) {
		p.line++
		p.x = left
		first = t.wrapLines(p.f, p.font, text, right-p.x)
	}
	p.spans = first[0]
	out := []joinPiece{p}
	end := p.x + t.spansWidth(p.f, p.font, first[0])
	for _, l := range t.wrapLines(p.f, p.font, restAfter(text, len(spansText(first[0]))), right-left) {
		p.line++
		p.x, p.spans = left, l
		out = append(out, p)
		end = left + t.spansWidth(p.f, p.font, l)
	}
	return out, p.line, end
}

// joinPart is an element of a joined row (0 the row's own, then its
// joined rows) and the lines of the row it prints on.
type joinPart struct {
	typ         string
	text        string
	first, last int
}

// joinedParts are a row's elements (its own, then those joined on its
// line) and their lines on the page: printed piece by piece, the lines
// of its pieces; printed as one text (flat), the lines its part of the
// text wraps to (flatParts).
func (t *Tree) joinedParts(row lex.Line) []joinPart {
	parts := []joinPart{{typ: row.Type, text: row.Contents, first: -1, last: -1}}
	if row.Continued == "" {
		parts[0].first, parts[0].last = 0, t.rowHeight(row)-1
		return parts
	}
	if t.flat(row, t.pageBox()) {
		return t.flatParts(row, t.pageBox())
	}
	for _, c := range row.Joined() {
		parts = append(parts, joinPart{typ: c.Type, text: c.Contents, first: -1, last: -1})
	}
	pieces, _ := t.joinedPieces(row, t.pageBox())
	for _, p := range pieces {
		if p.sep {
			continue
		}
		pt := &parts[p.part]
		if pt.first < 0 {
			pt.first = p.line
		}
		pt.last = max(pt.last, p.line)
	}
	out := parts[:0]
	for _, p := range parts {
		if p.first >= 0 {
			out = append(out, p)
		}
	}
	return out
}

// flatParts are the elements of a row printed as one text (flatIn) and
// the lines each prints on, as the text wraps: NAME: speech centred, its
// name on the first line, its speech from there on.
func (t *Tree) flatParts(row lex.Line, box joinBox) []joinPart {
	f, text, left, right := t.flatIn(row, box)
	whole := []joinPart{{typ: row.Type, text: row.Contents, first: 0, last: t.joinedHeight(row, box) - 1}}
	if f.LineSpacing() > 1 {
		return whole // (its lines further apart than the text's)
	}
	plain, starts := t.wrap(f, text, right-left)
	// where each element is in the text as wrapped (its styles out), as
	// flatIn puts them together
	length := func(s string) int {
		_, spans := t.Fonts.spans(f.Font, strings.TrimRight(s, "\r\n"))
		return len(spansText(spans))
	}
	_, joined, _, _ := box.place(row.Type, row.Contents, true)
	spans := [][2]int{{0, length(strings.TrimRight(joined, " "))}}
	for _, c := range row.Joined() {
		cf, ctext, _, _ := box.place(c.Type, c.Contents, false)
		sep := cf.Separator
		if sep == "" {
			sep = " "
		}
		joined = strings.TrimRight(joined, " ") + sep
		from := length(joined)
		joined += rules.Styled(ctext, cf.Style)
		spans = append(spans, [2]int{from, length(joined)})
	}
	if length(joined) != len(plain) {
		return whole // (not as flatIn has it: as one)
	}
	lineOf := func(b int) int { return max(sort.SearchInts(starts, b+1)-1, 0) }
	elements := append(lex.Screenplay{{Type: row.Type, Contents: row.Contents}}, row.Joined()...)
	var out []joinPart
	for k, s := range spans {
		if s[1] > s[0] {
			e := elements[k]
			out = append(out, joinPart{typ: e.Type, text: e.Contents, first: lineOf(s[0]), last: lineOf(s[1] - 1)})
		}
	}
	return out
}

// joinedWords are how many words a row has, with the rows on its line.
func joinedWords(row lex.Line) int {
	n := len(strings.Fields(row.Contents))
	for _, c := range row.Joined() {
		n += len(strings.Fields(c.Contents))
	}
	return n
}

// lastType is the element a row ends with: its last joined row's (a
// heading's parts aside: rules.HeadingSlot), else its own.
func lastType(row lex.Line) string {
	if j := row.Joined(); len(j) > 0 && !rules.HeadingSlot(j[len(j)-1].Type) {
		return j[len(j)-1].Type
	}
	return row.Type
}

// splitJoined cuts a joined row in its part k (0 its own text) at byte
// at of that part's text (k > 0, at 0: before that part): the row up to
// there, and the rest of that part
// (as a row of its type, keeping the row's direction) with the parts
// after it joined on its line.
func (t *Tree) splitJoined(row lex.Line, k, at int) (lex.Line, lex.Line) {
	parts := append(lex.Screenplay{{Type: row.Type, Contents: row.Contents}}, row.Joined()...)
	text := parts[k].Contents
	first, rest := row, row
	first.Continued, rest.Continued = "", ""
	first.Contents = parts[0].Contents
	for n := 1; n < k; n++ {
		first.Continue(parts[n].Type, parts[n].Contents)
	}
	head, tail := lex.CutStyled(text, at) // (emphasis over the cut on both sides)
	if k == 0 {
		first.Contents = head
	} else if head != "" { // (at 0: the row up to part k)
		first.Continue(parts[k].Type, head)
	}
	rest.Type, rest.Contents = parts[k].Type, t.keepDirection(text, tail)
	for _, p := range parts[k+1:] {
		rest.Continue(p.Type, p.Contents)
	}
	return first, rest
}

// wrapLines are spans wrapped at a width as the pagination wraps them,
// a line's spans each, the spaces it breaks at left out.
func (t *Tree) wrapLines(f rules.Format, font string, spans []lex.Span, width float64) [][]lex.Span {
	clean := make([]lex.Span, 0, len(spans))
	for _, s := range spans {
		s.Text = strings.ReplaceAll(s.Text, "\r", "")
		clean = append(clean, s)
	}
	if strings.TrimSpace(spansText(clean)) == "" {
		return nil
	}
	text, starts := t.wrapSpans(f, font, clean, max(width, 0.1), true)
	var out [][]lex.Span
	for k, a := range starts {
		b := len(text)
		if k+1 < len(starts) {
			b = starts[k+1]
		}
		b = a + len(strings.TrimRight(text[a:b], " \n"))
		out = append(out, spansIn(clean, a, b))
	}
	return out
}

// restAfter are spans without their first n bytes, and the spaces after
// them.
func restAfter(spans []lex.Span, n int) []lex.Span {
	text := spansText(spans)
	n = min(n, len(text))
	for n < len(text) && (text[n] == ' ' || text[n] == '\n') {
		n++
	}
	return spansIn(spans, n, len(text))
}

func spansText(spans []lex.Span) string {
	var b strings.Builder
	for _, s := range spans {
		b.WriteString(s.Text)
	}
	return b.String()
}

// spansWidth is how wide spans print in a format and font.
func (t *Tree) spansWidth(f rules.Format, font string, spans []lex.Span) float64 {
	w := 0.0
	for _, s := range spans {
		t.PDF.SetFont(font, fontStyle(f.Style, s), f.Size)
		w += t.PDF.GetStringWidth(s.Text)
	}
	return w
}

// joinedHeight is how many lines a joined row takes in a box.
func (t *Tree) joinedHeight(row lex.Line, box joinBox) int {
	key := [2]string{box.key + "\x1d" + row.Type + "\x1d" + row.Continued, row.Contents}
	if n, ok := t.heights[key]; ok {
		return n
	}
	var n int
	if t.flat(row, box) {
		f, text, left, right := t.flatIn(row, box)
		n = spacedHeight(t.lines(f, text, right-left), f.LineSpacing())
	} else {
		_, n = t.joinedPieces(row, box)
	}
	if t.heights == nil {
		t.heights = map[[2]string]int{}
	}
	t.heights[key] = n
	return n
}

// flatIn is a joined row as one text in a box (each continued row after
// its Separator, in its style as emphasis), for a row centred, at the
// right or in a right-to-left script: its format, text and edges.
func (t *Tree) flatIn(row lex.Line, box joinBox) (rules.Format, string, float64, float64) {
	f, text, left, right := box.place(row.Type, row.Contents, true)
	for _, c := range row.Joined() {
		cf, ctext, _, _ := box.place(c.Type, c.Contents, false)
		sep := cf.Separator
		if sep == "" {
			sep = " "
		}
		text = strings.TrimRight(text, " ") + sep + rules.Styled(ctext, cf.Style)
	}
	return f, text, left, right
}

// rowHeight is how many lines a row prints, the rows continued on its
// line with it.
func (t *Tree) rowHeight(row lex.Line) int {
	if row.Continued == "" {
		return t.height(row.Type, row.Contents)
	}
	return t.joinedHeight(row, t.pageBox())
}

// printPieces prints a joined row's pieces from where the PDF is, a line
// down for each of the row's lines.
func (t *Tree) printPieces(pieces []joinPiece) {
	pdf := t.PDF
	lh := t.lineH()
	line := 0
	for _, p := range pieces {
		if p.line > line {
			pdf.SetY(pdf.GetY() + lh*float64(p.line-line))
			line = p.line
		}
		x := p.x
		for _, s := range p.spans {
			pdf.SetFont(p.font, fontStyle(p.f.Style, s), p.f.Size)
			w := pdf.GetStringWidth(s.Text)
			pdf.SetX(x)
			pdf.CellFormat(w, lh, s.Text, "", 0, "L", false, 0, "")
			x += w
		}
	}
	pdf.SetY(pdf.GetY() + lh)
}

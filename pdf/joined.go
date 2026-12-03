package pdf

import (
	"strings"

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
// where, in what format and font.
type joinPiece struct {
	line  int
	x     float64
	f     rules.Format
	font  string
	spans []lex.Span
}

// joinFormat is the format of a continued row: its type's (a heading's
// time "time"; rules.Set.JoinFormat).
func (t *Tree) joinFormat(typ string) rules.Format {
	return t.Rules.JoinFormat(typ)
}

// flatJoined is a joined row as one text in its own format (each
// continued row after its Separator, in its style as emphasis), for a
// row centred, at the right or in a right-to-left script.
func (t *Tree) flatJoined(row lex.Line) (rules.Format, string) {
	f, text := t.format(row.Type, row.Contents)
	for _, c := range row.Joined() {
		cf := t.joinFormat(c.Type)
		sep := cf.Separator
		if sep == "" {
			sep = " "
		}
		text = strings.TrimRight(text, " ") + sep + rules.Styled(strings.TrimSpace(cf.Prefix+c.Contents+cf.Postfix), cf.Style)
	}
	return f, text
}

// flat reports whether a joined row is printed as one text.
func (t *Tree) flat(row lex.Line) bool {
	f, text := t.format(row.Type, row.Contents)
	if a := strings.ToUpper(f.Align); a == "C" || a == "R" {
		return true
	}
	// text that is shaped or runs right to left (bidiPrint), the row's
	// or one on its line: printed whole, as linePrint prints it
	for _, s := range append([]string{text}, joinedTexts(row)...) {
		if t.lineRTL(s) || needsBidi(s, t.lineRTL(s)) {
			return true
		}
	}
	return false
}

func joinedTexts(row lex.Line) []string {
	var out []string
	for _, c := range row.Joined() {
		out = append(out, c.Contents)
	}
	return out
}

// joinedPieces lays a joined row out (see above): its pieces and how
// many lines it takes.
func (t *Tree) joinedPieces(row lex.Line) ([]joinPiece, int) {
	pageWidth, _ := t.PDF.GetPageSize()
	var out []joinPiece
	f, text := t.format(row.Type, row.Contents)
	font, spans := t.Fonts.spans(f.Font, strings.TrimRight(text, "\r\n"))
	lines := t.wrapLines(f, font, spans, pageWidth-f.Left-f.Right)
	line, end := 0, f.Left
	for k, l := range lines {
		out = append(out, joinPiece{line: k, x: f.Left, f: f, font: font, spans: l})
		line, end = k, f.Left+t.spansWidth(f, font, l)
	}
	if len(lines) == 0 {
		out = append(out, joinPiece{x: f.Left, f: f, font: font})
	}
	for _, c := range row.Joined() {
		cf := t.joinFormat(c.Type)
		ctext := strings.TrimSpace(cf.Prefix + c.Contents + cf.Postfix)
		cfont, cspans := t.Fonts.spans(cf.Font, ctext)
		space := t.spansWidth(cf, cfont, []lex.Span{{Text: " "}})
		right := pageWidth - cf.Right
		width := t.spansWidth(cf, cfont, cspans)
		switch cf.Join {
		case rules.JoinRight:
			if end+space+width > right+1e-6 { // a line of its own, at the right
				line++
			}
			for k, l := range t.wrapLines(cf, cfont, cspans, right-cf.Left) {
				if k > 0 {
					line++
				}
				w := t.spansWidth(cf, cfont, l)
				out = append(out, joinPiece{line: line, x: right - w, f: cf, font: cfont, spans: l})
			}
			end = right
			continue
		case rules.JoinIndent:
			if end+space <= cf.Left+1e-6 {
				end = cf.Left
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
				out = append(out, joinPiece{line: line, x: end, f: cf, font: cfont, spans: sepSpans})
			}
			end += sepWidth
		}
		// the first line from end, the next at its own margins
		first := t.wrapLines(cf, cfont, cspans, right-end)
		if len(first) == 0 {
			continue
		}
		firstWords := strings.Fields(spansText(first[0]))
		if end > cf.Left && (right-end < space || len(firstWords) == 0 ||
			t.spansWidth(cf, cfont, []lex.Span{{Text: firstWords[0]}}) > right-end+1e-6) {
			// not even a word fits: on a line of its own
			line++
			end = cf.Left
			first = t.wrapLines(cf, cfont, cspans, right-end)
		}
		out = append(out, joinPiece{line: line, x: end, f: cf, font: cfont, spans: first[0]})
		end += t.spansWidth(cf, cfont, first[0])
		rest := restAfter(cspans, len(spansText(first[0])))
		for _, l := range t.wrapLines(cf, cfont, rest, right-cf.Left) {
			line++
			out = append(out, joinPiece{line: line, x: cf.Left, f: cf, font: cfont, spans: l})
			end = cf.Left + t.spansWidth(cf, cfont, l)
		}
	}
	return out, line + 1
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

// joinedHeight is how many lines a joined row takes.
func (t *Tree) joinedHeight(row lex.Line) int {
	key := [2]string{row.Type + "\x1d" + row.Continued, row.Contents}
	if n, ok := t.heights[key]; ok {
		return n
	}
	var n int
	if t.flat(row) {
		f, text := t.flatJoined(row)
		pageWidth, _ := t.PDF.GetPageSize()
		n = spacedHeight(t.lines(f, text, pageWidth-f.Left-f.Right), f.LineSpacing())
	} else {
		_, n = t.joinedPieces(row)
	}
	if t.heights == nil {
		t.heights = map[[2]string]int{}
	}
	t.heights[key] = n
	return n
}

// rowHeight is how many lines a row prints, the rows continued on its
// line with it.
func (t *Tree) rowHeight(row lex.Line) int {
	if row.Continued == "" {
		return t.height(row.Type, row.Contents)
	}
	return t.joinedHeight(row)
}

// prJoined prints a joined row (pr's, for a row with rows Continued on
// its line), and is the spans it fills.
func (t *Tree) prJoined(row lex.Line) []span {
	if t.flat(row) {
		f, text := t.flatJoined(row)
		if row.Type == lex.TypeScene {
			if _, number := lex.SceneNumber(row.Contents); number != "" && t.numberSides != "none" {
				t.sceneNumber(t.directed(f, text), number)
			}
		}
		return t.prf(f, text, row.Type == lex.TypeScene || row.Type == lex.TypeSection)
	}
	pieces, _ := t.joinedPieces(row)
	if row.Type == lex.TypeScene {
		if _, number := lex.SceneNumber(row.Contents); number != "" && t.numberSides != "none" {
			f, _ := t.format(row.Type, row.Contents)
			t.sceneNumber(f, number)
		}
	}
	pdf := t.PDF
	lh := t.lineH()
	return t.printed(func() {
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
	})
}

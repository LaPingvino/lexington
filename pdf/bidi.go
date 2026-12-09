package pdf

import (
	"strings"
	"unicode/utf8"

	"github.com/LaPingvino/inquire/canvas"
	"github.com/LaPingvino/inquire/direction"
	"github.com/LaPingvino/lexington/lex"
	"github.com/LaPingvino/lexington/rules"
)

// Right to left. A line runs right to left by its own letters (or its
// direction mark), a line with none by its language's direction
// (direction.LineRTL, PDFWriter.RTL), as Accolade's editor reads it. Such a
// line is laid out from the other side of the page (mirrored: its
// margins swapped, its alignment turned) and printed in visual order: its
// levels resolved over the whole row by the Unicode bidi algorithm, its
// wrapped lines reordered each (rule L2), the brackets in its
// right-to-left runs mirrored. A left-to-right line with right-to-left
// words in it keeps its side and is reordered the same way. Any other
// line prints as it always has.
//
// Combining marks (Arabic vowels, Hebrew points) in right-to-left text
// are printed apart, each where the font's GPOS anchors put it on its
// letter (InQuire's canvas: PlaceMarks, DrawMarks); Courier Badi's marks
// have no advance, so the letters print as without them.

// lineRTL tells whether a line reads right to left.
func (t Tree) lineRTL(text string) bool { return direction.LineRTL(lex.Unstyled(text), t.rtl) }

// mirrored is a format laid out from the other side of the page, for a
// right-to-left line: its margins swapped, its alignment turned. A
// centred line stays centred where a left-to-right one is (the title
// page's lines one under the other, whatever their direction).
func mirrored(f rules.Format) rules.Format {
	if strings.EqualFold(f.Align, "C") {
		return f
	}
	f.Left, f.Right = f.Right, f.Left
	f.Align = mirrorAlign(f.Align)
	return f
}

// mirrorAlign is an alignment from the other side: left is right.
func mirrorAlign(a string) string {
	switch strings.ToUpper(a) {
	case "R":
		return "L"
	case "C":
		return "C"
	}
	return "R"
}

// directed is the format a line prints in: mirrored when it reads right
// to left.
func (t Tree) directed(f rules.Format, text string) rules.Format {
	if t.lineRTL(text) {
		return mirrored(f)
	}
	return f
}

// piece is a run of a line in visual order printed in one style: its
// emphasis (Text unused).
type piece struct {
	canvas.Piece
	style lex.Span
}

// visualLines are a line's text wrapped in width as the PDF wraps it
// (Tree.wrap) and each line's pieces in visual order; rtl is the
// paragraph's direction. fontName is the font it prints in.
func (t Tree) visualLines(f rules.Format, text string, rtl bool, width float64) (string, [][]piece) {
	text = strings.TrimRight(text, "\r\n")
	fontName, spans := t.Fonts.spans(f.Font, text) // as printed (a standard font's bytes)
	plain := lex.Emphasis(text)                    // the characters, for their classes
	core := fontName == "Helvetica" || fontName == "Times"
	var chars []string
	var runes []rune
	var style []lex.Span
	var known []canvas.MarkPlace // each char's mark place, from the shaping of the text as written
	for i, s := range spans {
		var marks []canvas.MarkPlace
		if !core && i < len(plain) {
			marks = t.Fonts.marks(fontName, fontStyle(f.Style, s), plain[i].Text, s.Text)
		}
		for k, r := range []rune(s.Text) {
			if r == '\r' {
				continue
			}
			if k < len(marks) {
				known = append(known, marks[k])
			} else {
				known = append(known, canvas.MarkPlace{})
			}
		}
		printed := strings.ReplaceAll(s.Text, "\r", "")
		var cs []string
		if core {
			for k := 0; k < len(printed); k++ {
				cs = append(cs, printed[k:k+1])
			}
		} else {
			for _, r := range printed {
				cs = append(cs, string(r))
			}
		}
		rs := []rune(strings.ReplaceAll(plain[i].Text, "\r", ""))
		if len(rs) != len(cs) { // (a standard font's translation is one byte a character)
			rs = rs[:0]
			for _, c := range cs {
				rs = append(rs, []rune(c)[0])
			}
		}
		chars, runes = append(chars, cs...), append(runes, rs...)
		for range cs {
			style = append(style, s)
		}
	}
	if len(known) != len(chars) { // (a standard font's bytes)
		known = make([]canvas.MarkPlace, len(chars))
	}
	for len(chars) > 0 && chars[len(chars)-1] == "\n" {
		chars, runes, style = chars[:len(chars)-1], runes[:len(runes)-1], style[:len(style)-1]
	}
	t.PDF.SetFont(fontName, f.Style, f.Size)
	starts := t.breaks(chars, width, core)
	lv := canvas.Levels(runes, rtl)
	shaper := func(s lex.Span) *canvas.Shaper { // the marks' font: the letter's style
		if core {
			return nil
		}
		return t.Fonts.shaper(fontName, fontStyle(f.Style, s))
	}
	var lines [][]piece
	for k, a := range starts {
		b := len(chars)
		if k+1 < len(starts) {
			b = starts[k+1]
		}
		for b > a && (chars[b-1] == "\n" || (b < len(chars) && chars[b-1] == " ")) {
			b-- // the break: a new line, or the space wrapped at
		}
		var line []piece
		var pending []canvas.PlacedMark // marks before their letter (in visual order)
		order := canvas.VisualOrder(lv, a, b)
		for v, i := range order {
			if direction.IsControl(runes[i]) {
				continue
			}
			c := chars[i]
			if !core && lv[i]%2 == 1 && canvas.IsMark(runes[i]) {
				// in a right-to-left run a mark comes before its letter:
				// held for it, unless no letter of the run follows
				if v+1 < len(order) && lv[order[v+1]]%2 == 1 && order[v+1] == i-1 {
					pending = append(pending, canvas.PlacedMark{Mark: c, Known: known[i]})
					continue
				}
			}
			if lv[i]%2 == 1 {
				if m := canvas.Mirror(runes[i]); m != runes[i] {
					c = string(m)
					if core {
						c = t.Fonts.translate(c)
					}
				}
			}
			s := style[i]
			if n := len(line); n == 0 || !sameStyle(line[n-1].style, s) {
				line = append(line, piece{style: s})
			}
			p := &line[len(line)-1]
			if len(pending) > 0 { // the letter of the marks held: placed on it
				p.Marks = append(p.Marks, canvas.PlaceMarks(shaper(s), c, pending, utf8.RuneCountInString(p.Text))...)
				pending = pending[:0]
			}
			p.Text += c
		}
		for _, m := range pending { // (none: a mark always has its letter after it)
			line = append(line, piece{Piece: canvas.Piece{Text: m.Mark}, style: style[a]})
		}
		lines = append(lines, line)
	}
	return fontName, lines
}

// printMarks prints the marks of a line's pieces (printed from starts),
// each offset from its letter's origin as the font places it: the line's
// cells moved by the offset, with no page break (a mark below the last
// line of a page stays on it).
func (t Tree) printMarks(fontName string, f rules.Format, line []piece, starts []float64) {
	for i, p := range line {
		canvas.DrawMarks(t.PDF, fontName, fontStyle(f.Style, p.style), f.Size, lineHeight, p.Piece, starts[i])
	}
}

func sameStyle(a, b lex.Span) bool {
	return a.Bold == b.Bold && a.Italic == b.Italic && a.Underline == b.Underline
}

// bidiPrint prints a line that needs reordering (needsBidi) from left,
// width wide, in its format (mirrored already if it reads right to
// left): wrapped as MultiCell wraps (so as many lines as paginate
// counts), each line in visual order, aligned as MultiCell aligns.
func (t Tree) bidiPrint(f rules.Format, text string, rtl bool, left, width float64) {
	pdf := t.PDF
	fontName, lines := t.visualLines(f, text, rtl, width)
	core := fontName == "Helvetica" || fontName == "Times"
	shaper := func(p piece) *canvas.Shaper {
		if core {
			return nil
		}
		return t.Fonts.shaper(fontName, fontStyle(f.Style, p.style))
	}
	cell := pdf.GetCellMargin()
	pdf.SetCellMargin(0)
	defer pdf.SetCellMargin(cell)
	for _, line := range lines {
		widths, total := make([]float64, len(line)), 0.0
		for i, p := range line {
			pdf.SetFont(fontName, fontStyle(f.Style, p.style), f.Size)
			widths[i] = canvas.CellWidth(pdf, p.Text, core)
			total += widths[i]
		}
		x := left + cell
		switch strings.ToUpper(f.Align) {
		case "R":
			x = left + width - cell - total
		case "C":
			x = left + (width-total)/2
		}
		if len(line) == 0 { // an empty line: its height, breaking the page as a cell does
			pdf.SetX(left)
			pdf.CellFormat(width, t.lineH(), "", "", 0, "L", false, 0, "")
		}
		starts := make([]float64, len(line))
		for i, p := range line {
			pdf.SetFont(fontName, fontStyle(f.Style, p.style), f.Size)
			starts[i] = x
			canvas.PrintPiece(pdf, shaper(p), fontName, fontStyle(f.Style, p.style), f.Size, p.Piece, x, widths[i], t.lineH())
			x += widths[i]
		}
		t.printMarks(fontName, f, line, starts)
		pdf.Ln(t.lineH())
	}
	pdf.SetFont(fontName, f.Style, f.Size)
}

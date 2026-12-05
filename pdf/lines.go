package pdf

import (
	"math"
	"slices"
	"strings"

	"github.com/LaPingvino/lexington/layout"
	"github.com/LaPingvino/lexington/lex"
	"github.com/LaPingvino/lexington/rules"
)

// The script's lines as the PDF prints them, for a program that draws
// the pages itself (layout.Line): the PDF's own pagination is the only
// one, so that the pages, their breaks and what is on each are the
// PDF's, dual dialogue (the name once, merged parentheticals, its heads
// again over a page's rest) and rows joined on one line among them. Each
// row is recorded as it prints: wrapped as the pagination wraps it, its
// lines put on the pages the PDF put them on.

// laying gathers the lines printed, page by page.
type laying struct {
	lines []laidLine
}

type laidLine struct {
	page int
	line layout.Line
}

// Lines are a screenplay's lines as the writer prints them: the title
// page's (layout's, Block "title" and "meta"), then each page's lines in
// the order printed (a dual dialogue's left column's, then its right's,
// Column 1 and 2), a PageBreak line before each page. Each body line has
// its Row on the page (counted from the top margin), so that the
// columns of dual dialogue stand level and no page has more lines than
// it holds. Scene numbers and colours in the margins, page numbers,
// CONTINUEDs and revision marks are not lines.
func (p *PDFWriter) Lines(screenplay lex.Screenplay) []layout.Line {
	t := p.tree(screenplay)
	t.laid = &laying{}
	t.Render()
	var out []layout.Line
	if hasTitlePage(t.F) {
		set := p.Elements
		if set == nil {
			set = rules.Default
		}
		for _, l := range layout.Lay(screenplay, set) {
			if l.PageBreak {
				break
			}
			if l.Block != "" {
				out = append(out, l)
			}
		}
	}
	first := max(t.state().bodyFirst, 1)
	recs := slices.Clone(t.laid.lines)
	slices.SortStableFunc(recs, func(a, b laidLine) int { return a.page - b.page })
	k := 0
	for page := first; page <= t.PDF.PageCount(); page++ {
		if page > 1 {
			out = append(out, layout.Line{PageBreak: true})
		}
		for ; k < len(recs) && recs[k].page <= page; k++ {
			if recs[k].page == page {
				out = append(out, recs[k].line)
			}
		}
	}
	return out
}

// lay adds a line printed on a page at y.
func (t *Tree) lay(page int, y float64, l layout.Line) {
	if t.laid == nil {
		return
	}
	_, top, _, _ := t.PDF.GetMargins()
	l.Row = int(math.Round((y - top) / lineHeight))
	t.laid.lines = append(t.laid.lines, laidLine{page, l})
}

// cols are a length on the page in characters (ten to the inch on
// Letter) and a position in them from the set's leftmost margin.
func (t *Tree) cols(in float64) int { return int(math.Round(in / t.sc() * layout.CharsPerInch)) }

func (t *Tree) colAt(x float64) int { return t.cols(x - layout.Margin(t.Rules)) }

// layText records text printed in a format at its margins over spans
// (none: a blank line, just printed).
func (t *Tree) layText(typ, number string, f rules.Format, text string, spans []span) {
	pageWidth, _ := t.PDF.GetPageSize()
	t.layWrapped(typ, number, f, text, f.Left, pageWidth-f.Left-f.Right, 0, spans)
}

// layWrapped records text printed in a format from left, width wide, in
// a column of dual dialogue or none: its lines as wrapped, put on the
// spans it filled, as many on each as it holds.
func (t *Tree) layWrapped(typ, number string, f rules.Format, text string,
	left, width float64, column int, spans []span) {
	if t.laid == nil {
		return
	}
	if strings.TrimSpace(text) == "" {
		if len(spans) == 0 {
			t.lay(t.PDF.PageNo(), t.PDF.GetY()-lineHeight, layout.Line{Column: column})
		}
		return
	}
	align := byte('L')
	if a := strings.ToUpper(f.Align); a == "C" || a == "R" {
		align = a[0]
	}
	font, styled := t.Fonts.spans(f.Font, strings.TrimRight(text, "\r\n"))
	var lines []*layout.Line
	for k, l := range t.wrapLines(f, font, styled, width) {
		lines = append(lines, &layout.Line{Type: typ, Indent: t.colAt(left), Width: t.cols(width), Align: align,
			Spans: l, Column: column})
		if k == 0 {
			lines[0].SceneNumber = number
		}
	}
	t.layOn(lines, f.LineSpacing(), spans)
}

// layOn records lines printed over spans, step lines apart: as many on
// each span as it holds, the last span taking the rest. A nil line is a
// line left empty.
func (t *Tree) layOn(lines []*layout.Line, step float64, spans []span) {
	k := 0
	for n, sp := range spans {
		room := int(math.Round((sp.bottom - sp.top) / lineHeight))
		for at := 0.0; k < len(lines) && (int(math.Round(at)) < room || n == len(spans)-1); at += step {
			if lines[k] != nil {
				t.lay(sp.page, sp.top+math.Round(at)*lineHeight, *lines[k])
			}
			k++
		}
	}
}

// layPieces records a joined row's pieces printed over spans: a line
// each of its lines, its pieces at their places on it (spaces between
// them), on the spans it filled.
func (t *Tree) layPieces(typ string, pieces []joinPiece, column int, spans []span) {
	if t.laid == nil || len(pieces) == 0 {
		return
	}
	var lines []*layout.Line
	for _, p := range pieces {
		for len(lines) <= p.line {
			lines = append(lines, nil)
		}
		at := t.colAt(p.x)
		if lines[p.line] == nil {
			lines[p.line] = &layout.Line{Type: typ, Indent: at, Align: 'L', Column: column}
		}
		l := lines[p.line]
		if have := l.Indent + len([]rune(l.Text())); at > have {
			l.Spans = append(l.Spans, lex.Span{Text: strings.Repeat(" ", at-have)})
		}
		l.Spans = append(l.Spans, p.spans...)
		l.Width = max(l.Width, len([]rune(l.Text())))
	}
	t.layOn(lines, 1, spans)
}

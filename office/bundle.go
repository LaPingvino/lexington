package office

import (
	"math"
	"strconv"
	"strings"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/djot"
	inqlayout "github.com/LaPingvino/inquire/layout"
	"github.com/LaPingvino/inquire/model"
	inqstyle "github.com/LaPingvino/inquire/style"
	"github.com/LaPingvino/inquire/units"

	"github.com/LaPingvino/lexington/internal"
	"github.com/LaPingvino/lexington/layout"
	"github.com/LaPingvino/lexington/lex"
	"github.com/LaPingvino/lexington/rules"
	"github.com/LaPingvino/lexington/titlepage"
)

// Bundle is a screenplay as an InQuire document, laid out as the DOCX
// and ODT writers lay it out: every element a paragraph style of its
// own (from the element rules: font, size, emphasis, alignment, its
// margins as indents), the page's size and margins, the title page with
// its fields' sizes and pictures, a page break where a page starts,
// blank lines as space before the next paragraph, the page number at
// the top right with PageNumbers (not on a title page), dual dialogue as a grid table of
// two columns. The title is a heading of level 1, scene headings of
// level 2 and sections of level 3 (styled as their elements), so that
// an e-book has them as its contents. InQuire writes it as .doc, EPUB,
// RTF or FictionBook.
type BundleOptions struct {
	Elements rules.Set // the element rules; rules.Default if nil
	Page     string    // "letter" (the default), "a4" or "a5"
	// ScriptLanguage, TitlePage, TitlePictures and Dual as DOCXWriter's
	ScriptLanguage rules.Language
	TitlePage      *titlepage.Template
	TitlePictures  map[string][]byte
	Dual           lex.DualOptions
	// PageNumbers puts the page number in the page's header: for formats
	// with pages and headers (.doc), not for e-books.
	PageNumbers bool
}

// Bundle builds the InQuire document of a screenplay.
func Bundle(s lex.Screenplay, o BundleOptions) (*bundle.Bundle, error) {
	d := prepare(s, o.Elements, GetPage(o.Page), o.TitlePage, o.TitlePictures, o.Dual, o.ScriptLanguage)
	b := bundle.New("document")
	b.Meta.Kind = "document"
	b.Meta.Title = d.title
	b.Meta.Paper = d.page.Name
	sheet, err := d.sheet()
	if err != nil {
		return nil, err
	}
	b.Styles = sheet
	if b.StylesTOML, err = sheet.Encode(); err != nil {
		return nil, err
	}
	bb := &bundler{d: d, b: b}
	blocks := bb.blocks()
	if o.PageNumbers {
		blocks = append(blocks, d.headerBlock())
		b.LayoutTOML = d.headerFrame().Encode()
		if b.Layout, err = inqlayout.Parse(b.LayoutTOML); err != nil {
			return nil, err
		}
	}
	b.Content = djot.Write(blocks)
	b.Reparse()
	return b, nil
}

const (
	courierPrime = "Courier Prime" // the script's font
	alignCenter  = "center"
	alignRight   = "right"
	// elementSection is a section's element (Fountain's #)
	elementSection = "section"
)

// alignOf is an element's alignment as styles.toml has it ("" for left).
var alignOf = map[byte]string{'C': alignCenter, 'R': alignRight}

// headings are the elements that are headings, by their level.
var headings = map[string]int{internal.ElementScene: 2, elementSection: 3}

// inches is a length in inches as styles.toml has it.
func inches(in float64) string {
	return strconv.FormatFloat(math.Round(in*10000)/10000, 'f', -1, 64) + "in"
}

func lengthIn(in float64) *units.Length { l := units.Length(in * 72); return &l }

func boolp(b bool) *bool { return &b }

// sheet is the styles: Normal (the screenplay's font at 12 points,
// single spaced, no space between paragraphs) and one an element; the
// headings' levels styled as the elements they are; the page.
func (d *doc) sheet() (*inqstyle.Sheet, error) {
	sheet, err := inqstyle.Parse("")
	if err != nil {
		return nil, err
	}
	font := courierPrime
	one, zero := 1.0, units.Length(0)
	twelve := units.Length(12)
	black := "#000000"
	sheet.Set(inqstyle.Paragraph, "Normal", &inqstyle.Props{Font: &font, Size: &twelve, Leading: &one, SpaceBefore: &zero,
		SpaceAfter: &zero, Color: &black, IndentLeft: &zero, IndentRight: &zero, IndentFirst: &zero})
	for _, st := range d.styles {
		p := st.props()
		sheet.Set(inqstyle.Paragraph, st.ID, p)
		if lvl, ok := headings[st.Key]; ok {
			h := *p
			h.OutlineLevel = &lvl
			sheet.Set(inqstyle.Paragraph, "Heading"+strconv.Itoa(lvl), &h)
		}
		if st.Key == "title" {
			h := *p
			lvl := 1
			h.OutlineLevel = &lvl
			sheet.Set(inqstyle.Paragraph, "Heading1", &h)
		}
	}
	l, r := d.pageMargins()
	sheet.Page = map[string]any{"paper": d.page.Name,
		"margins": strings.Join([]string{inches(d.vscale), inches(r), inches(d.vscale), inches(l)}, " ")}
	if d.titlePage { // no number on the title page; the script starts at 1
		sheet.Page["first-number"] = int64(0)
	}
	return sheet, nil
}

// props are an element's style's properties.
func (st *style) props() *inqstyle.Props {
	p := &inqstyle.Props{BasedOn: "Normal", IndentLeft: lengthIn(st.Left), IndentRight: lengthIn(st.Right)}
	align := alignOf[st.Align]
	if align == "" {
		align = "left"
	}
	p.Align = &align
	if st.Bold {
		p.Bold = boolp(true)
	}
	if st.Italic {
		p.Italic = boolp(true)
	}
	if st.Underline {
		p.Underline = boolp(true)
	}
	if st.Font != courierPrime {
		f := st.Font
		p.Font = &f
	}
	if sz := size(st.Size); sz != 12 {
		l := units.Length(sz)
		p.Size = &l
	}
	if st.KeepNext {
		p.KeepWithNext = boolp(true)
	}
	return p
}

// bundler turns the prepared blocks into the content model's.
type bundler struct {
	d     *doc
	b     *bundle.Bundle
	blank int // blank lines before the next paragraph
}

func (bb *bundler) blocks() []*model.Block {
	var out []*model.Block
	brk, before := false, 0.0
	for i, bl := range bb.d.blocks {
		brk = brk || bl.BreakBefore
		before += bl.SpaceBefore
		switch {
		case bl.P.Column != 0:
			out = append(out, bb.dual(bl, brk, before))
		case bb.d.pictures[i] != nil:
			out = append(out, bb.picture(bl, bb.d.pictures[i], brk, before))
		case empty(bl.P):
			if !brk { // a blank line: space before the next paragraph (none at a page's top)
				bb.blank++
			}
			continue
		default:
			out = append(out, bb.paragraph(bl.P, brk, before, bl.KeepNext))
		}
		brk, before, bb.blank = false, 0, 0
	}
	return out
}

// empty reports whether a paragraph prints as a blank line.
func empty(p layout.Paragraph) bool {
	if p.Type == "" || len(p.Joined) > 0 || p.SceneNumber != "" {
		return p.Type == ""
	}
	for _, sp := range p.Spans {
		if strings.TrimSpace(sp.Text) != "" {
			return false
		}
	}
	return true
}

// space sets a paragraph's attributes for what is before it: a page
// break, blank lines, space.
func (bb *bundler) space(a *model.Attr, brk bool, before float64) {
	if brk {
		a.Set("page-break-before", "true")
	}
	if pt := float64(bb.blank)*12 + before*bb.d.vscale*72; pt > 0 {
		a.Set("space-before", strconv.FormatFloat(math.Round(pt*100)/100, 'f', -1, 64)+"pt")
	}
}

// paragraph is an element's paragraph: a heading for the title and the
// scene headings and sections.
func (bb *bundler) paragraph(p layout.Paragraph, brk bool, before float64, keepNext bool) *model.Block {
	st := bb.d.byKey[p.Key]
	b := &model.Block{Kind: model.Para, Inlines: bb.inlines(p, st)}
	if st != nil {
		b.Attr.Classes = []string{st.ID}
		if lvl, ok := headings[st.Key]; ok {
			b.Kind, b.Level = model.Heading, lvl
		}
		if p.TitleField != nil && p.Type == "Title" {
			b.Kind, b.Level = model.Heading, 1
		}
		if p.TitleField != nil && p.Align != st.Align { // a field's own alignment
			b.Attr.Set("align", map[byte]string{'C': alignCenter, 'R': alignRight, 'L': "left"}[p.Align])
		}
	}
	bb.space(&b.Attr, brk, before)
	if keepNext {
		b.Attr.Set("keep-with-next", "true")
	}
	return b
}

// inlines are a paragraph's text: its spans' emphasis beyond its
// style's, the rows joined to its line after a tab or their separator,
// its scene number after a tab; a title page field's size and font, and
// a colour, on a span around it.
func (bb *bundler) inlines(p layout.Paragraph, st *style) []model.Inline {
	spans := allSpans(p)
	var ins []model.Inline
	for _, sp := range spans {
		in := model.T(sp.Text)
		if sp.Underline && (st == nil || !st.Underline) {
			in = model.Inline{Kind: model.Span, Children: []model.Inline{in}, Attr: model.Attr{Classes: []string{"underline"}}}
		}
		if sp.Italic && (st == nil || !st.Italic) {
			in = model.Inline{Kind: model.Emph, Children: []model.Inline{in}}
		}
		if sp.Bold && (st == nil || !st.Bold) {
			in = model.Inline{Kind: model.Strong, Children: []model.Inline{in}}
		}
		ins = append(ins, in)
	}
	return titleSpan(ins, p, st)
}

// titleSpan wraps a title page field's runs in its size, font and colour.
func titleSpan(ins []model.Inline, p layout.Paragraph, st *style) []model.Inline {
	sz, font := titleRun(p, st)
	if sz > 0 || font != "" || p.Color != "" {
		var a model.Attr
		if sz > 0 {
			a.Set("size", strconv.FormatFloat(sz, 'f', -1, 64)+"pt")
		}
		if font != "" {
			a.Set("font", font)
		}
		if p.Color != "" {
			a.Set("color", p.Color)
		}
		ins = []model.Inline{{Kind: model.Span, Children: ins, Attr: a}}
	}
	return ins
}

// allSpans are a paragraph's spans, its joined rows' after a tab or
// their separator, its scene number after a tab.
func allSpans(p layout.Paragraph) []lex.Span {
	spans := p.Spans
	for _, j := range p.Joined {
		if j.Join == rules.JoinRight || j.Join == rules.JoinIndent {
			spans = append(spans, lex.Span{Text: "\t"})
		} else {
			spans = append(spans, lex.Span{Text: j.Separator})
		}
		spans = append(spans, j.Spans...)
	}
	if p.SceneNumber != "" {
		spans = append(spans, lex.Span{Text: "\t" + p.SceneNumber})
	}
	return spans
}

// picture is a title page picture's paragraph.
func (bb *bundler) picture(bl block, pic *picture, brk bool, before float64) *model.Block {
	name := "assets/" + pic.name
	bb.b.Files[name] = pic.data
	img := model.Inline{Kind: model.Image, URL: name, Text: pic.alt}
	img.Attr.Set("width", inches(pic.width))
	b := &model.Block{Kind: model.Para, Inlines: []model.Inline{img}}
	if a := alignOf[bl.P.Align]; a != "" {
		b.Attr.Set("align", a)
	}
	bb.space(&b.Attr, brk, before)
	return b
}

// dual is dual dialogue as a grid table: an empty column as wide as its
// indent, the left speech, the gap, the right speech; no borders, no
// padding.
func (bb *bundler) dual(bl block, brk bool, before float64) *model.Block {
	indent, col, gap := bb.d.dualTable()
	grid := &model.Block{Kind: model.Div}
	grid.Attr.Set("table", "grid")
	widths := []string{inches(col), inches(gap), inches(col)}
	row := &model.Block{Kind: model.Div}
	row.Attr.Set("table", "row")
	lead := bb.blank // the space before goes on each column's first paragraph
	cell := func(ps []layout.Paragraph) *model.Block {
		c := &model.Block{Kind: model.Div}
		c.Attr.Set("table", "cell")
		bb.blank = 0
		for _, p := range ps {
			if empty(p) {
				bb.blank++
				continue
			}
			para := bb.paragraph(p, false, 0, false)
			if len(c.Children) == 0 {
				bb.blank = lead
				bb.space(&para.Attr, brk, before)
			}
			c.Children = append(c.Children, para)
			bb.blank = 0
		}
		return c
	}
	if indent > 0 {
		widths = append([]string{inches(indent)}, widths...)
		row.Children = append(row.Children, cell(nil))
	}
	row.Children = append(row.Children, cell(bl.Dual[0]), cell(nil), cell(bl.Dual[1]))
	grid.Attr.Set("columns", strings.Join(widths, " "))
	grid.Attr.Set("padding", "0pt")
	grid.Children = []*model.Block{row}
	return grid
}

// headerFrame is the header's frame: the page number at the top right,
// half an inch down, on every page but a title page.
func (d *doc) headerFrame() *inqlayout.Layout {
	l, _ := d.pageMargins()
	pages := "all"
	if d.titlePage {
		pages = "after"
	}
	return &inqlayout.Layout{AnchoredFrames: []inqlayout.Frame{{Name: "Header", Anchor: inqlayout.AnchorPage, Page: 1,
		Pages: pages, Region: inqlayout.RegionHeader, X: units.Length(l * 72), Y: units.Length(0.5 * d.vscale * 72),
		W: units.Length(d.textWidth() * 72), Grow: true, Wrap: inqlayout.WrapNone}}}
}

// headerBlock is the header's text: "1." at the right.
func (d *doc) headerBlock() *model.Block {
	p := &model.Block{Kind: model.Para, Inlines: []model.Inline{{Kind: model.Field, Text: "page"}, model.T(".")}}
	p.Attr.Set("align", "right")
	div := &model.Block{Kind: model.Div, Children: []*model.Block{p}}
	div.Attr.ID = "Header"
	div.Attr.Set("frame", "Header")
	return div
}

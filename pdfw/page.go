// SPDX-License-Identifier: MIT OR GPL-3.0-or-later

package pdfw

import (
	"bytes"
	"fmt"
	"strconv"
	"strings"
)

// Page is a page of a Document: its size in points and its content,
// drawn by its methods in order. Coordinates are from the page's top
// left corner, y down.
type Page struct {
	W, H float64

	doc     *Document
	index   int
	obj     int
	content bytes.Buffer
	fonts   map[string]int // resource names used: font
	xobjs   map[string]bool
	gs      map[string]bool
	annots  []*Annot
	// tagged content: the structure elements of the page's marked
	// content, by MCID
	mcids  []*StructElem
	marked []bool // open marked content: whether each is a structure element's
	// the text state as set in the content (it outlasts BT … ET), and
	// those saved by Save
	ts    textState
	saved []textState
}

// textState is the text state parameters TextOptions set.
type textState struct {
	hscale, charSpacing, wordSpacing, rise float64
	render                                 int
}

// Index is the page's place in the document, from 0.
func (p *Page) Index() int { return p.index }

// Doc is the page's document.
func (p *Page) Doc() *Document { return p.doc }

func (p *Page) op(format string, args ...any) {
	fmt.Fprintf(&p.content, format, args...)
	p.content.WriteByte('\n')
}

// y is a top-down y as the PDF's, from the page's bottom.
func (p *Page) y(y float64) float64 { return p.H - y }

// Raw writes s into the page's content as it is.
func (p *Page) Raw(s string) {
	p.content.WriteString(s)
	p.content.WriteByte('\n')
}

// Content is the page's content stream so far.
func (p *Page) Content() []byte { return p.content.Bytes() }

// Save and Restore push and pop the graphics state (q, Q).
func (p *Page) Save() {
	p.op("q")
	p.saved = append(p.saved, p.ts)
}

func (p *Page) Restore() {
	p.op("Q")
	if n := len(p.saved); n > 0 {
		p.ts = p.saved[n-1]
		p.saved = p.saved[:n-1]
	}
}

// SetFillRGB sets the fill colour (text is filled), 0–255 a channel.
func (p *Page) SetFillRGB(r, g, b uint8) { p.op("%s rg", rgb(r, g, b)) }

// SetStrokeRGB sets the stroke colour.
func (p *Page) SetStrokeRGB(r, g, b uint8) { p.op("%s RG", rgb(r, g, b)) }

// SetFillGray and SetStrokeGray set a grey, 0 black to 1 white.
func (p *Page) SetFillGray(g float64)   { p.op("%.3f g", g) }
func (p *Page) SetStrokeGray(g float64) { p.op("%.3f G", g) }

func rgb(r, g, b uint8) string {
	return fmt.Sprintf("%.3f %.3f %.3f", float64(r)/255, float64(g)/255, float64(b)/255)
}

// SetLineWidth sets the stroke's width.
func (p *Page) SetLineWidth(w float64) { p.op("%s w", pos(w)) }

// SetLineCap and SetLineJoin set how lines end and meet (0, 1, 2).
func (p *Page) SetLineCap(c int)  { p.op("%d J", c) }
func (p *Page) SetLineJoin(j int) { p.op("%d j", j) }

// SetDash sets a dash pattern (nil: solid).
func (p *Page) SetDash(pattern []float64, phase float64) {
	s := make([]string, len(pattern))
	for i, v := range pattern {
		s[i] = num(v)
	}
	p.op("[%s] %s d", strings.Join(s, " "), num(phase))
}

// SetAlpha sets the opacity of what is filled and stroked, and the blend
// mode ("" or "Normal", "Multiply", …).
func (p *Page) SetAlpha(fill, stroke float64, blend string) {
	if blend == "" {
		blend = "Normal"
	}
	n := p.doc.gstate(gstateKey{fill, stroke, blend})
	if p.gs == nil {
		p.gs = map[string]bool{}
	}
	p.gs[n] = true
	p.op("/%s gs", n)
}

// Paint is how a path is painted.
type Paint int

const (
	Stroke Paint = 1 << iota
	Fill
	EvenOdd // with Fill: the even-odd rule
)

func (k Paint) op() string {
	switch {
	case k&Fill != 0 && k&Stroke != 0 && k&EvenOdd != 0:
		return "B*"
	case k&Fill != 0 && k&Stroke != 0:
		return "B"
	case k&Fill != 0 && k&EvenOdd != 0:
		return "f*"
	case k&Fill != 0:
		return "f"
	case k&Stroke != 0:
		return "S"
	}
	return "n"
}

// Rect draws a rectangle, its top left corner at x, y.
func (p *Page) Rect(x, y, w, h float64, paint Paint) {
	p.op("%s %s %s %s re %s", pos(x), pos(p.y(y)), pos(w), pos(-h), paint.op())
}

// Line strokes a line.
func (p *Page) Line(x1, y1, x2, y2 float64) {
	p.op("%s %s m %s %s l S", pos(x1), pos(p.y(y1)), pos(x2), pos(p.y(y2)))
}

// MoveTo, LineTo, CurveTo and ClosePath build a path, painted by
// PaintPath or made the clip by Clip.
func (p *Page) MoveTo(x, y float64) { p.op("%s %s m", pos(x), pos(p.y(y))) }
func (p *Page) LineTo(x, y float64) { p.op("%s %s l", pos(x), pos(p.y(y))) }
func (p *Page) CurveTo(x1, y1, x2, y2, x3, y3 float64) {
	p.op("%s %s %s %s %s %s c", pos(x1), pos(p.y(y1)), pos(x2), pos(p.y(y2)), pos(x3), pos(p.y(y3)))
}
func (p *Page) ClosePath()            { p.op("h") }
func (p *Page) PaintPath(paint Paint) { p.op("%s", paint.op()) }

// Clip makes the path the clip (within Save and Restore), even-odd if
// asked.
func (p *Page) Clip(evenOdd bool) {
	if evenOdd {
		p.op("W* n")
	} else {
		p.op("W n")
	}
}

// ClipRect clips to a rectangle.
func (p *Page) ClipRect(x, y, w, h float64) {
	p.op("%s %s %s %s re W n", pos(x), pos(p.y(y)), pos(w), pos(-h))
}

// Transform concatenates a matrix to the transformation (in the PDF's
// own coordinates: from the page's bottom left, y up).
func (p *Page) Transform(a, b, c, d, e, f float64) {
	p.op("%s %s %s %s %s %s cm", num(a), num(b), num(c), num(d), num(e), num(f))
}

// DrawImage draws a picture in the rectangle x, y, w, h (top left corner
// and size).
func (p *Page) DrawImage(im *Image, x, y, w, h float64) {
	if p.xobjs == nil {
		p.xobjs = map[string]bool{}
	}
	p.xobjs[im.res] = true
	p.op("q %s 0 0 %s %s %s cm /%s Do Q", pos(w), pos(h), pos(x), pos(p.y(y+h)), im.res)
}

// TextOptions are how a run of text is shown.
type TextOptions struct {
	// HScale is the horizontal scaling, in percent (0 is 100).
	HScale float64
	// Render is the text rendering mode: 0 fill, 1 stroke, 3 invisible.
	Render int
	// CharSpacing and WordSpacing (Tc, Tw) in points; WordSpacing only
	// applies to a standard font's spaces.
	CharSpacing, WordSpacing float64
	// Rise lifts the text (Ts), in points.
	Rise float64
}

func (p *Page) beginText(res string, size float64, x, y float64, o TextOptions) {
	p.op("BT /%s %s Tf %s %s Td", res, pos(size), pos(x), pos(p.y(y)))
	if o.HScale == 0 {
		o.HScale = 100
	}
	if p.ts.hscale == 0 {
		p.ts.hscale = 100
	}
	if o.HScale != p.ts.hscale {
		p.op("%s Tz", num(o.HScale))
	}
	if o.Render != p.ts.render {
		p.op("%d Tr", o.Render)
	}
	if o.CharSpacing != p.ts.charSpacing {
		p.op("%s Tc", num(o.CharSpacing))
	}
	if o.WordSpacing != p.ts.wordSpacing {
		p.op("%s Tw", num(o.WordSpacing))
	}
	if o.Rise != p.ts.rise {
		p.op("%s Ts", num(o.Rise))
	}
	p.ts = textState{hscale: o.HScale, charSpacing: o.CharSpacing, wordSpacing: o.WordSpacing,
		rise: o.Rise, render: o.Render}
}

// Glyph is a glyph placed: its ID in its font, its advance and offsets
// in thousandths of the font size (Advance 0 for a mark; XOff, YOff
// move the glyph without moving what follows), and the text it stands
// for (its cluster's, on the cluster's first glyph; "" on the rest).
type Glyph struct {
	ID         uint16
	Advance    float64
	XOff, YOff float64
	Text       string
}

// Glyphs is a font's glyphs for text as its cmap maps the characters,
// one a character, each with its natural advance (no shaping: a
// shaper's glyphs are given to ShowGlyphs as they are). Characters the
// font lacks are glyph 0.
func (f *Font) Glyphs(text string) []Glyph {
	out := make([]Glyph, 0, len(text))
	for _, r := range text {
		gid, _ := f.file.GlyphIndex(r)
		out = append(out, Glyph{ID: gid, Advance: f.file.Width(gid), Text: string(r)})
	}
	return out
}

// ShowGlyphs shows glyphs of f at size points, the first's origin at x,
// y (the baseline). A glyph whose advance differs from its natural one
// moves what follows by the difference.
func (p *Page) ShowGlyphs(f *Font, size, x, y float64, glyphs []Glyph, o TextOptions) {
	if len(glyphs) == 0 {
		return
	}
	res := p.useFont(f)
	p.beginText(res, size, x, y, o)
	var b strings.Builder
	b.WriteByte('[')
	inStr := false
	rise := o.Rise
	flush := func() {
		if inStr {
			b.WriteByte('>')
			inStr = false
		}
	}
	adjust := func(v float64) { // a move back by v thousandths (TJ's sense)
		if v == 0 {
			return
		}
		flush()
		b.WriteString(num(v))
		b.WriteByte(' ')
	}
	for _, g := range glyphs {
		f.use(g.ID, g.Text)
		nat := f.file.Width(g.ID)
		if g.YOff != 0 || rise != o.Rise {
			want := o.Rise + g.YOff*size/1000
			if want != rise {
				flush()
				b.WriteString("] TJ\n")
				p.content.WriteString(b.String())
				b.Reset()
				p.op("%s Ts", num(want))
				b.WriteByte('[')
				rise = want
			}
		}
		adjust(-g.XOff)
		if !inStr {
			b.WriteByte('<')
			inStr = true
		}
		fmt.Fprintf(&b, "%04X", g.ID)
		adjust(nat - g.Advance + g.XOff)
	}
	flush()
	b.WriteString("] TJ ET")
	p.ts.rise = rise
	p.content.WriteString(b.String())
	p.content.WriteByte('\n')
}

// ShowStd shows text in a standard font: s in WinAnsi (code page 1252)
// bytes, at size points from x, y (the baseline).
func (p *Page) ShowStd(f *StdFont, size, x, y float64, s string, o TextOptions) {
	res := p.useStd(f)
	p.beginText(res, size, x, y, o)
	p.op("%s Tj ET", literal(s))
}

func (p *Page) useFont(f *Font) string {
	if p.fonts == nil {
		p.fonts = map[string]int{}
	}
	p.fonts[f.res] = 1
	return f.res
}

func (p *Page) useStd(f *StdFont) string {
	if p.fonts == nil {
		p.fonts = map[string]int{}
	}
	p.fonts[f.res] = 2
	return f.res
}

// BeginMarked opens marked content tagged tag with properties props (a
// dictionary as written, "<< … >>"; "" none): BMC or BDC. EndMarked
// closes it.
func (p *Page) BeginMarked(tag, props string) {
	if props == "" {
		p.op("%s BMC", name(tag))
	} else {
		p.op("%s %s BDC", name(tag), props)
	}
	p.marked = append(p.marked, false)
}

// EndMarked closes the marked content opened last.
func (p *Page) EndMarked() {
	if len(p.marked) == 0 {
		return
	}
	p.marked = p.marked[:len(p.marked)-1]
	p.op("EMC")
}

// BeginSpan opens a span whose text is actual, as a reader reads it in
// place of the glyphs inside ("" for glyphs that are not read).
func (p *Page) BeginSpan(actual string) {
	p.BeginMarked("Span", "<< /ActualText "+textString(actual)+" >>")
}

// BeginArtifact opens content that is not the document's (a page
// number, a running header, a rule): typ is Pagination, Layout or Page
// ("" none), subtype Header, Footer or Watermark ("").
func (p *Page) BeginArtifact(typ, subtype string) {
	props := ""
	if typ != "" {
		props = "<< /Type /" + typ
		if subtype != "" {
			props += " /Subtype /" + subtype
		}
		props += " >>"
	}
	p.BeginMarked("Artifact", props)
}

// BeginContent opens the content of the structure element e on this
// page (its tag, with the next marked-content ID): what is drawn until
// EndMarked is e's, in reading order.
func (p *Page) BeginContent(e *StructElem) {
	mcid := len(p.mcids)
	p.mcids = append(p.mcids, e)
	e.kids = append(e.kids, structKid{page: p, mcid: mcid})
	p.op("%s << /MCID %s >> BDC", name(e.Type), strconv.Itoa(mcid))
	p.marked = append(p.marked, true)
}

// MarkedDepth is how many marked contents are open.
func (p *Page) MarkedDepth() int { return len(p.marked) }

// Annot is a link on a page.
type Annot struct {
	X, Y, W, H float64
	URI        string
	Dest       *Dest
	// Contents is the link's description (what a screen reader says of
	// it, beside its text).
	Contents string
	elem     *StructElem
	obj      int
	parent   int // StructParent
}

// Dest is a place in the document: a page and a y down it.
type Dest struct {
	Page *Page
	Y    float64
}

// LinkURI puts a link to uri over a rectangle.
func (p *Page) LinkURI(x, y, w, h float64, uri string) *Annot {
	a := &Annot{X: x, Y: y, W: w, H: h, URI: uri}
	p.annots = append(p.annots, a)
	return a
}

// LinkDest puts a link to a place in the document over a rectangle (the
// place may be set later, until the document is written).
func (p *Page) LinkDest(x, y, w, h float64, dest *Dest) *Annot {
	a := &Annot{X: x, Y: y, W: w, H: h, Dest: dest}
	p.annots = append(p.annots, a)
	return a
}

// destArray is a destination as the PDF writes it; "" if its page is
// not written.
func (w *writer) destArray(d *Dest) string {
	if d == nil || d.Page == nil || d.Page.obj == 0 || w.d.removed[d.Page] {
		return ""
	}
	return fmt.Sprintf("[%s /XYZ 0 %s null]", ref(d.Page.obj), num(d.Page.H-d.Y))
}

// page writes the page object, its content and annotations.
//
//nolint:gocyclo,funlen // the page dictionary, one optional entry a case
func (w *writer) page(p *Page, parent int, gs map[string]int) {
	content := w.alloc()
	w.stream(content, "", p.content.Bytes(), false)
	var res strings.Builder
	res.WriteString("<< /ProcSet [/PDF /Text /ImageB /ImageC /ImageI]")
	if len(p.fonts) > 0 {
		res.WriteString(" /Font <<")
		for _, n := range sortedKeys(p.fonts) {
			fmt.Fprintf(&res, " /%s %s", n, ref(w.d.fontObj(n)))
		}
		res.WriteString(" >>")
	}
	if len(p.xobjs) > 0 {
		res.WriteString(" /XObject <<")
		for _, n := range sortedKeys(p.xobjs) {
			fmt.Fprintf(&res, " /%s %s", n, ref(w.d.imageObj(n)))
		}
		res.WriteString(" >>")
	}
	if len(p.gs) > 0 {
		res.WriteString(" /ExtGState <<")
		for _, n := range sortedKeys(p.gs) {
			fmt.Fprintf(&res, " /%s %s", n, ref(gs[n]))
		}
		res.WriteString(" >>")
	}
	res.WriteString(" >>")
	var annots []string
	for _, a := range p.annots {
		var action string
		switch {
		case a.URI != "":
			action = "/A << /S /URI /URI " + literal(a.URI) + " >>"
		case a.Dest != nil:
			d := w.destArray(a.Dest)
			if d == "" {
				continue
			}
			action = "/Dest " + d
		default:
			continue
		}
		a.obj = w.alloc()
		extra := ""
		if a.Contents != "" {
			extra += " /Contents " + textString(a.Contents)
		}
		if a.elem != nil && w.d.structs != nil {
			a.parent = w.d.structs.annotParent(a)
			extra += " /StructParent " + strconv.Itoa(a.parent)
		}
		w.obj(a.obj, fmt.Sprintf("<< /Type /Annot /Subtype /Link /Rect [%s %s %s %s] /Border [0 0 0] %s%s >>",
			num(a.X), num(p.H-a.Y-a.H), num(a.X+a.W), num(p.H-a.Y), action, extra))
		annots = append(annots, ref(a.obj))
	}
	var b strings.Builder
	fmt.Fprintf(&b, "<< /Type /Page /Parent %s /MediaBox [0 0 %s %s] /Resources %s /Contents %s",
		ref(parent), num(p.W), num(p.H), res.String(), ref(content))
	if len(annots) > 0 {
		fmt.Fprintf(&b, " /Annots [%s]", strings.Join(annots, " "))
	}
	if w.d.structs != nil {
		fmt.Fprintf(&b, " /StructParents %d /Tabs /S", w.d.structs.pageParent(p))
	}
	b.WriteString(" >>")
	w.obj(p.obj, b.String())
}

func (d *Document) fontObj(res string) int {
	for _, f := range d.fonts {
		if f.res == res {
			return f.obj
		}
	}
	for _, f := range d.stdFonts {
		if f.res == res {
			return f.obj
		}
	}
	return 0
}

func (d *Document) imageObj(res string) int {
	for _, im := range d.images {
		if im.res == res {
			return im.obj
		}
	}
	return 0
}

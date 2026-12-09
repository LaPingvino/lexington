// SPDX-License-Identifier: MIT OR GPL-3.0-or-later

package prose

import (
	"github.com/phpdave11/gofpdf"

	"github.com/LaPingvino/lexington/pdf"
)

// Look is how one block prints, over the PDF's own look (InQuire's
// paragraph styles): a nil Look, and each zero field, is the default.
// Only the PDF reads it; Markdown, DOCX and ODT do not.
type Look struct {
	Size    float64 // the text's size, in points
	Leading float64 // a line's height, in sizes
	Bold    *bool
	Italic  *bool
	Mono    bool
	// Color and Background are RGB; nil: black, none
	Color      *[3]int
	Background *[3]int
	Align      Align
	// SpaceBefore and SpaceAfter are the gaps over and under the block,
	// in points (nil: the default gap over it, none under it)
	SpaceBefore, SpaceAfter *float64
	// IndentLeft and IndentRight are taken off the text's width;
	// IndentFirst is added to the first line's left (negative: hanging)
	IndentLeft, IndentRight, IndentFirst float64
	// Break is where the block starts: on the next page or frame
	Break Break
	// KeepWithNext keeps the block on the page of what follows it
	KeepWithNext bool
}

// SpanLook is how a span prints over its paragraph's look.
type SpanLook struct {
	Size      float64 // points; 0: the paragraph's
	Color     *[3]int
	Underline bool
	Bold      bool
	Italic    bool
	// Rise raises the span by a share of its size (0.35: superscript,
	// -0.15: subscript); its size is then 0.7 of the paragraph's
	Rise float64
}

// Align is a paragraph's alignment.
type Align int

// The alignments (justified text is set as left aligned).
const (
	AlignDefault Align = iota
	AlignLeft
	AlignCenter
	AlignRight
	AlignJustify
)

// Break is a block's start on a new page or frame.
type Break int

// The breaks.
const (
	BreakNone  Break = iota
	BreakPage        // on the next page (none on a page nothing is on yet)
	BreakFrame       // in the next frame of the page (the next page after its last)
)

// Frame is a rectangle on a page, in points from its top left.
type Frame struct {
	X, Y, W, H float64
}

// Placed is what is on a page besides the flowing text: a frame filled
// with a colour, a picture stretched over it, blocks laid out in it
// (never past it: what does not fit is cut).
type Placed struct {
	Frame
	Fill   *[3]int
	Image  *Image
	Blocks []*Block
}

// Layout lays a document out on pages of its own size, its text flowing
// through frames (InQuire's master pages): set, the PDF has no page
// numbers of its own and no title page.
type Layout struct {
	// W and H are the pages' size, in points.
	W, H float64
	// Frames are the frames page n (from 1) flows text into, in order;
	// none is the page inside an inch's margin.
	Frames func(n int) []Frame
	// Under is what page n has under its text (a master's background,
	// fixed text that does not need the page count).
	Under func(n int) []Placed
	// Over is what page n has over its text, laid out when the number of
	// pages is known (running feet with the page count).
	Over func(n, pages int) []Placed
	// Overflow is told when text did not fit page n's frames and went on
	// to the next page without a break asking for it (a slide too full).
	Overflow func(n int)
}

// startPage sets the page's first frame and draws what is under its
// text.
func (p *pdfWriter) startPage() {
	l := p.doc.Layout
	if l == nil {
		return
	}
	n := p.d.PageNo()
	p.frames = nil
	if l.Frames != nil {
		p.frames = l.Frames(n)
	}
	if len(p.frames) == 0 {
		p.frames = []Frame{{72, 72, l.W - 144, l.H - 144}}
	}
	p.frame = 0
	p.setFrame(p.frames[0])
	p.pageFresh = true
	if l.Under != nil {
		p.place(l.Under(n))
	}
}

func (p *pdfWriter) setFrame(f Frame) {
	p.left, p.right, p.top, p.bottom = f.X, f.X+f.W, f.Y, f.Y+f.H
	p.y, p.atTop = p.top, true
}

// advance goes on in the next frame, or on the next page after the
// page's last; asked tells whether a break asked for it (else the text
// overflowed).
func (p *pdfWriter) advance(asked bool) {
	if p.doc.Layout == nil {
		p.newPage()
		return
	}
	p.finishPage() // this frame's notes at its foot
	if p.frame+1 < len(p.frames) {
		p.frame++
		p.setFrame(p.frames[p.frame])
		return
	}
	if !asked && p.doc.Layout.Overflow != nil {
		p.doc.Layout.Overflow(p.d.PageNo())
	}
	p.newPage()
}

// breakBefore starts a block where its look says.
func (p *pdfWriter) breakBefore(l *Look) {
	if l == nil || p.collect != nil || p.fixed {
		return
	}
	switch l.Break {
	case BreakPage:
		if p.doc.Layout == nil && !p.atTop || p.doc.Layout != nil && !p.pageFresh {
			p.newPage()
		}
	case BreakFrame:
		p.advance(true)
	}
}

// place lays out what is placed on a page, each in its frame, the
// flowing text's place kept.
func (p *pdfWriter) place(ps []Placed) {
	if len(ps) == 0 {
		return
	}
	saved := [6]float64{p.left, p.right, p.top, p.bottom, p.y, 0}
	atTop, fixed, fresh := p.atTop, p.fixed, p.pageFresh
	p.fixed = true
	for _, pl := range ps {
		if pl.Fill != nil {
			p.d.SetFillColor(pl.Fill[0], pl.Fill[1], pl.Fill[2])
			p.d.Rect(pl.X, pl.Y, pl.W, pl.H, "F")
		}
		if pl.Image != nil {
			if pc := p.pic(pl.Image); pc.err == nil {
				pdf.DrawImage(p.d, pc.name, pl.X, pl.Y, pl.W, pl.H)
			}
		}
		if len(pl.Blocks) > 0 {
			p.setFrame(pl.Frame)
			p.blocks(pl.Blocks, 0, false)
		}
	}
	p.left, p.right, p.top, p.bottom, p.y = saved[0], saved[1], saved[2], saved[3], saved[4]
	p.atTop, p.fixed, p.pageFresh = atTop, fixed, fresh
}

// overPages lays out what is over each page's text.
func (p *pdfWriter) overPages() {
	l := p.doc.Layout
	if l == nil || l.Over == nil {
		return
	}
	n := p.d.PageCount()
	for i := 1; i <= n; i++ {
		p.d.SetPage(i)
		p.place(l.Over(i, n))
	}
}

// looked is the base style with a block's look over it.
func looked(base style, l *Look) style {
	if l == nil {
		return base
	}
	if l.Size > 0 {
		base.size = l.Size
	}
	if l.Leading > 0 {
		base.lead = l.Leading
	}
	if l.Bold != nil {
		base.bold = *l.Bold
	}
	if l.Italic != nil {
		base.italic = *l.Italic
	}
	if l.Mono {
		base.mono = true
	}
	if l.Color != nil {
		base.color = *l.Color
	}
	if l.Background != nil {
		base.bg, base.hasBg = *l.Background, true
	}
	return base
}

// spanLooked is a span's style with its look over it.
func spanLooked(st style, l *SpanLook) style {
	if l == nil {
		return st
	}
	if l.Size > 0 {
		st.size = l.Size
	}
	if l.Color != nil {
		st.color = *l.Color
	}
	st.underline = st.underline || l.Underline
	st.bold = st.bold || l.Bold
	st.italic = st.italic || l.Italic
	if l.Rise != 0 {
		st.rise = st.size * l.Rise
		st.size *= 0.7
	}
	return st
}

// gapBefore is the gap over a block: its look's, else def.
func gapBefore(l *Look, def float64) float64 {
	if l != nil && l.SpaceBefore != nil {
		return *l.SpaceBefore
	}
	return def
}

// gapAfter puts the gap a block's look wants under it.
func (p *pdfWriter) gapAfter(l *Look) {
	if l != nil && l.SpaceAfter != nil {
		p.gap(*l.SpaceAfter)
	}
}

// alignOf is the alignment a look gives (left by default).
func alignOf(l *Look) align {
	if l == nil {
		return alignLeft
	}
	switch l.Align {
	case AlignCenter:
		return alignCenter
	case AlignRight:
		return alignRight
	}
	return alignLeft
}

// indents are the block's left and right edges and its first line's
// indent, by its look.
func indents(l *Look, left, right float64) (float64, float64, float64) {
	if l == nil {
		return left, right, 0
	}
	return left + l.IndentLeft, right - l.IndentRight, l.IndentFirst
}

// shifted draws dx further right: the lines of a block that went on to
// another frame, laid out for the first.
type shifted struct {
	pdf.Drawer
	dx float64
}

func (s shifted) SetXY(x, y float64) { s.Drawer.SetXY(x+s.dx, y) }
func (s shifted) SetX(x float64)     { s.Drawer.SetX(x + s.dx) }
func (s shifted) GetX() float64      { return s.Drawer.GetX() - s.dx }
func (s shifted) Rect(x, y, w, h float64, st string) {
	s.Drawer.Rect(x+s.dx, y, w, h, st)
}
func (s shifted) Link(x, y, w, h float64, link int) { s.Drawer.Link(x+s.dx, y, w, h, link) }
func (s shifted) LinkString(x, y, w, h float64, url string) {
	s.Drawer.LinkString(x+s.dx, y, w, h, url)
}
func (s shifted) ImageOptions(name string, x, y, w, h float64, flow bool, o gofpdf.ImageOptions, link int, url string) {
	s.Drawer.ImageOptions(name, x+s.dx, y, w, h, flow, o, link, url)
}

package pdf

import (
	"image"
	"image/color"
	"io"
	"slices"
)

// Drawer is what Lexington's PDF writers draw with: a Doc, or a
// Recorder, which draws on a Doc and keeps what it drew (a Drawing), so
// that a program can show the pages without reading the PDF.
type Drawer interface {
	AddPage()
	AddUTF8FontFromBytes(family, style string, b []byte)
	SetFont(family, style string, size float64)
	GetFontSize() (pt, unit float64)
	GetStringWidth(s string) float64
	GetStringSymbolWidth(s string) int
	SplitText(text string, w float64) []string
	UnicodeTranslatorFromDescriptor(cp string) func(string) string

	Cell(w, h float64, text string)
	CellFormat(w, h float64, text, border string, ln int, align string, fill bool, link int, linkURL string)
	MultiCell(w, h float64, text, border, align string, fill bool)
	Write(h float64, text string)
	Ln(h float64)
	Rect(x, y, w, h float64, style string)
	RegisterImage(name string, img image.Image, data []byte)
	PlaceImage(name string, x, y, w, h float64)

	SetTextColor(r, g, b int)
	SetFillColor(r, g, b int)
	SetDrawColor(r, g, b int)
	SetLineWidth(w float64)
	SetAlpha(alpha float64, blend string)
	// SetTextRenderingMode 3 prints text invisible (to be read, not seen)
	SetTextRenderingMode(mode int)
	// RawWriteStr writes to the page's content as it is (marked content)
	RawWriteStr(s string)

	GetX() float64
	GetY() float64
	SetX(x float64)
	SetY(y float64)
	SetXY(x, y float64)
	GetMargins() (left, top, right, bottom float64)
	SetMargins(left, top, right float64)
	SetLeftMargin(m float64)
	SetRightMargin(m float64)
	GetCellMargin() float64
	SetCellMargin(m float64)
	GetAutoPageBreak() (auto bool, margin float64)
	SetAutoPageBreak(auto bool, margin float64)
	GetPageSize() (w, h float64)
	PageNo() int
	PageCount() int
	SetPage(n int)

	SetHeaderFuncMode(f func(), home bool)
	SetAcceptPageBreakFunc(f func() bool)
	Bookmark(text string, level int, y float64)
	AddLink() int
	SetLink(link int, y float64, page int)
	Link(x, y, w, h float64, link int)
	LinkString(x, y, w, h float64, url string)
	SetTitle(title string, utf8 bool)
	Output(w io.Writer) error
}

var (
	_ Drawer = (*Doc)(nil)
	_ Drawer = (*Recorder)(nil)
)

// Drawing is a document's pages as a Recorder saw them drawn. Lengths
// are in points, from the page's top left corner.
type Drawing struct {
	Pages []DrawnPage
	// Fonts are the fonts' files by their key (Text.Font): the family in
	// lower case and the style, "B", "I" or "BI" ("courierprimeBI"). The
	// standard fonts (courier, helvetica, times) have none.
	Fonts map[string][]byte
	// Images are the pictures drawn (Image marks), by their name.
	Images map[string]image.Image
	// Next, in a drawing a Resume stopped, is the start of the page it
	// stopped before.
	Next *PageStart
}

// DrawnPage is a page: its size and what is drawn on it, in the order
// drawn (a band multiplied over text comes after the text).
type DrawnPage struct {
	// Number is the page's number in the PDF made (from 1); a PDF of
	// revised pages only leaves the others out of Pages.
	Number        int
	Width, Height float64
	Marks         []Mark
	// Start is where the page's text starts in the script: a screenplay's
	// pages can be drawn again from it (Resume). First and Last are the
	// script's lines printed on it (lex.Line.Source: the script parsed
	// with fountain.ParseLines; 0 if none is known).
	Start       PageStart
	First, Last int
	// Links are the page's links, in the order made: not marks (a link
	// does not change how the page looks).
	Links []Link
}

// Link is a clickable area of a page (X, Y its top left corner, in
// points from the page's): to an address (URL), or a place in the
// document (Page, from 1, and Y down it, in points; DestY). Page is 0
// for an address, and for a place never set (SetLink).
type Link struct {
	X, Y, W, H float64
	URL        string
	Page       int
	DestY      float64
	id         int // the internal link's (AddLink), resolved by Drawing
}

// A Mark is a Text, a Box or an Image.
type Mark interface{ mark() }

// Paint is how a mark is painted: its opacity and blend mode ("Normal",
// "Multiply"), as SetAlpha set them.
type Paint struct {
	Alpha float64
	Blend string
}

// Text is a run of text as placed: X and Y the start of its baseline;
// the text in the order it reads on the page (a right-to-left line is
// in visual order already) and the characters printed (the Hebrew
// presentation forms), in UTF-8 also for a standard font.
type Text struct {
	X, Y  float64
	Font  string  // the key of its font in the Drawing's Fonts
	Size  float64 // in points
	Width float64 // as measured
	Color color.RGBA
	Paint
	Text string
}

// Box is a rectangle filled, stroked (its outline LineWidth wide, on the
// edges) or both; a cell's border and an underline are boxes too.
type Box struct {
	X, Y, W, H  float64
	Fill        bool
	FillColor   color.RGBA
	Stroke      bool
	StrokeColor color.RGBA
	LineWidth   float64
	Paint
}

// Image is a picture placed in the rectangle X, Y, W, H (its top left
// corner and size, in points): Name is its key in the Drawing's Images.
type Image struct {
	X, Y, W, H float64
	Name       string
	Paint
}

func (Text) mark()  {}
func (Box) mark()   {}
func (Image) mark() {}

// Recorder is a Doc that records what is drawn, page by page: where text
// and boxes landed, the pictures, the links.
type Recorder struct {
	*Doc
}

// NewRecorder records what is drawn on d from now on: make it before
// adding fonts or pages.
func NewRecorder(d *Doc) *Recorder {
	d.record = true
	d.drawing = Drawing{Fonts: map[string][]byte{}, Images: map[string]image.Image{}}
	return &Recorder{Doc: d}
}

// Drawing is what was drawn, a page for each of the PDF's.
func (r *Recorder) Drawing() Drawing {
	d := r.drawing
	r.recorded(r.PageCount())
	d.Pages = slices.Clone(r.drawing.Pages[:r.PageCount()])
	for i := range d.Pages {
		links := slices.Clone(d.Pages[i].Links)
		for j, l := range links {
			if l.id != 0 {
				dest := r.dests[l.id]
				links[j].Page, links[j].DestY = dest.Page, dest.DestY
			}
		}
		d.Pages[i].Links = links
	}
	return d
}

// recorded is the recorded page n (from 1), and those before it.
func (d *Doc) recorded(n int) *DrawnPage {
	for len(d.drawing.Pages) < n {
		d.drawing.Pages = append(d.drawing.Pages, DrawnPage{Number: len(d.drawing.Pages) + 1,
			Width: d.defW, Height: d.defH})
	}
	if n < 1 {
		return nil
	}
	return &d.drawing.Pages[n-1]
}

func (d *Doc) add(m Mark) {
	if p := d.recorded(d.page); p != nil {
		p.Marks = append(p.Marks, m)
	}
}

func rgbaOf(c [3]uint8) color.RGBA { return color.RGBA{c[0], c[1], c[2], 255} }

func (d *Doc) paint() Paint { return Paint{Alpha: d.alpha, Blend: d.blend} }

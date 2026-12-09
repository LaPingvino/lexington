package pdf

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"io"
	"math"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/text/encoding/charmap"

	ipdf "github.com/LaPingvino/lexington/internal/pdf"
	"github.com/LaPingvino/lexington/pdfw"
)

// Doc is a PDF laid out as Lexington's writers lay out their pages: a
// page cursor, margins, cells and their text (Cell, MultiCell, Write),
// page breaks when the text reaches the bottom margin, in a unit of the
// writer's choice. It is the layout gofpdf gave them, on Lexington's own
// PDF writer (pdfw), measured and placed as gofpdf did, so that a page
// comes out as it always did; it records what it draws when asked
// (NewRecorder), so that a program can show the pages without reading
// the PDF.
//
// Fonts are the PDF's standard ones (courier, helvetica, times,
// zapfdingbats; their text in code page 1252) and fonts added from
// files (AddUTF8FontFromBytes), embedded and subset. A character the
// current font has not got prints in the font Fallback finds for it, if
// it is set (a font of the computer's, say): measured and printed in
// that font.
type Doc struct {
	pdf  *pdfw.Document
	k    float64 // points in a unit
	defW float64 // the paper, in points
	defH float64
	page int // current page, from 1
	x, y float64
	w, h float64 // the current page's size, in the unit

	lMargin, tMargin, rMargin, bMargin, cMargin float64
	autoBreak                                   bool
	breakTrigger                                float64
	lasth                                       float64
	lineWidth                                   float64
	ws                                          float64 // word spacing, a standard font's, in the unit

	fonts           map[string]*cellFont
	font            *cellFont
	family, style   string
	sizePt, size    float64
	underline       bool
	render          int
	draw, fill, txt [3]uint8
	alpha           float64
	blend           string

	header      func()
	headerHome  bool
	inHeader    bool
	footer      func()
	inFooter    bool
	closed      bool
	acceptBreak func() bool

	links         []*pdfw.Dest // internal links, by AddLink's id - 1
	linkPages     []int        // their pages
	contentStates map[*pdfw.Page]*contentState
	images        map[string]*pdfw.Image
	err           error
	created       time.Time

	// Fallback, when set, is a font for a character the current font
	// (a font from a file, of style "", "B", "I" or "BI") has not got;
	// nil if there is none.
	Fallback func(r rune, style string) *pdfw.FontFile

	tags *tagState // when tagged (Tag)

	// recording (NewRecorder)
	record  bool
	drawing Drawing
	dests   map[int]Link
	fbKeys  map[*pdfw.FontFile]string // fallback fonts' keys in the drawing
}

// contentState is what a page's content has set: its colours and line width.
type contentState struct {
	fill, stroke [3]uint8
	lw           float64
	set          bool
}

// cellFont is a font of the Doc.
type cellFont struct {
	key    string
	std    *[256]uint16 // a standard font's widths
	stdPS  string       // its PostScript name
	data   []byte       // a file's
	file   *pdfw.FontFile
	up, ut float64 // underline position and thickness, in thousandths of the size
	asc    float64 // ascent and descent, in thousandths of the size (0 unknown)
	desc   float64
	miss   int // a missing character's width
	cw     map[rune]rawWidth
}

// rawWidth is a character's width as gofpdf's tables had it: 0 for one
// the font has not got, 65535 for one of no width.
type rawWidth struct {
	w    int
	file *pdfw.FontFile // the font that prints it (a fallback's)
	gid  uint16
}

var errNoFont = errors.New("pdf: no font set")

// pagePoints are the papers by name, in points.
var pagePoints = map[string][2]float64{
	"a3": {841.89, 1190.55}, "a4": {595.28, 841.89}, "a5": {420.94, 595.28}, "a6": {297.64, 420.94},
	"a2": {1190.55, 1683.78}, "a1": {1683.78, 2383.94}, "letter": {612, 792}, "legal": {612, 1008},
	"tabloid": {792, 1224},
}

// unitPoints are the units by name.
var unitPoints = map[string]float64{"pt": 1, "point": 1, "mm": 72 / 25.4, "cm": 72 / 2.54, "in": 72, "inch": 72}

// NewDoc is a document as Lexington's writers start one: in orientation
// "P" or "L", on paper size ("Letter", "A4", …), lengths in unit ("pt",
// "mm", "cm", "in"), Lexington its Creator.
func NewDoc(orientation, unit, size string) *Doc {
	d := &Doc{pdf: pdfw.New(), k: 1, fonts: map[string]*cellFont{}, alpha: 1, blend: "Normal",
		contentStates: map[*pdfw.Page]*contentState{}, images: map[string]*pdfw.Image{}, created: time.Now()}
	if k, ok := unitPoints[strings.ToLower(unit)]; ok {
		d.k = k
	} else {
		d.err = fmt.Errorf("pdf: unit %q unknown", unit)
	}
	pp, ok := pagePoints[strings.ToLower(size)]
	if !ok {
		pp = pagePoints["a4"]
		d.err = fmt.Errorf("pdf: paper %q unknown", size)
	}
	d.defW, d.defH = pp[0], pp[1]
	if strings.HasPrefix(strings.ToUpper(orientation), "L") {
		d.defW, d.defH = d.defH, d.defW
	}
	d.w, d.h = d.defW/d.k, d.defH/d.k
	margin := 28.35 / d.k
	d.SetMargins(margin, margin, margin)
	d.cMargin = margin / 10
	d.lineWidth = .567 / d.k
	d.SetAutoPageBreak(true, 2*margin)
	d.sizePt, d.size = 12, 12/d.k
	d.pdf.Info.Creator = Creator
	d.pdf.Info.Producer = "Lexington"
	if !fixedDate.IsZero() {
		d.created = fixedDate
	}
	return d
}

// NewDocSize is a Doc in points whose pages are w by h points.
func NewDocSize(w, h float64) *Doc {
	d := NewDoc("P", "pt", "a4")
	d.defW, d.defH = w, h
	d.w, d.h = w, h
	return d
}

// PDF is the document being made, as pdfw has it (its metadata, its
// structure when tagged).
func (d *Doc) PDF() *pdfw.Document { return d.pdf }

// Err reports whether something went wrong; Error is what.
func (d *Doc) Err() bool    { return d.err != nil }
func (d *Doc) Error() error { return d.err }

// SetError sets the document's error, if it has none.
func (d *Doc) SetError(err error) {
	if d.err == nil && err != nil {
		d.err = err
	}
}

// GetConversionRatio is points in the document's unit.
func (d *Doc) GetConversionRatio() float64 { return d.k }

// SetCreator, SetAuthor, SetSubject and SetTitle set the metadata.
func (d *Doc) SetCreator(s string, _ bool) { d.pdf.Info.Creator = s }
func (d *Doc) SetAuthor(s string, _ bool)  { d.pdf.Info.Author = s }
func (d *Doc) SetSubject(s string, _ bool) { d.pdf.Info.Subject = s }
func (d *Doc) SetTitle(s string, _ bool)   { d.pdf.Info.Title = s }

// SetCreationDate sets when the document was made (its dates).
func (d *Doc) SetCreationDate(t time.Time) { d.created = t }

func (d *Doc) cur() *pdfw.Page {
	if d.page < 1 || d.page > len(d.pdf.Pages()) {
		return nil
	}
	return d.pdf.Pages()[d.page-1]
}

// state is the current page's content state.
func (d *Doc) state() *contentState {
	p := d.cur()
	s := d.contentStates[p]
	if s == nil {
		s = &contentState{}
		d.contentStates[p] = s
	}
	return s
}

// ensure sets the page's fill and stroke colours and line width as the
// document's are, where they are not.
func (d *Doc) ensure(fill, stroke bool) {
	p, s := d.cur(), d.state()
	if !s.set {
		s.set = true
		s.lw = -1
	}
	if fill && s.fill != d.fill {
		p.SetFillRGB(d.fill[0], d.fill[1], d.fill[2])
		s.fill = d.fill
	}
	if stroke {
		if s.stroke != d.draw {
			p.SetStrokeRGB(d.draw[0], d.draw[1], d.draw[2])
			s.stroke = d.draw
		}
		if s.lw != d.lineWidth {
			p.SetLineWidth(d.lineWidth * d.k)
			s.lw = d.lineWidth
		}
	}
}

// AddPage starts a new page (after the last one), its header drawn.
func (d *Doc) AddPage() {
	if d.err != nil {
		return
	}
	d.page = len(d.pdf.Pages())
	if d.page > 0 && d.footer != nil {
		d.inFooter = true
		d.footer()
		d.inFooter = false
	}
	family, style, size := d.family, d.style, d.sizePt
	if d.underline {
		style += "U"
	}
	lw, dc, fc, tc := d.lineWidth, d.draw, d.fill, d.txt
	d.pdf.AddPage(d.defW, d.defH)
	d.page++
	d.w, d.h = d.defW/d.k, d.defH/d.k
	d.breakTrigger = d.h - d.bMargin
	d.x, d.y = d.lMargin, d.tMargin
	if d.record {
		d.recorded(d.page)
	}
	if d.header != nil {
		d.inHeader = true
		d.header()
		d.inHeader = false
		if d.headerHome {
			d.x, d.y = d.lMargin, d.tMargin
		}
	}
	d.lineWidth, d.draw, d.fill, d.txt = lw, dc, fc, tc
	if family != "" {
		d.SetFont(family, style, size)
	}
}

// SetHeaderFuncMode sets what draws each page's header, and whether the
// cursor goes back to the top left margin after it.
func (d *Doc) SetHeaderFuncMode(f func(), home bool) { d.header, d.headerHome = f, home }

// SetHeaderFunc sets what draws each page's header.
func (d *Doc) SetHeaderFunc(f func()) { d.header = f }

// SetFooterFunc sets what draws each page's footer, when it is done.
func (d *Doc) SetFooterFunc(f func()) { d.footer = f }

// SetAcceptPageBreakFunc sets what decides a page break when a cell
// reaches the bottom margin (else: whether breaks are automatic).
func (d *Doc) SetAcceptPageBreakFunc(f func() bool) { d.acceptBreak = f }

func (d *Doc) accept() bool {
	if d.acceptBreak != nil {
		return d.acceptBreak()
	}
	return d.autoBreak
}

// fontKey is a font's key: its family in lower case and its style.
func fontKey(family, style string) string {
	style = normStyle(style)
	return strings.ToLower(strings.ReplaceAll(family, " ", "#20")) + style
}

// AddFont adds a font's bytes to d (the bytes are not changed; a
// Recorder keeps them as the font's identity in its drawing, so that
// pages drawn with the same font compare equal).
//
// The font added is the file with a character for each of its glyphs
// (glyphCoded), so that shaped text can be printed.
func AddFont(d Drawer, family, style string, b []byte) {
	d.AddUTF8FontFromBytes(family, style, glyphCoded(b).data)
}

// AddUTF8FontFromBytes adds a font file as family in style ("", "B",
// "I", "BI"); it is read when first set.
func (d *Doc) AddUTF8FontFromBytes(family, style string, b []byte) {
	key := fontKey(family, style)
	if _, ok := d.fonts[key]; ok || d.err != nil {
		return
	}
	d.fonts[key] = &cellFont{key: key, data: b}
	if d.record {
		d.drawing.Fonts[key] = b
	}
}

// stdName is the PostScript name of the standard font with key (family
// and style: "helveticaBI"), "" if none is.
func stdName(key string) string {
	if key == "zapfdingbats" {
		return "ZapfDingbats"
	}
	for _, f := range stdFamilies {
		if style, ok := strings.CutPrefix(key, f); ok && (style == "" || style == "B" ||
			style == "I" || style == styleBI) {
			return ipdf.StdName(strings.ToUpper(f[:1])+f[1:], style)
		}
	}
	return ""
}

// helvetica is the standard sans serif's family; stdFamilies are the
// standard fonts' with styles.
const helvetica = "helvetica"

var stdFamilies = strings.Fields("courier " + helvetica + " times")

// styleBI is bold italic; normStyle the style in capitals, "IB" as "BI".
const styleBI = "BI"

func normStyle(style string) string {
	style = strings.ToUpper(style)
	if style == "IB" {
		return styleBI
	}
	return style
}

// noUpperLines takes underline and strikeout out of a style.
var noUpperLines = strings.NewReplacer("U", "", "S", "")

// SetFont sets the font: family ("" the current), style ("", "B", "I",
// "BI", with "U" underlined) and size in points (0 the current).
func (d *Doc) SetFont(family, style string, size float64) {
	if d.err != nil {
		return
	}
	if family == "" {
		family = d.family
	}
	family = strings.ToLower(strings.ReplaceAll(family, " ", "#20"))
	if family == "arial" {
		family = helvetica
	}
	style = strings.ToUpper(style)
	d.underline = strings.Contains(style, "U")
	style = normStyle(noUpperLines.Replace(style))
	if size == 0 {
		size = d.sizePt
	}
	key := family + style
	if family == "zapfdingbats" || family == "symbol" {
		key, style = family, ""
	}
	f, ok := d.fonts[key]
	if !ok {
		ps := stdName(key)
		if ps == "" {
			d.err = fmt.Errorf("pdf: undefined font: %s %s", family, style)
			return
		}
		f = &cellFont{key: key, std: pdfw.StdWidths(ps), stdPS: ps, up: -100, ut: 50}
		d.fonts[key] = f
	}
	if f.std == nil && f.file == nil {
		if !d.load(f) {
			return
		}
	}
	d.font, d.family, d.style = f, family, style
	d.sizePt, d.size = size, size/d.k
}

// load reads a font file added.
func (d *Doc) load(f *cellFont) bool {
	ff, err := pdfw.CachedFont(f.data, 0)
	if err != nil {
		d.err = fmt.Errorf("pdf: font %s: %w", f.key, err)
		return false
	}
	f.file = ff
	f.up, f.ut = math.Round(ff.UnderlinePosition), math.Round(ff.UnderlineThickness)
	f.asc, f.desc = math.Round(ff.Ascent), math.Round(ff.Descent)
	f.miss = int(ff.Width(0))
	f.cw = map[rune]rawWidth{}
	return true
}

// GetFontSize is the font's size in points and in the unit.
func (d *Doc) GetFontSize() (pt, unit float64) { return d.sizePt, d.size }

// raw is a character's width in the current font (a file's), as gofpdf
// had it, and the font and glyph that print it.
func (d *Doc) raw(f *cellFont, r rune) rawWidth {
	if w, ok := f.cw[r]; ok {
		return w
	}
	var out rawWidth
	if gid, ok := f.file.GlyphIndex(r); ok {
		out = rawWidth{file: f.file, gid: gid}
	} else if d.Fallback != nil && !isSpaceOrControl(r) {
		if fb := d.Fallback(r, d.style); fb != nil {
			if gid, ok := fb.GlyphIndex(r); ok {
				out = rawWidth{file: fb, gid: gid}
			}
		}
	}
	if out.file != nil {
		out.w = int(out.file.Width(out.gid))
		if out.w == 0 {
			out.w = 65535
		}
	} else {
		out.file = f.file
	}
	f.cw[r] = out
	return out
}

func isSpaceOrControl(r rune) bool {
	return r < 0x20 || r == 0x7F || r >= 0x80 && r < 0xA0
}

// GetStringSymbolWidth is s's width in thousandths of the font size.
func (d *Doc) GetStringSymbolWidth(s string) int {
	if d.err != nil || d.font == nil {
		return 0
	}
	f := d.font
	if f.std != nil {
		w := 0
		for i := 0; i < len(s); i++ {
			if s[i] == 0 {
				break
			}
			w += int(f.std[s[i]])
		}
		return w
	}
	w := 0
	for _, r := range s {
		switch c := d.raw(f, r).w; {
		case c == 65535:
		case c > 0:
			w += c
		case f.miss != 0:
			w += f.miss
		default:
			w += 500
		}
	}
	return w
}

// GetStringWidth is s's width in the unit.
func (d *Doc) GetStringWidth(s string) float64 {
	return float64(d.GetStringSymbolWidth(s)) * d.size / 1000
}

// cw is a character's width as SplitText counts it.
func (d *Doc) cw(r rune) int {
	f := d.font
	if f.std != nil {
		if r >= 0 && r < 256 {
			return int(f.std[r])
		}
		return 0
	}
	return d.raw(f, r).w
}

// SplitText breaks text into lines w wide at most (as MultiCell would),
// after spaces and Chinese characters, or anywhere in a word too long.
func (d *Doc) SplitText(txt string, w float64) (lines []string) {
	if d.err != nil || d.font == nil {
		return nil
	}
	wmax := int(math.Ceil((w - 2*d.cMargin) * 1000 / d.size))
	s := []rune(txt)
	nb := len(s)
	for nb > 0 && s[nb-1] == '\n' {
		nb--
	}
	s = s[:nb]
	sep, i, j, l := -1, 0, 0, 0
	for i < nb {
		c := s[i]
		l += d.cw(c)
		if isSpace(c) || isChinese(string(c)) {
			sep = i
		}
		if c == '\n' || l > wmax {
			if sep == -1 {
				if i == j {
					i++
				}
				sep = i
			} else {
				i = sep + 1
			}
			lines = append(lines, string(s[j:sep]))
			sep, j, l = -1, i, 0
		} else {
			i++
		}
	}
	if i != j {
		lines = append(lines, string(s[j:i]))
	}
	return lines
}

func isSpace(r rune) bool {
	switch r {
	case '\t', '\n', '\v', '\f', '\r', ' ', 0x85, 0xA0:
		return true
	}
	return r > 0xFF && (r == 0x1680 || r >= 0x2000 && r <= 0x200A || r == 0x2028 || r == 0x2029 ||
		r == 0x202F || r == 0x205F || r == 0x3000)
}

// UnicodeTranslatorFromDescriptor is the translation of UTF-8 text into
// code page 1252 (the only one: cp ""), for the standard fonts: a
// character it has not got becomes '.'.
func (d *Doc) UnicodeTranslatorFromDescriptor(cp string) func(string) string {
	return toCP1252
}

func toCP1252(s string) string {
	enc := charmap.Windows1252
	var b strings.Builder
	for _, r := range s {
		if r < 0x80 {
			b.WriteByte(byte(r))
			continue
		}
		if c, ok := enc.EncodeRune(r); ok && c >= 0x80 {
			b.WriteByte(c)
		} else {
			b.WriteByte('.')
		}
	}
	return b.String()
}

func fromCP1252(s string) string {
	out, err := charmap.Windows1252.NewDecoder().String(s)
	if err != nil {
		return s
	}
	return out
}

// Cell is CellFormat(w, h, text, "", 0, "L", false, 0, "").
func (d *Doc) Cell(w, h float64, text string) { d.CellFormat(w, h, text, "", 0, "L", false, 0, "") }

// CellFormat draws a cell w by h (w 0: to the right margin) from the
// cursor: its fill, its border ("1" all, else of "LTRB"), its text
// aligned by align (L, C, R; T, B, A, middle by default; J the words
// spread), a link over the text (link, AddLink's, or linkURL); then
// the cursor goes to its right (ln 0), the next line's start (1) or
// below it (2). A cell that would cross the bottom margin goes to a new
// page first, when a break is accepted.
//
//nolint:gocyclo,funlen // gofpdf's layout, ported as it is so that the pages stay the same
func (d *Doc) CellFormat(w, h float64, text, border string, ln int, align string, fill bool, link int, linkURL string) {
	if d.err != nil {
		return
	}
	if d.font == nil {
		d.err = errNoFont
		return
	}
	border = strings.ToUpper(border)
	if d.y+h > d.breakTrigger && !d.inHeader && !d.inFooter && d.accept() {
		x, ws := d.x, d.ws
		d.AddPage()
		if d.err != nil {
			return
		}
		d.x, d.ws = x, ws
	}
	if w == 0 {
		w = d.w - d.rMargin - d.x
	}
	if fill || border == "1" {
		style := "D"
		if fill {
			style = "F"
			if border == "1" {
				style = "FD"
			}
		}
		d.Rect(d.x, d.y, w, h, style)
	}
	if border != "" && border != "1" {
		x, y := d.x, d.y
		if strings.Contains(border, "L") {
			d.line(x, y, x, y+h)
		}
		if strings.Contains(border, "T") {
			d.line(x, y, x+w, y)
		}
		if strings.Contains(border, "R") {
			d.line(x+w, y, x+w, y+h)
		}
		if strings.Contains(border, "B") {
			d.line(x, y+h, x+w, y+h)
		}
	}
	if text != "" {
		d.cellText(w, h, text, align, link, linkURL)
	}
	d.lasth = h
	if ln > 0 {
		d.y += h
		if ln == 1 {
			d.x = d.lMargin
		}
	} else {
		d.x += w
	}
}

// cellText prints a cell's text.
//
//nolint:gocyclo,funlen // gofpdf's layout, ported as it is so that the pages stay the same
func (d *Doc) cellText(w, h float64, text, align string, link int, linkURL string) {
	sw := d.GetStringWidth(text)
	var dx, dy float64
	switch {
	case strings.Contains(align, "R"):
		dx = w - d.cMargin - sw
	case strings.Contains(align, "C"):
		dx = (w - sw) / 2
	default:
		dx = d.cMargin
	}
	switch {
	case strings.Contains(align, "T"):
		dy = (d.size - h) / 2
	case strings.Contains(align, "B"):
		dy = (h - d.size) / 2
	case strings.Contains(align, "A"):
		descent := -0.19 * d.size
		if f := d.font; f.std == nil && f.desc != 0 {
			descent = f.desc * d.size / (f.asc - f.desc)
		}
		dy = (h-d.size)/2 - descent
	}
	p := d.cur()
	d.ensure(true, false)
	colored := d.txt != d.fill
	if colored {
		p.Save()
		p.SetFillRGB(d.txt[0], d.txt[1], d.txt[2])
	}
	base := d.y + dy + .5*h + .3*d.size
	x := d.x + dx
	if d.font.std == nil && align == "J" {
		base = d.y + .5*h + .3*d.size
		d.justified(w, x, base, text)
	} else {
		d.show(x, base, text, sw)
	}
	if d.underline {
		f := d.font
		uw := sw + d.ws*float64(strings.Count(text, " "))
		uy := base - f.up/1000*d.size
		uh := f.ut / 1000 * d.size
		d.content(false, func() { p.Rect(x*d.k, uy*d.k, uw*d.k, uh*d.k, pdfw.Fill) })
		if d.record {
			d.add(Box{X: x * d.k, Y: uy * d.k, W: sw * d.k, H: uh * d.k, Fill: true,
				FillColor: rgbaOf(d.txt), Paint: d.paint()})
		}
	}
	if colored {
		p.Restore()
	}
	if link > 0 || linkURL != "" {
		d.newLink(x, d.y+dy+.5*h-.5*d.size, sw, d.size, link, linkURL, d.render != 3 && d.render != 7)
	}
}

func (d *Doc) textOptions() pdfw.TextOptions {
	return pdfw.TextOptions{Render: d.render, WordSpacing: d.ws * d.k}
}

// show prints text from x on the baseline y, in its runs of fonts.
func (d *Doc) show(x, y float64, text string, width float64) {
	p := d.cur()
	f := d.font
	if d.linking() != nil && d.render != 3 && d.render != 7 {
		d.tags.link.WriteString(text)
	}
	if f.std != nil {
		d.content(true, func() {
			p.ShowStd(d.pdf.StdFont(f.stdPS), d.sizePt, x*d.k, y*d.k, text, d.textOptions())
		})
		if d.record && d.render != 3 && d.render != 7 {
			d.add(Text{X: x * d.k, Y: y * d.k, Font: f.key, Size: d.sizePt,
				Width: (width + d.ws*float64(strings.Count(text, " "))) * d.k,
				Color: rgbaOf(d.txt), Paint: d.paint(), Text: fromCP1252(text)})
		}
		return
	}
	at := x
	for _, run := range d.runs(text) {
		pf := d.pdf.AddFont(run.file)
		d.content(true, func() { p.ShowGlyphs(pf, d.sizePt, at*d.k, y*d.k, run.glyphs, d.textOptions()) })
		if d.record && d.render != 3 && d.render != 7 {
			key := f.key
			if run.file != f.file {
				key = d.fallbackKey(run.file)
			}
			d.add(Text{X: at * d.k, Y: y * d.k, Font: key, Size: d.sizePt, Width: run.width * d.size / 1000 * d.k,
				Color: rgbaOf(d.txt), Paint: d.paint(), Text: run.text})
		}
		at += run.width * d.size / 1000
	}
}

// fallbackKey is a fallback font's key in the drawing (its file in its
// Fonts).
func (d *Doc) fallbackKey(ff *pdfw.FontFile) string {
	if k, ok := d.fbKeys[ff]; ok {
		return k
	}
	if d.fbKeys == nil {
		d.fbKeys = map[*pdfw.FontFile]string{}
	}
	data, _ := ff.Data()
	k := "fallback#" + ff.PostScriptName
	for n := 2; d.drawing.Fonts[k] != nil; n++ {
		k = fmt.Sprintf("fallback#%s#%d", ff.PostScriptName, n)
	}
	d.drawing.Fonts[k] = data
	d.fbKeys[ff] = k
	return k
}

// textRun is a run of a text in one font file.
type textRun struct {
	file   *pdfw.FontFile
	glyphs []pdfw.Glyph
	text   string
	width  float64 // in thousandths of the size
}

// runs are text's runs of fonts: the current font's, a fallback's.
func (d *Doc) runs(text string) []textRun {
	f := d.font
	var out []textRun
	var cur *textRun
	start := 0
	for i, r := range text {
		rw := d.raw(f, r)
		file := rw.file
		if cur == nil || cur.file != file {
			if cur != nil {
				cur.text = text[start:i]
				out = append(out, *cur)
			}
			cur, start = &textRun{file: file}, i
		}
		g := pdfw.Glyph{ID: rw.gid, Text: string(r)}
		switch {
		case rw.w == 65535:
		case rw.w > 0:
			g.Advance = float64(rw.w)
		default:
			g.Advance = float64(f.miss)
		}
		cur.glyphs = append(cur.glyphs, g)
		cur.width += g.Advance
	}
	if cur != nil {
		cur.text = text[start:]
		out = append(out, *cur)
	}
	return out
}

// justified prints a line of a font from a file, its words spread over
// the cell w wide (gofpdf's TJ with a shift after each space).
func (d *Doc) justified(w, x, y float64, text string) {
	wmax := int(math.Ceil((w - 2*d.cMargin) * 1000 / d.size))
	words := strings.Split(text, " ")
	shift := 0.0
	if len(words) > 1 {
		shift = float64(wmax-d.GetStringSymbolWidth(text)) / float64(len(words)-1)
	}
	at := x
	space := d.GetStringWidth(" ")
	for i, word := range words {
		ww := d.GetStringWidth(word)
		if word != "" {
			d.show(at, y, word, ww)
		}
		at += ww
		if i+1 < len(words) {
			at += space + shift/1000*d.size
		}
	}
}

// line strokes a line in the unit, and records it as the box it covers.
func (d *Doc) line(x1, y1, x2, y2 float64) {
	d.ensure(false, true)
	d.content(false, func() { d.cur().Line(x1*d.k, y1*d.k, x2*d.k, y2*d.k) })
	if d.record {
		lw := d.lineWidth
		x, y, w, h := x1-lw/2, y1, lw, y2-y1
		if y1 == y2 {
			x, y, w, h = x1, y1-lw/2, x2-x1, lw
		}
		k := d.k
		d.add(Box{X: x * k, Y: y * k, W: w * k, H: h * k, Fill: true, FillColor: rgbaOf(d.draw), Paint: d.paint()})
	}
}

// Rect draws a rectangle: style "F" filled, "FD" (or "DF", "B") filled
// and stroked, else stroked.
func (d *Doc) Rect(x, y, w, h float64, style string) {
	if d.err != nil || d.cur() == nil {
		return
	}
	style = strings.ToUpper(style)
	var paint pdfw.Paint
	switch style {
	case "F":
		paint = pdfw.Fill
	case "FD", "DF", "B":
		paint = pdfw.Fill | pdfw.Stroke
	default:
		paint = pdfw.Stroke
	}
	d.ensure(paint&pdfw.Fill != 0, paint&pdfw.Stroke != 0)
	d.content(false, func() { d.cur().Rect(x*d.k, y*d.k, w*d.k, h*d.k, paint) })
	if d.record {
		k := d.k
		d.add(Box{X: x * k, Y: y * k, W: w * k, H: h * k, Fill: paint&pdfw.Fill != 0, FillColor: rgbaOf(d.fill),
			Stroke: paint&pdfw.Stroke != 0, StrokeColor: rgbaOf(d.draw), LineWidth: d.lineWidth * k, Paint: d.paint()})
	}
}

// MultiCell prints text in lines w wide (0: to the right margin), h
// high, broken after spaces (or Chinese characters, or in a word too
// long), aligned by align ("" justified: J); border and fill as
// CellFormat's around the whole.
//
//nolint:gocyclo,funlen // gofpdf's layout, ported as it is so that the pages stay the same
func (d *Doc) MultiCell(w, h float64, text, border, align string, fill bool) {
	if d.err != nil || d.font == nil {
		if d.font == nil {
			d.SetError(errNoFont)
		}
		return
	}
	if align == "" {
		align = "J"
	}
	if w == 0 {
		w = d.w - d.rMargin - d.x
	}
	utf := d.font.std == nil
	wmax := int(math.Ceil((w - 2*d.cMargin) * 1000 / d.size))
	cs := d.chars(strings.ReplaceAll(text, "\r", ""))
	nb := len(cs)
	if utf {
		for nb > 0 && cs[nb-1] == "\n" {
			nb--
		}
	} else if nb > 0 && cs[nb-1] == "\n" {
		nb--
	}
	cs = cs[:nb]
	part := func(a, b int) string { return strings.Join(cs[a:b], "") }
	b, b2 := "0", ""
	if border != "" {
		if border == "1" {
			border, b, b2 = "LTRB", "LRT", "LR"
		} else {
			if strings.Contains(border, "L") {
				b2 += "L"
			}
			if strings.Contains(border, "R") {
				b2 += "R"
			}
			b = b2
			if strings.Contains(border, "T") {
				b = b2 + "T"
			}
		}
	}
	noSpacing := func() { d.ws = 0 }
	widths := map[string]int{}
	sep, i, j, l, ls, ns, nl := -1, 0, 0, 0, 0, 0, 1
	for i < nb {
		c := cs[i]
		if c == "\n" {
			noSpacing()
			a := align
			if utf && a == "J" {
				a = "L"
			}
			d.CellFormat(w, h, part(j, i), b, 2, a, fill, 0, "")
			i++
			sep, j, l, ns = -1, i, 0, 0
			nl++
			if border != "" && nl == 2 {
				b = b2
			}
			continue
		}
		if c == " " || isChinese(c) {
			sep, ls = i, l
			ns++
		}
		cw, ok := widths[c]
		if !ok {
			cw = d.GetStringSymbolWidth(c)
			widths[c] = cw
		}
		l += cw
		if l > wmax {
			if sep == -1 {
				if i == j {
					i++
				}
				noSpacing()
				d.CellFormat(w, h, part(j, i), b, 2, align, fill, 0, "")
			} else {
				if align == "J" && !utf {
					d.ws = 0
					if ns > 1 {
						d.ws = float64((wmax-ls)/1000) * d.size / float64(ns-1)
					}
				}
				d.CellFormat(w, h, part(j, sep), b, 2, align, fill, 0, "")
				i = sep + 1
			}
			sep, j, l, ns = -1, i, 0, 0
			nl++
			if border != "" && nl == 2 {
				b = b2
			}
		} else {
			i++
		}
	}
	noSpacing()
	if border != "" && strings.Contains(border, "B") {
		b += "B"
	}
	if utf && align == "J" {
		align = ""
	}
	d.CellFormat(w, h, part(j, i), b, 2, align, fill, 0, "")
	d.x = d.lMargin
}

// chars are the text's characters as counted: runes in a font from a
// file, bytes in a standard one.
func (d *Doc) chars(s string) []string {
	var cs []string
	if d.font.std == nil {
		for _, c := range s {
			cs = append(cs, string(c))
		}
		return cs
	}
	for i := 0; i < len(s); i++ {
		cs = append(cs, s[i:i+1])
	}
	return cs
}

// chineseRanges are the characters gofpdf's MultiCell may break after
// (CJK radicals, kana, Han, Yi, Hangul, compatibility and full-width
// forms).
var chineseRanges = [][2]rune{{0x2E80, 0x2FDF}, {0x2FF0, 0x2FFF}, {0x3000, 0x9FFF}, {0xA000, 0xA4FF},
	{0xAC00, 0xD7AF}, {0xF900, 0xFAFF}, {0xFE30, 0xFE4F}, {0xFF00, 0xFFEF}}

// isChinese is gofpdf's test of a character MultiCell may break after.
func isChinese(c string) bool {
	r, n := utf8.DecodeRuneInString(c)
	if n == 0 {
		return false
	}
	for _, rg := range chineseRanges {
		if r >= rg[0] && r <= rg[1] {
			return true
		}
	}
	return false
}

// Write prints text from the cursor as flowing text h high, wrapping at
// the right margin to the left one.
//
//nolint:gocyclo,funlen // gofpdf's layout, ported as it is so that the pages stay the same
func (d *Doc) Write(h float64, text string) {
	if d.err != nil || d.font == nil {
		if d.font == nil {
			d.SetError(errNoFont)
		}
		return
	}
	left, right, cm := d.lMargin, d.rMargin, d.cMargin
	w := d.w - right - d.x
	wmax := (w - 2*cm) * 1000 / d.size
	s := strings.ReplaceAll(text, "\r", "")
	cs := d.chars(s)
	nb := len(cs)
	utf := d.font.std == nil
	if utf && nb == 1 && s == " " {
		d.x += d.GetStringWidth(s)
		return
	}
	part := func(a, b int) string { return strings.Join(cs[a:b], "") }
	widths := map[string]float64{}
	width := func(c string) float64 {
		if v, ok := widths[c]; ok {
			return v
		}
		v := float64(d.GetStringSymbolWidth(c))
		if v == 0 && utf {
			v = 65535 // a zero-width mark: gofpdf's Write counts its marker
		}
		widths[c] = v
		return v
	}
	sep, i, j, l, nl := -1, 0, 0, 0.0, 1
	firstLine := func() {
		if nl == 1 {
			d.x = left
			w = d.w - right - d.x
			wmax = (w - 2*cm) * 1000 / d.size
		}
	}
	for i < nb {
		c := cs[i]
		if c == "\n" {
			d.CellFormat(w, h, part(j, i), "", 2, "", false, 0, "")
			i++
			sep, j, l = -1, i, 0
			firstLine()
			nl++
			continue
		}
		if c == " " {
			sep = i
		}
		l += width(c)
		if l > wmax {
			if sep == -1 {
				if d.x > left {
					d.x, d.y = left, d.y+h
					w = d.w - right - d.x
					wmax = (w - 2*cm) * 1000 / d.size
					i++
					nl++
					continue
				}
				if i == j {
					i++
				}
				d.CellFormat(w, h, part(j, i), "", 2, "", false, 0, "")
			} else {
				d.CellFormat(w, h, part(j, sep), "", 2, "", false, 0, "")
				i = sep + 1
			}
			sep, j, l = -1, i, 0
			firstLine()
			nl++
		} else {
			i++
		}
	}
	if i != j {
		d.CellFormat(l/1000*d.size, h, part(j, nb), "", 0, "", false, 0, "")
	}
}

// Text prints text with its baseline's start at x, y.
func (d *Doc) Text(x, y float64, text string) {
	if d.err != nil || d.font == nil || d.cur() == nil {
		return
	}
	p := d.cur()
	d.ensure(true, false)
	colored := d.txt != d.fill
	if colored {
		p.Save()
		p.SetFillRGB(d.txt[0], d.txt[1], d.txt[2])
	}
	d.show(x, y, text, d.GetStringWidth(text))
	if colored {
		p.Restore()
	}
}

// Ln moves the cursor to the next line's start, h below (h < 0: the last
// cell's height).
func (d *Doc) Ln(h float64) {
	d.x = d.lMargin
	if h < 0 {
		d.y += d.lasth
	} else {
		d.y += h
	}
}

// SetTextColor, SetFillColor and SetDrawColor set the colours of text,
// fills and strokes.
// The fill and stroke colours and the line width are set in the page's
// content at once, as gofpdf set them.
func (d *Doc) SetTextColor(r, g, b int) { d.txt = rgb8(r, g, b) }
func (d *Doc) SetFillColor(r, g, b int) {
	d.fill = rgb8(r, g, b)
	if p := d.cur(); p != nil && d.err == nil {
		p.SetFillRGB(d.fill[0], d.fill[1], d.fill[2])
		d.state().fill = d.fill
	}
}
func (d *Doc) SetDrawColor(r, g, b int) {
	d.draw = rgb8(r, g, b)
	if p := d.cur(); p != nil && d.err == nil {
		p.SetStrokeRGB(d.draw[0], d.draw[1], d.draw[2])
		d.state().stroke = d.draw
	}
}

// GetTextColor, GetFillColor and GetDrawColor are the colours.
func (d *Doc) GetTextColor() (int, int, int) { return int(d.txt[0]), int(d.txt[1]), int(d.txt[2]) }
func (d *Doc) GetFillColor() (int, int, int) { return int(d.fill[0]), int(d.fill[1]), int(d.fill[2]) }
func (d *Doc) GetDrawColor() (int, int, int) { return int(d.draw[0]), int(d.draw[1]), int(d.draw[2]) }

func rgb8(r, g, b int) [3]uint8 {
	c := func(v int) uint8 { return uint8(min(max(v, 0), 255)) }
	return [3]uint8{c(r), c(g), c(b)}
}

// SetLineWidth sets the strokes' width; GetLineWidth is it.
func (d *Doc) SetLineWidth(w float64) {
	d.lineWidth = w
	if p := d.cur(); p != nil && d.err == nil {
		s := d.state()
		if !s.set {
			s.set, s.lw = true, -1
		}
		p.SetLineWidth(w * d.k)
		s.lw = w
	}
}
func (d *Doc) GetLineWidth() float64 { return d.lineWidth }

// SetAlpha sets the opacity and blend mode of what is drawn next on the
// page.
func (d *Doc) SetAlpha(alpha float64, blend string) {
	if d.err != nil {
		return
	}
	if blend == "" {
		blend = "Normal"
	}
	d.alpha, d.blend = alpha, blend
	if p := d.cur(); p != nil {
		p.SetAlpha(alpha, alpha, blend)
	}
}

// GetAlpha is the opacity and blend mode.
func (d *Doc) GetAlpha() (float64, string) { return d.alpha, d.blend }

// SetTextRenderingMode sets how text prints: 0 filled, 3 invisible (to
// be read, not seen).
func (d *Doc) SetTextRenderingMode(mode int) { d.render = mode }

// RawWriteStr writes to the page's content as it is (marked content).
func (d *Doc) RawWriteStr(s string) {
	if p := d.cur(); p != nil && d.err == nil {
		p.Raw(s)
	}
}

// GetX, GetY, SetX, SetY and SetXY get and set the cursor (a negative
// value: from the right or bottom edge; SetY also goes to the left
// margin).
func (d *Doc) GetX() float64 { return d.x }
func (d *Doc) GetY() float64 { return d.y }
func (d *Doc) SetX(x float64) {
	if x >= 0 {
		d.x = x
	} else {
		d.x = d.w + x
	}
}
func (d *Doc) SetY(y float64) {
	d.x = d.lMargin
	if y >= 0 {
		d.y = y
	} else {
		d.y = d.h + y
	}
}
func (d *Doc) SetXY(x, y float64) {
	d.SetY(y)
	d.SetX(x)
}

// GetMargins and SetMargins: the left, top and right margins, and the
// bottom one (the page break's).
func (d *Doc) GetMargins() (left, top, right, bottom float64) {
	return d.lMargin, d.tMargin, d.rMargin, d.bMargin
}

func (d *Doc) SetMargins(left, top, right float64) {
	d.lMargin, d.tMargin = left, top
	if right < 0 {
		right = left
	}
	d.rMargin = right
}

// SetLeftMargin and SetRightMargin set a margin (the cursor moves in to
// the left one).
func (d *Doc) SetLeftMargin(m float64) {
	d.lMargin = m
	if d.page > 0 && d.x < m {
		d.x = m
	}
}
func (d *Doc) SetRightMargin(m float64) { d.rMargin = m }

// GetCellMargin and SetCellMargin: the space inside a cell before its text.
func (d *Doc) GetCellMargin() float64  { return d.cMargin }
func (d *Doc) SetCellMargin(m float64) { d.cMargin = m }

// GetAutoPageBreak and SetAutoPageBreak: whether text breaks to a new
// page at the bottom margin, and that margin.
func (d *Doc) GetAutoPageBreak() (bool, float64) { return d.autoBreak, d.bMargin }
func (d *Doc) SetAutoPageBreak(auto bool, margin float64) {
	d.autoBreak, d.bMargin = auto, margin
	d.breakTrigger = d.h - margin
}

// GetPageSize is the page's size in the unit.
func (d *Doc) GetPageSize() (w, h float64) { return d.w, d.h }

// PageNo is the current page (from 1); PageCount how many there are;
// SetPage goes to a page made already.
func (d *Doc) PageNo() int    { return d.page }
func (d *Doc) PageCount() int { return len(d.pdf.Pages()) }
func (d *Doc) SetPage(n int) {
	if n > 0 && n <= len(d.pdf.Pages()) {
		d.page = n
	}
}

// Bookmark adds an outline entry for this page, y down it (-1: the
// cursor's), at a level from 0.
func (d *Doc) Bookmark(text string, level int, y float64) {
	if d.err != nil || d.cur() == nil {
		return
	}
	if y == -1 {
		y = d.y
	}
	if !utf8.ValidString(text) {
		text = fromCP1252(text)
	}
	d.pdf.AddOutline(text, level, &pdfw.Dest{Page: d.cur(), Y: y * d.k})
}

// AddLink is a new internal link's id, for SetLink and Link.
func (d *Doc) AddLink() int {
	d.links = append(d.links, &pdfw.Dest{})
	d.linkPages = append(d.linkPages, 0)
	return len(d.links)
}

// SetLink sets where an internal link goes: page (-1 this one) and y
// down it (-1 the cursor's).
func (d *Doc) SetLink(link int, y float64, page int) {
	if link < 1 || link > len(d.links) {
		return
	}
	if y == -1 {
		y = d.y
	}
	if page == -1 {
		page = d.page
	}
	if page >= 1 && page <= len(d.pdf.Pages()) {
		d.links[link-1].Page = d.pdf.Pages()[page-1]
	}
	d.links[link-1].Y = y * d.k
	d.linkPages[link-1] = page
	if d.record {
		if d.dests == nil {
			d.dests = map[int]Link{}
		}
		d.dests[link] = Link{Page: page, DestY: y * d.k}
	}
}

// Link puts an internal link (AddLink's) over a rectangle.
func (d *Doc) Link(x, y, w, h float64, link int) { d.newLink(x, y, w, h, link, "", true) }

// LinkString puts a link to url over a rectangle.
func (d *Doc) LinkString(x, y, w, h float64, url string) { d.newLink(x, y, w, h, 0, url, true) }

func (d *Doc) newLink(x, y, w, h float64, link int, url string, rec bool) {
	p := d.cur()
	if d.err != nil || p == nil {
		return
	}
	k := d.k
	var a *pdfw.Annot
	switch {
	case url != "":
		a = p.LinkURI(x*k, y*k, w*k, h*k, url)
	case link >= 1 && link <= len(d.links):
		a = p.LinkDest(x*k, y*k, w*k, h*k, d.links[link-1])
	default:
		return
	}
	if e := d.linking(); e != nil {
		a.SetStruct(e)
		a.Contents = strings.TrimSpace(d.tags.link.String())
		if a.Contents == "" {
			a.Contents = url
		}
	}
	if d.record && rec {
		if pg := d.recorded(d.page); pg != nil {
			pg.Links = append(pg.Links, Link{X: x * k, Y: y * k, W: w * k, H: h * k, URL: url, id: link})
		}
	}
}

// RegisterImage adds a picture under name (once): data as it is if it
// is a JPEG the PDF shows as it is, else img.
func (d *Doc) RegisterImage(name string, img image.Image, data []byte) {
	if d.err != nil {
		return
	}
	if _, ok := d.images[name]; ok {
		return
	}
	var im *pdfw.Image
	if len(data) > 0 && bytes.HasPrefix(data, []byte("\xff\xd8")) {
		if _, err := jpeg.DecodeConfig(bytes.NewReader(data)); err == nil {
			if got, err := d.pdf.AddImageData(data); err == nil {
				im = got
			}
		}
	}
	if im == nil {
		im = d.pdf.AddImage(img)
	}
	d.images[name] = im
	if d.record {
		d.drawing.Images[name] = img
	}
}

// PlaceImage draws the picture added as name in the rectangle x, y, w, h
// (in the unit; w and h 0: at 96 dpi; one of them 0: in proportion).
func (d *Doc) PlaceImage(name string, x, y, w, h float64) {
	im := d.images[name]
	p := d.cur()
	if d.err != nil || im == nil || p == nil {
		return
	}
	px, py := float64(im.W), float64(im.H)
	switch {
	case w == 0 && h == 0:
		w, h = px*72/96/d.k, py*72/96/d.k
	case w == 0:
		w = h * px / py
	case h == 0:
		h = w * py / px
	}
	figure := d.tags != nil && d.tags.cur != nil && d.tags.cur.Type == "Figure"
	d.content(figure, func() { p.DrawImage(im, x*d.k, y*d.k, w*d.k, h*d.k) })
	if d.record {
		k := d.k
		d.add(Image{X: x * k, Y: y * k, W: w * k, H: h * k, Name: name, Paint: d.paint()})
	}
}

// Output writes the PDF.
func (d *Doc) Output(w io.Writer) error {
	if d.err != nil {
		return d.err
	}
	if !d.closed && d.footer != nil && d.PageCount() > 0 {
		d.page = d.PageCount()
		d.inFooter = true
		d.footer()
		d.inFooter = false
	}
	d.closed = true
	if d.err != nil {
		return d.err
	}
	if !d.created.IsZero() {
		d.pdf.Info.CreationDate, d.pdf.Info.ModDate = d.created, d.created
	}
	return d.pdf.Write(w)
}

// RemovePages leaves out of the PDF the pages (from 1) keep says no to.
func (d *Doc) RemovePages(keep func(page int) bool) {
	d.pdf.RemovePages(func(i int) bool { return keep(i + 1) })
}

// docOf is the Doc a Drawer draws on.
func docOf(d Drawer) *Doc {
	switch d := d.(type) {
	case *Doc:
		return d
	case *Recorder:
		return d.Doc
	}
	return nil
}

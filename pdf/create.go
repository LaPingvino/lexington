// The PDF package of Lexington creates a Screenplay PDF out of the Lex screenplay parsetree.
// This can be generated with the several other packages, e.g. the fountain package that parses
// fountain to lex in preparation.
package pdf

import (
	"bytes"
	"cmp"
	"io"
	"math"
	"os"
	"strings"
	"time"

	"github.com/LaPingvino/lexington/font"
	"github.com/LaPingvino/lexington/internal"
	"github.com/LaPingvino/lexington/lex"
	"github.com/LaPingvino/lexington/rules"
	"github.com/LaPingvino/lexington/titlepage"

	"github.com/phpdave11/gofpdf"
)

// PDFWriter implements the writer.Writer interface for PDF output.
type PDFWriter struct {
	OutputFile string
	Elements   rules.Set
	// Page is the paper: "letter" (the default), "a4" or "a5". The rules
	// are for Letter; on other paper their positions scale with the
	// page's width (and the title page's with its height).
	Page string
	// Revisions, when set, prints the rows' revisions: their marks, the
	// changed pages' headers, those pages only or on coloured paper
	// (lex.Revisions; revisions.go).
	Revisions *lex.Revisions
	// Lock, when set, keeps the locked pages: their breaks and numbers,
	// A-pages for what grew (pages.go). The paper and the CONTINUEDs are
	// then the lock's.
	Lock *lex.PageLock
	// Continueds prints the scenes' CONTINUEDs (pages.go).
	Continueds bool
	// DualNames prints dual dialogue whose two sides have the same name
	// (a speech and its translation) with the name once, where a
	// speech's name stands, what differs above each column, an opening
	// parenthetical both have once; a side marked as a translation
	// (SUBTITLE, TRANSLATION) without its name (dualnames.go).
	DualNames bool
	// ParenMerge is when a parenthetical both sides of dual dialogue have
	// at the same place in the middle prints once across both columns
	// (lex.ParenMerge; "" never).
	ParenMerge lex.ParenMerge
	// DualContd is what a dual dialogue broken over pages has again over
	// its columns' rest under NAME (CONT'D) (lex.DualContd; "" labels).
	DualContd lex.DualContd
	// SideParen keeps an opening parenthetical only one side has over
	// its column, with DualNames; by default it prints once in the
	// middle, under the name.
	SideParen bool
	// MergeOmitted prints a run of OMITTED headings as one, "12-14
	// OMITTED 12-14" (lex.MergeOmittedRuns): in the PDF and in its pages,
	// lock and measures alike.
	MergeOmitted bool
	// RTL is the script's language's direction (rules.TOMLConf.RTL): a
	// line with no direction of its own (no strong letter, no direction
	// mark) reads right to left in it (bidi.go).
	RTL bool
	// Language is the script's language, a BCP 47 tag ("ja", "zh-Hant";
	// "" for the computer's default): the computer's fonts are asked for
	// the characters the PDF's font lacks in it (sysfont.go), so that Han
	// characters print in its region's forms (a Japanese face for
	// Japanese, a Chinese one for Chinese).
	Language string
	// ScriptLanguage is the script's language as the configuration has
	// it: what its scene headings are read by where Elements print their
	// parts (rules.Set.ArrangeIn); the zero Language reads as English.
	ScriptLanguage rules.Language
	// Record, when set, is filled with the pages as Write draws them
	// (Recorder): what a program shows of the PDF without reading it.
	Record *Drawing
	// Resume, when set, draws the pages from a page's start (resume.go)
	// into Record, and makes no PDF.
	Resume *Resume
	// Pictures, when set, prints the storyboard frames (lex.Board: a
	// board note alone on its line) under the lines they illustrate: the
	// pictures' files by the name the note gives (PNG, JPEG, GIF, WebP).
	// A frame whose file is missing prints as a box with its name. Pages
	// with frames cannot be drawn again from a page's start (Resume).
	Pictures map[string][]byte
	// PictureLines is how many lines high a frame prints (0: 12, two
	// inches); a frame wider than the action is made smaller to fit.
	PictureLines int
	// TitlePage is the title page's template (nil: Fountain's, the
	// standard one): where each key goes and how (titlepage.go).
	TitlePage *titlepage.Template
	// TitlePictures are the files a title page's pictures name, by the
	// name the field gives (Picture: art.png, ![Key art](art.png)); a
	// picture not among them prints as a box with its name.
	TitlePictures map[string][]byte
	// SceneNumbers is where a scene's number prints: "" or "both" in both
	// margins, "left", "right", or "none" (not printed).
	SceneNumbers string
	// More and Contd are what a speech broken over two pages gets (the
	// pagination's More): below its first part ("" (MORE)), and after the
	// name again above the rest ("" (CONT'D)).
	More, Contd string

	tocPass bool // drawing to know a {{TOC}}'s pages (highland.go)
}

// fixedDate, when set (by the tests), is every PDF's creation date, so
// that two PDFs of the same are the same.
var fixedDate time.Time

// NewFpdf is a gofpdf document as Lexington's writers start one: its
// fonts in the order of their names, so that the same script makes the
// same PDF (but for its date), and Lexington its Creator.
func NewFpdf(orientation, unit, size string) *gofpdf.Fpdf {
	f := gofpdf.New(orientation, unit, size, "")
	f.SetCatalogSort(true)
	f.SetCreator(Creator, true)
	if !fixedDate.IsZero() {
		f.SetCreationDate(fixedDate)
		f.SetModificationDate(fixedDate)
	}
	return f
}

// NewFpdfSize is NewFpdf with pages of a size of their own, in points,
// as wide and high as given (gofpdf's "P": its "L" would turn them).
func NewFpdfSize(w, h float64) *gofpdf.Fpdf {
	f := gofpdf.NewCustom(&gofpdf.InitType{OrientationStr: "P", UnitStr: "pt", Size: gofpdf.SizeType{Wd: w, Ht: h}})
	f.SetCatalogSort(true)
	f.SetCreator(Creator, true)
	if !fixedDate.IsZero() {
		f.SetCreationDate(fixedDate)
		f.SetModificationDate(fixedDate)
	}
	return f
}

// Creator is the Creator a Lexington PDF names. One with revisions adds
// the layout of their dates in its headers ("Lexington; revision dates
// 02/01/06"), so that reading it back (pdfin) reads 01/12/26 as 1
// December.
const Creator = "Lexington"

// creatorFor is the Creator of a PDF with the revisions r.
func creatorFor(r *lex.Revisions) string {
	if r == nil {
		return Creator
	}
	return Creator + "; revision dates " + cmp.Or(r.DateLayout, lex.DefaultDateLayout)
}

// pages are the paper sizes by name, as gofpdf names them.
var pages = map[string]string{"letter": "Letter", "a4": "A4", "a5": "A5"}

type Tree struct {
	PDF          Drawer
	Rules        rules.Set
	F            lex.Screenplay
	DualDialogue bool          // Track if we're in dual dialogue mode
	DualColumn   int           // Track which column we're in (0 = left, 1 = right)
	DualBuffer   [2][]lex.Line // the dual dialogue's columns' rows, buffered
	dualInfo     [2][]rowInfo  // where they are from
	// side: the dual dialogue is a row of a shot and its sound side by
	// side (sidebyside.go), each line at its own margins
	side       bool
	Fonts      *fonts    // the rules' fonts (nil: Courier only)
	Scale      float64   // of horizontal positions: the page's width to Letter's (0: 1)
	VScale     float64   // of vertical ones
	bar        *colorBar // the color bar being drawn (line style)
	printing   *printing // where the text being printed lands
	pagination rules.Pagination
	foot       float64 // the page's bottom margin, while a row's break raises it (0: none)
	heights    map[[2]string]int
	cutFits    map[cutKey]cutLines // (cutFit)
	textCuts   map[string][2][]int // a speech's cuts (cutsIn)
	wraps      map[wrapKey][]int   // texts wrapped (wrapSpans)
	measure    *measuring          // where the scenes are printed, when measured (Measure)
	revs       *lex.Revisions
	revising   *revising // the revised rows as printed (revs set)
	lock       *lex.PageLock
	found      []bool // the lock's pages found in the text
	// the lock's pages that start within a dual dialogue, by the row
	// (of F) they start in: the page breaks in the dialogue there
	// (dualStops)
	dualLocks  map[int][]dualLock
	lockNext   string // the locked page the next page begun is (a row broken for it: breakAfter)
	continueds bool
	dual       lex.DualOptions // PDFWriter.DualNames, SideParen, ParenMerge
	dualContd  lex.DualContd   // PDFWriter.DualContd
	// numberSides is where scene numbers print (PDFWriter.SceneNumbers);
	// moreText and contdText what a broken speech gets (PDFWriter.More,
	// Contd)
	numberSides         string
	moreText, contdText string
	paper               string
	pages               *pageState
	rtl                 bool // the language's direction, for lines with none of their own
	// the pages' starts (resume.go): where Render is, each page's start
	// by PDF page, the script's lines on each page
	loop      loopState
	starts    map[int]PageStart
	pageLines map[int][2]int
	resume    *Resume
	stopAt    int            // the page the Resume stopped before (0: none)
	colorOf   map[int]string // each colour block's colour, by its number
	offset    int            // the document's pages before the PDF's first (a Resume's)
	pictures  *pictures      // the storyboard frames printed (nil: none)
	highland  *highland      // Highland's page directives (highland.go)
	lh        float64        // the line's height printing in a type other than 12 pt (0: lineHeight; titlepage.go)
	title     *titlepage.Template
	titlePics map[string][]byte
	laid      *laying // the lines printed, when wanted (PDFWriter.Lines)
}

// span is where printed text is on a page: from its top to its foot.
type span struct {
	page        int
	top, bottom float64
}

// printing follows a piece of text being printed over the pages it
// breaks over: the spans it fills, page by page (none on a page it only
// moves on from).
type printing struct {
	on    bool
	page  int
	top   float64
	spans []span
}

// start begins following text printed from where the PDF is now.
func (p *printing) start(pdf Drawer) {
	p.on, p.page, p.top, p.spans = true, pdf.PageNo(), pdf.GetY(), nil
}

// cut ends the span on this page: the PDF is about to break to the next,
// where the text goes on from the top margin (lower when the page starts
// with a CONTINUED: pageBegins says so, at).
func (p *printing) cut(pdf Drawer) {
	if !p.on {
		return
	}
	p.add(pdf)
	_, top, _, _ := pdf.GetMargins()
	p.page, p.top = pdf.PageNo()+1, top
}

// at: the text goes on from y on the page begun now (its header).
func (p *printing) at(pdf Drawer, y float64) {
	if p.on && p.page == pdf.PageNo() {
		p.top = y
	}
}

func (p *printing) add(pdf Drawer) {
	if y := pdf.GetY(); pdf.PageNo() == p.page && y > p.top {
		p.spans = append(p.spans, span{p.page, p.top, y})
	}
}

// stop ends following, with the spans the text filled.
func (p *printing) stop(pdf Drawer) []span {
	p.add(pdf)
	p.on = false
	return p.spans
}

// printed are the spans that what print prints fills. Within another's
// (a row of dual dialogue's, printed within the whole's), the other's
// goes on after it.
func (t Tree) printed(print func()) []span {
	if t.printing == nil {
		print()
		return nil
	}
	outer := *t.printing
	t.printing.start(t.PDF)
	print()
	spans := t.printing.stop(t.PDF)
	if outer.on {
		*t.printing = outer
	}
	return spans
}

func (t Tree) sc() float64 {
	if t.Scale == 0 {
		return 1
	}
	return t.Scale
}

func (t Tree) vsc() float64 {
	if t.VScale == 0 {
		return 1
	}
	return t.VScale
}

// pr prints a row at its margins, the rows Continued on its line with it
// (rules.Format.Join: as one text, or piece by piece), a scene's number
// in the margins; draws its marker or band (headingColor) on the spans
// it fills, which it returns (none for a blank line); and lays its lines
// (PDFWriter.Lines).
func (t *Tree) pr(row lex.Line) []span {
	f, text := t.format(row.Type, row.Contents)
	var pieces []joinPiece
	if row.Continued != "" {
		if t.flat(row, t.pageBox()) {
			f, text, _, _ = t.flatIn(row, t.pageBox())
		} else {
			pieces, _ = t.joinedPieces(row, t.pageBox())
		}
	}
	number := ""
	if row.Type == lex.TypeScene {
		if _, number = lex.SceneNumber(row.Contents); number != "" && t.numberSides != "none" {
			t.sceneNumber(t.directed(f, text), number)
		}
	}
	if pieces != nil {
		spans := t.printed(func() { t.printPieces(pieces) })
		if t.bar != nil {
			t.piecesColor(f, pieces, t.bar.block, row.Type == lex.TypeScene || row.Type == lex.TypeSection, spans)
		}
		t.layPieces(row.Type, pieces, 0, spans)
		return spans
	}
	spans := t.prf(f, text, row.Type == lex.TypeScene || row.Type == lex.TypeSection)
	t.layText(row.Type, number, t.directed(f, text), text, spans)
	return spans
}

// prf prints text in a format (see pr), a heading's or not: mirrored if
// it reads right to left.
func (t Tree) prf(f rules.Format, text string, heading bool) []span {
	f = t.directed(f, text)
	if strings.TrimSpace(text) == "" {
		t.linePrint(f, text)
		return nil
	}
	spans := t.printed(func() { t.linePrint(f, text) })
	if t.bar != nil {
		t.headingColor(f, text, t.bar.block, heading, spans)
	}
	return spans
}

// restoreFoot puts the page's bottom margin back when a row's break
// (paginate) raised it.
func (t *Tree) restoreFoot() {
	if t.foot != 0 {
		t.PDF.SetAutoPageBreak(true, t.foot)
		t.foot = 0
	}
}

// sceneNumber prints a scene's number in both margins, on the line the
// heading is about to be printed on.
func (t Tree) sceneNumber(f rules.Format, number string) {
	y := t.PDF.GetY()
	pageWidth, pageHeight := t.PDF.GetPageSize()
	if _, margin := t.PDF.GetAutoPageBreak(); y+0.165 > pageHeight-margin {
		t.breaking(false, 0)
		t.PDF.AddPage() // the heading goes there: its numbers with it
		y = t.PDF.GetY()
	}
	left, top, right, _ := t.PDF.GetMargins()
	defer t.PDF.SetMargins(left, top, right)
	fontName, number := t.Fonts.font(f.Font, number)
	t.PDF.SetFont(fontName, "", f.Size)
	t.PDF.SetMargins(0, top, 0)
	if t.numberSides != "right" {
		t.PDF.SetXY(f.Left-0.85, y)
		t.PDF.CellFormat(0.6, 0.165, number, "", 0, "R", false, 0, "")
	}
	if t.numberSides != "left" {
		// the right one a quarter inch past the text, a long label (a run
		// printed as one, I-1-A–I-1-C) moved in to end a quarter inch
		// before the page's edge
		x := min(pageWidth-f.Right+0.25, pageWidth-0.25-t.PDF.GetStringWidth(number))
		t.PDF.SetXY(x, y)
		t.PDF.CellFormat(0.6, 0.165, number, "", 0, "L", false, 0, "")
	}
	t.PDF.SetXY(0, y)
}

func (t *Tree) Render() {
	block, lastsection := &t.loop.block, &t.loop.lastsection
	if t.bar == nil {
		t.bar = &colorBar{}
	}
	if t.printing == nil {
		t.printing = &printing{}
	}
	if t.revising == nil {
		t.revising = &revising{}
	}
	t.pagination = t.Rules.Pagination()
	s := t.state()
	s.bodyFirst = 1
	if hasTitlePage(t.F) {
		s.bodyFirst = 0 // (the page after it)
	}
	if t.continueds { // the last line of a page kept for its (CONTINUED)
		auto, margin := t.PDF.GetAutoPageBreak()
		t.PDF.SetAutoPageBreak(auto, margin+lineHeight)
	}
	t.startHighland()
	t.PDF.SetHeaderFuncMode(t.pageBegins, false)
	t.PDF.SetAcceptPageBreakFunc(func() bool {
		auto, _ := t.PDF.GetAutoPageBreak()
		if auto {
			t.printing.cut(t.PDF)
			t.breaking(!s.heading, t.PDF.GetY())
		}
		t.restoreFoot()
		return auto
	})
	style, sch := lex.ColorStyle(""), lex.ColorScheme{}
	if t.Rules.ShowsColors() {
		sch = t.Rules.ColorScheme()
		style = sch.Style
	}
	rows, info := t.renderRows()
	colorOf := map[int]string{} // the color block of each row, its color
	t.colorOf = colorOf
	for _, row := range rows {
		if row.Block != 0 && colorOf[row.Block] == "" {
			colorOf[row.Block] = row.Color
		}
	}
	if t.lock != nil {
		rows, info, t.found = t.lockRows(rows, info)
	}
	first := 0
	if t.resume != nil && t.resume.From.at != nil { // from a page's start (resume.go)
		rows, info, first, _ = t.resumeRows(rows, info) // (PDFWriter.Render checked it)
		t.loop.rows, t.loop.info, t.loop.i, t.loop.next = rows, info, first, first
		t.resumeState()
	} else {
		t.loop.rows, t.loop.info = rows, info
		t.pageStarted() // the first page's
	}
	var dualInfo rowInfo
	for i := first; i < len(rows) && t.stopAt == 0; i++ {
		t.loop.rows, t.loop.info, t.loop.i, t.loop.next = rows, info, i, i
		if *block == "" && !t.DualDialogue {
			rows, info = t.paginate(rows, info, i)
			t.loop.rows, t.loop.info = rows, info
			if t.stopAt != 0 {
				break
			}
		}
		row := rows[i]
		t.applyDirectives(row, info[i])
		if row.Type == lex.TypeEmpty && *block == "" && !t.DualDialogue && (t.atTop() || t.room() < 1) {
			continue // no blank line at a page's top (nor one that would make a page)
		}
		// the block of a color (a scene, a section whole) the row is in;
		// none on the blank lines between two blocks
		t.bar.id, t.bar.color, t.bar.block = info[i].block, "", colorOf[info[i].block]
		if style == lex.ColorLine || (sch.Block && style == lex.ColorBackground) {
			t.bar.color = t.bar.block
		}
		if row.Type == lex.TypeScene || row.Type == lex.TypeSection {
			t.bar.block = row.Color
		}
		s.heading = row.Type == lex.TypeScene || row.Type == lex.TypeSection
		switch row.Type {
		case typeBreak:
			t.loop.next = i + 1
			t.newPage(true)
			continue
		case typeLock:
			if n := info[i].lines; n > 0 && !t.atTop() && n <= t.room() {
				t.breakAfter(n) // within the row after it, as it prints
				t.lockNext = row.Contents
				continue
			}
			if !t.atTop() {
				t.newPage(!headingAhead(rows, i+1))
			}
			s.locks[t.PDF.PageNo()] = row.Contents
			continue
		case lex.TypePicture:
			t.printPicture(row.Contents)
			continue
		case typeMore:
			f := t.Rules.Get(lex.TypeSpeaker)
			f.Prefix, f.Postfix = "", ""
			if i > 0 && t.lineRTL(rows[i-1].Contents) { // on the side of the speech it breaks
				f = mirrored(f)
			}
			spans := t.prf(f, row.Contents, false)
			t.layText(lex.TypeSpeaker, "", t.directed(f, row.Contents), row.Contents, spans)
			t.extendBar(spans)
			t.textPrinted(row, info[i], spans)
			continue
		case lex.TypeDualOpen:
			dualInfo = info[i]
		}
		if row.Type == lex.TypeNewPage {
			t.measure.forcedBreak(t.PDF)
			t.breaking(*block == "" && !headingAhead(rows, i+1), 0)
			t.loop.next = i + 1
		}
		if row.Type == lex.TypeDualClose && !t.DualDialogue {
			continue
		}
		if row.Type == lex.TypeDualClose {
			blank := t.dualEndsBlank()
			spans := t.printed(func() { t.handleSpecialCases(row, block, lastsection) })
			t.revised(lex.Line{Type: lex.TypeDialog, Revision: t.revising.dual}, withoutLastLine(spans, blank))
			t.textPrinted(lex.Line{Type: lex.TypeDualOpen, Revision: t.revising.dual}, dualInfo, spans)
			t.revising.dual = ""
			t.extendBar(spans)
			continue
		}
		if row.Type == lex.TypeTitlePage { // drawn whole, by its template (titlepage.go)
			_, to := titlepage.Rows(rows[i:])
			t.drawTitlePage(rows[i : i+to])
			*block = internal.ElementTitle
			i += to - 1
			continue
		}
		wasTitle := *block != ""
		if t.handleSpecialCases(row, block, lastsection) {
			if row.Type == lex.TypeNewPage && wasTitle {
				s.bodyFirst = t.PDF.PageNo()
			}
			continue
		}

		// Handle dual dialogue buffering
		if t.DualDialogue {
			t.bufferDualDialogue(row, info[i])
			continue
		}

		contents, level := t.processBookmarkContent(row, *lastsection)
		if contents != "" && (t.revs == nil || !t.revs.PagesOnly) { // (a page left out would be marked)
			t.PDF.Bookmark(contents, level, -1)
		}

		if row.Type == lex.TypeScene && *block == "" {
			t.measure.scene(t.PDF)
		}
		if t.shouldSkipElement(row, *block) {
			continue
		}

		if c, ok := lex.ColorFor(lex.ColorText, row.Color); ok && style == lex.ColorText &&
			(row.Type == lex.TypeScene || row.Type == lex.TypeSection) {
			t.PDF.SetTextColor(int(c[0]), int(c[1]), int(c[2]))
			spans := t.pr(row)
			if row.Type == lex.TypeScene {
				t.measure.heading(spans)
			}
			t.PDF.SetTextColor(0, 0, 0)
			if *block == "" {
				t.revised(row, spans)
				t.bodyPrinted(row, info[i], spans)
			}
			continue
		}
		// text+block: every line of a block of a color in it (the
		// heading's own, above)
		c, blockText := t.blockTextColor()
		if blockText {
			t.PDF.SetTextColor(c[0], c[1], c[2])
		}
		spans := t.pr(row)
		if row.Type == lex.TypeScene && *block == "" {
			t.measure.heading(spans)
		}
		t.tocPage(row, spans)
		if blockText {
			t.PDF.SetTextColor(0, 0, 0)
		}
		t.restoreFoot()
		if *block == "" {
			t.revised(row, spans)
			t.bodyPrinted(row, info[i], spans)
			t.extendBar(spans)
		}
	}

	// Flush any remaining dual dialogue at the end
	if t.DualDialogue && t.stopAt == 0 {
		blank := t.dualEndsBlank()
		spans := t.printed(t.flushDualDialogue)
		t.revised(lex.Line{Type: lex.TypeDialog, Revision: t.revising.dual}, withoutLastLine(spans, blank))
		t.extendBar(spans)
	}
	t.closeBar()
	t.endHighland()
	t.dualLocksPassed()
	t.drawPages()
	t.drawRevisions()
}

// colorBar is the bar of a scene's color in the left margin (the line
// style), or its band: drawn a page at a time, from the top of the
// block's first text on the page to the foot of its last (never beside
// blank lines alone, before or after it).
type colorBar struct {
	id          int    // the block the line is in (lex.ColorBlocks)
	color       string // of the block drawn beside (bar) or under (band); "" for none
	block       string // the color of the block the line is in (its heading's)
	drawn       string // the color of the bar drawn so far
	drawnID     int    // and its block
	page        int
	top, bottom float64
}

// The bar: its width, and how far it is before the action's text, in
// inches (before the scene numbers).
const (
	barWidth = 0.04
	barGap   = 1.0
)

// extendBar draws the bar of the scene's color beside the text just
// printed, on the spans it filled (blank lines extend nothing: within a
// block the bar runs on over them from text to text).
func (t *Tree) extendBar(spans []span) {
	t.measure.printed(spans)
	b := t.bar
	if b == nil {
		return
	}
	for _, s := range spans {
		if b.drawn != "" && (b.id != b.drawnID || b.color != b.drawn || s.page != b.page) {
			t.closeBar()
		}
		if b.color == "" || b.id == 0 {
			continue
		}
		if b.drawn == "" {
			b.drawn, b.drawnID, b.page, b.top = b.color, b.id, s.page, s.top
		}
		b.bottom = s.bottom
	}
}

// textArea is where the script's text can stand on the page: from the
// leftmost to the rightmost margin of the elements a block holds, so that a
// band covers every line of it and the bar stands left of all of them in
// any format (Inverse puts names and dialogue left of the action).
func (t *Tree) textArea() (left, right float64) {
	pageWidth, _ := t.PDF.GetPageSize()
	left, right = pageWidth, 0
	for _, k := range []string{"scene", "action", "speaker", "dialog", "paren", "trans", "lyrics"} {
		f, err := t.Rules.GetSafe(k)
		if err != nil {
			continue
		}
		left, right = min(left, f.Left), max(right, pageWidth-f.Right)
	}
	if right <= left { // no elements: the action's
		a := t.Rules.Get("action")
		return a.Left, pageWidth - a.Right
	}
	return left, right
}

// closeBar draws the bar so far, on its page.
func (t *Tree) closeBar() {
	b := t.bar
	if b == nil || b.drawn == "" {
		return
	}
	sch := t.Rules.ColorScheme()
	band := lex.ColorStyle("")
	switch {
	case sch.Style == lex.ColorLine && sch.Tint:
		band = lex.ColorTint
	case sch.Style == lex.ColorBackground && sch.Block:
		band = lex.ColorBackground
	}
	if b.bottom > b.top {
		now := t.PDF.PageNo()
		t.PDF.SetPage(b.page)
		left, right := t.textArea() // (scaled to the page already)
		if c, ok := lex.ColorFor(band, b.drawn); ok && band != "" {
			// a band across the text under the block: drawn after its text,
			// multiplied, so that the text stays as it is (black on it)
			t.PDF.SetAlpha(1, "Multiply")
			t.PDF.SetFillColor(int(c[0]), int(c[1]), int(c[2]))
			t.PDF.Rect(left-0.05, b.top, right-left+0.1, b.bottom-b.top, "F")
			t.PDF.SetAlpha(1, "Normal")
		}
		if c, ok := lex.ColorFor(lex.ColorLine, b.drawn); ok && sch.Style == lex.ColorLine {
			t.PDF.SetFillColor(int(c[0]), int(c[1]), int(c[2]))
			if sch.Patterns {
				t.patternBar(lex.BarPattern(b.drawn), left-barGap, b.top, b.bottom)
			} else {
				t.PDF.Rect(left-barGap, b.top, barWidth*t.sc(), b.bottom-b.top, "F")
			}
		}
		t.PDF.SetPage(now)
	}
	b.drawn, b.drawnID = "", 0
}

// patternWidth is the width of a bar with a pattern, in inches: wider
// than a plain one, for its stripes to show.
const patternWidth = 0.07

// patternBar draws a bar in a pattern, from top to bottom at x: its
// stripes, solid or dashed (lengths in points).
func (t *Tree) patternBar(p lex.Pattern, x, top, bottom float64) {
	w := patternWidth * t.sc()
	for _, s := range p.Stripes {
		x0, sw := x+s.From*w, (s.To-s.From)*w
		if len(s.Dash) == 0 {
			t.PDF.Rect(x0, top, sw, bottom-top, "F")
			continue
		}
		y, on := top+s.Offset/72, true
		for k := 0; y < bottom; k++ {
			l := s.Dash[k%len(s.Dash)] / 72
			if on {
				t.PDF.Rect(x0, y, sw, min(l, bottom-y), "F")
			}
			y += l
			on = !on
		}
	}
}

// headingColor draws a marker behind a line's text (a heading's, or any
// line's of a block with a marker over blocks), or a heading's background,
// on the spans the text was printed on: after it, multiplied, so that the
// text stays as it is on it, and on the pages it went on to.
func (t Tree) headingColor(f rules.Format, text, color string, heading bool, spans []span) {
	t.colorBehind(f, color, heading, spans, func() [][2]float64 {
		pdf := t.PDF
		fontName, _ := t.Fonts.font(f.Font, text)
		pdf.SetFont(fontName, f.Style, f.Size)
		pageWidth, _ := pdf.GetPageSize()
		room := pageWidth - f.Left - f.Right
		var boxes [][2]float64
		for _, l := range pdf.SplitText(lex.Unstyled(text), room) {
			w := pdf.GetStringWidth(l)
			x := f.Left
			switch strings.ToUpper(f.Align) {
			case "C":
				x += (room - w) / 2
			case "R":
				x += room - w
			}
			boxes = append(boxes, [2]float64{x, w})
		}
		return boxes
	})
}

// piecesColor is headingColor for a joined row printed piece by piece
// (joinedPieces): the marker behind each of its lines from its first
// piece to the end of its last.
func (t Tree) piecesColor(f rules.Format, pieces []joinPiece, color string, heading bool, spans []span) {
	t.colorBehind(f, color, heading, spans, func() [][2]float64 {
		var boxes [][2]float64
		for _, p := range pieces {
			for len(boxes) <= p.line {
				boxes = append(boxes, [2]float64{-1, 0})
			}
			b := &boxes[p.line]
			end := p.x + t.spansWidth(p.f, p.font, p.spans)
			if b[0] < 0 {
				b[0] = p.x
			}
			b[0], b[1] = min(b[0], p.x), max(b[0]+b[1], end)-min(b[0], p.x)
		}
		return boxes
	})
}

// behind is the style and colour drawn behind a line of a colour (a
// heading's or not), if any: a marker, or a heading's background.
func (t Tree) behind(color string, heading bool) (lex.ColorStyle, [3]uint8, bool) {
	if !t.Rules.ShowsColors() {
		return "", [3]uint8{}, false
	}
	sch := t.Rules.ColorScheme()
	style := sch.Style
	c, ok := lex.ColorFor(style, color)
	switch {
	case !ok:
	case style == lex.ColorMarker && (heading || sch.Block):
		return style, c, true
	case style == lex.ColorBackground && heading && !sch.Block:
		return style, c, true
	}
	return "", [3]uint8{}, false
}

// colorBehind draws the marker of a line's colour behind its text, its
// lines (boxes: each one's left and width) put on the spans it was
// printed on, or a heading's background across its format's width (see
// headingColor).
func (t Tree) colorBehind(f rules.Format, color string, heading bool, spans []span, boxes func() [][2]float64) {
	style, c, ok := t.behind(color, heading)
	if !ok || len(spans) == 0 {
		return
	}
	pdf := t.PDF
	pageWidth, _ := pdf.GetPageSize()
	room := pageWidth - f.Left - f.Right
	var lines [][2]float64
	if style == lex.ColorMarker {
		lines = boxes()
	}
	now := pdf.PageNo()
	defer pdf.SetPage(now)
	pdf.SetAlpha(1, "Multiply")
	defer pdf.SetAlpha(1, "Normal")
	pdf.SetFillColor(int(c[0]), int(c[1]), int(c[2]))
	for _, s := range spans {
		pdf.SetPage(s.page)
		if style == lex.ColorBackground {
			pdf.Rect(f.Left-0.05, s.top, room+0.1, s.bottom-s.top, "F")
			continue
		}
		for y := s.top; y+lineHeight/2 < s.bottom && len(lines) > 0; y += lineHeight {
			if b := lines[0]; b[0] >= 0 {
				pdf.Rect(b[0]-0.03, y, b[1]+0.06, lineHeight, "F")
			}
			lines = lines[1:]
		}
	}
}

// handleSpecialCases processes special element types that require immediate action
func (t *Tree) handleSpecialCases(row lex.Line, block *string, lastsection *int) bool {
	switch row.Type {
	case "newpage":
		if t.DualDialogue { // printed up to here, the rest after the page break
			t.flushDualDialogue()
			t.DualBuffer, t.dualInfo = [2][]lex.Line{}, [2][]rowInfo{}
		}
		*block = ""
		t.PDF.AddPage()
		return true
	case "dualspeaker_open":
		t.DualDialogue = true
		t.side = row.Contents == sideRow
		t.DualColumn = 0
		t.DualBuffer, t.dualInfo = [2][]lex.Line{}, [2][]rowInfo{}
		return true
	case "dualspeaker_next":
		t.DualColumn = 1
		return true
	case "dualspeaker_close":
		t.flushDualDialogue()
		t.DualDialogue, t.side = false, false
		t.DualColumn = 0
		t.DualBuffer, t.dualInfo = [2][]lex.Line{}, [2][]rowInfo{}
		return true
	}
	return false
}

// bufferDualDialogue adds a line to the dual dialogue buffer, and where
// it is from.
func (t *Tree) bufferDualDialogue(row lex.Line, info rowInfo) {
	if t.revising != nil && t.revs != nil {
		t.revising.dual = t.later(t.revising.dual, row.Revision)
	}
	t.DualBuffer[t.DualColumn] = append(t.DualBuffer[t.DualColumn], row)
	t.dualInfo[t.DualColumn] = append(t.dualInfo[t.DualColumn], info)
}

// processBookmarkContent processes content for bookmarks
func (t *Tree) processBookmarkContent(row lex.Line, lastsection int) (string, int) {
	var contents string
	var level int

	switch row.Type {
	case "section":
		section := strings.TrimSpace(row.Contents)
		level = len(section) - len(strings.TrimLeft(section, "#"))
		contents = lex.SectionText(section)
	case "scene":
		level = lastsection + 1
		contents, _ = lex.SceneNumber(row.Contents)
	}

	return contents, level
}

// shouldSkipElement determines if an element should be skipped
func (t *Tree) shouldSkipElement(row lex.Line, block string) bool {
	if row.Type == lex.TypeNote {
		return !t.Rules.PrintsNotes()
	}
	return t.Rules.Get(row.Type).Hide && block == ""
}

// blockTextColor is the colour every line of the current block prints
// in, when colours print as text over the whole block (-colorstyle text
// -colorscope block).
func (t *Tree) blockTextColor() ([3]int, bool) {
	if !t.Rules.ShowsColors() || t.bar.block == "" {
		return [3]int{}, false
	}
	sch := t.Rules.ColorScheme()
	if sch.Style != lex.ColorText || !sch.Block {
		return [3]int{}, false
	}
	c, ok := lex.ColorFor(lex.ColorText, t.bar.block)
	return [3]int{int(c[0]), int(c[1]), int(c[2])}, ok
}

func (t *Tree) flushDualDialogue() {
	leftElements, rightElements := t.DualBuffer[0], t.DualBuffer[1]
	if len(leftElements)+len(rightElements) == 0 {
		return
	}
	// dual dialogue in a coloured block takes the block's colour too
	if c, ok := t.blockTextColor(); ok {
		t.PDF.SetTextColor(c[0], c[1], c[2])
		defer t.PDF.SetTextColor(0, 0, 0)
	}

	if t.side { // a shot and its sound: each line at its own margins
		t.sideRowFits(leftElements, rightElements)
		startY := t.PDF.GetY()
		bottom := startY
		for c, elements := range [][]lex.Line{leftElements, rightElements} {
			y := startY
			for _, line := range elements {
				f, text, width := t.sideCell(line)
				t.PDF.SetXY(f.Left, y)
				page := t.PDF.PageNo()
				h := t.renderDualDialogueLine(f, text, width)
				t.layWrapped(line.Type, "", f, text, f.Left, width, c+1, []span{{page, y, y + h}})
				y += h
			}
			bottom = max(bottom, y)
		}
		t.PDF.SetY(bottom)
		return
	}

	// Store original position and margins
	startY := t.PDF.GetY()

	// Store original margins for restoration
	sc := t.sc()
	origLeftMargin := 1.5 * sc
	origRightMargin := 1.0 * sc

	// Industry standard dual dialogue column positions:
	// Left column: 1.5" to 3.5" (2" width)
	// Right column: 4.5" to 6.5" (2" width)
	// This provides proper separation and readable columns
	// The columns of afterwriting, Better Fountain and screenplain: 2.5"
	// wide, at 2" and 5" from the page's edge (the right one ends at the
	// 1" margin); the dual rules' left margins, counted from 1", indent
	// within a column (dialogue 0, paren 0.3", speaker 0.5"). Lexington
	// had them at 1.5" and 4.5" with the margins counted from 1.5", which
	// put the dialogue left of the page's margin.
	leftColStart := 2.0 * sc
	leftColWidth := 2.5 * sc
	rightColStart := 5.0 * sc
	rightColWidth := 2.5 * sc

	// A dual dialogue whose first speaker reads right to left is
	// mirrored: its first column on the right; a right-to-left line is
	// indented from its column's right edge, its alignment turned.
	if len(leftElements) > 0 && t.lineRTL(leftElements[0].Contents) {
		pageWidth, _ := t.PDF.GetPageSize()
		leftColStart, rightColStart = pageWidth-leftColStart-leftColWidth, pageWidth-rightColStart-rightColWidth
	}
	starts := [2]float64{leftColStart, rightColStart}
	widths := [2]float64{leftColWidth, rightColWidth}
	// a column's rows, joined on one line as their formats say
	// (rules.Set.JoinColumn), from y: the y they end at
	column := func(elements []lex.Line, c int, y float64) float64 {
		rows, _ := t.Rules.JoinColumn(elements)
		for _, line := range rows {
			page := t.PDF.PageNo()
			box := t.columnBox(starts[c], widths[c])
			if line.Continued != "" && !t.flat(line, box) {
				pieces, n := t.joinedPieces(line, box)
				t.PDF.SetY(y)
				t.printPieces(pieces)
				spans := []span{{page, y, y + float64(n)*lineHeight}}
				if t.bar != nil { // a marker over the block, as behind any line of it
					t.piecesColor(pieces[0].f, pieces, t.bar.block, false, spans)
				}
				t.layPieces(line.Type, pieces, c+1, spans)
				y += float64(n) * lineHeight
				continue
			}
			format, indent := t.dualFormat(line)
			text := line.Contents
			if line.Continued != "" { // as one text (rules.Format.Join)
				format, text, _, _ = t.flatIn(line, box)
			}
			x := starts[c] + indent
			if t.lineRTL(text) {
				x, format.Align = starts[c], mirrorAlign(format.Align)
			}
			t.PDF.SetXY(x, y)
			h := t.renderDualDialogueLine(format, text, widths[c]-indent)
			t.layWrapped(line.Type, "", format, text, x, widths[c]-indent, c+1, []span{{page, y, y + h}})
			y += h
		}
		return y
	}
	// the name once, where a speech's name stands, with DualNames
	// (dualnames.go); the columns level, broken over pages together
	t.PDF.SetY(startY)
	t.printDual(t.planDual([2][]lex.Line{leftElements, rightElements}), leftColWidth, column)
	// (the blank line after the block follows as usual)

	// Restore original margins
	t.PDF.SetLeftMargin(origLeftMargin)
	t.PDF.SetRightMargin(origRightMargin)
}

func (t Tree) linePrint(format rules.Format, text string) {
	pdf := t.PDF
	if rtl := t.lineRTL(text); strings.TrimSpace(text) != "" && needsBidi(text, rtl) {
		pageWidth, _ := pdf.GetPageSize()
		pdf.SetX(0)
		pdf.SetLeftMargin(format.Left)
		pdf.SetRightMargin(format.Right)
		t.bidiPrint(format, text, rtl, format.Left, pageWidth-format.Left-format.Right)
		return
	}
	fontName, spans := t.Fonts.spans(format.Font, strings.TrimRight(text, "\r\n"))
	pdf.SetFont(fontName, format.Style, format.Size)
	pdf.SetX(0)
	pdf.SetLeftMargin(format.Left)
	pdf.SetRightMargin(format.Right)
	if format.LineSpacing() > 1 {
		t.spacedPrint(format, fontName, spans)
		return
	}
	if len(spans) == 1 && !styled(spans[0]) {
		pdf.MultiCell(0, t.lineH(), spans[0].Text, "", format.Align, false)
		return
	}
	t.writeSpans(format, fontName, spans)
	pdf.SetY(pdf.GetY() + t.lineH())
}

// spacedPrint prints text in a format whose lines are further apart
// than one line (Format.Spacing): wrapped as the pagination wraps it,
// each line printed as a line of its own, the space between them after
// each but the last.
func (t Tree) spacedPrint(format rules.Format, fontName string, spans []lex.Span) {
	pdf := t.PDF
	left, _, right, _ := pdf.GetMargins()
	pageWidth, _ := pdf.GetPageSize()
	clean := make([]lex.Span, len(spans))
	for i, s := range spans {
		s.Text = strings.ReplaceAll(s.Text, "\r", "")
		clean[i] = s
	}
	text, starts := t.wrapSpans(format, fontName, clean, pageWidth-left-right, true)
	gap := (format.LineSpacing() - 1) * t.lineH()
	single := format
	single.Spacing = 0
	for k, a := range starts {
		b := len(text)
		if k+1 < len(starts) {
			b = starts[k+1]
		}
		b = a + len(strings.TrimRight(text[a:b], " \n"))
		if k > 0 {
			pdf.SetY(pdf.GetY() + gap)
		}
		line := spansIn(clean, a, b)
		pdf.SetX(left)
		if len(line) == 1 && !styled(line[0]) {
			pdf.MultiCell(0, t.lineH(), line[0].Text, "", single.Align, false)
			continue
		}
		t.writeSpans(single, fontName, line)
		pdf.SetY(pdf.GetY() + t.lineH())
	}
}

// spacedHeight is how many lines n lines take at a spacing: the space
// between them, not after the last, a part of a line counted whole.
func spacedHeight(n int, spacing float64) int {
	if n <= 1 || spacing <= 1 {
		return n
	}
	return int(math.Ceil(float64(n-1)*spacing + 1 - 1e-9))
}

// lineH is the height of the lines printed: lineHeight, or the title
// page's line of a larger type (Tree.lh).
func (t Tree) lineH() float64 {
	if t.lh > 0 {
		return t.lh
	}
	return lineHeight
}

// lineHeight is a line's height: 12 pt type, six lines to the inch.
const lineHeight = 0.165

func styled(s lex.Span) bool { return s.Bold || s.Italic || s.Underline }

// fontStyle is gofpdf's style for a span in a format's style.
func fontStyle(base string, s lex.Span) string {
	style := strings.ToUpper(base)
	for _, f := range []struct {
		on bool
		c  string
	}{{s.Bold, "B"}, {s.Italic, "I"}, {s.Underline, "U"}} {
		if f.on && !strings.Contains(style, f.c) {
			style += f.c
		}
	}
	return style
}

// writeSpans writes styled text between the margins, line by line as
// the pagination counts it (wrapSpans: where MultiCell would wrap the
// plain text), each line placed where MultiCell would place it (left,
// centred or right-aligned), its runs printed side by side. (Write
// cannot do this: it wraps on its own, a cell margin short on each
// side, so that styled text took other lines than were counted: "FADE
// IN:" underlined broke after "FADE", italics in a column took a line
// less.) The position is left after the last line's text, on that line,
// as Write leaves it.
func (t Tree) writeSpans(format rules.Format, fontName string, spans []lex.Span) {
	pdf := t.PDF
	align := strings.ToUpper(format.Align)
	defer pdf.SetFont(fontName, format.Style, format.Size)
	left, _, right, _ := pdf.GetMargins()
	pageWidth, _ := pdf.GetPageSize()
	room := pageWidth - left - right
	clean := make([]lex.Span, len(spans))
	for i, s := range spans {
		s.Text = strings.ReplaceAll(s.Text, "\r", "")
		clean[i] = s
	}
	text, starts := t.wrapSpans(format, fontName, clean, room, true)
	cm := pdf.GetCellMargin()
	pdf.SetCellMargin(0)
	defer pdf.SetCellMargin(cm)
	y := pdf.GetY()
	for k, a := range starts {
		b := len(text)
		if k+1 < len(starts) {
			b = starts[k+1]
		}
		// the space (or new line) a line breaks at is not printed
		b = a + len(strings.TrimRight(text[a:b], " \n"))
		line := spansIn(clean, a, b)
		width := 0.0
		for _, s := range line {
			pdf.SetFont(fontName, fontStyle(format.Style, s), format.Size)
			width += pdf.GetStringWidth(s.Text)
		}
		x := left + cm
		switch align {
		case "C":
			x = left + (room-width)/2
		case "R":
			x = left + room - cm - width
		}
		if k > 0 { // the next line (on the page the last one went to)
			y = pdf.GetY() + t.lineH()
		}
		pdf.SetXY(x, y)
		for _, s := range line {
			pdf.SetFont(fontName, fontStyle(format.Style, s), format.Size)
			pdf.CellFormat(pdf.GetStringWidth(s.Text), t.lineH(), s.Text, "", 0, "L", false, 0, "")
		}
	}
}

// spansIn are the parts of spans in bytes a to b of their text joined.
func spansIn(spans []lex.Span, a, b int) []lex.Span {
	var in []lex.Span
	at := 0
	for _, s := range spans {
		n := len(s.Text)
		if from, to := max(a, at), min(b, at+n); from < to {
			s.Text = s.Text[from-at : to-at]
			in = append(in, s)
		}
		at += n
	}
	return in
}

// renderDualDialogueLine renders a single line of dual dialogue and returns the height consumed
func (t Tree) renderDualDialogueLine(format rules.Format, text string, columnWidth float64) float64 {
	page, x, top := t.PDF.PageNo(), t.PDF.GetX(), t.PDF.GetY()
	h := t.printDualDialogueLine(format, text, columnWidth)
	// a marker over the block (-colorstyle marker -colorscope block)
	// behind the column's line too, as behind any other line of the block
	if t.bar != nil && strings.TrimSpace(text) != "" && t.PDF.PageNo() == page && h > 0 {
		pageWidth, _ := t.PDF.GetPageSize()
		cf := format
		cf.Left, cf.Right = x, pageWidth-x-columnWidth
		t.headingColor(cf, text, t.bar.block, false, []span{{page, top, top + h}})
	}
	return h
}

// printDualDialogueLine prints one line of a dual dialogue's column at
// the PDF's position, columnWidth wide: the height it took.
func (t Tree) printDualDialogueLine(format rules.Format, text string, columnWidth float64) float64 {
	currentY := t.PDF.GetY()
	if rtl := t.lineRTL(text); strings.TrimSpace(text) != "" && needsBidi(text, rtl) {
		t.bidiPrint(format, text, rtl, t.PDF.GetX(), columnWidth)
		return t.PDF.GetY() - currentY
	}
	fontName, spans := t.Fonts.spans(format.Font, strings.TrimRight(text, "\r\n"))
	t.PDF.SetFont(fontName, format.Style, format.Size)
	if len(spans) == 1 && !styled(spans[0]) {
		t.PDF.MultiCell(columnWidth, lineHeight, spans[0].Text, "", format.Align, false)
		return t.PDF.GetY() - currentY
	}
	// styled text wraps at the margins: keep it in its column
	x := t.PDF.GetX()
	left, top, right, _ := t.PDF.GetMargins()
	pageWidth, _ := t.PDF.GetPageSize()
	t.PDF.SetMargins(x, top, pageWidth-x-columnWidth)
	t.writeSpans(format, fontName, spans)
	t.PDF.Ln(lineHeight)
	t.PDF.SetMargins(left, top, right)
	return t.PDF.GetY() - currentY
}

// Write converts the internal lex.Screenplay format to a PDF file.
// It implements the writer.Writer interface.
// Note: For PDF, the 'w io.Writer' argument is currently ignored as gofpdf
// requires a file path for output. The output file path is taken from PDFWriter.OutputFile.
func (p *PDFWriter) Write(w io.Writer, screenplay lex.Screenplay) error {
	data, err := p.Render(screenplay)
	if err != nil || p.Resume != nil {
		return err
	}
	return os.WriteFile(p.OutputFile, data, 0o644)
}

// Render is the screenplay's PDF, made as Write makes it (OutputFile
// aside), and its drawing in p.Record if set.
// With a Resume it makes no PDF (nil), only the drawing.
func (p *PDFWriter) Render(screenplay lex.Screenplay) ([]byte, error) {
	if p.Resume != nil && p.Record == nil {
		p.Record = &Drawing{}
		defer func() { p.Record = nil }()
	}
	f := p.tree(screenplay)
	if r := p.Resume; r != nil {
		f.resume = r
		if r.From.at != nil {
			if _, _, _, err := f.resumeRows(f.F, rowInfos(f.F)); err != nil {
				return nil, err
			}
		}
	}
	f.Render()
	if p.Resume != nil {
		*p.Record = f.drawing()
		return nil, nil
	}
	var buf bytes.Buffer
	if err := f.PDF.Output(&buf); err != nil {
		return nil, err
	}
	keep := func(int) bool { return true }
	data := buf.Bytes()
	if p.Revisions != nil && p.Revisions.PagesOnly {
		revised := f.revisedPages()
		keep = func(page int) bool { return revised[page] != "" }
		var err error
		if data, err = onlyPages(data, keep); err != nil {
			return nil, err
		}
	}
	if p.Record != nil {
		d := f.drawing()
		kept := d.Pages[:0:0]
		for _, page := range d.Pages {
			if keep(page.Number) {
				kept = append(kept, page)
			}
		}
		d.Pages = kept
		*p.Record = d
	}
	return data, nil
}

// tree is the screenplay ready to render on the writer's paper, with its
// rules.
func (p *PDFWriter) tree(screenplay lex.Screenplay) *Tree {
	if p.MergeOmitted {
		screenplay = lex.MergeOmittedRuns(screenplay)
	}
	if p.Pictures != nil {
		screenplay = lex.WithPictures(screenplay)
	}
	paper, continueds := p.Page, p.Continueds
	if p.Lock != nil { // a lock is a layout: its paper, its CONTINUEDs
		continueds = p.Lock.Continueds
		if p.Lock.Paper != "" {
			paper = p.Lock.Paper
		}
	}
	size, ok := pages[strings.ToLower(paper)]
	if !ok {
		size = "Letter"
	}
	fpdf := NewFpdf("P", "in", size)
	fpdf.SetCreator(creatorFor(p.Revisions), true)
	var pdf Drawer = fpdf
	if p.Record != nil || p.Resume != nil {
		r := NewRecorder(fpdf)
		r.lazy = p.Resume != nil
		pdf = r
	}
	width, height := pdf.GetPageSize()
	elements := p.Elements
	if elements == nil {
		elements = rules.Default
	}
	if size != "Letter" { // the rules' positions, scaled to the page
		scaled := rules.Set{}
		for k, f := range elements {
			f.Left, f.Right = f.Left*width/8.5, f.Right*width/8.5
			scaled[k] = f
		}
		elements = scaled
	}

	// Courier Badi, with the glyphs it lacks for the script's characters
	// from the computer's fonts (fallback.go)
	printed := lex.Printable(screenplay, elements.Hides)    // notes are not printed
	printed = elements.ArrangeIn(printed, p.ScriptLanguage) // capitals, numbers, parentheticals beside the name
	runes := fallbackRunes(printed, p.TitlePage, elements, continueds)
	for _, style := range []string{"", "B", "I", "BI"} {
		AddFont(pdf, "CourierPrime", style, withFallback(font.GetFont("CourierPrime", style), style, runes, p.Language))
	}

	// Set default font for the document
	pdf.SetFont("CourierPrime", "", 12)
	pdf.AddPage()
	pdf.SetMargins(1, 1, 1)
	pdf.SetXY(1, 1)
	t := &Tree{
		revs:         p.Revisions,
		rtl:          p.RTL,
		lock:         p.Lock,
		continueds:   continueds,
		dual:         lex.DualOptions{Names: p.DualNames, SideParen: p.SideParen, ParenMerge: p.ParenMerge},
		dualContd:    p.DualContd,
		paper:        strings.ToLower(size),
		PDF:          pdf,
		Rules:        elements,
		F:            printed,
		DualDialogue: false,
		Fonts:        newFonts(pdf, runes, p.Language),
		Scale:        width / 8.5,
		VScale:       height / 11,
		title:        p.TitlePage,
		titlePics:    p.TitlePictures,
		numberSides:  strings.ToLower(strings.TrimSpace(p.SceneNumbers)),
		moreText:     cmp.Or(strings.TrimSpace(p.More), moreText),
		contdText:    cmp.Or(strings.TrimSpace(p.Contd), contdText),
	}
	if _, ok := pdf.(*Recorder); ok {
		t.starts, t.pageLines = map[int]PageStart{}, map[int][2]int{}
	}
	t.hl().on = lex.HasPageDirectives(t.F)
	if hasTOC(t.F) && !p.tocPass { // a {{TOC}}'s pages: drawn once to know them
		q := *p
		q.Record, q.Resume, q.tocPass = nil, nil, true
		first := q.tree(screenplay)
		first.Render()
		t.hl().toc = first.sectionLabels()
	}
	if p.Pictures != nil {
		t.pictures = &pictures{files: p.Pictures, lines: cmp.Or(p.PictureLines, 12), added: map[string]bool{}}
	}
	return t
}

// drawing is what the tree's Recorder drew, each page with its start and
// lines, numbered in the document (a Resume's from its first page), the
// pages from the one a Resume stopped before left out.
func (t *Tree) drawing() Drawing {
	r, ok := t.PDF.(*Recorder)
	if !ok {
		return Drawing{}
	}
	d := r.Drawing()
	if t.stopAt > 0 {
		d.Pages = d.Pages[:t.stopAt-1]
		next := t.starts[t.stopAt]
		d.Next = &next
	}
	for i := range d.Pages {
		p := &d.Pages[i]
		n := p.Number
		p.Start, p.First, p.Last = t.starts[n], t.pageLines[n][0], t.pageLines[n][1]
		p.Number += t.offset
		if p.Start.Page == 0 {
			p.Start.Page = p.Number
		}
	}
	return d
}

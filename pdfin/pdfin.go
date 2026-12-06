// Package pdfin reads a screenplay from a PDF: the text of a printed
// script (from Lexington, Final Draft, Highland, Fade In, ...), not a
// scanned one. It finds each line's position on the page and tells the
// elements apart by their indents, as a reader does: scene headings and
// action at the margin, dialogue about an inch in, parentheticals a bit
// further, character names about two inches in, transitions at the
// right. Page numbers, (MORE), (CONT'D) and CONTINUED at page breaks are
// dropped, scene numbers in the margins kept, the title page recognised.
// A revision's mark (*) in the right margin marks its element revised
// (lex.Line.Revision): in the set its page's header names, else the
// latest the title page lists (ReadRevisions), else the set its colour
// names, else Blue. Text in a colour without a mark is that colour: a
// scene's in a note on its heading with the colour's name as a tag
// (colors.go).
package pdfin

import (
	"context"
	"fmt"
	"io"
	"math"
	"os"
	"regexp"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/LaPingvino/lexington/internal/pdf"

	"github.com/LaPingvino/lexington/lex"
)

// run is text printed in one go on a line, in inches from the page's
// left edge.
type run struct {
	X, End float64 // where it starts and (about) ends
	Text   string
	Bold   bool
	Italic bool
	Size   float64 // the font size in points (OCR: the words' height), 0 if not known
	// SmallCaps: letters of it were small capitals (a word processor's
	// small caps: lower-case letters drawn as smaller capitals), read
	// back in lower case
	SmallCaps bool
	// SmallFirst: its first glyph is a letter that was a small capital,
	// read in lower case (a typist's lower case the page shows as a
	// capital: a sentence may start there all the same)
	SmallFirst bool
	// Wide are the stretches of typed spaces in it as wide as a gutter
	// (wideSpaces): a word processor's two columns set with spaces, not
	// placed apart, are one run
	Wide []wideGap
	// Inks are its letters by the colour they are printed in (#rrggbb;
	// "" black, or so dark it reads as black)
	Inks map[string]int
}

// wideGap is a stretch of spaces in a run: after its first words words
// (of strings.Fields), from where the text before it ends to where the
// text after it starts.
type wideGap struct {
	words      int
	end, start float64
	small      bool // the text after it starts as SmallFirst says
}

// wideSpaces: spaces typed over as much as this (inches, four of them
// at least) set two pieces of a line apart as a gap between runs would.
const wideSpaces = 0.5

// line is a printed line: its runs from left to right.
type line struct {
	Page int
	Y    float64 // inches from the page's top
	Runs []run
	// numbered: the same scene number in both margins, which makes it a
	// scene heading, INT. or not
	numbered bool
	numberAt float64 // where a scene number before the heading stood
	wordsAt  float64 // where a heading's words stand, its number in the same run
	ocr      bool    // read by OCR, with its misreadings
	typed    bool    // a text's line, set out in Courier's lines (text.go)
	scanned  bool    // a scanned page's text layer (an OCR's)
	// revised: a revision's mark (*) stood in the right margin; set: the
	// revision set it is in
	revised bool
	set     string
	// columns: a speech in two columns starts here (translationBlock);
	// note: a short note at the margin over a speech (marginNote); cue:
	// a name in other case, set as the script's names are
	// (boldCentredNames)
	columns, note, cue bool
	// label: a parenthetical's line right over a speech's two columns
	// (a column's label, over the right one as deep as it stands)
	label bool
	// shot: a shot's heading, foot: a note at a page's foot, in a book's
	// layout (book)
	shot, foot bool
	// pageH is the height of its page's paper in inches (0: Letter's)
	pageH float64
}

// height is the height of the line's paper, in inches.
func (l line) height() float64 {
	if l.pageH <= 0 {
		return 11
	}
	return l.pageH
}

// nearFoot: the line stands within d inches of its page's foot; on
// Letter's height or A4's, within d of where Letter's foot is (as a
// footer stands on both).
func (l line) nearFoot(d float64) bool {
	return l.height()-l.Y < d || l.height() < 12 && l.Y > 11-d
}

func (l line) x() float64   { return l.Runs[0].X }
func (l line) end() float64 { return l.Runs[len(l.Runs)-1].End }
func (l line) text() string { return joinRuns(l.Runs) }
func (l line) upper() bool  { t := l.text(); return t == strings.ToUpper(t) && hasLetter(t) }
func (l line) bold() bool   { return l.Runs[0].Bold }

// inks are the line's letters by their colour (run.Inks).
func (l line) inks() map[string]int {
	var m map[string]int
	for _, r := range l.Runs {
		m = addInks(m, r.Inks)
	}
	return m
}

// addInks is the letters of a and b by colour, in a new map.
func addInks(a, b map[string]int) map[string]int {
	if len(b) == 0 {
		return a
	}
	m := make(map[string]int, len(a)+len(b))
	for k, v := range a {
		m[k] += v
	}
	for k, v := range b {
		m[k] += v
	}
	return m
}

// inkOf is the colour a piece of text is printed in, as #rrggbb; ""
// for black, colours so dark they read as black, and grays (a
// printer's black in a lighter shade, an OCR layer's).
func inkOf(t pdf.Text) string {
	if !t.Colored {
		return ""
	}
	c := [3]uint8{uint8(math.Round(t.Color[0] * 255)), uint8(math.Round(t.Color[1] * 255)), uint8(math.Round(t.Color[2] * 255))}
	if lex.Dark(c) || lex.Gray(c) {
		return ""
	}
	return fmt.Sprintf("#%02x%02x%02x", c[0], c[1], c[2])
}

// smallCaps: the line has letters set in small capitals.
func (l line) smallCaps() bool {
	for _, r := range l.Runs {
		if r.SmallCaps {
			return true
		}
	}
	return false
}
func joinRuns(rs []run) string {
	var p []string
	for _, r := range rs {
		p = append(p, r.Text)
	}
	return strings.Join(p, " ")
}

func hasLetter(s string) bool {
	for _, r := range s {
		if 'a' <= r && r <= 'z' || 'A' <= r && r <= 'Z' || r > 127 {
			return true
		}
	}
	return false
}

// ReadFile reads the screenplay in a PDF file.
func ReadFile(path string) (lex.Screenplay, error) {
	return ReadFileWith(path, Options{})
}

// ReadFileWith reads the screenplay in a PDF file, OCRing scanned pages
// if opts has an OCR.
func ReadFileWith(path string, opts Options) (lex.Screenplay, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return nil, err
	}
	return ReadWith(f, st.Size(), opts)
}

// ScannedPages counts the pages of the PDF file at path that have no text
// (scanned: OCR reads them) and all its pages, without reading them, so a
// program can ask how to read them first.
func ScannedPages(path string) (scanned, pages int, err error) {
	err = eachPage(path, func(i int, p pdf.Page) {
		pages++
		if len(lines(i, p)) == 0 {
			scanned++
		}
	})
	return scanned, pages, err
}

// eachPage gives do every page of the PDF file at path, numbered from 1
// (a page the PDF lacks is left out).
func eachPage(path string, do func(i int, p pdf.Page)) (err error) {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return err
	}
	defer func() {
		if p := recover(); p != nil { // the PDF library panics on some files
			err = fmt.Errorf("reading the PDF: %v", p)
		}
	}()
	doc, err := pdf.NewReader(f, st.Size())
	if err != nil {
		return err
	}
	for i := 1; i <= doc.NumPage(); i++ {
		if p := doc.Page(i); !p.V.IsNull() {
			do(i, p)
		}
	}
	return nil
}

// Read reads the screenplay in a PDF.
func Read(r io.ReaderAt, size int64) (lex.Screenplay, error) {
	return ReadWith(r, size, Options{})
}

// ReadWith reads the screenplay in a PDF, OCRing scanned pages if opts
// has an OCR.
func ReadWith(r io.ReaderAt, size int64, opts Options) (lex.Screenplay, error) {
	pages, err := readPages(r, size, opts)
	if err != nil {
		return nil, err
	}
	s, _, err := classifyWith(opts, pages)
	return s, err
}

// ReadRevisions reads the screenplay in a PDF as ReadWith does, with its
// revision sets, oldest first: those its title page lists ("Blue
// Revisions - 10/31/06") and its pages' headers name ("Tan Rev.
// 11/2/06"), by the names they give. A line with a revision's mark is in
// its page's header's set; without a header, in the latest set (when the
// PDF names none, the first after White in opts.RevisionOrder: Blue).
func ReadRevisions(r io.ReaderAt, size int64, opts Options) (lex.Screenplay, []lex.RevisionSet, error) {
	pages, err := readPages(r, size, opts)
	if err != nil {
		return nil, nil, err
	}
	return classifyWith(opts, pages)
}

// classifyWith classifies the pages with opts' settings.
func classifyWith(opts Options, pages document) (lex.Screenplay, []lex.RevisionSet, error) {
	s, sets, _, err := classifyPages(opts, pages)
	return s, sets, err
}

// classifyPages classifies the pages with opts' settings, with each
// page's facts.
func classifyPages(opts Options, d document) (
	lex.Screenplay, []lex.RevisionSet, []PrintedPage, error) {
	seq, ok := lex.RevisionSequenceIn(opts.RevisionOrder, opts.RevisionOrders)
	if !ok {
		return nil, nil, nil, fmt.Errorf("no revision order %q (%s)", opts.RevisionOrder, lex.RevisionSequenceKeys())
	}
	escapeBrackets(d.pages) // (printed, no notes)
	s, ds, sets, printed := classify(d.pages, d.width, scenePattern(opts.Scenes), opts.Extensions, seq,
		opts.ParenMerge, d.writer)
	if opts.Pattern != "" {
		for i, l := range s {
			if l.Type == lex.TypeScene {
				s[i].Contents, _ = opts.Language.Unprinted(l.Contents, opts.Pattern)
			}
		}
	}
	if opts.ImportNotes {
		bracketDoubts(s, ds)
		s = writeDoubts(s, ds) // (notes go into rows: the rows stay)
	}
	return s, sets, printed, nil
}

// document is what a PDF gives to read: its pages' lines, their width
// in inches, and the program it was written with.
type document struct {
	pages  [][]line
	width  float64
	writer writer
}

// readPages is the lines of every page that could be read (OCRed if opts
// has an OCR), the pages' width in inches, and the PDF's writer.
func readPages(r io.ReaderAt, size int64, opts Options) (_ document, err error) {
	pages, width, w, err := readLines(r, size, opts)
	return document{pages, width, w}, err
}

// readLines is readPages's reading.
//
//nolint:gocyclo // long-standing: readPages's body, its writer added
func readLines(r io.ReaderAt, size int64, opts Options) (pages [][]line, width float64, w writer, err error) {
	defer func() {
		if p := recover(); p != nil { // the PDF library panics on some files
			err = fmt.Errorf("reading the PDF: %v", p)
		}
	}()
	doc, err := pdf.NewReader(r, size)
	if err != nil {
		return nil, 0, writer{}, err
	}
	var firstErr error
	width = 8.5
	ctx := opts.Context
	if ctx == nil {
		ctx = context.Background()
	}
	last := doc.NumPage()
	if opts.MaxPages > 0 && opts.MaxPages < last {
		last = opts.MaxPages
	}
	for i := 1; i <= last; i++ {
		if err := ctx.Err(); err != nil {
			return nil, 0, writer{}, err
		}
		p := doc.Page(i)
		if p.V.IsNull() {
			continue
		}
		if _, _, w, _, ok := mediaBox(p); ok {
			width = w
		}
		ls, err := readPage(ctx, i, p, width, opts)
		// every page counts, read or not, so the count reaches the end
		if opts.Progress != nil {
			opts.Progress(i, last)
		}
		if ctx.Err() != nil {
			return nil, 0, writer{}, ctx.Err()
		}
		if err != nil {
			// a page that cannot be read is left out, not the script
			if firstErr == nil {
				firstErr = fmt.Errorf("page %d: %v", i, err)
			}
			if opts.Skipped != nil {
				opts.Skipped(i, err)
			}
			continue
		}
		pages = append(pages, ls)
	}
	if len(pages) == 0 {
		if firstErr != nil {
			return nil, 0, writer{}, firstErr
		}
		return nil, 0, writer{}, fmt.Errorf("no pages")
	}
	all := 0
	for _, p := range pages {
		all += len(p)
	}
	if all == 0 {
		return nil, 0, writer{}, fmt.Errorf("the PDF has no text: a scanned document needs OCR")
	}
	info := doc.Trailer().Key("Info")
	return pages, width, writer{info.Key("Creator").Text(), info.Key("Producer").Text()}, nil
}

// readPage is a page's lines: its text, or what OCR reads in its scan.
func readPage(ctx context.Context, i int, p pdf.Page, width float64, opts Options) (ls []line, err error) {
	defer func() {
		if r := recover(); r != nil { // the PDF library panics on broken data
			err = fmt.Errorf("%v", r)
		}
	}()
	defer func() { // each line knows its paper's height (line.nearFoot)
		if _, _, _, h, ok := mediaBox(p); ok {
			for k := range ls {
				ls[k].pageH = h
			}
		}
	}()
	ls = lines(i, p)
	if opts.OCR != nil && (len(ls) == 0 || opts.OCRText && isScan(p)) { // a scanned page
		read, err := ocrPage(ctx, i, p, width, opts.OCR)
		if err == nil || len(ls) == 0 || ctx.Err() != nil {
			ls = read
			return ls, err
		}
		// OCR could not read it: its own text layer, then
	}
	if rtlPage(ls) {
		mirror(ls, width, true)
	}
	if len(ls) > 0 && isScan(p) { // a scan's text layer, an OCR's
		for k := range ls {
			ls[k].scanned = true
		}
	}
	return ls, nil
}

// joinSplitLines joins the pieces of a line a scan's text layer prints at
// two heights (the page skewed or curved under the camera: "small radio
// plays a" and, a little lower, "minuet. Pat is"): a line just under or
// over the one before it, far closer than the next line, going on where
// it ends (or ending where it starts), each with words. A speck a little
// off the line, or words far apart on it, stay apart. Only lines of a
// scan's layer, once the page is clean: a page's furniture (a running
// watermark, CONTINUED) is gone before it could be joined to a line.
func joinSplitLines(ls []line) []line {
	if len(ls) < 5 {
		return ls
	}
	gaps := make([]float64, 0, len(ls)-1)
	for i := 1; i < len(ls); i++ {
		gaps = append(gaps, ls[i].Y-ls[i-1].Y)
	}
	sort.Float64s(gaps)
	step := gaps[len(gaps)/2] // a line's
	out := []line{ls[0]}
	for _, l := range ls[1:] {
		p := &out[len(out)-1]
		if l.scanned && p.scanned && l.Page == p.Page && l.Y-p.Y < 0.35*step && (math.Abs(l.x()-p.end()) <= 0.3 || math.Abs(p.x()-l.end()) <= 0.3) &&
			letters(l.text()) >= 2 && letters(p.text()) >= 2 {
			if len(l.text()) > len(p.text()) {
				p.Y = l.Y // the height of the longer piece
			}
			p.Runs = joinPieces(p.Runs, l.Runs)
			continue
		}
		out = append(out, l)
	}
	return out
}

// joinPieces are the runs of a line's two pieces as one line's: a scene
// number the page's cleaning put at a heading's end ("#30#") stays at
// the end of the whole heading, the same number printed at the other
// piece's end ("… (DAY 3) 18") going.
func joinPieces(a, b []run) []run {
	var tag *run
	var rest []run
	for _, r := range append(append([]run(nil), a...), b...) {
		if strings.HasPrefix(r.Text, "#") && strings.HasSuffix(r.Text, "#") && len(r.Text) > 2 && tag == nil {
			r := r
			tag = &r
			continue
		}
		rest = append(rest, r)
	}
	rest = mergeRuns(rest)
	if tag == nil || len(rest) == 0 {
		return rest
	}
	last := &rest[len(rest)-1]
	if num := strings.Trim(tag.Text, "#"); strings.HasSuffix(last.Text, " "+num) {
		last.Text = strings.TrimSuffix(last.Text, " "+num)
	} else if last.Text == num && len(rest) > 1 {
		rest = rest[:len(rest)-1]
		last = &rest[len(rest)-1]
	}
	tag.X, tag.End = last.End, last.End
	return append(rest, *tag)
}

// mergeRuns are runs from left to right, those that overlap or nearly
// touch made one (words of an OCR text layer, each placed on its own,
// estimated too wide).
func mergeRuns(runs []run) []run {
	sort.SliceStable(runs, func(a, b int) bool { return runs[a].X < runs[b].X })
	var joined []run
	for _, r := range runs {
		if n := len(joined); n > 0 && r.X < joined[n-1].End+0.15 {
			j := &joined[n-1]
			j.SmallCaps = j.SmallCaps || r.SmallCaps
			j.Inks = addInks(j.Inks, r.Inks)
			for _, w := range r.Wide {
				w.words += len(strings.Fields(j.Text))
				j.Wide = append(j.Wide, w)
			}
			j.Text = strings.TrimRight(j.Text, " ") + " " + strings.TrimLeft(r.Text, " ")
			j.End = math.Max(j.End, r.End)
			continue
		}
		joined = append(joined, r)
	}
	return joined
}

// ocrPage is a page's lines as OCR reads its scan.
func ocrPage(ctx context.Context, i int, p pdf.Page, width float64, ocr OCR) ([]line, error) {
	img, err := pageImage(p)
	if err != nil {
		return nil, err
	}
	dpi := float64(img.Bounds().Dx()) / width
	hocr, err := hocrOf(ctx, ocr, img, dpi)
	if err != nil {
		return nil, err
	}
	ls := hocrLines(i, hocr, dpi)
	if rtlPage(ls) {
		mirror(ls, width, false)
	}
	return ls, nil
}

// mediaBox is the page's paper in inches: where it starts and its width
// and height. Its own box or, as many writers give all pages one, the
// one it inherits from its page tree; ok is false when it has none.
func mediaBox(p pdf.Page) (x0, y0, width, height float64, ok bool) {
	box := p.MediaBox()
	if box.Len() != 4 {
		return 0, 0, 0, 0, false
	}
	a, b, c, d := box.Index(0).Float64(), box.Index(1).Float64(), box.Index(2).Float64(), box.Index(3).Float64()
	if c-a <= 0 || d-b <= 0 {
		return 0, 0, 0, 0, false
	}
	return a / 72, b / 72, (c - a) / 72, (d - b) / 72, true
}

// lines are a page's text lines, top to bottom.
func lines(page int, p pdf.Page) []line {
	x0, y0, width, height := 0.0, 0.0, 8.5, 11.0
	if bx, by, w, h, ok := mediaBox(p); ok {
		x0, y0, width, height = bx, by, w, h
	}
	// a page shown upside down (/Rotate 180, as some scans are, their OCR
	// text upside down with them): read as it is shown, its glyphs turned
	// the right way up, else every line's words came out back to front
	turned := p.Rotate() == 180
	type glyph struct {
		x, y, size, w float64 // w: the glyph's width, 0 if the PDF does not say
		s             string
		bold, italic  bool
		font          string
		sc            bool   // a small capital, read in lower case
		ink           string // its colour (#rrggbb), "" black
	}
	var gs []glyph
	for _, t := range p.Content().Text {
		if t.S == "" || t.S == "\n" || t.S == "\r" || t.S == "\uFFFD" { // no Unicode for it: lost
			continue
		}
		font := strings.ToLower(t.Font)
		x, y, size, w := t.X/72-x0, height-(t.Y/72-y0), t.FontSize, t.W/72
		if turned {
			x, y, size, w = width-x, height-y, math.Abs(size), math.Abs(w)
		}
		gs = append(gs, glyph{x, y, size, w, t.S,
			strings.Contains(font, "bold") || strings.HasSuffix(t.Font, "B"),
			strings.Contains(font, "italic") || strings.Contains(font, "oblique"), t.Font, false, inkOf(t)})
	}
	smallCapitals(len(gs), func(i int) (x, y, size float64, s, font string) {
		g := gs[i]
		return g.x, g.y, g.size, g.s, g.font
	}, func(i int, full float64) {
		gs[i].size, gs[i].sc = full, true
		gs[i].s = strings.ToLower(gs[i].s)
	})
	// rows: glyphs on (nearly) the same baseline, in the order printed
	sort.SliceStable(gs, func(i, j int) bool { return gs[i].y < gs[j].y-0.02 })
	var out []line
	for i := 0; i < len(gs); {
		j := i
		for j < len(gs) && math.Abs(gs[j].y-gs[i].y) < 0.03 {
			j++
		}
		row := gs[i:j]
		// runs in the order the PDF draws them: a glyph goes on the run if
		// it is where the run's text ends, or where the glyph before it was
		// (a run drawn from one position, glyphs without widths); then the
		// runs from left to right
		var runs []run
		est, last := -1.0, -1.0 // where the run's text should end; the glyph before
		// the typed spaces since the run's last other glyph: how many, and
		// where that glyph ended (wideGap)
		spaces, textEnd := 0, 0.0
		for _, g := range row {
			em := g.size / 72 // the font size, in inches
			if em == 0 {
				em = 1.0 / 6
			}
			cw := 0.6 * em // Courier's width, where the PDF gives none
			onRun := math.Abs(g.x-last) < 0.02 || (g.x >= est-0.5*em && g.x <= est+0.9*em)
			if len(runs) == 0 || !onRun {
				if len(runs) > 0 && strings.TrimSpace(runs[len(runs)-1].Text) == "" {
					runs = runs[:len(runs)-1]
				}
				runs = append(runs, run{X: g.x, Bold: g.bold, Italic: g.italic, Size: g.size})
				est, spaces = g.x, 0
			}
			r := &runs[len(runs)-1]
			r.SmallCaps = r.SmallCaps || g.sc
			if strings.IndexFunc(g.s, unicode.IsLetter) >= 0 {
				if r.Inks == nil {
					r.Inks = map[string]int{}
				}
				r.Inks[g.ink]++
			}
			// a run starts at its first glyph that is not a space: a line
			// indented with spaces (Ghostscript's "(    NAME)Tj") stands
			// where its text does, not where its spaces began (in a font
			// whose widths are unknown, its glyphs all drawn from one
			// position: where the estimate has got to)
			if strings.TrimSpace(r.Text) == "" && strings.TrimSpace(g.s) != "" {
				r.X, r.Text = g.x, ""
				if math.Abs(g.x-last) < 0.02 {
					r.X = math.Max(est, g.x)
				}
				first, _ := utf8.DecodeRuneInString(g.s)
				r.SmallFirst = g.sc && unicode.IsLower(first)
			}
			if g.s == " " {
				spaces++
			} else {
				if spaces >= 4 && strings.TrimSpace(r.Text) != "" && g.x-textEnd >= wideSpaces {
					first, _ := utf8.DecodeRuneInString(g.s)
					r.Wide = append(r.Wide, wideGap{len(strings.Fields(r.Text)), textEnd, g.x, g.sc && unicode.IsLower(first)})
				}
				spaces = 0
			}
			// a glyph after the run's estimated end with a gap is a space
			// the PDF left out
			if g.x > est+0.15*em && !strings.HasSuffix(r.Text, " ") && g.s != " " {
				r.Text += " "
			}
			r.Text += g.s
			adv := g.w
			if adv <= 0 { // one of the standard fonts, which need not say
				adv = standardWidth(g.font, g.s, g.size)
			}
			if adv <= 0 { // Courier's width a character; a combining mark has none
				for _, c := range g.s {
					if !unicode.Is(unicode.Mn, c) {
						adv += cw
					}
				}
			}
			// from the glyph's own position: the PDF's widths can be wider
			// than its spacing (tight tracking), and adding them up drifted
			// past the text until a word was split in two; glyphs drawn
			// from one position add up
			if math.Abs(g.x-last) < 0.02 {
				est = math.Max(est, g.x) + adv
			} else {
				est = g.x + adv
			}
			last = g.x
			r.End = est
			if g.s != " " {
				textEnd = est
			}
		}
		runs = mergeRuns(runs)
		var clean []run
		for _, r := range runs {
			r.Text = strings.Join(strings.Fields(r.Text), " ")
			if r.Text != "" {
				clean = append(clean, r)
			}
		}
		if len(clean) > 0 {
			out = append(out, line{Page: page, Y: row[0].y, Runs: clean})
		}
		i = j
	}
	return out
}

var (
	pageNumber      = regexp.MustCompile(`^\(?\d+[A-Z]?(-\d+[A-Z]?)?\.?\)?$`)                    // 12, 12A., 70A-71.
	numberedHeading = regexp.MustCompile(`^([A-Z]?[0-9]+[A-Z]?\.?)(?: +|/ *)(.+)$`)              // 12. INT., 12/INT.
	sceneNumber     = regexp.MustCompile(`^[A-Z]?[0-9]+(-?[A-Z]{1,3})?(-[0-9]+[A-Z]{0,3})?\.?$`) // 12, 12A, 4-A, P3, 46-47
	marginNumber    = regexp.MustCompile(`^[A-Z]{0,3}[0-9]+[A-Z]{0,3}(-[0-9]+[A-Z]{0,3})?\.?$`)  // 12, VX8, AA39, 46-47
	elementNumber   = regexp.MustCompile(`^[A-Z]{0,2}[0-9]{1,3}[A-Z]{0,3}$`)                     // 3, 3O, 12AB, S1
	more            = regexp.MustCompile(`^\(\s*(MORE|more)\s*\)$`)
	// (and "(con't)", as some scripts misspell it)
	contdAlone   = regexp.MustCompile(`^\((CONT'D|CONT’D|CONTINUED|cont'd|(?i:con['’]t))\)$`)
	contd        = regexp.MustCompile(`\s*\((CONT'D|CONT’D|CONTINUED|cont'd|(?i:con['’]t))\)\s*$`)
	continued    = regexp.MustCompile(`^\(?CONTINUED[:)]?\)?$|^CONTINUED:? ?(\(\d+\))?$`)
	revisionMark = regexp.MustCompile(`^\*+$`)
	trailingMark = regexp.MustCompile(` +\*+$`)
	// a comma for the full stop: as OCR often reads it
	scenePrefix = regexp.MustCompile(`^(INT|EXT|EST|INT\.?/EXT|EXT\.?/INT|I/E)[ .,]`)
	ocrComma    = regexp.MustCompile(`^(INT|EXT|EST|I/E),`)
	// (and a typescript's CUT TO without its colon)
	transition = regexp.MustCompile(`(TO:|TO BLACK\.|OUT\.|IN:|\b(CUT|DISSOLVE|BACK|WIPE) TO\.?)$`)
	// "Written by", "Written and Directed by", "Original screenplay by"
	creditLine = regexp.MustCompile(`(?i)^(((original|final|revised) )?(written|directed|screenplay|teleplay|story|adapted|created|produced)` +
		`(,? (and|&) (written|directed|produced|screenplay))*( for the screen)? by|by|an? .* by):?$`)
	// what a script is based on: "From a story by ...", "Based on the
	// novel by ...", "Based on:"
	sourceStart = regexp.MustCompile(`(?i)^((based (up)?on|adapted from|inspired by|suggested by)\b|` +
		`from (a|an|the) .*\bby\b)`)
	// the script's last line; and the fade out before it
	endMark  = regexp.MustCompile(`^(THE END|END|FIN)\.?( #[^#]*#)?$`)
	fadeOut  = regexp.MustCompile(`^(FADE OUT|FADE TO BLACK|CUT TO BLACK)[.:]?( #[^#]*#)?$`)
	dateLike = regexp.MustCompile(`(?i)\b(19|20)\d\d\b|\b(draft|revis)`)
)

// scenePattern matches the start of a scene heading: starts are the words
// headings start with in the script's language (Lexington's Scenes for
// it); nil is English.
func scenePattern(starts []string) *regexp.Regexp {
	if len(starts) == 0 {
		return scenePrefix
	}
	alts := make([]string, 0, len(starts))
	var signs []string // words ending in a sign need nothing after them (○)
	for _, st := range starts {
		st = strings.TrimSuffix(strings.TrimSpace(st), ".")
		if last, _ := utf8.DecodeLastRuneInString(st); st != "" && !unicode.IsLetter(last) && !unicode.IsDigit(last) {
			signs = append(signs, regexp.QuoteMeta(st))
			continue
		}
		alts = append(alts, regexp.QuoteMeta(st))
	}
	sort.Slice(alts, func(i, j int) bool { return len(alts[i]) > len(alts[j]) }) // the longest first
	pattern := `^(` + strings.Join(alts, "|") + `)[ .,]`
	if len(alts) == 0 {
		pattern = `^$.` // matches nothing
	}
	if len(signs) > 0 {
		pattern += `|^(` + strings.Join(signs, "|") + `)`
	}
	return regexp.MustCompile(pattern)
}

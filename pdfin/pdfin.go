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
//
// The PDF's lines and runs, OCR, right-to-left pages, small capitals and
// garbled text layers are InQuire's general PDF reading (pdfread, on its
// parser pdfparse); what is screenplay-shaped is here.
package pdfin

import (
	"fmt"
	"io"
	"math"
	"os"
	"regexp"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/LaPingvino/inquire/pdfread"

	"github.com/LaPingvino/lexington/lex"
)

// run is text printed in one go on a line (pdfread.Run), in inches from
// the page's left edge.
type run = pdfread.Run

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
func (l line) text() string { return pdfread.JoinRuns(l.Runs) }
func (l line) upper() bool  { t := l.text(); return t == strings.ToUpper(t) && hasLetter(t) }
func (l line) bold() bool   { return l.Runs[0].Bold }

// inks are the line's letters by their colour (run.Inks).
func (l line) inks() map[string]int {
	var m map[string]int
	for _, r := range l.Runs {
		m = pdfread.AddInks(m, r.Inks)
	}
	return m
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
func readPages(r io.ReaderAt, size int64, opts Options) (document, error) {
	d, err := pdfread.Read(r, size, pdfread.Options{OCR: opts.OCR, OCRText: opts.OCRText, Progress: opts.Progress,
		Skipped: opts.Skipped, Context: opts.Context, MaxPages: opts.MaxPages})
	if err != nil {
		return document{}, err
	}
	pages := make([][]line, len(d.Pages))
	for i, p := range d.Pages {
		pages[i] = fromRead(p)
	}
	return document{pages, d.Width, writer{d.Creator, d.Producer}}, nil
}

// fromRead are lines as pdfread reads them, as the lines classified here.
func fromRead(ls []pdfread.Line) []line {
	if ls == nil {
		return nil
	}
	out := make([]line, len(ls))
	for i, l := range ls {
		out[i] = line{Page: l.Page, Y: l.Y, Runs: l.Runs, pageH: l.PageH, ocr: l.OCR, scanned: l.Scanned}
	}
	return out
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
	rest = pdfread.MergeRuns(rest)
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

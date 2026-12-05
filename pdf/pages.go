package pdf

import (
	"cmp"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/LaPingvino/lexington/lex"
)

// Locked pages in print (lex.PageLock): each locked page after the first
// starts where its anchor is found, with a page break of its own (a
// typeLock row, put in before the render); text that does not fit before
// the next locked page goes on to A-pages, named between the two
// (lex.PageLabelBetween); a page whose anchor is gone gives its number to
// the page before the next one found ("12-13"). The labels are printed
// once the text is laid out, as "12A." where the page number goes (none on
// the first page, as before).
//
// Scenes' CONTINUEDs (PDFWriter.Continueds): a scene broken over pages has
// "(CONTINUED)" on the line under its last text on the page, ending where
// a transition ends, and "CONTINUED:" at the top of the next (at the
// heading's place, its number in both margins; "CONTINUED: (2)" on the
// scene's second page after its first, and on), as screenwriting software
// puts them in a shooting script (johnaugust.com/?p=3959: "most
// screenwriting software will offer to put CONTINUED: at the top left of
// the next page, next to the scene number"; the bottom's "(CONTINUED)" as
// SimplyScripts' format sample has it under a page's (MORE), and a school's
// format page, seen as a search snippet only: "(CONTINUED)" at the bottom
// of the page where the break occurs; Charles Deemer's guide has the top's
// (and an old "CONTINUED 2:"); the "(2)" is Final Draft's way as
// remembered, not seen in a source). They take
// lines: a page keeps its last line free for the bottom one always (so
// that a page's text does not depend on what follows it), and a page that
// continues a scene starts two lines down.

// The row a locked page starts with (its label in Contents).
const typeLock = "_lock"

// rowInfo is what is known of a row while rendering: its colour block,
// and where it came from in the screenplay (origin: its row in t.F, -1 for
// a row the writer put in; word: the word of that row it starts at, for
// the rest of a row broken in two; lines, on a locked page's row: its
// page starts after so many lines of the row after it, 0 at it).
type rowInfo struct {
	block, origin, word int
	lines               int
}

func rowInfos(rows []lex.Line) []rowInfo {
	blocks := lex.ColorBlocks(rows)
	out := make([]rowInfo, len(rows))
	for i := range rows {
		out[i] = rowInfo{block: blocks[i], origin: i}
	}
	return out
}

// pageState follows the pages as they are made.
type pageState struct {
	bodyFirst int                 // the first page of the body (after the title page)
	locks     map[int]string      // the pages a locked page began, by PDF page: its label
	starts    map[int]lex.PagePos // each body page's first text (its origin row and word)
	firstRev  map[int]string      // the revision of that text's row
	top       float64             // where the text starts on the page topPage
	topPage   int
	// CONTINUED
	inScene    bool   // a scene's text is being printed
	scene      string // its number
	rtl        bool   // its heading reads right to left: its CONTINUEDs mirrored
	contd      int    // its pages so far after its first
	continuing bool   // the page being made continues the scene
	marks      []contMark
	lastPage   int     // the last text printed: its page
	lastBottom float64 // and foot
	heading    bool    // a scene heading is being printed
}

// contMark is a CONTINUED to draw: at the top of a page or the foot.
type contMark struct {
	page  int
	y     float64
	top   bool
	scene string
	nth   int
	rtl   bool // mirrored, for a scene whose heading reads right to left
}

func (t *Tree) state() *pageState {
	if t.pages == nil {
		t.pages = &pageState{locks: map[int]string{}, starts: map[int]lex.PagePos{}, firstRev: map[int]string{}}
	}
	return t.pages
}

// textTop is where text starts on the page the PDF is on.
func (t *Tree) textTop() float64 {
	_, top, _, _ := t.PDF.GetMargins()
	if s := t.pages; s != nil && s.topPage == t.PDF.PageNo() && s.top > 0 {
		return s.top
	}
	return top
}

// pageBegins is the header of each new page: a page that continues a
// scene starts lower, for its CONTINUED:.
func (t *Tree) pageBegins() {
	t.pageStarted()
	t.highlandPage()
	s := t.state()
	_, top, _, _ := t.PDF.GetMargins()
	y := top
	if t.continueds && s.continuing {
		s.contd++
		s.marks = append(s.marks, contMark{page: t.PDF.PageNo(), y: top, top: true, scene: s.scene, nth: s.contd, rtl: s.rtl})
		y += 2 * lineHeight
	}
	s.continuing = false
	s.top, s.topPage = y, t.PDF.PageNo()
	t.PDF.SetY(y)
	if t.printing != nil { // a text going on here goes on from y
		t.printing.at(t.PDF, y)
	}
	if t.lockNext != "" { // a locked page that starts within a row
		s.locks[t.PDF.PageNo()], t.lockNext = t.lockNext, ""
	}
}

// breaking notes that the page breaks here: whether the next page
// continues the scene, and the (CONTINUED) at this one's foot, at y (0:
// under the last text on the page).
func (t *Tree) breaking(cont bool, y float64) {
	s := t.state()
	cont = cont && s.inScene
	if t.continueds && cont {
		if y == 0 {
			y = t.PDF.GetY()
			if s.lastPage == t.PDF.PageNo() {
				y = s.lastBottom
			}
		}
		s.marks = append(s.marks, contMark{page: t.PDF.PageNo(), y: y, rtl: s.rtl})
	}
	s.continuing = cont
}

// newPage starts a new page here; cont: the scene goes on on it.
func (t *Tree) newPage(cont bool) { t.newPageAt(cont, 0) }

// newPageAt starts a new page, the page's text ending at y (0: its last
// line; for its (CONTINUED)), what is printing cut there (printed): a
// row's, or dual dialogue's (printDual), page break alike.
func (t *Tree) newPageAt(cont bool, y float64) {
	if t.printing != nil {
		t.printing.cut(t.PDF)
	}
	t.breaking(cont, y)
	t.PDF.AddPage()
}

// headingAhead tells whether the next row from i that prints is a scene
// heading or a section (or the script ends): a page break before it
// continues no scene.
func headingAhead(rows lex.Screenplay, i int) bool {
	for k := i; k < len(rows); k++ {
		switch rows[k].Type {
		case lex.TypeEmpty, typeLock, typeBreak, lex.TypeNote, lex.TypeSynopsis:
			continue
		case lex.TypeScene, lex.TypeSection, lex.TypeNewPage:
			return true
		}
		return false
	}
	return true
}

// textPrinted follows the body's text as printed: its last line (for a
// (CONTINUED) under it), and the first text of each page (for a lock).
func (t *Tree) textPrinted(row lex.Line, info rowInfo, spans []span) {
	if len(spans) == 0 {
		return
	}
	s := t.state()
	last := spans[len(spans)-1]
	s.lastPage, s.lastBottom = last.page, last.bottom
	if t.pageLines != nil && info.origin >= 0 && info.origin < len(t.F) && t.F[info.origin].Source > 0 {
		line := t.F[info.origin].Source
		for _, sp := range spans {
			l, ok := t.pageLines[sp.page]
			if !ok || line < l[0] {
				l[0] = line
			}
			l[1] = max(l[1], line)
			t.pageLines[sp.page] = l
		}
	}
	if info.origin < 0 || lex.PageText(row) == "" && row.Type != lex.TypeSection && row.Type != lex.TypeDualOpen {
		return
	}
	if row.Type == lex.TypeDualOpen { // its first page: those it goes on to start within it (dualPageStarted)
		spans = spans[:1]
	}
	lines := 0
	for n, sp := range spans {
		if _, ok := s.starts[sp.page]; !ok && sp.page >= s.bodyFirst {
			word := info.word
			if n > 0 { // the row went on from the page before: after its lines there
				word += t.wordAtLine(row, lines)
			}
			s.starts[sp.page] = lex.PagePos{Row: info.origin, Word: word}
			s.firstRev[sp.page] = row.Revision
		}
		lines += int(math.Round((sp.bottom - sp.top) / lineHeight))
	}
}

// wordAtLine is the word (of the row's text, lex.PageFields) its line n
// starts with, as the row wraps.
func (t *Tree) wordAtLine(row lex.Line, n int) int {
	if row.Continued != "" && !t.flat(row, t.pageBox()) {
		// the words of the parts before the first piece on line n, and
		// of its part's pieces above it (but the words its format puts
		// before its text)
		pieces, _ := t.joinedPieces(row, t.pageBox())
		parts := append(lex.Screenplay{{Type: row.Type, Contents: row.Contents}}, row.Joined()...)
		at := slices.IndexFunc(pieces, func(p joinPiece) bool { return p.line >= n && !p.sep })
		if at < 0 {
			return len(lex.PageFields(row))
		}
		w, above := 0, 0
		for k := range pieces[at].part {
			w += len(strings.Fields(lex.PageText(parts[k])))
		}
		for _, p := range pieces[:at] {
			if p.part == pieces[at].part && !p.sep {
				above += len(strings.Fields(spansText(p.spans)))
			}
		}
		if above > 0 {
			above -= len(strings.Fields(pieces[at].f.Prefix))
		}
		return w + max(0, above)
	}
	f, printed := t.format(row.Type, row.Contents)
	pageWidth, _ := t.PDF.GetPageSize()
	width := pageWidth - f.Left - f.Right
	if row.Continued != "" { // printed as one text, the joined rows with it
		var left, right float64
		f, printed, left, right = t.flatIn(row, t.pageBox())
		width = right - left
	}
	text, starts := t.wrap(f, printed, width)
	if n >= len(starts) {
		return len(lex.PageFields(row))
	}
	w := len(strings.Fields(text[:starts[n]])) - len(strings.Fields(f.Prefix))
	return max(0, w)
}

// lockRows puts in the locked pages' breaks: before each page's first
// row, or within it (a speech with (MORE) and its CONT'D). A row that
// does not break (a heading) breaks before it; a break before a row goes
// before the blank lines and sections in front of it. A dual dialogue
// breaks before it at its start, else within it where the page starts
// (t.dualLocks, for printDual). It notes the pages found (found[i] for
// the lock's page i).
func (t *Tree) lockRows(rows lex.Screenplay, info []rowInfo) (lex.Screenplay, []rowInfo, []bool) {
	pos := lex.LocatePages(rows, t.lock)
	found := make([]bool, len(pos))
	if len(found) > 0 {
		found[0] = true
	}
	t.dualLocks = map[int][]dualLock{}
	for i := len(pos) - 1; i >= 1; i-- {
		at := pos[i]
		if at == lex.Missing {
			continue
		}
		found[i] = true
		label := t.lock.Pages[i].Label
		r, w := at.Row, at.Word
		if open, ok := dualOpenOf(rows, r); ok {
			if w > 0 || slices.ContainsFunc(rows[open:r], func(l lex.Line) bool { return lex.PageText(l) != "" }) {
				o := info[r].origin
				t.dualLocks[o] = append(t.dualLocks[o], dualLock{word: info[r].word + w, label: label, page: i})
				continue
			}
			r, w = open, 0 // at its start: before it
		}
		row := rows[r]
		part, cut, within := t.wordPlace(row, w)
		lock := lex.Line{Type: typeLock, Contents: label, Color: row.Color, Block: row.Block}
		parts := append(lex.Screenplay{{Type: row.Type, Contents: row.Contents}}, row.Joined()...)
		// a speech, at its row or within its speech: broken with (MORE)
		// and its CONT'D, as the pagination breaks one (not between a
		// parenthetical's lines, nor a name's and the line after it)
		speaker := ""
		pt := parts[part].Type
		if t.pagination.More && (!within && (row.Type == lex.TypeDialog || row.Type == lex.TypeParen) ||
			within && cut > 0 && pt == lex.TypeDialog) {
			speaker = speechOf(rows, r)
			if row.Type == lex.TypeSpeaker {
				speaker = row.Contents
			}
		}
		if speaker != "" {
			if !within {
				part, cut = 0, 0
			}
			at, atInfo := t.breakSpeech(row, info[r], part, cut, speaker, lock)
			rows = append(append(slices.Clone(rows[:r]), at...), rows[r+1:]...)
			info = append(append(slices.Clone(info[:r]), atInfo...), info[r+1:]...)
			continue
		}
		if row.Continued != "" && t.flat(row, t.pageBox()) {
			// a row printed as one text (right to left, centred): broken
			// after its line n as it prints, as the pagination breaks it
			// (its rest would print at its own margins)
			if n := t.flatLine(row, w); n > 0 {
				rows = slices.Insert(slices.Clone(rows), r, lock)
				info = slices.Insert(slices.Clone(info), r, rowInfo{block: info[r].block, origin: -1, lines: n})
				continue
			}
			within = false
		}
		if !within { // before the row, and the blank lines and sections in front of it
			k := r
			for k > 0 && (rows[k-1].Type == lex.TypeEmpty || rows[k-1].Type == lex.TypeSection ||
				rows[k-1].Type == lex.TypeSynopsis || rows[k-1].Type == lex.TypeNote) {
				k--
			}
			rows = slices.Insert(slices.Clone(rows), k, lock)
			info = slices.Insert(slices.Clone(info), k, rowInfo{block: info[r].block, origin: -1})
			continue
		}
		first, rest := t.splitJoined(row, part, cut)
		restInfo := info[r]
		restInfo.word += w
		rows = append(append(slices.Clone(rows[:r]), first, lock, rest), rows[r+1:]...)
		gen := rowInfo{block: info[r].block, origin: -1}
		info = append(append(slices.Clone(info[:r]), info[r], gen, restInfo), info[r+1:]...)
	}
	return rows, info, found
}

// wordPlace is where a row's word w (lex.PageFields: in its own text or
// in a row joined on its line) is: its part (0 the row's own text), and
// the byte of that part's text it starts at (0: the part from its start,
// on a line of its own). within false: at the row's start, or where the
// row cannot be cut as it printed (a part that would print a prefix or a
// postfix it did not have).
func (t *Tree) wordPlace(row lex.Line, w int) (part, at int, within bool) {
	parts := append(lex.Screenplay{{Type: row.Type, Contents: row.Contents}}, row.Joined()...)
	for k, p := range parts {
		n := len(strings.Fields(lex.PageText(p)))
		if w >= n {
			w -= n
			continue
		}
		f := t.Rules.Get(p.Type)
		if k == 0 && w == 0 || k > 0 && t.Rules.JoinFormat(p.Type).Prefix != f.Prefix ||
			w > 0 && (f.Prefix != "" || f.Postfix != "") {
			return 0, 0, false
		}
		return k, lex.WordOffset(p.Contents, w), true
	}
	return 0, 0, false
}

// flatLine is the line of a joined row printed as one text (flatIn)
// that its word w (lex.PageFields) starts, as wordAtLine counts them; 0
// for none (w at its start, a row printed otherwise, a word within a
// line).
func (t *Tree) flatLine(row lex.Line, w int) int {
	if w == 0 || row.Continued == "" || !t.flat(row, t.pageBox()) {
		return 0
	}
	for n := 1; n < t.rowHeight(row); n++ {
		if t.wordAtLine(row, n) == w {
			return n
		}
	}
	return 0
}

// dualLock is a locked page that starts within a dual dialogue: at a
// word of a row (of F), its label, and its index in the lock.
type dualLock struct {
	word  int
	label string
	page  int
	met   bool // a page of the dialogue started there (dualPageStarted)
}

// dualOpenOf is the row a dual dialogue that row r is in opens with.
func dualOpenOf(rows lex.Screenplay, r int) (int, bool) {
	for k := r; k >= 0; k-- {
		switch {
		case rows[k].Type == lex.TypeDualClose && k < r:
			return 0, false
		case rows[k].Type == lex.TypeDualOpen:
			return k, true
		}
	}
	return 0, false
}

// dualStops are where the dual dialogue being printed has locked pages
// start (t.dualLocks), in its columns' rows as buffered, in order.
func (t *Tree) dualStops() []dualStart {
	var out []dualStart
	for c := range 2 {
		for j, in := range t.dualInfo[c] {
			for _, l := range t.dualLocks[in.origin] {
				if in.origin >= 0 && l.word >= in.word && !l.met {
					out = append(out, dualStart{col: c, at: colAt{j, l.word - in.word}, ok: true})
				}
			}
		}
	}
	slices.SortFunc(out, func(a, b dualStart) int {
		switch {
		case a.before(b):
			return -1
		case b.before(a):
			return 1
		}
		return 0
	})
	return out
}

// dualPageStarted follows a page a dual dialogue went on to, starting at
// st: its first text (for a lock), and the locked page it is, if it
// starts where one did.
func (t *Tree) dualPageStarted(st dualStart) {
	if !st.ok || st.col < 0 || st.col > 1 || st.at.row >= len(t.dualInfo[st.col]) {
		return
	}
	in := t.dualInfo[st.col][st.at.row]
	if in.origin < 0 {
		return
	}
	s := t.state()
	page := t.PDF.PageNo()
	pos := lex.PagePos{Row: in.origin, Word: in.word + st.at.word}
	if _, ok := s.starts[page]; !ok && page >= s.bodyFirst {
		s.starts[page] = pos
		if in.origin < len(t.F) {
			s.firstRev[page] = t.F[in.origin].Revision
		}
	}
	for k, l := range t.dualLocks[in.origin] {
		if l.word == pos.Word && !l.met {
			t.dualLocks[in.origin][k].met = true
			s.locks[page] = l.label
		}
	}
}

// dualLocksPassed: the locked pages that start within a dual dialogue
// but where none of its pages did (the dialogue changed) are not found.
func (t *Tree) dualLocksPassed() {
	for _, ls := range t.dualLocks {
		for _, l := range ls {
			if !l.met && l.page < len(t.found) {
				t.found[l.page] = false
			}
		}
	}
}

// contd is a speaker's name with (CONT'D) (PDFWriter.Contd), unless it
// has it already.
func (t *Tree) contd(speaker string) string {
	name := strings.TrimSpace(lex.StripNotes(speaker))
	text := cmp.Or(t.contdText, contdText)
	if !strings.HasSuffix(strings.ToUpper(name), strings.ToUpper(text)) {
		name += " " + text
	}
	return name
}

// more is what a speech broken over two pages gets below its first part
// (PDFWriter.More).
func (t *Tree) more() string { return cmp.Or(t.moreText, moreText) }

// labels are the body's pages' numbers as printed, by PDF page, with the
// locked page each page's text belongs to (its span: the index of the
// lock's page; -1 without a lock).
func (t *Tree) labels() (map[int]string, map[int]int) {
	s := t.state()
	n := t.PDF.PageCount()
	out, spans := map[int]string{}, map[int]int{}
	if t.lock == nil || len(t.lock.Pages) == 0 {
		if t.hl().on { // (PAGENUMBER)
			for p, l := range t.numbered(s.bodyFirst, n) {
				out[p], spans[p] = l, -1
			}
			return out, spans
		}
		for p := s.bodyFirst; p <= n; p++ {
			out[p], spans[p] = strconv.Itoa(p-s.bodyFirst+1), -1
		}
		return out, spans
	}
	pages := t.lock.Pages
	index, taken := map[string]int{}, map[string]bool{}
	for i, lp := range pages {
		index[lp.Label] = i
		taken[lp.Label] = true
	}
	nextFound := func(i int) int { // the next page found after the lock's page i
		for j := i + 1; j < len(pages); j++ {
			if t.found[j] {
				return j
			}
		}
		return len(pages)
	}
	cur, prev := 0, ""
	for p := s.bodyFirst; p <= n; p++ {
		label := ""
		if p == s.bodyFirst {
			label = pages[0].Label
		} else if l, ok := s.locks[p]; ok {
			label, cur = l, index[l]
		} else {
			next := ""
			if j := nextFound(cur); j < len(pages) {
				next = pages[j].Label
			}
			label = lex.PageLabelBetween(prev, next, taken)
			taken[label] = true
		}
		prev = label
		// the last page before the next found: the missing ones' numbers
		if _, ok := s.locks[p+1]; ok || p == n {
			if j := nextFound(cur); j > cur+1 {
				label += "-" + pages[j-1].Label
			}
		}
		out[p], spans[p] = label, cur
	}
	return out, spans
}

// drawPages prints the pages' numbers and the CONTINUEDs, once the text
// is laid out.
func (t *Tree) drawPages() {
	pdf := t.PDF
	s := t.state()
	now := pdf.PageNo()
	defer pdf.SetPage(now)
	left, top, right, _ := pdf.GetMargins()
	defer pdf.SetMargins(left, top, right)
	pdf.SetMargins(0, top, 0)
	auto, foot := pdf.GetAutoPageBreak()
	pdf.SetAutoPageBreak(false, 0)
	defer pdf.SetAutoPageBreak(auto, foot)
	cell := pdf.GetCellMargin()
	defer pdf.SetCellMargin(cell)
	pdf.SetCellMargin(0)
	pdf.SetTextColor(0, 0, 0)
	pageWidth, _ := pdf.GetPageSize()
	if s.bodyFirst > 0 || t.offset > 0 {
		labels, _ := t.labels()
		pageHeight := 11 * t.vsc()
		if _, h := pdf.GetPageSize(); h > 0 {
			pageHeight = h
		}
		for p := max(s.bodyFirst, 1); p <= pdf.PageCount(); p++ {
			pdf.SetPage(p)
			t.sideBySideHeaders(cell)
			if t.drawPageTexts(p, labels[p], labels[pdf.PageCount()], pageWidth, pageHeight) || p == s.bodyFirst {
				continue // (its header in place of its number; none on the first)
			}
			pageFont(pdf, "CourierPrime", 12)
			pdf.SetXY(pageWidth-1, 0.5)
			pdf.Cell(0, 0, labels[p]+".")
		}
	}
	scene := t.Rules.Get(lex.TypeScene)
	trans := t.Rules.Get(lex.TypeTrans)
	for _, m := range s.marks {
		pdf.SetPage(m.page)
		fontName, _ := t.Fonts.font(scene.Font, "CONTINUED")
		pageFont(pdf, fontName, scene.Size)
		scene, trans, align := scene, trans, "L"
		if m.rtl { // from the other side, as its scene's heading
			scene, trans, align = mirrored(scene), mirrored(trans), "R"
		}
		if m.top {
			text := "CONTINUED:"
			if m.nth > 1 {
				text += " (" + strconv.Itoa(m.nth) + ")"
			}
			pdf.SetXY(scene.Left, m.y)
			pdf.CellFormat(pageWidth-scene.Left-scene.Right, lineHeight, text, "", 0, align, false, 0, "")
			if m.scene != "" {
				_, n := t.Fonts.font(scene.Font, m.scene)
				pdf.SetXY(scene.Left-0.85, m.y)
				pdf.CellFormat(0.6, lineHeight, n, "", 0, "R", false, 0, "")
				pdf.SetXY(pageWidth-scene.Right+0.25, m.y)
				pdf.CellFormat(0.6, lineHeight, n, "", 0, "L", false, 0, "")
			}
			continue
		}
		w := pdf.GetStringWidth("(CONTINUED)")
		x := pageWidth - trans.Right - w
		if m.rtl {
			x = trans.Left
		}
		pdf.SetXY(x, m.y)
		pdf.CellFormat(w, lineHeight, "(CONTINUED)", "", 0, "L", false, 0, "")
	}
}

// Page is a page of the script as printed.
type Page struct {
	// Label is its number: 12, 12A, 12-13 (a locked page's text gone).
	Label string
	// Revision is the latest set on it, "" if it is not a revised page.
	Revision string
	// New is a page the lock has not got (an A-page, or one after the
	// last locked page).
	New bool
}

// Pages are the script's pages after its title page, as printed, with
// their numbers and revisions.
func (p *PDFWriter) Pages(screenplay lex.Screenplay) []Page {
	t := p.tree(screenplay)
	if t.revs == nil {
		t.revs = &lex.Revisions{}
	}
	t.Render()
	labels, _ := t.labels()
	revised := t.revisedPages()
	var out []Page
	for n := t.state().bodyFirst; n <= t.PDF.PageCount(); n++ {
		_, locked := t.pages.locks[n]
		out = append(out, Page{Label: labels[n], Revision: revised[n],
			New: t.lock != nil && !locked && n != t.pages.bodyFirst})
	}
	return out
}

// LockPages are the pages of a screenplay as printed now, locked: each
// page's number and where it starts. With a lock already, its pages keep
// their numbers and the A-pages theirs (Final Draft's Lock A Pages).
func (p *PDFWriter) LockPages(screenplay lex.Screenplay) lex.PageLock {
	t := p.tree(screenplay)
	t.Render()
	labels, _ := t.labels()
	s := t.state()
	var starts []lex.PagePos
	var names []string
	for n := s.bodyFirst; n <= t.PDF.PageCount(); n++ {
		at, ok := s.starts[n]
		if !ok {
			continue // a page with no text of the script's (a forced break's)
		}
		starts = append(starts, at)
		names = append(names, strings.SplitN(labels[n], "-", 2)[0])
	}
	l := lex.PageLock{Paper: strings.ToLower(t.paper), Continueds: t.continueds}
	for i, a := range lex.PageAnchors(t.F, starts) {
		a.Label = names[i]
		l.Pages = append(l.Pages, a)
	}
	return l
}

// bodyPrinted follows a row of the body just printed: the scene it is in,
// its text (textPrinted).
func (t *Tree) bodyPrinted(row lex.Line, info rowInfo, spans []span) {
	s := t.state()
	switch row.Type {
	case lex.TypeScene:
		heading, number := lex.SceneNumber(row.Contents)
		s.scene, s.rtl = number, t.lineRTL(heading)
		s.inScene, s.contd = true, 0
	case lex.TypeSection:
		s.inScene = false
	}
	t.highlandText(spans)
	t.textPrinted(row, info, spans)
}

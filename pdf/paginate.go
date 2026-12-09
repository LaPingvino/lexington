package pdf

import (
	"math"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/LaPingvino/inquire/canvas"
	"github.com/LaPingvino/inquire/lekhan"
	"github.com/LaPingvino/lexington/lex"
	"github.com/LaPingvino/lexington/rules"
)

// Pagination: where a page may break, as screenplay software has it
// (rules.Pagination). Before each row of the script's body the page
// ahead is measured, from where the PDF is now down to the first line
// that no longer fits, with every place on the way where a break may
// fall; the last of those is where the page breaks. When it is before
// the row, a new page starts; when it is in it, the row breaks there; when
// it is further on, the row prints as it is (the rows after it decide
// again). Without any, the page simply fills to its foot.
//
// Breaks may fall where the page fills up at a blank line, and before a
// line of text, except:
//   - within a scene heading, a section, a character's name or a
//     transition, ever (whole);
//   - after a scene heading, a section, a character's name or a
//     parenthetical (through the blank lines after it), and within a
//     parenthetical (Keep); after one, the next paragraph keeps its
//     first two lines with it too;
//   - before a transition: it goes over with what is before it (Keep);
//   - within dual dialogue (one taller than a page starts where it
//     stands, its head and a speech's first lines in each column
//     fitting, and breaks itself: dualpage.go);
//   - after a paragraph's first line or before its last (Widows);
//   - within a speech, unless it breaks after a sentence with (MORE)
//     below it and NAME (CONT'D) above the rest (More; between words
//     only when nothing else on the page can break); without More, a
//     speech goes over whole when it can.
//
// Consecutive rows of one element (Fountain's lines of action without a
// blank line between) are one paragraph.

// Rows the pagination puts in the script: (MORE), and a page break that
// is not one of the script's own (no new page numbering).
const (
	typeMore  = "_more"
	typeBreak = "_break"
)

// The marks of a speech broken over pages (as pdfin reads them back).
const (
	moreText  = "(MORE)"
	contdText = "(CONT'D)"
)

// keepsWithNext are the elements that are never the last on a page.
func keepsWithNext(t lex.ElementType) bool {
	switch t {
	case lex.TypeScene, lex.TypeSection, lex.TypeSpeaker, lex.TypeParen:
		return true
	}
	return false
}

// whole are the elements never broken over pages, whatever the
// pagination: a heading, a section, a name, a transition.
func whole(t lex.ElementType) bool {
	switch t {
	case lex.TypeScene, lex.TypeSection, lex.TypeSpeaker, lex.TypeTrans:
		return true
	}
	return false
}

// unbreakable are the elements not broken over pages with Keep: those
// never broken, and a parenthetical.
func unbreakable(t lex.ElementType) bool {
	return whole(t) || t == lex.TypeParen
}

// room is how many lines still fit on the page.
func (t *Tree) room() int {
	_, h := t.PDF.GetPageSize()
	_, margin := t.PDF.GetAutoPageBreak()
	return int(math.Floor((h - margin - t.PDF.GetY() + 1e-6) / lineHeight))
}

// atTop reports whether nothing is printed on the page yet.
func (t *Tree) atTop() bool {
	return t.PDF.GetY() <= t.textTop()+1e-6
}

// format is the format a row prints in and its text as printed (with the
// prefix and postfix, without a scene's number).
func (t *Tree) format(a, text string) (rules.Format, string) {
	if a == lex.TypeNote {
		a = rules.KeyPrintNotes.String()
	}
	f := t.Rules.Get(a)
	switch a {
	case "section":
		text = lex.SectionText(text)
	case "scene":
		text, _ = lex.SceneNumber(text)
	}
	return f, f.Prefix + text + f.Postfix
}

// height is how many lines a row prints.
func (t *Tree) height(a, text string) int {
	switch a {
	case lex.TypeEmpty, typeMore:
		return 1
	case lex.TypePicture:
		return t.pictureLines(text)
	}
	key := [2]string{a, text}
	if n, ok := t.heights[key]; ok {
		return n
	}
	f, printed := t.format(a, text)
	pageWidth, _ := t.PDF.GetPageSize()
	n := spacedHeight(t.lines(f, printed, pageWidth-f.Left-f.Right), f.LineSpacing())
	if t.heights == nil {
		t.heights = map[[2]string]int{}
	}
	t.heights[key] = n
	return n
}

// lines is how many lines text wraps to in a format and a width, as
// MultiCell wraps it (styled text, which Write wraps, as near as does).
func (t *Tree) lines(f rules.Format, text string, width float64) int {
	_, starts := t.wrap(f, text, width)
	return len(starts)
}

// wrap is the text as it is wrapped (styles taken out) and the byte each
// of its lines starts at, as lines counts them.
func (t *Tree) wrap(f rules.Format, text string, width float64) (string, []int) {
	fontName, spans := t.Fonts.spans(f.Font, strings.TrimRight(text, "\r\n"))
	return t.wrapSpans(f, fontName, spans, width, !canvas.NeedsBidi(text, t.lineRTL(text)))
}

// wrapSpans is wrap for text taken into its spans already in its font;
// core as breaks takes it (a line MultiCell, or Write, prints).
func (t *Tree) wrapSpans(f rules.Format, fontName string, spans []lex.Span, width float64, core bool) (string, []int) {
	var b strings.Builder
	for _, s := range spans {
		b.WriteString(s.Text)
	}
	s := strings.TrimRight(strings.ReplaceAll(b.String(), "\r", ""), "\n")
	if strings.TrimSpace(s) == "" {
		return s, []int{0}
	}
	t.PDF.SetFont(fontName, f.Style, f.Size)
	key := wrapKey{fontName, f.Style, f.Size, s, width, t.PDF.GetCellMargin(), core}
	if starts, ok := t.wraps[key]; ok { // (a text is measured again and again as the page is planned)
		return s, slices.Clone(starts)
	}
	var chars []string // as MultiCell takes them: runes, or bytes in a standard font
	if fontName == "Helvetica" || fontName == "Times" {
		for i := 0; i < len(s); i++ {
			chars = append(chars, s[i:i+1])
		}
	} else {
		for _, r := range s {
			chars = append(chars, string(r))
		}
	}
	offsets := make([]int, len(chars)+1) // the byte each char starts at
	for k, c := range chars {
		offsets[k+1] = offsets[k] + len(c)
	}
	// a line printed piece by piece is measured by its cells, one that
	// MultiCell prints as gofpdf measures it
	core = core || fontName == "Helvetica" || fontName == "Times"
	starts := t.breaks(chars, width, core)
	for k, i := range starts {
		starts[k] = offsets[i]
	}
	if t.wraps == nil {
		t.wraps = map[wrapKey][]int{}
	}
	t.wraps[key] = slices.Clone(starts)
	return s, starts
}

// wrapKey is what a text's wrapping depends on (wrapSpans).
type wrapKey struct {
	font, style string
	size        float64
	text        string
	width, cell float64 // (the cell margin, 0 where a line is printed piece by piece)
	core        bool
}

// breaks are the chars each line starts at, of chars wrapped in width
// in the PDF's font, as MultiCell wraps them: at the last space that
// fits, or within a word that does not, and at each new line. Unless
// core (a standard font, or a line MultiCell prints), what takes no cell
// (zeroCell) has no width, Devanagari takes its cells by the Lekhan width,
// and a word breaks between its clusters.
func (t *Tree) breaks(chars []string, width float64, core bool) []int {
	pdf := t.PDF
	_, size := pdf.GetFontSize()
	wmax := int(math.Ceil((width - 2*pdf.GetCellMargin()) * 1000 / size))
	widths := map[string]int{}
	starts := []int{0}
	// Devanagari by its clusters (Lekhan width): a cluster's cells on its
	// runes, a cell as wide as a space
	var rs []rune
	var shares []int
	cell := pdf.GetStringSymbolWidth(" ")
	if !core {
		rs = make([]rune, len(chars))
		for k, c := range chars {
			rs[k], _ = utf8.DecodeRuneInString(c)
		}
		shares = lekhan.Cells(rs)
	}
	sep, i, j, l := -1, 0, 0, 0
	for i < len(chars) {
		c := chars[i]
		if c == "\n" {
			i++
			sep, j, l = -1, i, 0
			starts = append(starts, i)
			continue
		}
		if c == " " {
			sep = i
		}
		w, ok := widths[c]
		if !core && lekhan.Devanagari(rs[i]) {
			w, ok = shares[i]*cell, true
		}
		if !ok {
			w = pdf.GetStringSymbolWidth(c)
			if r, _ := utf8.DecodeRuneInString(c); !core && len(c) > 1 && lekhan.RuneWidth(r) == 0 {
				w = 0 // no cell (a joiner, a direction mark), as Accolade counts
			}
			widths[c] = w
		}
		l += w
		if l > wmax {
			if sep == -1 {
				// within a word: not inside a cluster (a conjunct, a letter
				// and its marks), unless it is the line's only one
				for k := i; !core && k > j+1; k-- {
					if lekhan.Boundary(rs, k) {
						i = k
						break
					}
				}
				if i == j {
					i++
				}
			} else {
				i = sep + 1
			}
			sep, j, l = -1, i, 0
			starts = append(starts, i)
			continue
		}
		i++
	}
	return starts
}

// dualCols are the columns of the dual dialogue that starts at row i,
// whether it is a shot and its sound (sidebyside.go), and the row it
// ends at.
func dualCols(rows lex.Screenplay, i int) ([2][]lex.Line, bool, int) {
	col := 0
	var cols [2][]lex.Line
	side := rows[i].Contents == sideRow
	end := -1
	j := i + 1
	for ; j < len(rows) && rows[j].Type != lex.TypeDualClose; j++ {
		r := rows[j]
		switch r.Type {
		case lex.TypeDualNext:
			col = 1
			continue
		case lex.TypeNewPage, lex.TypeDualOpen:
			end = j - 1
		}
		if end >= 0 {
			break
		}
		cols[col] = append(cols[col], r)
	}
	if end < 0 {
		end = j
	}
	return cols, side, end
}

// dualHeight is how many lines a dual dialogue's columns print (side: a
// shot and its sound).
func (t *Tree) dualHeight(cols [2][]lex.Line, side bool) int {
	if !side {
		return t.piecesHeight(t.pieces(t.planDual(cols)), 2.5*t.sc())
	}
	height := func(rows []lex.Line) int { // a shot and its sound (sidebyside.go)
		n := 0
		for _, r := range rows {
			f, text, w := t.sideCell(r)
			n += t.lines(f, text, w)
		}
		return n
	}
	return max(height(cols[0]), height(cols[1]))
}

// pageRoom is how many lines a page holds, from its top margin to its
// foot.
func (t *Tree) pageRoom() int {
	_, h := t.PDF.GetPageSize()
	_, margin := t.PDF.GetAutoPageBreak()
	_, top, _, _ := t.PDF.GetMargins()
	return int(math.Floor((h - margin - top + 1e-6) / lineHeight))
}

// A breakAt is a place where the page may break: before row (lines
// into it: 0), or in a speech at a sentence's end (at: the byte where the
// rest starts), with (MORE).
type breakAt struct {
	row, lines, at int
	part           int // in a joined row, the element the break is in (0 its own)
	more           bool
	speaker        string // the speech's, for its CONT'D
}

// sentenceEnd is where a sentence ends and the next starts.
var sentenceEnd = regexp.MustCompile(`[.!?…]+["'”’)\]]*\s+`)

// flows are the elements whose consecutive lines (rows without a blank
// line between) make one paragraph, which may break between its lines.
func flows(t lex.ElementType) bool {
	switch t {
	case lex.TypeAction, lex.TypeDialog, lex.TypeCenter, lex.TypeLyrics, lex.TypeNote, "allcaps":
		return true
	}
	return false
}

// continues reports whether row j goes on with the paragraph of the row
// before it.
func continues(rows lex.Screenplay, j int) bool {
	return j > 0 && flows(rows[j].Type) && rows[j-1].Type == rows[j].Type
}

// keptBefore reports whether the last element before row j that prints
// keeps with what follows it.
func keptBefore(rows lex.Screenplay, j int) bool {
	for k := j - 1; k >= 0; k-- {
		if rows[k].Type != lex.TypeEmpty {
			return keepsWithNext(lastType(rows[k]))
		}
	}
	return false
}

// transitionAfter reports whether the next element after row j that
// prints is a transition.
func transitionAfter(rows lex.Screenplay, j int) bool {
	for k := j + 1; k < len(rows); k++ {
		if rows[k].Type != lex.TypeEmpty {
			return rows[k].Type == lex.TypeTrans
		}
	}
	return false
}

// speechOf is the name of the speech row j is in, "" if none.
func speechOf(rows lex.Screenplay, j int) string {
	for k := j; k >= 0; k-- {
		switch rows[k].Type {
		case lex.TypeSpeaker:
			if k < j {
				return rows[k].Contents
			}
		case lex.TypeDialog, lex.TypeParen:
		default:
			return ""
		}
	}
	return ""
}

// paginate decides, before row i, where the page breaks (see above), and
// acts on it: a new page now, a row to break, or rows to put in for a
// speech broken over pages. It returns the rows as they are now.
//
//nolint:gocyclo,funlen // one walk down the page, case by case
func (t *Tree) paginate(rows lex.Screenplay, blocks []rowInfo, i int) (lex.Screenplay, []rowInfo) {
	p := t.pagination
	if p == (rules.Pagination{}) {
		return rows, blocks
	}
	room, top := t.room(), t.atTop()
	used := 0
	var best, fallback *breakAt
	consider := func(b breakAt, last bool) {
		if b.row == i && b.lines == 0 && b.at == 0 && top {
			return // a break before what is at a page's top already
		}
		if last {
			fallback = &b
		} else {
			best = &b
		}
	}
	// the paragraph the row is in: its lines before the row, all its
	// lines, whether it follows what keeps with the next
	paraOff, paraLen, afterKeep := 0, 0, false
	prevKeep := p.Keep && keptBefore(rows, i)
walk:
	for j := i; j < len(rows); j++ {
		r := rows[j]
		if r.Type == lex.TypeEmpty || r.Type == typeMore {
			if used++; used > room {
				if !prevKeep && r.Type == lex.TypeEmpty && !(p.Keep && transitionAfter(rows, j)) {
					return rows, blocks // the page breaks at a blank line: as it would
				}
				break
			}
			continue
		}
		switch r.Type {
		case lex.TypeNewPage, lex.TypeTitlePage, typeBreak, typeLock:
			return rows, blocks // it all fits before the page ends
		case lex.TypeDualOpen:
			cols, side, end := dualCols(rows, j)
			h := t.dualHeight(cols, side)
			if !prevKeep {
				consider(breakAt{row: j}, false)
			}
			if used+h > room && h > t.pageRoom() && !side && t.dualStarts(t.planDual(cols), 2.5*t.sc(), room-used) {
				return rows, blocks // taller than a page: it starts here and breaks itself (dualpage.go)
			}
			if used += h; used > room {
				break walk
			}
			j, prevKeep = end, false
			continue
		case lex.TypeDualNext, lex.TypeDualClose:
			continue
		}
		if t.shouldSkipElement(r, "") {
			continue
		}
		h := t.rowHeight(r)
		if j == i || !continues(rows, j) {
			start := j
			for continues(rows, start) {
				start--
			}
			paraOff, paraLen = 0, 0
			for k := start; k < len(rows) && (k == start || continues(rows, k)); k++ {
				n := t.rowHeight(rows[k])
				if k < j {
					paraOff += n
				}
				paraLen += n
			}
			afterKeep = p.Keep && keptBefore(rows, start)
		}
		speech := speechOf(rows, j)
		inSpeech := speech != ""
		// may the page break before line o of the paragraph?
		least := 1
		if p.Widows || afterKeep {
			least = 2
		}
		// before the row
		switch {
		case paraOff > 0 && (paraOff < least || p.Widows && paraLen-paraOff < 2):
		case p.Keep && (prevKeep || r.Type == lex.TypeTrans):
		case inSpeech && p.More:
			if used+1 <= room {
				consider(breakAt{row: j, more: true, speaker: speech}, false)
			}
		default:
			consider(breakAt{row: j}, inSpeech && p.Keep)
		}
		// in the row (also when it fits: a transition after it may need
		// some of it to go over with it); a picture is never broken
		if r.Type != lex.TypePicture {
			t.rowBreaks(r, j, used, room, speech, paraOff, paraLen, afterKeep, consider)
		}
		if used += h; used > room {
			break
		}
		paraOff += h
		prevKeep = p.Keep && keepsWithNext(lastType(r)) // a name with its speech on its line goes with it
	}
	if used <= room {
		return rows, blocks // to the script's end
	}
	b := best
	if b == nil {
		b = fallback
	}
	if b == nil || b.row != i {
		return rows, blocks
	}
	return t.breakPage(rows, blocks, *b)
}

// cutsIn tries the places a speech may break in text (try, at the byte
// the rest starts, last for a break only when nothing else breaks):
// after its sentences; when none does and the text overflows the page,
// between its words.
func (t *Tree) cutsIn(text string, overflows bool, try func(at int, last bool) bool) {
	c, ok := t.textCuts[text]
	if !ok {
		c[0], c[1] = cuts(text)
		if t.textCuts == nil {
			t.textCuts = map[string][2][]int{}
		}
		t.textCuts[text] = c
	}
	sentences, words := c[0], c[1]
	found := false
	for _, at := range sentences {
		if try(at, false) {
			found = true
		}
	}
	if found || !overflows {
		return
	}
	for _, at := range words {
		try(at, true)
	}
}

// cuts are the places, in order, where a speech's text may be cut (the
// byte the rest starts at): after its sentences, and after its words;
// never within emphasis.
func cuts(text string) (sentences, words []int) {
	for _, m := range sentenceEnd.FindAllStringIndex(text, -1) {
		if m[1] < len(text) && !withinEmphasis(text[:m[1]]) {
			sentences = append(sentences, m[1])
		}
	}
	open := [2]bool{} // within emphasis: an asterisk, an underscore left open
	for i, c := range text {
		switch c {
		case '*':
			open[0] = !open[0]
		case '_':
			open[1] = !open[1]
		case ' ':
			if i > 0 && !open[0] && !open[1] {
				words = append(words, i+1)
			}
		}
	}
	return sentences, words
}

// rowBreaks considers the breaks within row j, as the rules of the
// elements on the lines around each say (a row with rows on its line,
// rules.Format.Join, as each of them may break): between two lines
// where every element printed over both may break there (no heading,
// name or transition, no parenthetical with Keep, no speech with More; it
// keeps its first lines with an element that keeps with the next before
// it, and two with Widows, and two after with Widows; the row's own
// element counted in its paragraph), and between two elements where the
// one above does not keep with the next nor the one below is a
// transition (Keep). A speech breaks with More after a sentence, (MORE)
// under it and the name again over its rest (breakPage); between its
// words only when the row overflows the page and no sentence can; else,
// with Keep, only when nothing else can.
//
//nolint:gocyclo // one walk over the row's lines, part by part
func (t *Tree) rowBreaks(r lex.Line, j, used, room int, speech string, paraOff, paraLen int, afterKeep bool,
	consider func(breakAt, bool)) {
	p := t.pagination
	parts := t.joinedParts(r)
	h := t.rowHeight(r)
	name := speech
	if r.Type == lex.TypeSpeaker {
		name = r.Contents
	}
	talks := func(k int) bool { // part k is in a speech
		typ := parts[k].typ
		return name != "" && (typ == lex.TypeDialog || typ == lex.TypeParen) && (k > 0 || speech != "")
	}
	least := func(k int) int { // the lines part k keeps before a break
		kept := afterKeep
		if k > 0 {
			kept = keepsWithNext(parts[k-1].typ)
		}
		if p.Widows || p.Keep && kept {
			return 2
		}
		return 1
	}
	for m := 1; m < h && used+m <= room; m++ {
		ok, last := true, false
		for k, pt := range parts {
			switch {
			case pt.first < m && m <= pt.last: // it goes on over the break
				before, after := m-pt.first, pt.last-m+1
				if k == 0 {
					before, after = before+paraOff, after+paraLen-paraOff-h
				}
				if whole(pt.typ) || p.Keep && unbreakable(pt.typ) || talks(k) && p.More ||
					before < least(k) || p.Widows && after < 2 {
					ok = false
				}
				last = last || talks(k) && p.Keep
			case pt.last == m-1 && k+1 < len(parts) && parts[k+1].first == m: // between two
				if p.Keep && (keepsWithNext(pt.typ) || parts[k+1].typ == lex.TypeTrans) {
					ok = false
				}
			}
		}
		if ok {
			consider(breakAt{row: j, lines: m}, last)
		}
	}
	if !p.More {
		return
	}
	for k, pt := range parts {
		if pt.typ != lex.TypeDialog || !talks(k) {
			continue
		}
		if used+2 > room {
			break // no cut leaves a line of it and (MORE) on the page
		}
		t.cutsIn(pt.text, used+h > room, func(at int, last bool) bool {
			c := t.cutFit(r, k, at)
			n, mine, after := c.n, c.mine, c.after
			if k == 0 {
				mine += paraOff
				after += paraLen - paraOff - h
			}
			if used+n+1 > room || mine < least(k) || p.Widows && after < 2 {
				return false
			}
			consider(breakAt{row: j, at: at, part: k, more: true, speaker: name}, last)
			return true
		})
	}
}

// cutKey is a row cut in its part k at byte at (splitJoined).
type cutKey struct {
	typ, contents, continued string
	k, at                    int
}

// cutLines are a cut's lines: the row's up to the cut (n), the speech's
// among them, and the speech's after it.
type cutLines struct{ n, mine, after int }

// cutFit is how row r cut in its part k at byte at prints (cutLines),
// counted once: the page's walk (paginate) comes past each cut again
// from every row before it on the page.
func (t *Tree) cutFit(r lex.Line, k, at int) cutLines {
	key := cutKey{r.Type, r.Contents, r.Continued, k, at}
	if c, ok := t.cutFits[key]; ok {
		return c
	}
	first, rest := t.splitJoined(r, k, at)
	fp := t.joinedParts(first)
	c := cutLines{
		n:     t.rowHeight(first),
		mine:  fp[len(fp)-1].last - fp[len(fp)-1].first + 1,
		after: t.height(lex.TypeDialog, rest.Contents),
	}
	if t.cutFits == nil {
		t.cutFits = map[cutKey]cutLines{}
	}
	t.cutFits[key] = c
	return c
}

// breakSpeech breaks a speech in its row r (in: where it is from), at
// byte at of its part (at 0: before the row), as a speech breaks over
// pages: (MORE), brk (the page's end: a page break, a locked page's),
// the name again (speaker, with (CONT'D)), the rest of the speech, the
// name on its line as the rules join them. The rows in r's place.
func (t *Tree) breakSpeech(r lex.Line, in rowInfo, part, at int, speaker string,
	brk lex.Line) (lex.Screenplay, []rowInfo) {
	name := t.contd(speaker)
	mark := func(typ, text string) lex.Line {
		return lex.Line{Type: typ, Contents: text, Color: r.Color, Block: r.Block}
	}
	add := []lex.Line{mark(typeMore, t.more()), brk, mark(lex.TypeSpeaker, name)}
	gen := rowInfo{block: in.block, origin: -1}
	addInfo := []rowInfo{gen, gen, gen}
	after, afterInfo := r, in // the rest: the row on
	if at > 0 {               // split after a sentence (a joined row's rest with its line's others)
		first, rest := t.splitJoined(r, part, at)
		restInfo := in
		restInfo.word += joinedWords(first)
		if part > 0 && r.Type == lex.TypeSpeaker { // NAME (CONT'D): the rest, as it began
			parts := rest
			rest = lex.Line{Type: lex.TypeSpeaker, Contents: name, Color: r.Color, Block: r.Block, Revision: r.Revision}
			for _, c := range append(lex.Screenplay{{Type: parts.Type, Contents: parts.Contents}}, parts.Joined()...) {
				rest.Continue(c.Type, c.Contents)
			}
			add, addInfo = add[:2], addInfo[:2]
		}
		add = append([]lex.Line{first}, add...)
		addInfo = append([]rowInfo{in}, addInfo...)
		after, afterInfo = rest, restInfo
	}
	// the name again with its speech on its line, as the rules join them
	again := add[len(add)-1]
	if j := t.Rules.JoinRows(lex.Screenplay{again, after}); again.Type == lex.TypeSpeaker && len(j) == 1 {
		add, addInfo = add[:len(add)-1], addInfo[:len(addInfo)-1]
		after = j[0]
	}
	return append(add, after), append(addInfo, afterInfo)
}

// breakPage breaks the page at b, in row b.row, the row about to print.
func (t *Tree) breakPage(rows lex.Screenplay, blocks []rowInfo, b breakAt) (lex.Screenplay, []rowInfo) {
	i := b.row
	r := rows[i]
	switch {
	case b.more:
		brk := lex.Line{Type: typeBreak, Color: r.Color, Block: r.Block}
		at, atInfo := t.breakSpeech(r, blocks[i], b.part, b.at, b.speaker, brk)
		out := append(append(slices.Clone(rows[:i]), at...), rows[i+1:]...)
		return out, append(append(slices.Clone(blocks[:i]), atInfo...), blocks[i+1:]...)
	case b.lines == 0:
		t.newPage(!headingAhead(rows, i))
	default:
		t.breakAfter(b.lines)
	}
	return rows, blocks
}

// breakAfter breaks the page after n lines of the row about to print:
// the page's foot raised to there until it breaks (Render's page break
// function puts it back).
func (t *Tree) breakAfter(n int) {
	_, h := t.PDF.GetPageSize()
	_, margin := t.PDF.GetAutoPageBreak()
	if t.foot == 0 { // (not raised already)
		t.foot = margin
	}
	t.PDF.SetAutoPageBreak(true, h-(t.PDF.GetY()+float64(n)*lineHeight+0.001))
}

package pdfin

import (
	"html"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/LaPingvino/lexington/lex"
)

// A web page's screenplay: a script archive's text in <pre> (its tags
// for bold, italics and underlining kept as the text's style), or, with
// no <pre>, its paragraphs, each where its class (or id) says such an
// element is printed (slug, action, speaker, dialogue: as a script's
// own page and Lexington's HTML name them), the rest at the margin.
// What is not the script goes: the head, scripts, styles, comments, and
// around a <pre> all that is not in it (an archive's menus and ads).

var (
	htmlDrop = regexp.MustCompile(`(?is)<!--.*?-->|<(script|style|head|noscript|iframe|select|svg)\b[^>]*>.*?` +
		`</(script|style|head|noscript|iframe|select|svg)\s*>`)
	htmlPre  = regexp.MustCompile(`(?is)<pre\b[^>]*>(.*?)(</pre\s*>|\z)`)
	htmlTag  = regexp.MustCompile(`(?s)<(/?)([a-zA-Z][a-zA-Z0-9]*)([^>]*)>`)
	htmlAttr = regexp.MustCompile(`(?i)\b(class|id)\s*=\s*("[^"]*"|'[^']*'|[^\s>]+)`)
	htmlBody = regexp.MustCompile(`(?is)<body\b[^>]*>(.*)`)
	// a web page's own tags: <html>, <body>, <pre>, <p>, <div>, its doctype
	htmlStart = regexp.MustCompile(`(?i)<(html|head|body|pre|p|div|!doctype\s+html)[\s>]`)
)

// IsHTML tells whether a text is a web page.
func IsHTML(data []byte) bool {
	s := strings.TrimSpace(DecodeText(data[:min(len(data), 4096)]))
	return strings.HasPrefix(s, "<") && htmlStart.MatchString(s)
}

// ScriptHTML tells whether a web page holds a screenplay to read: its
// <pre> a script set out as on paper (LaidOut), or a dozen paragraphs
// or more whose class or id says they are names or speech; not one
// Lexington wrote (LexingtonHTML). A program going through a folder
// takes such pages, not every page (nor its own exports read back).
func ScriptHTML(data []byte) bool {
	if !IsHTML(data) || LexingtonHTML(data) {
		return false
	}
	s := htmlDrop.ReplaceAllString(DecodeText(data), "")
	if htmlPre.MatchString(s) {
		return laidOutRows(htmlRows(s))
	}
	speech := 0
	for _, m := range htmlTag.FindAllStringSubmatch(s, -1) {
		if k := kindOf(m[3]); k == blockName || k == blockDialogue {
			speech++
		}
	}
	return speech >= 12
}

// LexingtonHTML tells whether a web page is one Lexington wrote (its HTML
// export): by its generator, or, written before it named one, by its
// pages' and elements' own markup.
func LexingtonHTML(data []byte) bool {
	s := DecodeText(data)
	return lexingtonGenerator.MatchString(s) ||
		strings.Contains(s, `<div class="page">`) && lexingtonElement.MatchString(s)
}

var (
	lexingtonGenerator = regexp.MustCompile(`(?i)<meta\s+name="generator"\s+content="Lexington`)
	lexingtonElement   = regexp.MustCompile(`<div class="(scene-heading|action|speaker|dialogue)" dir="`)
)

// ReadHTML reads the screenplay in a web page.
func ReadHTML(data []byte, opts Options) (lex.Screenplay, []lex.RevisionSet, error) {
	s, sets, err := readRows(htmlRows(DecodeText(data)), opts)
	for i := range s {
		s[i].Contents = underJoin.ReplaceAllString(s[i].Contents, "$1 $2")
	}
	return s, sets, err
}

// underJoin is underlining that a line's end shut and the next line
// opened again, its lines joined: "_THE TIN_ _RATTLES_" is "_THE TIN RATTLES_".
var underJoin = regexp.MustCompile(`([^\s_])_ _([^\s_])`)

// htmlRows are the lines of the page's script.
func htmlRows(s string) []textRow {
	s = htmlDrop.ReplaceAllString(s, "")
	if pres := htmlPre.FindAllStringSubmatch(s, -1); len(pres) > 0 {
		var rows []textRow
		for _, m := range pres {
			rows = append(rows, preRows(m[1])...)
		}
		return rows
	}
	if m := htmlBody.FindStringSubmatch(s); m != nil {
		s = m[1]
	}
	return blockRows(s)
}

// styleState counts the open tags of each style.
type styleState struct{ b, i, u int }

func (st *styleState) tag(name string, closing bool) bool {
	d := 1
	if closing {
		d = -1
	}
	switch name {
	case "b", "strong":
		st.b = max(0, st.b+d)
	case "i", "em", "cite":
		st.i = max(0, st.i+d)
	case "u", "ins":
		st.u = max(0, st.u+d)
	default:
		return false
	}
	return true
}

func (st styleState) cells(text string) []cell {
	var cs []cell
	for _, r := range html.UnescapeString(text) {
		cs = append(cs, cell{r: r, bold: st.b > 0, italic: st.i > 0, underline: st.u > 0})
	}
	return cs
}

// preRows are the lines of a <pre>'s text: its tags gone but for its
// styles, line breaks and centring, its entities decoded.
func preRows(s string) []textRow {
	var st styleState
	rows := []textRow{{}}
	add := func(cs []cell) {
		for _, c := range cs {
			switch c.r {
			case '\n':
				rows = append(rows, textRow{})
			case '\f':
				rows = append(rows, textRow{brk: true})
			default:
				rows[len(rows)-1].cells = append(rows[len(rows)-1].cells, c)
			}
		}
	}
	at, centre := 0, 0 // (how many <center>s are open)
	cells := func(text string) []cell {
		cs := st.cells(text)
		for i := range cs {
			cs[i].centre = centre > 0
		}
		return cs
	}
	for _, m := range htmlTag.FindAllStringSubmatchIndex(s, -1) {
		add(cells(s[at:m[0]]))
		at = m[1]
		name, closing := strings.ToLower(s[m[4]:m[5]]), m[3] > m[2]
		switch {
		case name == tagCenter && closing:
			centre = max(0, centre-1)
		case name == tagCenter:
			centre++
		case !st.tag(name, closing) && (name == tagBR || name == "p" && !closing):
			rows = append(rows, textRow{})
		}
	}
	add(cells(s[at:]))
	// the line the <pre> starts on, and the one its </pre> ends
	if len(rows) > 0 && blankCells(rows[0].cells) {
		rows = rows[1:]
	}
	return rows
}

func blankCells(cs []cell) bool {
	for _, c := range cs {
		if !unicode.IsSpace(c.r) {
			return false
		}
	}
	return true
}

// blockKind is what a block's class or id says it is, by the words
// script pages and Lexington's HTML use.
type blockKind int

const (
	blockNone blockKind = iota
	blockScene
	blockAction
	blockName
	blockDialogue
	blockParen
	blockTransition
	blockCenter
	blockNumber // a heading's scene number
	blockPage   // a page break
	blockDual   // a table of dual dialogue: its cells side by side
)

func kindOf(attrs string) blockKind {
	for _, m := range htmlAttr.FindAllStringSubmatch(attrs, -1) {
		v := strings.ToLower(strings.Trim(m[2], `"'`))
		for _, w := range strings.FieldsFunc(v, func(r rune) bool { return r == ' ' || r == '_' }) {
			switch w {
			case "scene-heading", "sceneheading", "slug", "slugline", "scene", "heading":
				return blockScene
			case "action", "act", "description", "general":
				return blockAction
			case "speaker", "character", "char", "cue", "charactername":
				return blockName
			case "dialogue", "dialog", "dia", "speech", "lyrics", "lyric":
				return blockDialogue
			case "parenthetical", "paren", "parentheticals", "wryly":
				return blockParen
			case "transition", "trans":
				return blockTransition
			case "center", "centered", "centre", "title-centre", "title-center", "title-top", "title":
				return blockCenter
			case "scene-number":
				return blockNumber
			case "newpage", "page-break", "pagebreak":
				return blockPage
			case "dual-dialogue", "dualdialogue", "dual":
				return blockDual
			}
		}
	}
	return blockNone
}

// where a kind of block is set: its first column (from the action's)
// and how wide it is.
func (k blockKind) column() (col, width int) {
	switch k {
	case blockName:
		return 22, 38
	case blockDialogue:
		return 10, 35
	case blockParen:
		return 16, 25
	}
	return 0, 60
}

var blockTags = map[string]bool{"p": true, "div": true, "br": true, "h1": true, "h2": true, "h3": true, "h4": true,
	"h5": true, "h6": true, "li": true, "tr": true, tagTable: true, tagCenter: true, "blockquote": true, "dd": true,
	"dt": true, "section": true, "article": true, "hr": true}

// blockRows are the lines of a page's blocks: each block's text, its
// spaces run together as a browser shows them (but &nbsp;'s), wrapped
// in the column its kind is set in.
func blockRows(s string) []textRow {
	var br blockReader
	at := 0
	for _, m := range htmlTag.FindAllStringSubmatchIndex(s, -1) {
		br.text(s[at:m[0]])
		at = m[1]
		br.tag(strings.ToLower(s[m[4]:m[5]]), m[3] > m[2], s[m[6]:m[7]])
	}
	br.text(s[at:])
	return br.rows()
}

// block is a paragraph of a page, as its tags set it.
type block struct {
	kind  blockKind
	cells []cell
	brk   bool // a page break, not text
	on    bool // after a <br>: its block's next line
	// side: in dual dialogue's left (1) or right (2) cell, of the
	// table group
	side, group int
}

// blockReader reads a page's blocks, tag by tag.
type blockReader struct {
	blocks []block
	st     styleState
	stack  []blockKind // the kinds of the open blocks
	// the dual dialogue's cell, its table, how deep in it
	side, group, dual int
	numbers           []string // a heading's scene numbers
	inNumber          int
}

// kind is the innermost kind the open blocks name.
func (br *blockReader) kind() blockKind {
	for i := len(br.stack) - 1; i >= 0; i-- {
		if k := br.stack[i]; k != blockNone && k != blockDual {
			return k
		}
	}
	return blockNone
}

// last is the block being read, a new one if there is none.
func (br *blockReader) last() *block {
	if len(br.blocks) == 0 {
		br.newBlock()
	}
	return &br.blocks[len(br.blocks)-1]
}

// newBlock starts a block (an empty one is taken over).
func (br *blockReader) newBlock() {
	b := block{kind: br.kind(), side: br.side, group: br.group}
	if n := len(br.blocks); n == 0 || br.blocks[n-1].brk || !blankCells(br.blocks[n-1].cells) {
		br.blocks = append(br.blocks, b)
	} else {
		br.blocks[n-1] = b
	}
}

// space ends the block's text with a space, if it has text.
func (br *blockReader) space() {
	if b := br.last(); len(b.cells) > 0 && !unicode.IsSpace(b.cells[len(b.cells)-1].r) {
		b.cells = append(b.cells, cell{r: ' '})
	}
}

// text adds the text between two tags: its white space one space, as a
// browser shows it.
func (br *blockReader) text(raw string) {
	if raw == "" {
		return
	}
	words := strings.FieldsFunc(raw, func(r rune) bool { return r != ' ' && unicode.IsSpace(r) })
	if br.inNumber > 0 {
		br.numbers = append(br.numbers, strings.TrimSpace(html.UnescapeString(strings.Join(words, " "))))
		return
	}
	if first, _ := utf8.DecodeRuneInString(raw); unicode.IsSpace(first) && first != ' ' {
		br.space()
	}
	if len(words) == 0 {
		return
	}
	b := br.last()
	b.cells = append(b.cells, br.st.cells(strings.Join(words, " "))...)
	if last, _ := utf8.DecodeLastRuneInString(raw); unicode.IsSpace(last) && last != ' ' {
		br.space()
	}
}

// tag takes a tag: a style's, a block's (its class or id saying its
// kind), a span with a scene's number, dual dialogue's table and cells.
func (br *blockReader) tag(name string, closing bool, attrs string) {
	if br.st.tag(name, closing) {
		return
	}
	k := kindOf(attrs)
	if name == "span" {
		if k == blockNumber && !closing {
			br.inNumber++
		} else if closing && br.inNumber > 0 {
			br.inNumber--
		}
		return
	}
	if !blockTags[name] && name != "td" {
		return
	}
	br.table(name, closing, k)
	br.open(name, closing, attrs, k)
	if k == blockPage {
		br.blocks = append(br.blocks, block{brk: true})
	}
	br.newBlock()
	if name == tagBR {
		br.last().on = true
	}
	if len(br.numbers) > 0 && len(br.blocks) >= 2 {
		// the scene's numbers on both sides of its heading
		b := &br.blocks[len(br.blocks)-2]
		num := cellsOf(br.numbers[0] + "    ")
		b.cells = append(append(num, b.cells...), cellsOf("    "+br.numbers[0])...)
		br.numbers = nil
	}
}

// open keeps the kinds of the open blocks: a block's closing tag ends
// its kind, an unclosed <p> before the next one with a kind its own.
func (br *blockReader) open(name string, closing bool, attrs string, k blockKind) {
	switch {
	case closing:
		if len(br.stack) > 0 {
			br.stack = br.stack[:len(br.stack)-1]
		}
	case name != tagBR && name != "hr" && !strings.HasSuffix(attrs, "/"):
		if name == "p" && len(br.stack) > 0 && br.stack[len(br.stack)-1] != blockNone && k != blockNone {
			br.stack = br.stack[:len(br.stack)-1]
		}
		br.stack = append(br.stack, k)
	}
}

// table follows dual dialogue's table: which of its cells is open.
func (br *blockReader) table(name string, closing bool, k blockKind) {
	switch {
	case name == tagTable && !closing && (k == blockDual || br.dual > 0):
		if br.dual++; br.dual == 1 {
			br.group++
			br.side = 0
		}
	case name == tagTable && closing && br.dual > 0:
		if br.dual--; br.dual == 0 {
			br.side = 0
		}
	case name == "td" && !closing && br.dual == 1:
		br.side = min(br.side+1, 2)
	}
}

// rows are the blocks set in their lines, a blank line between them
// (not before a speech's next line or parenthetical, nor a <br>'s).
func (br *blockReader) rows() []textRow {
	var rows []textRow
	margin := cellsOf(strings.Repeat(" ", 10)) // the action's margin
	add := func(l []cell) { rows = append(rows, textRow{cells: append(slices.Clone(margin), l...)}) }
	for i := 0; i < len(br.blocks); i++ {
		b := br.blocks[i]
		switch {
		case b.brk:
			rows = append(rows, textRow{brk: true})
		case b.side > 0:
			if len(rows) > 0 {
				rows = append(rows, textRow{})
			}
			var lines [][]cell
			lines, i = br.dualLines(i)
			for _, l := range lines {
				add(l)
			}
		default:
			lines := b.kind.lines(trimCells(b.cells), false)
			if len(lines) > 0 && len(rows) > 0 && !b.on && b.kind != blockDialogue && b.kind != blockParen {
				rows = append(rows, textRow{})
			}
			for _, l := range lines {
				add(l)
			}
		}
	}
	return rows
}

// dualLines are the lines of the dual dialogue whose first block is
// the i-th: each cell's lines in its half, side by side; and its last
// block.
func (br *blockReader) dualLines(i int) (lines [][]cell, last int) {
	var cols [2][][]cell
	j := i
	for ; j < len(br.blocks) && br.blocks[j].group == br.blocks[i].group && br.blocks[j].side > 0; j++ {
		d := br.blocks[j]
		cols[d.side-1] = append(cols[d.side-1], d.kind.lines(trimCells(d.cells), true)...)
	}
	for k := range max(len(cols[0]), len(cols[1])) {
		var l []cell
		if k < len(cols[0]) {
			l = cols[0][k]
		}
		if k < len(cols[1]) {
			l = append(append(l, cellsOf(strings.Repeat(" ", max(4, dualRight-len(l))))...), cols[1][k]...)
		}
		lines = append(lines, l)
	}
	return lines, j - 1
}

const (
	tagBR     = "br"
	tagTable  = "table"
	tagCenter = "center"
)

// dualRight is where dual dialogue's right column starts, from the
// action's margin: past the middle of the page.
const dualRight = 32

// lines are a block's text set in the lines its kind is printed in,
// indented from the action's margin; dual: in a column of dual
// dialogue, half as wide.
func (k blockKind) lines(cs []cell, dual bool) [][]cell {
	if len(cs) == 0 {
		return nil
	}
	col, width := k.column()
	if dual {
		col, width = map[blockKind]int{blockName: 8, blockParen: 4}[k], 26
	}
	var lines [][]cell
	switch {
	case k == blockTransition && !dual:
		for _, l := range wrapCells(cs, width) {
			lines = append(lines, append(cellsOf(strings.Repeat(" ", max(0, 60-len(l)))), l...))
		}
		return lines
	case k == blockCenter && !dual:
		for _, l := range wrapCells(cs, width) {
			lines = append(lines, append(cellsOf(strings.Repeat(" ", max(0, (60-len(l))/2))), l...))
		}
		return lines
	case k == blockScene && !dual:
		for i := range cs {
			cs[i].bold = true
		}
		lines = [][]cell{cs}
	default:
		lines = wrapCells(cs, width)
	}
	for i, l := range lines {
		lines[i] = append(cellsOf(strings.Repeat(" ", col)), l...)
	}
	return lines
}

func trimCells(cs []cell) []cell {
	for len(cs) > 0 && unicode.IsSpace(cs[0].r) {
		cs = cs[1:]
	}
	for len(cs) > 0 && unicode.IsSpace(cs[len(cs)-1].r) {
		cs = cs[:len(cs)-1]
	}
	return cs
}

// wrapCells breaks a paragraph into lines of width characters at most,
// at its spaces (a line break it has, kept).
func wrapCells(cs []cell, width int) [][]cell {
	var out [][]cell
	for len(cs) > width {
		k := width
		for k > 0 && cs[k].r != ' ' {
			k--
		}
		if k == 0 {
			k = width
		}
		out = append(out, trimCells(cs[:k]))
		cs = trimCells(cs[k:])
	}
	if len(cs) > 0 {
		out = append(out, cs)
	}
	return out
}

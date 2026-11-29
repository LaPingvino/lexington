package celtx

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

// Celtx's kinds of documents, and how each is read (see the package's
// doc): a screenplay (ScriptDocument) and a stage play (TheatreDocument)
// as they always were; an audio play (RadioDocument) with its sound,
// music and voice cues as action; an AV script (AVDocument) with its
// shots (the picture column) as action written as typed, its speeches
// the sound column; a comic (ComicDocument) page by page and panel by
// panel as Lexington's comic preset writes one; a text document
// (TextDocument: a novel, notes) as prose, its headings sections.

// comicParas are a comic's paragraphs as Lexington's comic preset has
// them (examples/comic.fountain): a page (Celtx's scene heading) a
// heading "PAGE 1" with the page's text after it ("PAGE 2 (4 Panels)")
// and a page break before it, a panel (Celtx's shot) action numbered in
// its page ("Panel 1. …"), a caption a speech of CAPTION; a balloon is
// the character's speech it is. Celtx numbers pages and panels itself as
// it shows them, so the numbers are Lexington's, counted as Celtx counts
// them; the words "PAGE" and "Panel" are the preset's.
func comicParas(in []para) []para {
	var out []para
	page, panel := 0, 0
	for _, cp := range in {
		switch strings.ToLower(cp.class) {
		case classHeading:
			page, panel = page+1, 0
			label := "PAGE " + strconv.Itoa(page)
			if len(cp.text) > 0 {
				label += " "
			}
			cp.text, cp.newPage = prefixed(label, cp.text), true
		case classShot:
			panel++
			cp.text = prefixed("Panel "+strconv.Itoa(panel)+". ", cp.text)
		case "caption":
			out = append(out, para{class: classCharacter, text: prefixed("CAPTION", nil)})
			cp.class = classDialog
		}
		out = append(out, cp)
	}
	return out
}

// prefixed is text with s before it, unstyled and untagged.
func prefixed(s string, text []srune) []srune {
	var out []srune
	for _, r := range s {
		out = append(out, srune{r: r, tag: -1})
	}
	return append(out, text...)
}

// block is a text document's paragraph, heading or list item as read:
// its text as a paragraph's (para: a line break '\n', a heading's level
// and chapter), its list mark ("-", "3."), how deep in quotes it is.
type block struct {
	para
	list  string
	quote int
}

const elQuote, elOrdered = "blockquote", "ol"

func isList(name string) bool { return name == "ul" || name == elOrdered }

// noteMark stands for a note in a text document's text until its blocks
// are found (srune.note is the note's number, from 1).
const noteMark = '￼'

// textElement is an element open in a text document: its name and what
// it does to the text in it.
type textElement struct {
	name string
	st   style
	tag  *spanTag
}

// listCtx is a list open in a text document: ordered, and its count.
type listCtx struct {
	ordered bool
	n       int
}

// blockNames are the HTML elements that are blocks of their own.
var blockNames = func() map[string]bool {
	m := map[string]bool{}
	for _, n := range strings.Fields("p div h1 h2 h3 h4 h5 h6 li ul ol blockquote pre center address " +
		"table tr td th dl dt dd hr") {
		m[n] = true
	}
	return m
}()

// headingLevel is a heading element's level (h1 is 1), 0 for another.
func headingLevel(name string) int {
	if len(name) == 2 && name[0] == 'h' && name[1] >= '1' && name[1] <= '6' {
		return int(name[1] - '0')
	}
	return 0
}

// HTML elements the readers look for.
const (
	elTitle = "title"
	elBody  = "body"
	elBr    = "br"
	elMeta  = "meta"
)

// textReader reads a text document's HTML: the blocks read, the one
// being read, what is open around it.
type textReader struct {
	doc         *document
	blocks      []block
	cur         *block
	open        []textElement
	lists       []listCtx
	notes       []string // the notes, by srune.note
	quote       int
	level       int    // the heading's being read
	res         string // its chapter's URI
	pendingList string // an item's mark, for the paragraph in it
	inTitle     bool
	inBody      bool
	tagIndex    map[*spanTag]int // the open tags' indices in cur
}

// parseText reads a text document's HTML (Celtx's rich text: the body's
// text with <br>s, a blank line between paragraphs, <h1> for a chapter,
// <p>, lists and quotes if pasted in) as its head and its blocks.
func parseText(data []byte) (*document, []block, error) {
	d := xml.NewDecoder(bytes.NewReader(data))
	d.Strict, d.AutoClose, d.Entity = false, xml.HTMLAutoClose, xml.HTMLEntity
	r := &textReader{doc: &document{meta: map[string]string{}}}
	for {
		tok, err := d.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			if len(r.blocks) > 0 || r.cur != nil {
				break // a broken end: what was read
			}
			return nil, nil, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			r.startElement(t)
		case xml.EndElement:
			r.endElement(strings.ToLower(t.Name.Local))
		case xml.CharData:
			r.text(string(t))
		}
	}
	r.flush()
	return r.doc, r.blocks, nil
}

// start begins a block, if none is being read.
func (r *textReader) start() {
	if r.cur == nil {
		r.cur = &block{quote: r.quote, list: r.pendingList}
		r.cur.level, r.cur.res = r.level, r.res
		r.pendingList = ""
		r.tagIndex = map[*spanTag]int{}
	}
}

// flush ends the block being read.
func (r *textReader) flush() {
	if r.cur == nil {
		return
	}
	got := splitBlock(*r.cur, r.notes)
	if len(got) == 0 && r.cur.list != "" {
		r.pendingList = r.cur.list
	}
	r.blocks = append(r.blocks, got...)
	r.cur = nil
}

func (r *textReader) startElement(t xml.StartElement) {
	name := strings.ToLower(t.Name.Local)
	switch {
	case name == elTitle:
		r.inTitle = true
	case name == elMeta:
		if n := attr(t, "", "name"); n != "" {
			r.doc.meta[n] = attr(t, "", "content")
		}
	case name == elBody:
		r.inBody = true
	case !r.inBody:
	case name == elBr:
		r.start()
		r.cur.text = append(r.cur.text, srune{r: lineBreak, tag: -1})
	case blockNames[name]:
		r.startBlock(t, name)
	case name == "img":
		// a picture: left out
	default:
		r.startInline(t, name)
	}
}

// startBlock opens a block element: a heading, a list, a quote, an item.
func (r *textReader) startBlock(t xml.StartElement, name string) {
	r.flush()
	switch {
	case headingLevel(name) > 0:
		r.level, r.res = headingLevel(name), attr(t, "", "res")
	case isList(name):
		r.lists = append(r.lists, listCtx{ordered: name == elOrdered})
	case name == elQuote:
		r.quote++
	case name == "li":
		r.start()
		r.cur.list = "-"
		if n := len(r.lists); n > 0 && r.lists[n-1].ordered {
			r.lists[n-1].n++
			r.cur.list = strconv.Itoa(r.lists[n-1].n) + "."
		}
	}
}

// startInline opens an inline element: a style, a note, an attachment
// (left out), a breakdown tag.
func (r *textReader) startInline(t xml.StartElement, name string) {
	el := textElement{name: name, st: textStyle(t, name)}
	class := strings.ToLower(strings.TrimSpace(attr(t, "", "class")))
	switch {
	case class == "note":
		if n := trimLines(attr(t, "", "text")); n != "" {
			r.start()
			r.notes = append(r.notes, n)
			r.cur.text = append(r.cur.text, srune{r: noteMark, tag: -1, note: len(r.notes)})
		}
		el.st.skip = true
	case class == "media" || attr(t, "", "mediares") != "":
		el.st.skip = true
	case attr(t, "", "ref") != "":
		el.tag = &spanTag{ref: attr(t, "", "ref"), class: class}
	}
	r.open = append(r.open, el)
}

func (r *textReader) endElement(name string) {
	switch {
	case name == elTitle:
		r.inTitle = false
	case name == elBody:
		r.flush()
		r.inBody = false
	case !r.inBody, name == elBr:
	case blockNames[name]:
		r.flush()
		switch {
		case headingLevel(name) > 0:
			r.level, r.res = 0, ""
		case isList(name) && len(r.lists) > 0:
			r.lists = r.lists[:len(r.lists)-1]
		case name == elQuote && r.quote > 0:
			r.quote--
		}
	default:
		for i := len(r.open) - 1; i >= 0; i-- { // the element, and any left open in it
			if r.open[i].name == name {
				r.open = r.open[:i]
				break
			}
		}
	}
}

// text takes in text, in the styles and the tag open around it.
func (r *textReader) text(s string) {
	if r.inTitle {
		r.doc.title += s
		return
	}
	if !r.inBody {
		return
	}
	st, tag := style{tag: -1}, (*spanTag)(nil)
	for _, el := range r.open {
		st.b, st.i, st.u, st.skip = st.b || el.st.b, st.i || el.st.i, st.u || el.st.u, st.skip || el.st.skip
		if el.tag != nil {
			tag = el.tag
		}
	}
	if st.skip || (r.cur == nil && strings.TrimSpace(s) == "") {
		return
	}
	r.start()
	ti := -1
	if tag != nil {
		var ok bool
		if ti, ok = r.tagIndex[tag]; !ok {
			ti = len(r.cur.tags)
			r.tagIndex[tag] = ti
			r.cur.tags = append(r.cur.tags, *tag)
		}
	}
	for _, c := range s {
		r.cur.text = append(r.cur.text, srune{r: c, b: st.b, i: st.i, u: st.u, tag: ti})
	}
}

// textStyle is the style an inline element gives its text.
func textStyle(t xml.StartElement, name string) style {
	st := style{tag: -1}
	switch name {
	case "b", "strong":
		st.b = true
	case "i", "em", "cite":
		st.i = true
	case "u":
		st.u = true
	}
	css := strings.ToLower(strings.ReplaceAll(attr(t, "", "style"), " ", ""))
	st.b = st.b || strings.Contains(css, "font-weight:bold")
	st.i = st.i || strings.Contains(css, "font-style:italic")
	st.u = st.u || strings.Contains(css, "text-decoration:underline")
	return st
}

// splitBlock is a block as read split into its paragraphs: Celtx keeps
// a text document's paragraphs apart with a blank line (two <br>s), not
// as elements of their own. Each takes the notes marked in it, and the
// tags it has.
func splitBlock(b block, notes []string) []block {
	text := collapse(b.text)
	var out []block
	from := 0
	emit := func(to int) {
		if nb, ok := piece(b, text[from:to], notes); ok {
			out = append(out, nb)
		}
		b.list = "" // a list item's mark on its first paragraph alone
	}
	for i := 0; i+1 < len(text); i++ {
		if text[i].r == '\n' && text[i+1].r == '\n' {
			emit(i)
			for i < len(text) && text[i].r == '\n' {
				i++
			}
			from = i
		}
	}
	emit(len(text))
	if b.level > 0 && len(out) > 1 { // a heading is one: its lines joined
		for _, o := range out[1:] {
			out[0].text = append(out[0].text, srune{r: ' ', tag: -1})
			for _, c := range o.text {
				if c.tag >= 0 { // its tags, after the first piece's
					c.tag += len(out[0].tags)
				}
				out[0].text = append(out[0].text, c)
			}
			out[0].tags = append(out[0].tags, o.tags...)
			out[0].notes = append(out[0].notes, o.notes...)
		}
		out = out[:1]
	}
	return out
}

// piece is a paragraph of block b, its text text (collapsed): its notes
// taken out of the text, its tags its own; false for an empty one.
func piece(b block, text []srune, notes []string) (block, bool) {
	for len(text) > 0 && text[0].r == '\n' {
		text = text[1:]
	}
	nb := b
	nb.text, nb.notes, nb.tags = nil, nil, nil
	remap := map[int]int{}
	for _, c := range text {
		switch c.r {
		case noteMark:
			if c.note > 0 && c.note <= len(notes) {
				nb.notes = append(nb.notes, notes[c.note-1])
			}
			continue
		case '\n':
			c.r = lineBreak // collapsed again below, its line breaks kept
		}
		if c.tag >= 0 {
			n, ok := remap[c.tag]
			if !ok {
				n = len(nb.tags)
				remap[c.tag] = n
				nb.tags = append(nb.tags, b.tags[c.tag])
			}
			c.tag = n
		}
		nb.text = append(nb.text, c)
	}
	nb.text = collapse(nb.text) // the spaces a note stood between, the line breaks at its ends
	return nb, len(nb.text) > 0 || len(nb.notes) > 0
}

// textParas are a text document's blocks as a script's paragraphs: a
// heading a section of its level, a paragraph action, a list item action
// after its mark ("- ", "3. "); a quote is a paragraph as others.
func textParas(blocks []block) []para {
	var out []para
	for _, b := range blocks {
		p := b.para
		p.class = classAction
		if b.list != "" {
			p.text = prefixed(b.list+" ", p.text)
		}
		out = append(out, p)
	}
	return out
}

// chapterCards are a text document's chapters' index card texts, by the
// chapters' URIs (a heading's res).
func (p *Project) chapterCards(sc Script) map[string]string {
	out := map[string]string{}
	doc, ok := p.g[sc.res]
	if !ok {
		return out
	}
	for _, seq := range doc.props[nsCX+" chapters"] {
		if s, ok := p.g[seq]; ok {
			for _, it := range s.items {
				if n, ok := p.g[it]; ok {
					if d := strings.TrimSpace(n.prop(nsDC, "description")); d != "" {
						out[it] = d
					}
				}
			}
		}
	}
	return out
}

// Markdown is a text document of the project as Markdown, to carry it as
// a story's text (Accolade's adaptation source): its headings with #s,
// paragraphs a blank line apart, list items with their marks, quotes
// with >, bold and italics as ** and *, a line break a backslash at the
// line's end. Celtx's notes, pictures and breakdown tags are left out
// (the tagged words kept as text), and so are underlining (Markdown has
// none) and the head's title page; Script.Title is the document's name.
func (p *Project) Markdown(sc Script) (string, error) {
	if !sc.IsText() {
		return "", fmt.Errorf("%s is a script (%s), not a text document", sc.Title, sc.Kind)
	}
	f, ok := p.files[sc.File]
	if !ok {
		return "", fmt.Errorf("no %s in the project", sc.File)
	}
	data, err := readFile(f)
	if err != nil {
		return "", err
	}
	_, blocks, err := parseText(data)
	if err != nil {
		return "", fmt.Errorf("could not read %s: %w", sc.File, err)
	}
	return markdownOf(blocks), nil
}

// markdownOf writes the blocks as Markdown.
func markdownOf(blocks []block) string {
	var b strings.Builder
	prev := block{}
	for _, bl := range blocks {
		if len(bl.text) == 0 {
			continue
		}
		if b.Len() > 0 {
			b.WriteString("\n")
			if bl.list == "" || prev.list == "" || bl.quote != prev.quote {
				b.WriteString("\n")
			}
		}
		quote := strings.Repeat("> ", bl.quote)
		switch {
		case bl.level > 0: // a heading's own style is its level's: plain
			var plain strings.Builder
			for _, c := range bl.text {
				plain.WriteRune(c.r)
			}
			heading := strings.Join(strings.Fields(plain.String()), " ")
			b.WriteString(quote + strings.Repeat("#", bl.level) + " " + escapeMarkdown(heading))
		default:
			lines := mdLines(bl.text)
			lead := ""
			if bl.list != "" {
				lead = bl.list + " "
			}
			for i := range lines { // a line after a break would start a block too
				lines[i] = escapeBlockStart(lines[i])
			}
			b.WriteString(quote + lead + strings.Join(lines, "\\\n"+quote+strings.Repeat(" ", len(lead))))
		}
		prev = bl
	}
	if b.Len() > 0 {
		b.WriteString("\n")
	}
	return b.String()
}

// mdLines are a block's lines as Markdown: its runes in runs of a style,
// each run's text escaped, bold and italics around it (the spaces at its
// ends outside them).
func mdLines(text []srune) []string {
	var lines []string
	var line strings.Builder
	i := 0
	for i <= len(text) {
		if i == len(text) || text[i].r == '\n' {
			lines = append(lines, strings.TrimSpace(line.String()))
			line.Reset()
			i++
			continue
		}
		j := i
		for j < len(text) && text[j].r != '\n' && text[j].b == text[i].b && text[j].i == text[i].i {
			j++
		}
		var run strings.Builder
		for _, c := range text[i:j] {
			run.WriteRune(c.r)
		}
		line.WriteString(emphasised(run.String(), text[i].b, text[i].i))
		i = j
	}
	return lines
}

// emphasised is a run's text escaped, with ** for bold and * for
// italics around it.
func emphasised(s string, bold, italic bool) string {
	inner := strings.TrimSpace(s)
	if inner == "" || !bold && !italic {
		return escapeMarkdown(s)
	}
	lead := s[:strings.Index(s, inner)]
	trail := s[len(lead)+len(inner):]
	mark := ""
	if bold {
		mark += "**"
	}
	if italic {
		mark += "*"
	}
	return lead + mark + escapeMarkdown(inner) + reverse(mark) + trail
}

func reverse(s string) string {
	r := []rune(s)
	for i, j := 0, len(r)-1; i < j; i, j = i+1, j-1 {
		r[i], r[j] = r[j], r[i]
	}
	return string(r)
}

// mdSpecial are the characters that are markup in Markdown's text.
var mdSpecial = strings.NewReplacer(`\`, `\\`, "*", `\*`, "_", `\_`, "`", "\\`", "[", `\[`, "]", `\]`, "<", `\<`)

func escapeMarkdown(s string) string { return mdSpecial.Replace(s) }

// mdBlockStart is what would make a paragraph something else in
// Markdown at its start: a heading's #, a quote's >, a list's mark.
var mdBlockStart = regexp.MustCompile(`^(#|>|[-+] |\d+[.)] )`)

// escapeBlockStart escapes such a start: \# \> \- and 1\. for a number.
func escapeBlockStart(s string) string {
	m := mdBlockStart.FindString(s)
	switch {
	case m == "":
		return s
	case unicode.IsDigit(rune(m[0])):
		n := len(m) - 2
		return s[:n] + `\` + s[n:]
	}
	return `\` + s
}

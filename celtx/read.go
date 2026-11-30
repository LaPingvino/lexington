package celtx

import (
	"bytes"
	"cmp"
	"crypto/sha1"
	"encoding/xml"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/LaPingvino/lexington/lex"
)

// Parse reads a Celtx project's first script.
func Parse(r io.Reader) (lex.Screenplay, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}
	return ParseScript(data, "")
}

// ParseScript reads the script pick names (Project.Script: "" the first)
// of a Celtx project's zip.
func ParseScript(data []byte, pick string) (lex.Screenplay, error) {
	s, _, _, err := ParseTags(data, pick)
	return s, err
}

// ParseTags reads the script pick names with its breakdown tags: the set
// (nil if it has none) and the words tagged by row (the text as
// lex.TagPlain counts it), as fdx.ParseTags has them.
func ParseTags(data []byte, pick string) (lex.Screenplay, *lex.TagSet, map[int][]lex.LineTag, error) {
	p, err := ReadProject(data)
	if err != nil {
		return nil, nil, nil, err
	}
	sc, err := p.Script(pick)
	if err != nil {
		return nil, nil, nil, err
	}
	return p.Read(sc)
}

// Read reads one of the project's scripts, with its tags (ParseTags).
func (p *Project) Read(sc Script) (lex.Screenplay, *lex.TagSet, map[int][]lex.LineTag, error) {
	s, set, tags, _, err := p.read(sc)
	return s, set, tags, err
}

// Cursor is where a script's <span id="cursor"> (Celtx's caret, in the
// HTML it sends to be shown) is in the screenplay read: the first row of
// its paragraph, and the letters (runes not white space) of the
// paragraph's text before it. Row is -1 when the script has none.
type Cursor struct{ Row, Letters int }

// ReadCursor reads one of the project's scripts as Read does, and where
// its cursor is.
func (p *Project) ReadCursor(sc Script) (lex.Screenplay, Cursor, error) {
	s, _, _, c, err := p.read(sc)
	return s, c, err
}

func (p *Project) read(sc Script) (lex.Screenplay, *lex.TagSet, map[int][]lex.LineTag, Cursor, error) {
	none := Cursor{Row: -1}
	data, err := p.file(sc)
	if err != nil {
		return nil, nil, nil, none, err
	}
	var doc *document
	var blocks []block
	if sc.IsText() {
		doc, blocks, err = parseText(data)
	} else {
		doc, err = parseHTML(data)
	}
	if err != nil {
		return nil, nil, nil, none, fmt.Errorf("could not read %s: %w", sc.File, err)
	}
	if sc.IsText() {
		doc.paras = textParas(blocks)
	}
	if sc.Kind == KindComic {
		doc.paras = comicParas(doc.paras)
	}
	s, set, tags, err := p.build(sc, doc)
	return s, set, tags, doc.cursorAt, err
}

// para is a script's paragraph as read: its class and id, its text
// (styled runes; a line break '\n'), notes and tagged words; a text
// document's heading has its level, and its chapter's URI (res), a
// page of a comic a page break before it.
type para struct {
	class, id string
	text      []srune
	notes     []string
	tags      []spanTag
	level     int
	res       string
	newPage   bool
}

// srune is a rune of a paragraph with its style and the tag it is in
// (an index in the paragraph's tags, -1 none); in a text document, a
// note's mark (noteMark) has the note's number.
type srune struct {
	r       rune
	b, i, u bool
	tag     int
	note    int
}

// spanTag is a breakdown span: the item's URI and the span's class.
type spanTag struct{ ref, class string }

// document is a script's HTML as read: its head's fields and its body's
// paragraphs.
type document struct {
	title string
	meta  map[string]string
	paras []para
	// cursor is the paragraph a <span id="cursor"> is in (or before),
	// -1 none, and letters the letters of its text before it; cursorAt
	// where it is in the screenplay built (build).
	cursor, letters int
	cursorAt        Cursor
}

// lineBreak stands for a <br> until the HTML's own white space is
// collapsed.
const lineBreak = ' '

// style is what an element open in a paragraph does to its text.
type style struct {
	b, i, u, skip bool
	tag           int // -1: none of its own
}

// parseHTML reads a script's HTML (HTML 4, not XML: <br>, <meta>,
// &nbsp;) as the decoder's lenient mode reads it.
func parseHTML(data []byte) (*document, error) {
	d := xml.NewDecoder(bytes.NewReader(data))
	d.Strict, d.AutoClose, d.Entity = false, xml.HTMLAutoClose, xml.HTMLEntity
	doc := &document{meta: map[string]string{}, cursor: -1}
	var cur *para
	var stack []style
	inTitle, inBody := false, false
	closePara := func() {
		if cur != nil {
			cur.text = collapse(cur.text)
			doc.paras = append(doc.paras, *cur)
			cur, stack = nil, nil
		}
	}
	for {
		tok, err := d.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			if cur != nil || len(doc.paras) > 0 { // a broken end: what was read
				break
			}
			return nil, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			name := strings.ToLower(t.Name.Local)
			switch {
			case name == "title":
				inTitle = true
			case name == "meta":
				if n := attr(t, "", "name"); n != "" {
					doc.meta[n] = attr(t, "", "content")
				}
			case name == "body":
				inBody = true
			case !inBody:
			case name == "p" || name == "div" && cur == nil:
				closePara()
				cur = &para{class: strings.TrimSpace(attr(t, "", "class")), id: attr(t, "", "id")}
			case name == "span" && attr(t, "", "id") == "cursor" && doc.cursor < 0:
				doc.cursor = len(doc.paras) // this one's, or the next's
				if cur != nil {
					doc.letters = letters(cur.text)
					stack = append(stack, style{tag: -1}) // its end pops it
				}
			case cur == nil:
			case name == "br":
				cur.text = append(cur.text, srune{r: lineBreak, tag: -1})
			default:
				stack = append(stack, open(cur, t, name))
			}
		case xml.EndElement:
			name := strings.ToLower(t.Name.Local)
			switch {
			case name == "title":
				inTitle = false
			case name == "body":
				closePara()
				inBody = false
			case cur == nil:
			case name == "p" || name == "div":
				closePara()
			case name == "br":
			case len(stack) > 0:
				stack = stack[:len(stack)-1]
			}
		case xml.CharData:
			if inTitle {
				doc.title += string(t)
				continue
			}
			if cur == nil {
				continue
			}
			st := current(stack)
			if st.skip {
				continue
			}
			for _, r := range string(t) {
				cur.text = append(cur.text, srune{r: r, b: st.b, i: st.i, u: st.u, tag: st.tag})
			}
		}
	}
	closePara()
	return doc, nil
}

// letters are the runes of text that are not white space.
func letters(text []srune) int {
	n := 0
	for _, r := range text {
		if !unicode.IsSpace(r.r) && r.r != lineBreak {
			n++
		}
	}
	return n
}

// open is what an element in a paragraph does: a style, a note, a tag.
func open(p *para, t xml.StartElement, name string) style {
	st := style{tag: -1}
	switch name {
	case "b", "strong":
		st.b = true
	case "i", "em":
		st.i = true
	case "u":
		st.u = true
	case "span", "font":
		css := strings.ToLower(strings.ReplaceAll(attr(t, "", "style"), " ", ""))
		st.b = strings.Contains(css, "font-weight:bold")
		st.i = strings.Contains(css, "font-style:italic")
		st.u = strings.Contains(css, "text-decoration:underline")
		class := strings.ToLower(strings.TrimSpace(attr(t, "", "class")))
		switch {
		case class == "note":
			if n := trimLines(attr(t, "", "text")); n != "" {
				p.notes = append(p.notes, n)
			}
			st.skip = true
		case class == "media" || attr(t, "", "mediares") != "":
			st.skip = true // an attachment
		case attr(t, "", "ref") != "":
			st.tag = len(p.tags)
			p.tags = append(p.tags, spanTag{ref: attr(t, "", "ref"), class: class})
		}
	}
	return st
}

// current is the style the open elements give text: each adds its own.
func current(stack []style) style {
	st := style{tag: -1}
	for _, s := range stack {
		st.b, st.i, st.u, st.skip = st.b || s.b, st.i || s.i, st.u || s.u, st.skip || s.skip
		if s.tag >= 0 {
			st.tag = s.tag
		}
	}
	return st
}

// collapse is a paragraph's text as HTML shows it: a run of white space
// one space, none at a line's ends, a line break where a <br> is (the
// last ones, Mozilla's, left out). A no-break space is a space of its
// own: Mozilla writes two spaces as "&nbsp; ", which stay two.
func collapse(in []srune) []srune {
	var out []srune
	trim := func() {
		for len(out) > 0 && out[len(out)-1].r == ' ' {
			out = out[:len(out)-1]
		}
	}
	for _, c := range in {
		switch {
		case c.r == lineBreak:
			trim()
			c.r = '\n'
			out = append(out, c)
		case c.r != '\u00a0' && unicode.IsSpace(c.r):
			if len(out) == 0 || out[len(out)-1].r == '\n' || out[len(out)-1].r == ' ' {
				continue
			}
			c.r = ' '
			out = append(out, c)
		default:
			out = append(out, c)
		}
	}
	for i := range out {
		if out[i].r == '\u00a0' {
			out[i].r = ' '
		}
	}
	for {
		trim()
		if len(out) == 0 || out[len(out)-1].r != '\n' {
			break
		}
		out = out[:len(out)-1]
	}
	for len(out) > 0 && out[0].r == ' ' {
		out = out[1:]
	}
	return out
}

// The paragraph classes the readers make or look for.
const (
	classHeading   = "sceneheading"
	classShot      = "shot"
	classCharacter = "character"
	classDialog    = "dialog"
	classAction    = "action"
)

// upper are the classes whose text Celtx shows in capitals. A shot is a
// screenplay's (and a stage play's) camera direction, in capitals; an AV
// script's shot is its picture column, and a comic's its panel, both
// written as typed.
var upper = map[string]bool{"sceneheading": true, "character": true, "transition": true, "shot": true, "act": true}

// upperIn tells whether a class's text is in capitals in a kind.
func upperIn(kind, class string) bool {
	switch {
	case class == classShot:
		return kind != KindAV && kind != KindComic
	case class == classHeading && kind == KindComic:
		return false // "PAGE 1" and the page's text as typed (comicParas)
	}
	return upper[class]
}

// classTypes are the paragraph classes Lexington has a type for; any
// other is action. An audio play's sound, music and voice cues are
// action ("SOUND: …", as the radio preset prints its effects); a
// comic's caption and balloon are a speech (comicParas).
var classTypes = map[string]lex.ElementType{
	"sceneheading": lex.TypeScene, "action": lex.TypeAction, "character": lex.TypeSpeaker,
	"dialog": lex.TypeDialog, "parenthetical": lex.TypeParen, "transition": lex.TypeTrans,
	"shot": lex.TypeAction, "act": lex.TypeSection,
	"sound": lex.TypeAction, "music": lex.TypeAction, "voice": lex.TypeAction,
	"balloon": lex.TypeDialog,
}

// noteSection and noteSynopsis are the notes a section and a synopsis
// are written as.
var (
	noteSection  = regexp.MustCompile(`^(#{1,6})\s+(.*)$`)
	noteSynopsis = regexp.MustCompile(`^=\s+(.*)$`)
	centred      = regexp.MustCompile(`^>\s*([^\n]*?)\s*<$`)
	blankLine    = regexp.MustCompile(`\n[ \t]*\n\s*`)
)

// titleMetas are the head's fields of the title page, in the order they
// are read, by their Fountain keys.
var titleMetas = []struct{ key, meta string }{
	{"Credit", "CX.byline"}, {"Author", "Author"}, {"Source", "DC.source"},
	{"Copyright", "DC.rights"}, {"Contact", "CX.contact"},
}

// otherKeys are the title page's keys Celtx has no field for, which the
// writer writes at the head of the contact ("Draft date: …").
var otherKeys = []string{"Draft date", "Draft", "Date", "Notes"}

// otherFields are the fields at the head of a contact the writer put
// there (Celtx having no place for them), each "Key: value" and its
// lines indented under it, and the contact after them.
func otherFields(contact string) ([]lex.TitleField, string) {
	lines := strings.Split(contact, "\n")
	var out []lex.TitleField
	i := 0
	for i < len(lines) {
		key, value, ok := strings.Cut(lines[i], ":")
		if !ok || !slices.ContainsFunc(otherKeys, func(k string) bool { return strings.EqualFold(k, key) }) {
			break
		}
		f := lex.TitleField{Key: key, Value: lex.EscapeEmphasis(strings.TrimSpace(value))}
		for i++; i < len(lines) && strings.HasPrefix(lines[i], "    "); i++ {
			f.Value += "\n" + lex.EscapeEmphasis(strings.TrimSpace(lines[i]))
		}
		out = append(out, f)
	}
	return out, strings.TrimSpace(strings.Join(lines[i:], "\n"))
}

// build lays the document out as a screenplay, with its tags.
func (p *Project) build(sc Script, doc *document) (lex.Screenplay, *lex.TagSet, map[int][]lex.LineTag, error) {
	var b lex.Builder
	var title []lex.TitleField
	if t := strings.TrimSpace(doc.title); t != "" {
		title = append(title, lex.TitleField{Key: "Title", Value: lex.EscapeEmphasis(t)})
	}
	for _, m := range titleMetas {
		v := strings.TrimSpace(doc.meta[m.meta])
		if m.key == "Contact" {
			var others []lex.TitleField
			others, v = otherFields(v)
			title = append(title, others...)
		}
		if v != "" {
			title = append(title, lex.TitleField{Key: m.key, Value: lex.EscapeEmphasis(v)})
		}
	}
	b.TitlePage(title)
	synopses, chapters := p.sceneCards(sc), p.chapterCards(sc)
	tr := newTagReader(p)
	var paras []lex.Paragraph
	var tagged [][]placedTag // the paragraphs' tags
	cursorPara, cursorLetters := -1, 0
	for i, cp := range doc.paras {
		lp, tags := paragraph(sc.Kind, cp, tr)
		if lp == nil {
			continue
		}
		if doc.cursor >= 0 && cursorPara < 0 && i >= doc.cursor {
			cursorPara = len(paras) // an empty paragraph's: the next one's start
			if i == doc.cursor {
				cursorLetters = doc.letters
			}
		}
		lp.NewPage = cp.newPage && len(paras) > 0
		switch {
		case lp.Type == lex.TypeScene && synopses[cp.id] != "":
			lp.Synopses = cardParas(synopses[cp.id])
		case lp.Type == lex.TypeSection && chapters[cp.res] != "":
			lp.Synopses = cardParas(chapters[cp.res])
		}
		if (lp.Type == lex.TypeDialog || lp.Type == lex.TypeParen) && !inSpeech(paras) {
			lp.Type = lex.TypeAction // a speech with no name: what Fountain reads it as
		}
		if lp.Type == lex.TypeSpeaker && colonCue[sc.Kind] {
			lp.Text = strings.TrimSpace(strings.TrimSuffix(lp.Text, ":"))
		}
		if lp.Type == lex.TypeSpeaker {
			if cue, ok := strings.CutSuffix(lp.Text, "^"); ok {
				lp.Text = strings.TrimSpace(cue)
				if first := dualFirst(paras); first >= 0 {
					paras[first].Dual = lex.DualFirst
					lp.Dual = lex.DualSecond
				}
			}
		}
		paras = append(paras, *lp)
		tagged = append(tagged, tags)
	}
	byRow := map[int][]lex.LineTag{}
	doc.cursorAt = Cursor{Row: -1}
	for i, lp := range paras {
		from := b.Len()
		b.Add(lp)
		to := b.Len()
		if i == cursorPara { // its first row of text
			rows := b.Rows()
			at := from
			for at < to-1 && (rows[at].Type == lex.TypeEmpty || rows[at].Type == lex.TypeNewPage ||
				rows[at].Type == lex.TypeDualOpen || rows[at].Type == lex.TypeDualNext) {
				at++
			}
			doc.cursorAt = Cursor{Row: at, Letters: cursorLetters}
		}
		if len(tagged[i]) > 0 {
			tr.place(b.Rows(), from, to, lp.Type, tagged[i], byRow)
		}
	}
	s := b.Screenplay()
	if len(tr.set.Elements) == 0 {
		return s, nil, nil, nil
	}
	return s, tr.set, byRow, nil
}

// cardParas are an index card's paragraphs, a synopsis each: a synopsis
// is a line of its own in Fountain, which a blank line would end.
func cardParas(card string) []string {
	var out []string
	for _, p := range blankLine.Split(trimLines(card), -1) {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// inSpeech tells whether the paragraph after paras is in a speech: the
// last of them a name or a speech's.
func inSpeech(paras []lex.Paragraph) bool {
	if len(paras) == 0 {
		return false
	}
	switch paras[len(paras)-1].Type {
	case lex.TypeSpeaker, lex.TypeDialog, lex.TypeParen, lex.TypeLyrics:
		return true
	}
	return false
}

// colonCue are the kinds whose presets print a name with a colon after
// it (radio, comic, av): a colon typed after one ("VOICE:") is left
// out, as the preset puts it there.
var colonCue = map[string]bool{KindRadio: true, KindComic: true, KindAV: true}

// dualFirst is the speaker of the speech just before, if it is not in
// dual dialogue already: -1 if there is none.
func dualFirst(paras []lex.Paragraph) int {
	for i := len(paras) - 1; i >= 0; i-- {
		switch p := paras[i]; p.Type {
		case lex.TypeDialog, lex.TypeParen:
			continue
		case lex.TypeSpeaker:
			if p.Dual == lex.NotDual {
				return i
			}
		}
		return -1
	}
	return -1
}

// sceneCards are the scenes' index card texts, by their headings' ids.
func (p *Project) sceneCards(sc Script) map[string]string {
	out := map[string]string{}
	doc, ok := p.g[sc.res]
	if !ok {
		return out
	}
	for _, seq := range doc.props[nsCX+" scenes"] {
		s, ok := p.g[seq]
		if !ok {
			continue
		}
		for _, it := range s.items {
			if n, ok := p.g[it]; ok {
				if id, d := n.prop(nsCX, "sceneid"), strings.TrimSpace(n.prop(nsDC, "description")); id != "" && d != "" {
					out[id] = d
				}
			}
		}
	}
	return out
}

// placedTag is a tagged word of a paragraph: its line in the paragraph,
// its text and the time it stands in the line before, the elements.
type placedTag struct {
	line    int
	at, all int // the times it stands before in its line, in the paragraph
	text    string
	element string
}

// paraLines are a paragraph's text in lines, as read: each line's
// styled runs and its plain text, and the words tagged; the line being
// read, and the tag.
type paraLines struct {
	cp      para
	tr      *tagReader
	lines   [][]lex.Run
	plain   []string
	tags    []placedTag
	line    []lex.Run
	cur     []rune
	lastTag int
	tagText []rune
}

// readLines reads the paragraph's text (cp's, its case as shown) in lines.
func readLines(cp para, text []srune, tr *tagReader) *paraLines {
	pt := &paraLines{cp: cp, tr: tr, line: []lex.Run{}, lastTag: -1}
	for _, c := range text {
		if c.r == '\n' {
			pt.endLine()
			continue
		}
		if c.tag != pt.lastTag {
			pt.flushTag()
			pt.lastTag = c.tag
		}
		pt.cur = append(pt.cur, c.r)
		if c.tag >= 0 {
			pt.tagText = append(pt.tagText, c.r)
		}
		sp := lex.Span{Text: string(c.r), Bold: c.b, Italic: c.i, Underline: c.u}
		if n := len(pt.line); n > 0 && pt.line[n-1].SameStyle(sp) {
			pt.line[n-1].Text += sp.Text
		} else {
			pt.line = append(pt.line, lex.Run{Span: sp})
		}
	}
	pt.endLine()
	return pt
}

// flushTag places the tagged words just read.
func (pt *paraLines) flushTag() {
	if word := strings.TrimSpace(string(pt.tagText)); pt.lastTag >= 0 && word != "" {
		before := string(pt.cur[:len(pt.cur)-len(pt.tagText)])
		all := strings.Count(strings.Join(pt.plain, "\n")+"\n"+before, word)
		if len(pt.plain) == 0 {
			all = strings.Count(before, word)
		}
		if e := pt.tr.element(pt.cp.tags[pt.lastTag], word); e != "" {
			pt.tags = append(pt.tags, placedTag{line: len(pt.lines), at: strings.Count(before, word), all: all,
				text: word, element: e})
		}
	}
	pt.lastTag, pt.tagText = -1, nil
}

func (pt *paraLines) endLine() {
	pt.flushTag()
	pt.lines = append(pt.lines, pt.line)
	pt.plain = append(pt.plain, string(pt.cur))
	pt.line, pt.cur = []lex.Run{}, nil
}

// paragraph is a paragraph as Lexington's, with its tags; nil for one
// with nothing in it.
func paragraph(kind string, cp para, tr *tagReader) (*lex.Paragraph, []placedTag) {
	class := strings.ToLower(cp.class)
	t := classType(cp)
	text := cp.text
	if upperIn(kind, class) {
		for i := range text {
			text[i].r = unicode.ToUpper(text[i].r)
		}
	}
	pt := readLines(cp, text, tr)
	plain, tags := pt.plain, pt.tags
	var out []string
	for _, l := range pt.lines {
		out = append(out, lex.FountainRuns(l))
	}
	p := &lex.Paragraph{Type: t, Text: strings.TrimSpace(strings.Join(out, "\n")), Notes: cp.notes}
	switch t {
	case lex.TypeScene: // its number as Fountain's marker, as the writer writes it
		if text, n := lex.SceneNumber(p.Text); n != "" && !lex.HasNotes(p.Text) {
			p.Text, p.Number = strings.TrimSpace(text), n
		}
	case lex.TypeSection:
		p.Level, p.Text = max(cp.level, 1), lex.EscapeEmphasis(strings.TrimSpace(strings.Join(plain, " ")))
	case lex.TypeAction:
		if marked := fromMarks(p); marked != nil {
			return marked, nil
		}
		if p.Type == lex.TypeCenter {
			tags = nil
		}
	}
	if t == lex.TypeDialog || t == lex.TypeAction {
		if lyrics, ok := lyricText(p.Text); ok {
			p.Type, p.Text = lex.TypeLyrics, lyrics
		}
	}
	if p.Text == "" && len(p.Notes) == 0 {
		return nil, nil
	}
	return p, tags
}

// classType is a paragraph's type: its class's, a heading's of a text
// document a section; any other class is action.
func classType(cp para) lex.ElementType {
	if cp.level > 0 {
		return lex.TypeSection
	}
	if t, ok := classTypes[strings.ToLower(cp.class)]; ok {
		return t
	}
	return lex.TypeAction
}

// fromMarks reads what an action paragraph holds as Fountain's markers
// (the roundtrip mode's): a note alone of a section or a synopsis is
// that (returned), a line "> … <" a centred line (p made one).
func fromMarks(p *lex.Paragraph) *lex.Paragraph {
	if p.Text == "" && len(p.Notes) == 1 {
		if m := noteSection.FindStringSubmatch(p.Notes[0]); m != nil {
			return &lex.Paragraph{Type: lex.TypeSection, Level: len(m[1]), Text: lex.EscapeEmphasis(m[2])}
		}
		if m := noteSynopsis.FindStringSubmatch(p.Notes[0]); m != nil {
			return &lex.Paragraph{Type: lex.TypeSynopsis, Text: m[1]}
		}
	}
	ls := strings.Split(p.Text, "\n")
	for i, l := range ls {
		m := centred.FindStringSubmatch(strings.TrimSpace(l))
		if m == nil {
			break
		}
		if ls[i] = m[1]; i == len(ls)-1 {
			p.Type, p.Text = lex.TypeCenter, strings.Join(ls, "\n")
		}
	}
	return nil
}

// tagReader gathers the tagged items as a breakdown.
type tagReader struct {
	p        *Project
	set      *lex.TagSet
	elements map[string]string // an item's URI → its element's ID
}

func newTagReader(p *Project) *tagReader {
	return &tagReader{p: p, set: &lex.TagSet{}, elements: map[string]string{}}
}

// element is the element of the item a span tags (its words the name,
// when the item has none): its ID.
func (t *tagReader) element(sp spanTag, words string) string {
	if id, ok := t.elements[sp.ref]; ok {
		return id
	}
	dept, name := sp.class, words
	if n, ok := t.p.g[sp.ref]; ok {
		dept = cmp.Or(n.typeIn(nsCX), dept)
		name = cmp.Or(strings.TrimSpace(n.prop(nsDC, "title")), name)
	}
	if dept == "" || name == "" {
		return ""
	}
	cat, ok := lex.TagCategoryOf(dept)
	if !ok {
		if cat, ok = t.set.Category(uuidOf("celtx-department:" + strings.ToLower(dept))); !ok {
			cat = lex.TagCategory{ID: uuidOf("celtx-department:" + strings.ToLower(dept)), Name: dept}
			t.set.Categories = append(t.set.Categories, cat)
		}
	}
	id := uuidOf("celtx-item:" + sp.ref)
	t.elements[sp.ref] = id
	t.set.Elements = append(t.set.Elements, lex.TagElement{ID: id, Category: cat.ID, Name: name})
	return id
}

// place puts a paragraph's tags on the rows it was built as (from, to):
// a tag on its line's row (a paragraph's lines are rows of their own), the
// time it stands there counted again in the row's text.
func (t *tagReader) place(rows lex.Screenplay, from, to int, typ lex.ElementType, tags []placedTag, byRow map[int][]lex.LineTag) {
	var own []int // the paragraph's rows of its type
	for r := from; r < to && r < len(rows); r++ {
		if rows[r].Type == typ {
			own = append(own, r)
		}
	}
	if len(own) == 0 {
		return
	}
	for _, tg := range tags {
		row, at := own[0], tg.all // the paragraph's lines in one row
		switch {
		case len(own) > 1 && tg.line < len(own): // its lines rows of their own
			row, at = own[tg.line], tg.at
		case typ == lex.TypeDialog || typ == lex.TypeLyrics:
			at = tg.at
		}
		plain := lex.TagPlain(rows[row].Contents, rows[row].Type == lex.TypeScene)
		if lex.TagIndex(plain, tg.text, at) < 0 {
			at = 0
		}
		if lex.TagIndex(plain, tg.text, at) < 0 {
			continue
		}
		byRow[row] = append(byRow[row], lex.LineTag{Text: tg.text, At: at, Elements: []string{tg.element}})
	}
}

// uuidOf is a UUID (version 5's form) made from a name: the same name,
// the same UUID.
func uuidOf(name string) string {
	h := sha1.Sum([]byte(name))
	h[6] = h[6]&0x0f | 0x50
	h[8] = h[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", h[0:4], h[4:6], h[6:8], h[8:10], h[10:16])
}

// trimLines is a note's text without the spaces at its lines' ends.
func trimLines(s string) string {
	lines := strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight(l, " \t")
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
}

// lyricText is a paragraph's text as lyrics, if each of its lines is
// lyrics as Fountain marks them ("~la la la"): without the ~s.
func lyricText(text string) (string, bool) {
	if text == "" {
		return "", false
	}
	lines := strings.Split(text, "\n")
	for i, l := range lines {
		rest, ok := strings.CutPrefix(strings.TrimSpace(l), "~")
		if !ok {
			return "", false
		}
		lines[i] = strings.TrimSpace(rest)
	}
	return strings.Join(lines, "\n"), true
}

package fdr

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"encoding/xml"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"

	"github.com/LaPingvino/lexington/fdx"
	"github.com/LaPingvino/lexington/lex"
	"github.com/LaPingvino/lexington/rules"
	"golang.org/x/text/encoding/charmap"
)

// FDRWriter writes a screenplay as Final Draft 7 saves one (.fdr), so
// that Final Draft 7 (and later, which converts it) opens it. It writes
// what package fdx writes for Final Draft (each paragraph's element, its
// runs' bold, italics, underlining and capitals, revisions, script notes,
// scene numbers, the title page) in Final Draft 7's own records, around
// the settings of Final Draft 7's blank screenplay (its page, fonts,
// element types, SmartType lists, macros, revision sets, header and
// footer: skeleton.go). The text is in Windows-1252, as the file's
// settings say; a character it has not is written as "?".
//
// Dual dialogue is written as Final Draft 7 saves it: its two speeches,
// and where it starts in the list after the sNTE table. What it cannot
// write as Final Draft 7 would, it writes as near as it can: a script
// note as a note in the object Final Draft 7 anchors at a numbered scene
// heading (its own notes are not known), a scene's colour as its note;
// page breaks are left out.
type FDRWriter struct {
	// Revisions are the script's revision sets, as fdx.FDXWriter takes
	// them: a run's set is written as Final Draft 7's revision level.
	Revisions *lex.Revisions
	// Elements is the script's format: its elements' look (indents,
	// alignment, bold, italics, underlining, capitals, spacing; not the
	// font) is written into the element definitions, as fdx.SettingsOf
	// has it. nil, or the screenplay's: Final Draft 7's blank
	// screenplay's.
	Elements rules.Set
}

// Write writes the screenplay as an .fdr.
func (w *FDRWriter) Write(out io.Writer, screenplay lex.Screenplay) error {
	var buf bytes.Buffer
	if err := (&fdx.FDXWriter{Revisions: w.Revisions, Elements: w.Elements}).Write(&buf, screenplay); err != nil {
		return err
	}
	var doc fdx.FdxFile
	if err := xml.Unmarshal(buf.Bytes(), &doc); err != nil {
		return fmt.Errorf("the FDX made for the .fdr: %w", err)
	}
	f := FromFDX(&doc)
	if fdx.SettingsOf(w.Elements) != nil {
		f.styled(doc.ElementSettings)
	}
	_, err := out.Write(f.Encode())
	return err
}

// FromFDX is an FDX document as a Final Draft 7 file: its paragraphs'
// types as element types (the built-in ones by their numbers, the others
// numbered after them in the order they come), dual dialogue's
// paragraphs one after the other and the first's place in Duals.
func FromFDX(doc *fdx.FdxFile) *File {
	f := &File{Elements: map[int]string{}, Script: &Doc{}}
	for k, v := range builtin {
		f.Elements[k] = v
	}
	numbers := map[string]int{}
	for k, v := range builtin {
		numbers[v] = k
	}
	element := func(t string) int {
		if t == "" {
			t = fdx.FDXGeneral
		}
		if n, ok := numbers[t]; ok {
			return n
		}
		n := len(f.Elements) + 1
		numbers[t], f.Elements[n] = n, t
		return n
	}
	revisions := map[string]int{}
	if doc.Revisions != nil {
		for _, r := range doc.Revisions.Revisions {
			if n, err := strconv.Atoi(r.ID); err == nil && n > 0 {
				revisions[r.ID] = n
				f.Revisions = append(f.Revisions, RevisionSet{Number: n, Name: r.Name, Mark: r.Mark,
					Color: hexColor(r.PageColor)})
			}
		}
	}
	var add func(ps []fdx.FdxParagraph, d *Doc, typed bool)
	add = func(ps []fdx.FdxParagraph, d *Doc, typed bool) {
		for _, p := range ps {
			if p.DualDialogue != nil {
				if typed {
					d.Duals = append(d.Duals, len(d.Paragraphs))
				}
				add(p.DualDialogue.Paragraphs, d, typed)
				continue
			}
			para := Paragraph{Element: 1, Align: alignOf(p.Alignment)}
			if typed {
				para.Element = element(p.Type)
				if para.Element == 2 && p.Number != "" && p.Number != "No" {
					para.Number = p.Number
				}
			}
			at := p.NotesAt()
			note := func(i int) {
				var lines []string
				for _, np := range p.ScriptNotes[i].Paragraphs {
					var s strings.Builder
					for _, t := range np.Texts {
						s.WriteString(t.Content)
					}
					lines = append(lines, s.String())
				}
				if text := strings.TrimSpace(strings.Join(lines, "\n")); text != "" {
					para.Runs = append(para.Runs, Run{Object: &Object{Text: text}})
				}
			}
			n := 0
			for i, t := range p.Texts {
				for ; n < len(p.ScriptNotes) && n < len(at) && at[n] <= i; n++ {
					note(n)
				}
				para.Runs = append(para.Runs, runOf(t, revisions))
			}
			for ; n < len(p.ScriptNotes); n++ {
				note(n)
			}
			if sp := p.SceneProperties; sp != nil && fdx.ColorName(sp.Color) != "" {
				// a scene's colour: Final Draft 7 keeps none that is known,
				// so it is its note, as Fountain has it
				para.Runs = append(para.Runs, Run{Object: &Object{Text: fdx.ColorName(sp.Color)}})
			}
			d.Paragraphs = append(d.Paragraphs, para)
		}
	}
	add(doc.Content.Paragraphs, f.Script, true)
	if doc.TitlePage != nil {
		f.TitlePage = &Doc{}
		add(doc.TitlePage.Content.Paragraphs, f.TitlePage, false)
		f.TitlePage.place()
	}
	return f
}

// The lines of a title page as Final Draft's places its text with empty
// lines: the title on line 21, the contact ending on line 54 of 54.
const titleLine, titleLines = 20, 54

// place lays a title page out as Final Draft's: its centred lines (the
// title, the credit, the authors) a third down, the others (the contact,
// the draft) at the page's foot, empty lines before them.
func (d *Doc) place() {
	var centred, others []Paragraph
	for _, p := range d.Paragraphs {
		if p.Align == 1 {
			centred = append(centred, p)
		} else {
			others = append(others, p)
		}
	}
	trim := func(ps []Paragraph) []Paragraph {
		for len(ps) > 0 && strings.TrimSpace(ps[0].text()) == "" {
			ps = ps[1:]
		}
		for len(ps) > 0 && strings.TrimSpace(ps[len(ps)-1].text()) == "" {
			ps = ps[:len(ps)-1]
		}
		return ps
	}
	centred, others = trim(centred), trim(others)
	blank := func(n int) []Paragraph {
		out := make([]Paragraph, max(n, 0))
		for i := range out {
			out[i] = Paragraph{Element: 1}
		}
		return out
	}
	out := blank(titleLine)
	out = append(out, centred...)
	out = append(out, blank(max(titleLines-len(out)-len(others), 1))...)
	d.Paragraphs = append(out, others...)
}

// latestRevision is the latest revision set a run of the script is in.
func (d *Doc) latestRevision() int {
	n := 0
	for _, p := range d.Paragraphs {
		for _, r := range p.Runs {
			n = max(n, r.Revision)
		}
	}
	return n
}

// textColor is a set's paper colour as the colour Final Draft 7 shows
// its text in: the tint made strong (its weakest channel 0, its strongest
// full), so that pink is no near white; zero for a grey or white one.
func textColor(c [3]uint16) [3]uint16 {
	lo, hi := min(c[0], c[1], c[2]), max(c[0], c[1], c[2])
	if hi-lo < 0x1000 {
		return [3]uint16{}
	}
	var out [3]uint16
	for i, v := range c {
		out[i] = uint16(uint32(v-lo) * 0xFFFF / uint32(hi-lo))
	}
	return out
}

// hexColor is an FDX colour ("#RRRRGGGGBBBB") as three channels; zero
// for none.
func hexColor(s string) [3]uint16 {
	var c [3]uint16
	if len(s) != 13 || s[0] != '#' {
		return c
	}
	for i := range c {
		n, err := strconv.ParseUint(s[1+4*i:5+4*i], 16, 16)
		if err != nil {
			return [3]uint16{}
		}
		c[i] = uint16(n)
	}
	return c
}

func alignOf(a string) int {
	for k, v := range alignments {
		if v == a {
			return k
		}
	}
	return 0
}

// runOf is a run of FDX text, its RevisionID a revision set's number.
func runOf(t fdx.FdxText, revisions map[string]int) Run {
	r := Run{Text: t.Content, Revision: revisions[t.RevisionID]}
	for _, s := range strings.Split(t.Style, "+") {
		switch s {
		case "Bold":
			r.Bold = true
		case "Italic":
			r.Italic = true
		case "Underline":
			r.Underline = true
		case "AllCaps":
			r.AllCaps = true
		}
	}
	return r
}

// The kinds of the numbers of the records written (s short, L long), as
// Final Draft 7 writes them.
const (
	charKinds   = "sssssssLLssssssssLLLLLLLLLLLLLLLLLLLLLLssssssssssssssssssssssssssssssssLLsssL"
	paraKinds   = "sssLLLLLLLLLLLLLLLsLLLLLLLLLLsLsLsssL"
	layoutKinds = "LLsLsLsLLLLLssssLLLLLL"
	caretKinds  = "LLssssL"
	objectKinds = "LLLLLLLLLLLssss"
)

// capsElements are the built-in element types in capitals (Scene Heading,
// Character, Transition, Shot).
var capsElements = map[int]bool{2: true, 4: true, 7: true, 8: true}

// The default paragraph styles of the built-in element types (indents
// and spacing, as fields of a paragraph style); others take General's.
var elementLayout = map[int]map[int]int64{
	1: {3: 108, 4: 72}, 2: {3: 108, 4: 72, 10: 24}, 3: {3: 108, 4: 72, 10: 12}, 4: {3: 252, 4: 90, 10: 12},
	5: {3: 216, 4: 216, 5: -7}, 6: {3: 180, 4: 180}, 7: {0: 2, 3: 396, 4: 99, 10: 12}, 8: {3: 108, 4: 72, 10: 24},
}

// Encode is the file as Final Draft 7 writes one.
func (f *File) Encode() []byte {
	var b fileBuilder
	b.raw(magic)
	tablesAt := b.placeholder()
	b.block(func() {
		b.u32string("Final Draft, Inc.")
		b.u32string("Final Draft")
		b.raw([]byte{0, 0, 0, 0, 0, 1, 0, 0, 0x01, 0xF4, 0, 0, 0x01, 0xF4})
	})
	script := f.Script
	if script == nil {
		script = &Doc{}
	}
	doc, scenes, duals := f.encodeDoc(script, mainRecords, true)
	b.block(func() {
		b.raw(doc)
		b.raw(mainTail)
		b.raw(mainHeaderFooter)
		b.block(func() {
			b.block(func() { b.block(func() { b.sceneList(scenes) }) })
			f.tables(&b, tablesAt, script, duals)
		})
		b.sceneStats(len(scenes))
	})
	title := f.TitlePage
	if title == nil {
		title = &Doc{}
	}
	b.block(func() {
		doc, _, _ := f.encodeDoc(title, titleRecords, false)
		b.raw(doc)
		b.raw(titleTail)
		b.raw(titleHeaderFooter)
	})
	b.raw(endBlocks)
	return b.bytes()
}

// tables writes the tagged tables: eLEM with the file's element types,
// sTCH with its characters, the rest as the blank screenplay has them.
func (f *File) tables(b *fileBuilder, tablesAt int, script *Doc, duals []int) {
	b.fill(tablesAt, b.len())
	next := b.placeholder()
	b.raw([]byte("eLEM"))
	entries := f.elementEntries()
	b.u32(uint32(4 + len(entries)))
	b.u32(uint32(f.elementCount()))
	b.raw(entries)
	b.raw(elementTrailer)
	b.fill(next, b.len())
	next = b.placeholder()
	b.raw([]byte("sTCH"))
	var names []byte
	count := 0
	for _, name := range script.characters() {
		e := u32string(name)
		e = append(e, 0, 0, 0, 0)
		names = append(names, blockOf(e)...)
		count++
	}
	b.u32(uint32(4 + len(names)))
	b.u32(uint32(count))
	b.raw(names)
	b.fill(next, b.len())
	// the rest as the blank screenplay has it, but for its list of dual
	// dialogue (sNTE's last block): a count, then a block each of where
	// one starts in the text
	var dual []byte
	dual = binary.BigEndian.AppendUint32(dual, uint32(len(duals)))
	for _, at := range duals {
		dual = append(dual, blockOf(binary.BigEndian.AppendUint32(nil, uint32(at)))...)
	}
	dual = blockOf(dual)
	// and for the revision sets, the script's (rVIS: its length, then its
	// sets and the 14 bytes after them)
	sets := f.revisionSetsBlock()
	rvis := binary.BigEndian.AppendUint32(nil, uint32(len(sets)+rvisTrailer))
	rvis = append(rvis, sets...)
	trailer := append([]byte(nil), tablesRest[rvisSetsEnd:rvisSetsEnd+rvisTrailer]...)
	// the set Final Draft shows (it shows one at a time): the latest one
	// the script's text is in, 0 for none, as a u16 at the trailer's 9th
	// byte (1 in Final Draft's own file with a line of set 1)
	binary.BigEndian.PutUint16(trailer[8:], uint16(script.latestRevision()))
	rvis = append(rvis, trailer...)
	splices := []struct {
		at, end int
		with    []byte
	}{
		{rvisLengthAt, rvisSetsEnd + rvisTrailer, rvis},
		{dualListAt, dualListEnd, dual},
	}
	base := b.len()
	rest := append([]byte(nil), tablesRest...)
	for _, at := range tablesRestNext {
		n := int(binary.BigEndian.Uint32(rest[at:]))
		if n == 0xFFFFFFFF {
			continue
		}
		n -= tablesRestStart
		moved := n
		for _, sp := range splices {
			if n >= sp.end {
				moved += len(sp.with) - (sp.end - sp.at)
			}
		}
		binary.BigEndian.PutUint32(rest[at:], uint32(base+moved))
	}
	at := 0
	for _, sp := range splices {
		b.raw(rest[at:sp.at])
		b.raw(sp.with)
		at = sp.end
	}
	b.raw(rest[at:])
}

// Where tablesRest has the rVIS table's length (after its next table's
// offset and its tag), the end of its sets' block, and the 14 bytes after
// them.
const rvisLengthAt, rvisSetsEnd, rvisTrailer = 5456, 5698, 14

// defaultRevisionSets are the blank screenplay's revision sets: their
// names and colours (red, blue, green and yellow, 16 bits a channel).
var defaultRevisionSets = []RevisionSet{
	{Number: 1, Name: "First Revision", Mark: "*", Color: [3]uint16{0xFFFF, 0, 0}},
	{Number: 2, Name: "Second Revision", Mark: "*", Color: [3]uint16{0, 0, 0xFFFF}},
	{Number: 3, Name: "Third Revision", Mark: "*", Color: [3]uint16{0, 0xFFFF, 0}},
	{Number: 4, Name: "Fourth Revision", Mark: "*", Color: [3]uint16{0xFFFF, 0xFFFF, 0}},
}

// revisionSetsBlock is the rVIS table's block of sets: the file's own, by
// their numbers, then the blank screenplay's after them up to its four
// (Final Draft 7 may want them). A set is its name (a length and the
// name), its colour (red, green, blue, a u32 each, 16 bits a channel: the
// colour of the set's text, the strong colour of its paper's tint), its
// number, a zero and its mark (a length and the mark).
func (f *File) revisionSetsBlock() []byte {
	sets := append([]RevisionSet(nil), f.Revisions...)
	sort.SliceStable(sets, func(i, j int) bool { return sets[i].Number < sets[j].Number })
	last := 0
	if len(sets) > 0 {
		last = sets[len(sets)-1].Number
	}
	for _, d := range defaultRevisionSets {
		if d.Number > last {
			sets = append(sets, d)
		}
	}
	out := binary.BigEndian.AppendUint32(nil, uint32(len(sets)))
	for _, s := range sets {
		e := u32string(s.Name)
		c := textColor(s.Color)
		if c == ([3]uint16{}) {
			c = defaultRevisionSets[(max(s.Number, 1)-1)%len(defaultRevisionSets)].Color // no colour, or white
		}
		for _, ch := range c {
			e = binary.BigEndian.AppendUint32(e, uint32(ch))
		}
		e = binary.BigEndian.AppendUint32(e, uint32(s.Number))
		e = binary.BigEndian.AppendUint32(e, 0)
		mark := s.Mark
		if mark == "" {
			mark = "*"
		}
		e = append(e, u32string(mark)...)
		out = append(out, blockOf(e)...)
	}
	return blockOf(out)
}

// dualListAt and dualListEnd are where tablesRest has its (empty) list of
// dual dialogue.
const dualListAt, dualListEnd = 6090, 6106

// tablesRestStart is where tablesRest was in the blank screenplay.
const tablesRestStart = 7689

// elementCount is how many element types are written: the built-in
// eight and the file's own.
func (f *File) elementCount() int {
	n := 8
	for k := range f.Elements {
		n = max(n, k)
	}
	return n
}

// elementEntries are the eLEM entries: the built-in ones as the blank
// screenplay has them, the others as its General with their names.
func (f *File) elementEntries() []byte {
	var out []byte
	builtins := splitEntries(elementEntries)
	for id := 1; id <= f.elementCount(); id++ {
		var entry []byte
		if id <= len(builtins) {
			entry = builtins[id-1]
		} else {
			name := f.Elements[id]
			if name == "" {
				name = "General " + strconv.Itoa(id)
			}
			entry = customElement(builtins[0], name, id)
		}
		if st, ok := f.Styles[id]; ok {
			entry = patched(entry, st)
		}
		out = append(out, blockOf(entry)...)
	}
	return out
}

// splitEntries are the payloads of a run of blocks.
func splitEntries(b []byte) [][]byte {
	var out [][]byte
	for p := 0; p+12 <= len(b) && bytes.Equal(b[p:p+8], blockMark); {
		n := int(binary.BigEndian.Uint32(b[p+8 : p+12]))
		out = append(out, b[p+12:p+12+n])
		p += 12 + n
	}
	return out
}

// customElement is General's entry (its name, font, layout block, the
// types after it on Return and Tab) with another name and number.
func customElement(general []byte, name string, id int) []byte {
	nameLen := int(binary.BigEndian.Uint32(general[:4]))
	rest := general[4+nameLen:]
	font := rest[:12+int(binary.BigEndian.Uint32(rest[8:12]))]
	rest = rest[len(font):]
	layout := append([]byte(nil), rest[:12+int(binary.BigEndian.Uint32(rest[8:12]))]...)
	binary.BigEndian.PutUint32(layout[24:], uint32(id))
	binary.BigEndian.PutUint32(layout[28:], uint32(id))
	out := u32string(name)
	out = append(out, font...)
	out = append(out, layout...)
	out = append(out, u32string(fdx.FDXGeneral)...)
	out = append(out, u32string(name)...)
	out = append(out, u32string("")...)
	return append(out, u32string(fdx.FDXGeneral)...)
}

// sceneNumbered is a scene heading's number and where it is in the text.
type sceneNumbered struct {
	start, end int
	number     string
}

// characters are the names of the script's characters, for SmartType.
func (d *Doc) characters() []string {
	seen := map[string]bool{}
	var out []string
	for _, p := range d.Paragraphs {
		if p.Element != 4 {
			continue
		}
		name := strings.TrimSpace(p.text())
		if i := strings.Index(name, "("); i > 0 {
			name = strings.TrimSpace(name[:i])
		}
		if name != "" && !seen[strings.ToUpper(name)] {
			seen[strings.ToUpper(name)] = true
			out = append(out, name)
		}
	}
	return out
}

// text is the paragraph's text, without its objects.
func (p Paragraph) text() string {
	var s strings.Builder
	for _, r := range p.Runs {
		if r.Object == nil {
			s.WriteString(r.Text)
		}
	}
	return s.String()
}

// charStyle is a character style's key: its element type, style and
// object (0: none).
type charStyle struct {
	element                          int64
	bold, italic, underline, allCaps bool
	revision                         int
	object                           int64
}

// paraStyle is a paragraph style's key.
type paraStyle struct {
	element int64
	align   int
}

// docEncoder lays a document's text and styles out.
type docEncoder struct {
	text      []byte
	charRuns  [][2]int64
	paraRuns  [][2]int64
	chars     []charStyle
	charIndex map[charStyle]int
	charRefs  map[int]int
	paras     []paraStyle
	paraIndex map[paraStyle]int
	paraRefs  map[int]int
	objects   [][]byte
	scenes    []sceneNumbered
	starts    []int // where each paragraph starts in the text
	main      bool
	f         *File
}

// The paragraph and character styles every document has before its own:
// the default, and for the script the element types' own.
func (e *docEncoder) baseStyles() {
	e.charIndex, e.paraIndex = map[charStyle]int{}, map[paraStyle]int{}
	e.charRefs, e.paraRefs = map[int]int{}, map[int]int{}
	e.chars = []charStyle{{}, {}} // the default and the base style
	e.paras = []paraStyle{{}}
	if !e.main {
		e.charIndex[charStyle{}] = 1 // the title page's text is in its base style
		return
	}
	for id := 1; id <= e.f.elementCount(); id++ {
		e.chars = append(e.chars, charStyle{element: int64(id)})
		e.paras = append(e.paras, paraStyle{element: int64(id)})
	}
}

func (e *docEncoder) charStyleOf(c charStyle) int {
	if i, ok := e.charIndex[c]; ok {
		return i
	}
	e.chars = append(e.chars, c)
	e.charIndex[c] = len(e.chars) - 1
	return len(e.chars) - 1
}

func (e *docEncoder) paraStyleOf(p paraStyle) int {
	if i, ok := e.paraIndex[p]; ok {
		return i
	}
	e.paras = append(e.paras, p)
	e.paraIndex[p] = len(e.paras) - 1
	return len(e.paras) - 1
}

// win is text in Windows-1252, a character it has not as "?", a line
// break as LF.
func win(s string) []byte {
	enc := charmap.Windows1252.NewEncoder()
	var out []byte
	for _, r := range s {
		if r == '\r' {
			continue
		}
		b, err := enc.Bytes([]byte(string(r)))
		if err != nil || len(b) != 1 {
			b = []byte{'?'}
		}
		out = append(out, b...)
	}
	return out
}

// lay lays the document's paragraphs out: text, runs and styles.
func (e *docEncoder) lay(d *Doc) {
	for i, p := range d.Paragraphs {
		element := int64(0)
		if e.main {
			element = -int64(p.Element)
		}
		e.starts = append(e.starts, len(e.text))
		ps := e.paraStyleOf(paraStyle{element: element, align: p.Align})
		// a paragraph in the style of the one before is in its run, as
		// Final Draft writes them
		if n := len(e.paraRuns); n == 0 || e.paraRuns[n-1][1] != int64(ps) {
			e.paraRuns = append(e.paraRuns, [2]int64{int64(len(e.text)), int64(ps)})
			e.paraRefs[ps]++
		}
		st := e.f.Styles[p.Element] // its element's look, which its runs have too
		if !e.main {
			st = ElementStyle{}
		}
		caps := e.main && (capsElements[p.Element] || st.Caps)
		addRun := func(c charStyle, text []byte) {
			cs := e.charStyleOf(c)
			n := len(e.charRuns)
			switch {
			case n > 0 && e.charRuns[n-1][1] == int64(cs):
			case n > 0 && e.charRuns[n-1][0] == int64(len(e.text)): // an empty run: this one in its place
				e.charRefs[int(e.charRuns[n-1][1])]--
				e.charRuns[n-1][1] = int64(cs)
				e.charRefs[cs]++
			default:
				e.charRuns = append(e.charRuns, [2]int64{int64(len(e.text)), int64(cs)})
				e.charRefs[cs]++
			}
			e.text = append(e.text, text...)
		}
		plain := charStyle{element: element, allCaps: caps}
		start := len(e.text)
		anchor := func(note string) {
			id := int64(0x2331800) + int64(len(e.objects))*16
			addRun(charStyle{element: element, allCaps: caps, object: id}, []byte("[]"))
			e.objects = append(e.objects, sceneObject(id, win(note)))
		}
		// a numbered heading's notes after its text go in its number's
		// object, at its end, as Final Draft keeps a scene's
		var sceneNotes []string
		last := len(p.Runs)
		if p.Number != "" {
			for last > 0 && p.Runs[last-1].Object != nil {
				last--
				if t := strings.TrimSpace(p.Runs[last].Object.Text); t != "" {
					sceneNotes = append([]string{t}, sceneNotes...)
				}
			}
		}
		for _, r := range p.Runs[:last] {
			switch {
			case r.Object != nil && strings.TrimSpace(r.Object.Text) != "":
				anchor(strings.TrimSpace(r.Object.Text))
			case r.Object == nil && r.Text != "":
				addRun(charStyle{element: element, bold: r.Bold || st.Bold, italic: r.Italic || st.Italic,
					underline: r.Underline || st.Underline, allCaps: r.AllCaps || caps, revision: r.Revision}, win(r.Text))
			}
		}
		if len(e.text) == start {
			addRun(plain, nil)
		}
		if p.Number != "" {
			anchor(strings.Join(sceneNotes, "\n"))
			e.scenes = append(e.scenes, sceneNumbered{start, len(e.text) + 1, p.Number})
		}
		if n := len(e.charRuns); n > 0 && e.chars[e.charRuns[n-1][1]].object != 0 {
			addRun(plain, nil) // the paragraph's end is no part of an anchor
		}
		if i < len(d.Paragraphs)-1 {
			e.text = append(e.text, '\r')
		}
	}
	end := int64(len(e.text) + 2)
	last := int64(0)
	if n := len(e.charRuns); n > 0 {
		last = e.charRuns[n-1][1]
	}
	e.charRuns = append(e.charRuns, [2]int64{end, last})
	e.paraRuns = append(e.paraRuns, [2]int64{end, 0})
	e.paraRefs[0]++
}

// sceneObject is the object Final Draft 7 anchors at a scene heading's
// end: its number's, with the scene's note (a plain note, as Final
// Draft's tutorial has) in it.
func sceneObject(id int64, note []byte) []byte {
	n := 20 + len(note) + 44
	if len(note) == 0 {
		n = 64
	}
	data := make([]byte, n)
	binary.BigEndian.PutUint32(data[0:], uint32(n-4))
	binary.BigEndian.PutUint32(data[4:], 7)
	binary.BigEndian.PutUint32(data[16:], uint32(len(note)))
	copy(data[20:], note)
	// the token before the strings is the third string's length
	head := numbers(objectKinds, []int64{id, 5, 0xC, 0, 0, 0, 0, int64(n), 0, id + 4, 0, 0, 0, 0, 0})
	body := append(head, counted0(make([]byte, 0x2C))...)
	body = append(body, counted0(make([]byte, 0xE))...)
	body = append(body, counted0(data)...)
	return recordBytes("0014", 0, body)
}

// charStyleRow is a character style's 77 numbers.
func (e *docEncoder) charStyleRow(i int, c charStyle) []int64 {
	row := make([]int64, charStride)
	row[3], row[4], row[18] = 9, 3, 0xC0000
	row[13], row[14], row[15] = 0xFFFF, 0xFFFF, 0xFFFF // white, it seems: 0 is red
	// the first number is the font's, in the document's font list
	// (record 0008): Courier Final Draft in the script's, Courier in the
	// title page's
	if i > 0 {
		row[0] = 1
		if e.main {
			row[0] = 3
		}
	}
	switch i {
	case 0:
		row[0], row[3], row[4] = 0, 12, 8
	case 1:
		row[0] = 1
	}
	row[charElement] = c.element
	if st, ok := e.f.Styles[int(c.element)]; ok && e.main && c.element > 0 && c.object == 0 { // an element's own style
		c.bold, c.italic, c.underline, c.allCaps = st.Bold, st.Italic, st.Underline, st.Caps
	}
	if c.object != 0 {
		row[1], row[3], row[4], row[7], row[34] = 1, 0, 0, 0x102004, 0x404DC7
		row[37], row[charObject] = int64(27+2*i), c.object
	}
	row[charBold], row[charItalic], row[charUnderline] = neg(c.bold), neg(c.italic), neg(c.underline)
	row[charCaps] = neg(c.allCaps)
	row[charRevision] = int64(c.revision)
	row[30] = int64(max(e.charRefs[i], 1))
	if i == 1 {
		row[30]++
	}
	return row
}

// paraStyleRow is a paragraph style's 37 numbers.
func (e *docEncoder) paraStyleRow(i int, p paraStyle) []int64 {
	row := make([]int64, paraStride)
	row[20], row[30] = int64(max(e.paraRefs[i], 1)), 24
	if i == 0 {
		return row
	}
	id := int(p.element)
	if id < 0 {
		id = -id
	}
	layout, ok := elementLayout[id]
	if !ok {
		layout = elementLayout[1]
	}
	if !e.main {
		layout = map[int]int64{3: 72, 4: 72}
	}
	for k, v := range layout {
		row[k] = v
	}
	row[paraElement] = p.element
	if p.align != 0 || !e.main {
		row[paraAlign] = int64(p.align)
	}
	if st, ok := e.f.Styles[id]; ok && e.main {
		for k, v := range st.paraFields() {
			row[k] = v
		}
		if p.element > 0 || p.align == 0 { // the element's alignment, left too
			row[paraAlign] = int64(st.Align)
		}
	}
	return row
}

func neg(b bool) int64 {
	if b {
		return -1
	}
	return 0
}

// encodeDoc is a text document's records.
func (f *File) encodeDoc(d *Doc, constants map[string][]byte, main bool) ([]byte, []sceneNumbered, []int) {
	e := &docEncoder{main: main, f: f}
	e.baseStyles()
	e.lay(d)
	out := []byte(string(docStart) + "\x0177AA\x03")
	out = append(out, recordBytes("0000", 0, bytes.TrimSuffix(constants["0000"], []byte{3}))...)
	chunks := chunk(e.text)
	var layout []byte
	for i, c := range chunks {
		layout = append(layout, numbers(layoutKinds, []int64{int64(c[0]), int64(c[1]), 0x4081, 0, 0, 0, 0, 0,
			0x4F, 0x2EF, 0x5B, 0x2EF, 0, 0, 3, 0x8E00, int64(i), 0x4F, 0x2EF, 0x5B, 0x2EF, 0})...)
	}
	out = append(out, recordBytes("0001", len(chunks), layout)...)
	for _, c := range chunks {
		out = append(out, recordBytes("0002", c[0], counted0(e.text[c[0]:c[1]]))...)
	}
	out = append(out, recordBytes("0004", len(e.charRuns), spansOf(e.charRuns))...)
	out = append(out, recordBytes("0005", len(e.paraRuns), spansOf(e.paraRuns))...)
	chars := numbers("s", []int64{10})
	for i, c := range e.chars {
		chars = append(chars, numbers(charKinds, e.charStyleRow(i, c))...)
	}
	out = append(out, recordBytes("0006", len(e.chars), chars)...)
	var paras []byte
	for i, p := range e.paras {
		paras = append(paras, numbers(paraKinds, e.paraStyleRow(i, p))...)
	}
	out = append(out, recordBytes("0007", len(e.paras), paras)...)
	counts := map[string]int{"0008": 4, "0009": 2, "000A": 2, "000B": 2, "000C": 1}
	if !main {
		counts["0008"] = 2 // the title page's two fonts
	}
	for _, r := range []string{"0008", "0009", "000A", "000B", "000C", "000F", "0013"} {
		out = append(out, recordBytes(r, counts[r], bytes.TrimSuffix(constants[r], []byte{3}))...)
	}
	end := int64(len(e.text) + 2) // the selection: from and to the text's end
	caret := numbers(caretKinds, []int64{end, end, 0, 0, 0, 0, 0})
	out = append(out, recordBytes("0128", 1, caret)...)
	out = append(out, recordBytes("0129", 1, caret)...)
	for _, o := range e.objects {
		out = append(out, o...)
	}
	// the dual dialogue list counts each one before as Final Draft does
	// (Doc.dual)
	var duals []int
	sorted := append([]int(nil), d.Duals...)
	sort.Ints(sorted)
	starts := append(append([]int(nil), e.starts...), len(e.text)+1)
	shift := 0
	for _, i := range sorted {
		if i < 0 || i >= len(e.starts) {
			continue
		}
		duals = append(duals, starts[i]-shift)
		shift += starts[speechEnd(d.Paragraphs, speechEnd(d.Paragraphs, i))] - starts[i] - dualUnits
	}
	return append(out, "FFFE0000000600020001\x0177AA\x03"...), e.scenes, duals
}

// chunk splits the text into the pieces of its text records: at a
// paragraph's end after 1,600 bytes or so, as Final Draft does.
func chunk(text []byte) [][2]int {
	var out [][2]int
	start := 0
	for i := 0; i < len(text); i++ {
		if text[i] == '\r' && i+1-start >= 1600 {
			out = append(out, [2]int{start, i + 1})
			start = i + 1
		}
	}
	return append(out, [2]int{start, len(text)})
}

func spansOf(ss [][2]int64) []byte {
	var out []byte
	for _, s := range ss {
		out = append(out, numbers("Ls", s[:])...)
	}
	return out
}

// numbers are values as a record's body has them, each of its kind (s or
// L, the last kind repeating), a value the same as the one before as
// Final Draft packs it: 80 + kind once, C0 + kind and a count for more.
func numbers(kinds string, vs []int64) []byte {
	var out []byte
	kindOf := func(i int) byte {
		if kinds[min(i, len(kinds)-1)] == 's' {
			return 1
		}
		return 2
	}
	for i := 0; i < len(vs); {
		k := kindOf(i)
		if i == 0 || vs[i] != vs[i-1] {
			out = append(out, k)
			if vs[i] < 0 {
				out = append(out, '-')
			}
			out = append(out, strings.ToUpper(strconv.FormatInt(max(vs[i], -vs[i]), 16))...)
			i++
			continue
		}
		j := i
		for j < len(vs) && vs[j] == vs[i-1] && kindOf(j) == k && j-i < 255 {
			j++
		}
		if j-i == 1 {
			out = append(out, 0x80|k)
		} else {
			out = append(out, 0xC0|k, byte(j-i))
		}
		i = j
	}
	return out
}

// counted0 is a counted string of a record's body.
func counted0(s []byte) []byte {
	return append([]byte(fmt.Sprintf("\x00%X,", len(s))), s...)
}

// recordBytes is a record: its type, its number, its body (03 at its end).
func recordBytes(typ string, x int, body []byte) []byte {
	b := append(append([]byte(nil), body...), 0x03)
	return append([]byte(fmt.Sprintf("%s%08X%08X", typ, len(b), x)), b...)
}

func u32string(s string) []byte {
	b := win(s)
	return append(binary.BigEndian.AppendUint32(nil, uint32(len(b))), b...)
}

func blockOf(b []byte) []byte {
	out := append([]byte(nil), blockMark...)
	out = binary.BigEndian.AppendUint32(out, uint32(len(b)))
	return append(out, b...)
}

// fileBuilder writes a file with blocks whose lengths and offsets are
// filled in after.
type fileBuilder struct{ buf []byte }

func (b *fileBuilder) raw(p []byte)       { b.buf = append(b.buf, p...) }
func (b *fileBuilder) u32(n uint32)       { b.buf = binary.BigEndian.AppendUint32(b.buf, n) }
func (b *fileBuilder) len() int           { return len(b.buf) }
func (b *fileBuilder) bytes() []byte      { return b.buf }
func (b *fileBuilder) u32string(s string) { b.raw(u32string(s)) }

// placeholder writes four bytes to fill in later, and is where they are.
func (b *fileBuilder) placeholder() int {
	b.u32(0)
	return len(b.buf) - 4
}

func (b *fileBuilder) fill(at, n int) { binary.BigEndian.PutUint32(b.buf[at:], uint32(n)) }

// block writes a block of what body writes.
func (b *fileBuilder) block(body func()) {
	b.raw(blockMark)
	at := b.placeholder()
	body()
	b.fill(at, len(b.buf)-at-4)
}

// sceneList writes the scene numbers: their count, and for each the
// heading's start and end (after its CR) and its number, then 16 zeros.
func (b *fileBuilder) sceneList(scenes []sceneNumbered) {
	b.u32(uint32(len(scenes)))
	for _, s := range scenes {
		b.block(func() {
			b.u32(uint32(s.start))
			b.u32(uint32(s.end))
			b.u32string(s.number)
			b.raw(make([]byte, 16))
		})
	}
}

// sceneStats writes the scenes' lengths (in eighths of a page, after a
// "0" for what is before the first) and pages, which Final Draft works
// out again: a scene an eighth, on page 1.
func (b *fileBuilder) sceneStats(scenes int) {
	b.block(func() {
		b.u32(uint32(scenes + 1))
		b.u32string("0")
		for i := 0; i < scenes; i++ {
			b.u32string("1/8")
		}
	})
	b.u32string("PAGE")
	b.block(func() {
		b.u32(uint32(scenes))
		for i := 0; i < scenes; i++ {
			b.u32string("1")
		}
	})
}

// unhex is hex as bytes, for skeleton.go.
func unhex(s string) []byte {
	b, err := hex.DecodeString(s)
	if err != nil {
		panic(err)
	}
	return b
}

// styled gives the file the element styles of FDX's element settings:
// of its element types, and of the types the settings have that the
// script does not use (an act's heading), which it then has too.
func (f *File) styled(es []fdx.FdxElementSettings) {
	f.Styles = map[int]ElementStyle{}
	numbers := map[string]int{}
	for k, v := range f.Elements {
		numbers[v] = k
	}
	for _, e := range es {
		n, ok := numbers[e.Type]
		if !ok {
			if e.ParagraphSpec.Alignment != "Center" {
				continue // only an act's heading is added
			}
			n = len(f.Elements) + 1
			f.Elements[n], numbers[e.Type] = e.Type, n
		}
		f.Styles[n] = styleOf(e)
	}
}

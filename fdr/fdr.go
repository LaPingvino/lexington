// Package fdr reads and writes Final Draft 5–7's own files: scripts
// (.fdr) and templates (.fdt), the binary format Final Draft saved before
// FDX (Final Draft 8, 2009), which Final Draft 10 and later can no longer
// save.
//
// The format was never published. What this package knows of it is from
// files Final Draft 7 itself shipped (its tutorial script, its sample
// scripts and its templates) and files Joop saved in it, as
// docs/fdr-format.md describes; no other program's code is in it. In
// short: after a magic of four FD bytes, the file is a list of blocks,
// each eight FF bytes and a length. The second block is the script, the
// third its title page, both as a text document of Final Draft's own:
// records in ASCII hex ("0002" + length + offset + body), whose bodies
// are numbers in hex (a number the same as the one before packed into a
// byte) and counted strings. The text records hold the script's text,
// paragraphs ending in CR; other records give each paragraph's style (and
// so its element: Scene Heading, Action, ...) and each run's (bold,
// italics, underlining, capitals, revision, or an object such as a scene
// number's or a note) by offsets into that text. The element types' names
// are in an "eLEM" table after the script, the scene numbers in a list
// before it, the revision sets in an "rVIS" table, dual dialogue in a list
// after the sNTE table.
//
// The reader makes Final Draft's FDX of what it reads (a paragraph its
// element and scene number, its runs their style and revision, a script
// note where its anchor is, the title page's paragraphs centred or not)
// and reads that as package fdx reads every FDX, so that an element means
// the same from both formats. The text is in the codepage of the computer
// that saved the file, Mac Roman or Windows-1252, which a number of the
// script's settings tells; for a file whose number is neither, what the
// bytes above 7F would be in each (a letter in a word, a curly quote, a
// dash) does.
//
// Dual dialogue is a list of where each starts (its first speech's
// Character), at the end of the sNTE table; the speeches are ordinary
// ones. Not read: the header and footer (Final Draft's own page numbers)
// and locked pages.
package fdr

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"sort"
	"strconv"

	"github.com/LaPingvino/lexington/fdx"
	"github.com/LaPingvino/lexington/lex"
	"github.com/LaPingvino/lexington/rules"
)

// magic is how a .fdr or .fdt file starts.
var magic = []byte{0xFD, 0xFD, 0xFD, 0xFD}

// blockMark is what each block of the file starts with, before its length.
var blockMark = bytes.Repeat([]byte{0xFF}, 8)

// docStart is how a text document (the script, the title page, a header,
// a note's text) starts: its first record, of type FFFF.
var docStart = []byte("FFFF0000000600020001")

// IsFDR tells whether a file's first bytes are Final Draft 5–7's.
func IsFDR(head []byte) bool {
	return bytes.HasPrefix(head, magic)
}

// Parse reads a Final Draft 5–7 script or template.
func Parse(r io.Reader) (lex.Screenplay, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}
	f, err := Decode(data)
	if err != nil {
		return nil, err
	}
	return fdx.ParseWithError(bytes.NewReader(f.FDX()))
}

// ParseFormat reads a Final Draft 5–7 file's look, its element
// definitions, as a format of one's own (fdx.FormatOf,
// rules.ImportedFormat: "From CSI.fdr", with the nearest preset), which
// Parse leaves out of the script's text.
func ParseFormat(r io.Reader, source string) (rules.Preset, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return rules.Preset{}, err
	}
	f, err := Decode(data)
	if err != nil {
		return rules.Preset{}, err
	}
	return fdx.ParseFormat(bytes.NewReader(f.FDX()), source)
}

// ParseLockedPages reads a Final Draft 5–7 file's locked pages (nil for
// none), as fdx.ParseLockedPages reads an FDX's.
func ParseLockedPages(r io.Reader) (*lex.PageLock, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}
	f, err := Decode(data)
	if err != nil {
		return nil, err
	}
	return fdx.ParseLockedPages(bytes.NewReader(f.FDX()))
}

// File is what is read of a Final Draft 5–7 file.
type File struct {
	// Script is the script's text, TitlePage its title page's (nil: none).
	Script, TitlePage *Doc
	// Elements are the element types' names by their number (the
	// paragraph styles' Element).
	Elements map[int]string
	// Styles are the element types' definitions by their number: their
	// font, indents, spacing, alignment, bold, italics, underlining and
	// capitals (the eLEM table's; docs/fdr-format.md).
	Styles map[int]ElementStyle
	// Revisions are the revision sets (a run's Revision is one's Number).
	Revisions []RevisionSet
	// Locked are the locked pages: where each starts in the script's
	// text, in order (none: the pages are not locked).
	Locked []int
	// Encoding is the codepage the text was read in: "Mac Roman" or
	// "Windows-1252". EncodingGuessed: the script's settings did not say
	// which, its text's bytes above 7F did (guessCodepage).
	Encoding        string
	EncodingGuessed bool
}

// RevisionSet is a revision set: its number, name, mark and colour (16
// bits a channel: red, green, blue).
type RevisionSet struct {
	Number     int
	Name, Mark string
	Color      [3]uint16
}

// Doc is a text document: its paragraphs.
type Doc struct {
	Paragraphs []Paragraph
	// Duals are the paragraphs dual dialogue starts at: the first
	// speech's Character, the speech after its own the second.
	Duals []int
}

// Paragraph is a paragraph of a document.
type Paragraph struct {
	// Element is the number of its element type (File.Elements); the
	// paragraph style gives it, its sign telling an element's own style
	// (positive) from one a paragraph uses (negative), so it is kept
	// without its sign.
	Element int
	// Align is its alignment: 0 left, 1 centred, 2 right, 3 justified.
	Align int
	// Number is a scene heading's number ("" for none).
	Number string
	Runs   []Run
}

// Run is a run of a paragraph's text in one style, or an object.
type Run struct {
	Text                             string
	Bold, Italic, Underline, AllCaps bool
	// Revision is the revision set the run was changed in (0: none).
	Revision int
	// Object is what the run anchors (its text is the anchor's, "[]",
	// and not the script's): a script note, or dual dialogue.
	Object *Object
}

// Object is a script note (one document, or a plain Text) or dual
// dialogue (two documents, one a column).
type Object struct {
	Docs []*Doc
	Text string
}

// Decode reads a Final Draft 5–7 file.
func Decode(data []byte) (*File, error) {
	if !IsFDR(data) {
		return nil, errors.New("not a Final Draft 5–7 file: no FD FD FD FD at its start")
	}
	// The script is the second block, its title page the third, each a
	// document; in a file not laid out so, the first document is read.
	var script, title []byte
	scriptAt := 0
	for i, b := range splitBlocks(data) {
		block := data[b[0]:b[1]]
		switch {
		case !bytes.HasPrefix(block, docStart):
		case script == nil:
			script, scriptAt = block, b[0]
		case i == 2:
			title = block
		}
	}
	if script == nil {
		at := bytes.Index(data, docStart)
		if at < 0 {
			return nil, errors.New("not a Final Draft 5–7 script: no text document in it")
		}
		script = data[at:]
	}
	raw := []*rawDoc{readDoc(script, 0)}
	if title != nil {
		raw = append(raw, readDoc(title, 0))
	}
	var all [][]byte
	for _, d := range raw {
		all = append(all, d.allText()...)
	}
	cp, guessed := codepageOf(raw[0], all)
	f := &File{Elements: elements(data, cp), Styles: elementStyles(data, cp), Encoding: cp.String(), EncodingGuessed: guessed}
	f.Script = raw[0].doc(cp)
	if len(raw) > 1 {
		f.TitlePage = raw[1].doc(cp)
	}
	f.Revisions = revisionSets(data, cp)
	f.Locked = lockedPages(data, len(raw[0].text()))
	if script != nil && scriptAt > 0 {
		f.Script.number(sceneList(data, scriptAt+raw[0].end, scriptAt+len(script)), raw[0].text())
	}
	f.Script.dual(dualList(data), raw[0].text())
	return f, nil
}

// sceneList is the script's scene numbers, by where their headings start
// in its text: the first block of the block (after the script's
// document, from at to end) in which the tagged tables start. That block
// holds a count, then a block each: the heading's start and end in the
// text, its number (a length and the number), 16 bytes.
func sceneList(data []byte, at, end int) map[int]string {
	if len(data) < 8 {
		return nil
	}
	tables := int(binary.BigEndian.Uint32(data[4:8]))
	for _, b := range splitBlocksAt(data, at, end) {
		if tables < b[0] || tables >= b[1] {
			continue
		}
		outer := splitBlocksAt(data, b[0], b[1])
		if len(outer) == 0 {
			return nil
		}
		inner := splitBlocksAt(data, outer[0][0], outer[0][1])
		if len(inner) == 0 || inner[0][1]-inner[0][0] < 4 {
			return nil
		}
		list := data[inner[0][0]:inner[0][1]]
		out := map[int]string{}
		for _, e := range splitBlocksAt(list, 4, len(list)) {
			entry := list[e[0]:e[1]]
			if len(entry) < 12 {
				continue
			}
			n := int(binary.BigEndian.Uint32(entry[8:12]))
			if n <= len(entry)-12 {
				out[int(binary.BigEndian.Uint32(entry[0:4]))] = string(entry[12 : 12+n])
			}
		}
		return out
	}
	return nil
}

// splitBlocksAt are the blocks from at to end, one after the other.
func splitBlocksAt(data []byte, at, end int) [][2]int {
	var out [][2]int
	end = min(end, len(data))
	for p := at; p+12 <= end && bytes.Equal(data[p:p+8], blockMark); {
		n := int(binary.BigEndian.Uint32(data[p+8 : p+12]))
		start := p + 12
		if n > end-start {
			n = end - start
		}
		out = append(out, [2]int{start, start + n})
		p = start + n
	}
	return out
}

// number gives the paragraphs that start where a scene number's heading
// does that number.
func (d *Doc) number(numbers map[int]string, text []byte) {
	if len(numbers) == 0 {
		return
	}
	at := 0
	for i := range d.Paragraphs {
		if n, ok := numbers[at]; ok {
			d.Paragraphs[i].Number = n
		}
		next := bytes.IndexByte(text[min(at, len(text)):], '\r')
		if next < 0 {
			return
		}
		at += next + 1
	}
}

// dualList is where the script's dual dialogue starts (its first
// speech's Character), from the last block of the sNTE table: a count,
// then a block each of an offset into the text.
func dualList(data []byte) []int {
	i := tagged(data, "sNTE")
	if i < 4 || i+8 > len(data) {
		return nil
	}
	next := int(binary.BigEndian.Uint32(data[i-4 : i]))
	n := int(binary.BigEndian.Uint32(data[i+4 : i+8]))
	if next <= i || next > len(data) || n > next-i-8 {
		return nil
	}
	blocks := splitBlocksAt(data, i+8+n, next)
	if len(blocks) < 3 {
		return nil
	}
	last := blocks[len(blocks)-1]
	var out []int
	for _, e := range splitBlocksAt(data, last[0]+4, last[1]) {
		if e[1]-e[0] >= 4 {
			out = append(out, int(binary.BigEndian.Uint32(data[e[0]:e[0]+4])))
		}
	}
	return out
}

// dual gives the paragraphs dual dialogue starts at as its start. The
// list counts as Final Draft 7 does while it shows a dual dialogue: each
// one before as three characters (an anchor and its paragraph's end, it
// seems, "[]" and CR), not as the two speeches it saves in the text.
func (d *Doc) dual(offsets []int, text []byte) {
	if len(offsets) == 0 {
		return
	}
	starts := paragraphStarts(text, len(d.Paragraphs))
	index := map[int]int{}
	for i, at := range starts {
		index[at] = i
	}
	sort.Ints(offsets)
	shift := 0
	for _, o := range offsets {
		i, ok := index[o+shift]
		if !ok || i >= len(d.Paragraphs) {
			continue
		}
		d.Duals = append(d.Duals, i)
		shift += starts[speechEnd(d.Paragraphs, speechEnd(d.Paragraphs, i))] - starts[i] - dualUnits
	}
}

// dualUnits is what a dual dialogue counts as in the list's offsets.
const dualUnits = 3

// paragraphStarts are where the text's n paragraphs start, and where one
// after the last would (n+1 of them).
func paragraphStarts(text []byte, n int) []int {
	out := make([]int, 0, n+1)
	at := 0
	for len(out) < n {
		out = append(out, at)
		next := bytes.IndexByte(text[min(at, len(text)):], '\r')
		if next < 0 {
			at = len(text) + 1
		} else {
			at += next + 1
		}
	}
	return append(out, at)
}

// lockedPages reads where the locked pages start: after the rVIS table
// (its sets and 14 bytes, as its length counts), a block of a block of a count and a block each of
// 16 bytes, the page's start in the text and its index (then zeros); the
// last, FFFFFDD5 and an empty block, ends the list.
func lockedPages(data []byte, textLen int) []int {
	i := tagged(data, "rVIS")
	if i < 0 || i+8 > len(data) {
		return nil
	}
	n := int(binary.BigEndian.Uint32(data[i+4 : i+8]))
	at := i + 8 + n
	if n < 0 || at > len(data) {
		return nil
	}
	outer := splitBlocksAt(data, at, len(data))
	if len(outer) == 0 {
		return nil
	}
	inner := splitBlocksAt(data, outer[0][0], outer[0][1])
	if len(inner) == 0 {
		return nil
	}
	var out []int
	for _, e := range splitBlocksAt(data, inner[0][0]+4, inner[0][1]) {
		if e[1]-e[0] < 4 {
			continue
		}
		pos := int(int32(binary.BigEndian.Uint32(data[e[0] : e[0]+4])))
		if pos >= 0 && pos <= textLen && (len(out) == 0 || pos > out[len(out)-1]) {
			out = append(out, pos)
		}
	}
	return out
}

// revisionSets reads the rVIS table: after its tag, a length, then a
// block of a count and a block each: the set's name (a length and the
// name), its colour (red, green, blue: a u32 each, 16 bits used), its
// number, a zero, its mark (a length and the mark).
func revisionSets(data []byte, cp codepage) []RevisionSet {
	i := tagged(data, "rVIS")
	if i < 0 || i+8 > len(data) {
		return nil
	}
	blocks := splitBlocksAt(data, i+8, len(data))
	if len(blocks) == 0 || blocks[0][1]-blocks[0][0] < 4 {
		return nil
	}
	var out []RevisionSet
	for _, e := range splitBlocksAt(data, blocks[0][0]+4, blocks[0][1]) {
		entry := data[e[0]:e[1]]
		if len(entry) < 4 {
			continue
		}
		n := int(binary.BigEndian.Uint32(entry[:4]))
		if n > len(entry)-4-16 {
			continue
		}
		rest := entry[4+n:]
		set := RevisionSet{
			Number: int(binary.BigEndian.Uint32(rest[12:16])),
			Name:   cp.decode(entry[4 : 4+n]),
			Mark:   cp.decode(rest[len(rest)-1:]),
		}
		for c := range set.Color {
			set.Color[c] = uint16(binary.BigEndian.Uint32(rest[4*c : 4*c+4]))
		}
		if len(rest) >= 24 { // the mark: a length and the mark
			if m := int(binary.BigEndian.Uint32(rest[20:24])); m <= len(rest)-24 {
				set.Mark = cp.decode(rest[24 : 24+m])
			}
		}
		out = append(out, set)
	}
	return out
}

// splitBlocks are the start and end of each block of the file, after the
// magic and its four bytes: eight FF bytes, a length, that many bytes.
func splitBlocks(data []byte) [][2]int {
	var out [][2]int
	p := 8
	for p+12 <= len(data) && bytes.Equal(data[p:p+8], blockMark) {
		n := int(binary.BigEndian.Uint32(data[p+8 : p+12]))
		start := p + 12
		if n > len(data)-start {
			n = len(data) - start
		}
		out = append(out, [2]int{start, start + n})
		p = start + n
	}
	return out
}

// record is a record of a text document: its type (four hex digits),
// the number after its length (an offset, a count), its body.
type record struct {
	typ  string
	x    int
	body []byte
}

// rawDoc is a text document's records.
type rawDoc struct {
	data    []byte
	records []record
	end     int
	depth   int // how deep in objects it is: 0 the script's, the title page's
}

// maxDepth is how deep documents in objects are read (a note's text is
// one deep; Final Draft has no deeper ones).
const maxDepth = 3

// readDoc reads the records of the document at p in data, to its FFFE
// record (or data's end: an object's documents are read in its body).
func readDoc(data []byte, p int) *rawDoc {
	d := &rawDoc{data: data}
	for p+20 <= len(data) {
		typ := string(data[p : p+4])
		n, ok1 := hexNumber(data[p+4 : p+12])
		x, ok2 := hexNumber(data[p+12 : p+20])
		if !isHex(data[p:p+4]) || !ok1 || !ok2 || n < 0 {
			break
		}
		start := p + 20
		end := start + int(n)
		if int(n) > len(data)-start {
			end = len(data)
		}
		d.records = append(d.records, record{typ: typ, x: int(x), body: data[start:end:end]})
		p = end
		if typ == "FFFE" {
			break
		}
	}
	d.end = p
	return d
}

func isHex(b []byte) bool {
	for _, c := range b {
		if (c < '0' || c > '9') && (c < 'A' || c > 'F') {
			return false
		}
	}
	return true
}

func hexNumber(b []byte) (int64, bool) {
	if !isHex(b) {
		return 0, false
	}
	n, err := strconv.ParseInt(string(b), 16, 64)
	return n, err == nil
}

// first is the body of the document's first record of a type.
func (d *rawDoc) first(typ string) []byte {
	for _, r := range d.records {
		if r.typ == typ {
			return r.body
		}
	}
	return nil
}

// text is the document's text, its text records' strings each at its
// offset.
func (d *rawDoc) text() []byte {
	var out []byte
	for _, r := range d.records {
		if r.typ != "0002" {
			continue
		}
		vs := values(r.body)
		if len(vs) == 0 || vs[0].str == nil || r.x < 0 || r.x > len(d.data) {
			continue
		}
		s := vs[0].str
		if need := r.x + len(s); need > len(out) {
			out = append(out, make([]byte, need-len(out))...)
		}
		copy(out[r.x:], s)
	}
	return out
}

// allText are the document's texts and its objects', for the codepage.
func (d *rawDoc) allText() [][]byte {
	out := [][]byte{d.text()}
	for _, o := range d.rawObjects() {
		for _, n := range o.docs {
			out = append(out, n.allText()...)
		}
		out = append(out, o.text)
	}
	return out
}

// rawObject is an object (record 0014): its number, its documents, or
// its text.
type rawObject struct {
	id   int64
	docs []*rawDoc
	text []byte
}

// rawObjects are the document's objects.
func (d *rawDoc) rawObjects() []rawObject {
	var out []rawObject
	for _, r := range d.records {
		if r.typ != "0014" {
			continue
		}
		vs := values(r.body)
		if len(vs) == 0 {
			continue
		}
		o := rawObject{id: vs[0].num}
		for p := 0; d.depth < maxDepth; {
			i := bytes.Index(r.body[p:], docStart)
			if i < 0 {
				break
			}
			nd := readDoc(r.body, p+i)
			nd.depth = d.depth + 1
			o.docs = append(o.docs, nd)
			p = max(nd.end, p+i+len(docStart))
		}
		if len(o.docs) == 0 {
			o.text = noteText(vs)
		}
		out = append(out, o)
	}
	return out
}

// noteText is a plain script note's text: in a string of its record,
// after 16 bytes, a length (four bytes) and that many bytes.
func noteText(vs []value) []byte {
	for _, v := range vs {
		s := v.str
		if len(s) < 20 {
			continue
		}
		n := int(binary.BigEndian.Uint32(s[16:20]))
		if n > 0 && n <= len(s)-20 {
			return s[20 : 20+n]
		}
	}
	return nil
}

// The fields of a character style (record 0006, 77 numbers each, after
// one number before them all) and of a paragraph style (record 0007, 37
// each) that are read.
const (
	charStride, paraStride = 77, 37

	charElement, charObject                       = 8, 38
	charBold, charItalic, charUnderline, charCaps = 39, 40, 41, 54
	charRevision                                  = 67

	paraAlign, paraElement = 0, 2
)

// styles are the rows of a style record: count rows of stride numbers,
// after skip numbers; nil if the record does not have them.
func styles(body []byte, count, stride, skip int) [][]int64 {
	if count <= 0 {
		return nil
	}
	var nums []int64
	for _, v := range values(body) {
		nums = append(nums, v.num)
	}
	if len(nums) < skip+count*stride {
		return nil
	}
	nums = nums[skip:]
	out := make([][]int64, count)
	for i := range out {
		out[i] = nums[i*stride : (i+1)*stride]
	}
	return out
}

// runs are a run record's (0004, 0005) offsets and styles.
type span struct {
	at    int
	style int
}

func spans(body []byte) []span {
	vs := values(body)
	var out []span
	for i := 0; i+1 < len(vs); i += 2 {
		out = append(out, span{int(vs[i].num), int(vs[i+1].num)})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].at < out[j].at })
	return out
}

// styleAt is the style of the span an offset is in (-1: none), and where
// the next span starts (-1: none).
func styleAt(ss []span, at int) (style, next int) {
	i := sort.Search(len(ss), func(i int) bool { return ss[i].at > at })
	style, next = -1, -1
	if i > 0 {
		style = ss[i-1].style
	}
	if i < len(ss) {
		next = ss[i].at
	}
	return style, next
}

func (d *rawDoc) recordX(typ string) int {
	for _, r := range d.records {
		if r.typ == typ {
			return r.x
		}
	}
	return 0
}

// doc reads the document: its paragraphs, their styles and runs.
func (d *rawDoc) doc(cp codepage) *Doc {
	text := d.text()
	chars := styles(d.first("0006"), d.recordX("0006"), charStride, 1)
	paras := styles(d.first("0007"), d.recordX("0007"), paraStride, 0)
	charRuns, paraRuns := spans(d.first("0004")), spans(d.first("0005"))
	objects := map[int64]*Object{}
	for _, o := range d.rawObjects() {
		obj := &Object{Text: cp.decode(o.text)}
		for _, nd := range o.docs {
			obj.Docs = append(obj.Docs, nd.doc(cp))
		}
		objects[o.id] = obj
	}
	out := &Doc{}
	for start := 0; start <= len(text); {
		end := bytes.IndexByte(text[start:], '\r')
		last := end < 0
		if last {
			end = len(text)
		} else {
			end += start
		}
		if last && start == end && start > 0 {
			break // the text's last CR ends the last paragraph
		}
		p := Paragraph{Element: 1}
		if ps, _ := styleAt(paraRuns, start); ps >= 0 && ps < len(paras) {
			p.Align = int(paras[ps][paraAlign])
			if e := int(paras[ps][paraElement]); e != 0 {
				p.Element = max(e, -e)
			}
		}
		p.Runs = runsOf(text, start, end, charRuns, chars, objects, cp)
		out.Paragraphs = append(out.Paragraphs, p)
		if last {
			break
		}
		start = end + 1
	}
	return out
}

// runsOf are the runs of the text from start to end, by the character
// styles' spans.
func runsOf(text []byte, start, end int, charRuns []span, chars [][]int64,
	objects map[int64]*Object, cp codepage) []Run {
	var out []Run
	for at := start; at < end; {
		cs, next := styleAt(charRuns, at)
		if next < 0 || next > end {
			next = end
		}
		var style []int64
		if cs >= 0 && cs < len(chars) {
			style = chars[cs]
		}
		r := Run{Text: cp.decode(text[at:next])}
		if style != nil {
			if id := style[charObject]; id != 0 {
				r.Object = objects[id] // nil: an anchor whose object is not there
				r.Text = ""            // the anchor's []
			}
			r.Bold, r.Italic, r.Underline = style[charBold] != 0, style[charItalic] != 0, style[charUnderline] != 0
			r.AllCaps = style[charCaps] != 0
			r.Revision = int(style[charRevision])
		}
		if r.Text != "" || r.Object != nil {
			out = append(out, r)
		}
		at = next
	}
	return out
}

// value is a number or a string of a record's body.
type value struct {
	num int64
	str []byte
}

// values are the numbers and strings of a record's body: 01 or 02 and
// a number in hex (a short or a long one), 80 + 1 or 2 the number before
// again, C0 + 1 or 2 and a count the number before that many times (0
// before any), 00 and a length in hex, a comma and that many bytes; 03
// ends the body. Only the first maxValues are read (a
// style table has some thousands; runs of zeros would make a few bytes
// many).
func values(b []byte) []value {
	var out []value
	var last int64
	for i := 0; i < len(b) && len(out) < maxValues; {
		c := b[i]
		switch {
		case c == 0x01 || c == 0x02:
			n, next := hexDigits(b, i+1, true)
			out = append(out, value{num: n})
			last = n
			i = next
		case c == 0x03:
			return out
		case c == 0x00:
			s, next, ok := counted(b, i+1)
			if !ok {
				return out
			}
			out = append(out, value{str: s})
			i = next
		case c >= 0xC0:
			for k := 0; i+1 < len(b) && k < int(b[i+1]); k++ {
				out = append(out, value{num: last})
			}
			i += 2
		case c >= 0x80:
			out = append(out, value{num: last})
			i++
		default:
			i++
		}
	}
	return out
}

const maxValues = 1 << 20

// hexDigits is the number in hex at i (0 for none; a minus before it if
// signed) and where it ends.
func hexDigits(b []byte, i int, signed bool) (int64, int) {
	j := i
	if signed && j < len(b) && b[j] == '-' {
		j++
	}
	for j < len(b) && isHex(b[j:j+1]) {
		j++
	}
	n, err := strconv.ParseInt(string(b[i:j]), 16, 64)
	if err != nil {
		n = 0
	}
	return n, j
}

// counted is the string at i, its length in hex and a comma before it
// (cut at the body's end), and where it ends; not ok if there is none.
func counted(b []byte, i int) ([]byte, int, bool) {
	n, j := hexDigits(b, i, false)
	if j == i || j >= len(b) || b[j] != ',' {
		return nil, i, false
	}
	j++
	n = min(n, int64(len(b)-j))
	return append([]byte{}, b[j:j+int(n)]...), j + int(n), true
}

// builtin are the element types every script has, by their numbers, as
// FDX names them.
var builtin = map[int]string{
	1: fdx.FDXGeneral, 2: fdx.FDXSceneHeading, 3: fdx.FDXAction, 4: fdx.FDXCharacter,
	5: fdx.FDXParenthetical, 6: fdx.FDXDialogue, 7: fdx.FDXTransition, 8: "Shot",
}

// elements are the element types' names, from the eLEM table: the
// built-in ones (1–7) always by their FDX names, the others (8 and on)
// by the table's, else Shot for 8.
func elements(data []byte, cp codepage) map[int]string {
	out := map[int]string{}
	for k, v := range builtin {
		out[k] = v
	}
	for k, v := range elementTable(data, cp) {
		if k > 7 {
			out[k] = v
		}
	}
	return out
}

// tagged is where the tagged table of a tag is (its tag's place), or -1:
// the file's four bytes after its magic are where the first table is,
// each table's four bytes before its tag where the next one is.
func tagged(data []byte, tag string) int {
	at := int64(-1)
	if len(data) >= 8 {
		at = int64(binary.BigEndian.Uint32(data[4:8]))
	}
	for n := 0; at >= 0 && at+8 <= int64(len(data)) && n < 64; n++ {
		if string(data[at+4:at+8]) == tag {
			return int(at + 4)
		}
		next := int64(binary.BigEndian.Uint32(data[at : at+4]))
		if next <= at {
			break
		}
		at = next
	}
	return bytes.Index(data, []byte(tag)) // tables not chained as Final Draft 7 chains them
}

// elementTable reads the eLEM table: its length and count, then an entry
// a block (eight FF bytes, a length) starting with its name (a length
// and the name), its number in the block of ten bytes in it.
func elementTable(data []byte, cp codepage) map[int]string {
	i := tagged(data, "eLEM")
	if i < 0 || i+12 > len(data) {
		return nil
	}
	count := int(binary.BigEndian.Uint32(data[i+8 : i+12]))
	out := map[int]string{}
	p := i + 12
	for k := 0; k < count && p+16 <= len(data) && bytes.Equal(data[p:p+8], blockMark); k++ {
		n := int(binary.BigEndian.Uint32(data[p+8 : p+12]))
		start := p + 12
		if n < 4 || n > len(data)-start {
			break
		}
		entry := data[start : start+n]
		p = start + n
		nameLen := int(binary.BigEndian.Uint32(entry[:4]))
		if nameLen > len(entry)-4 {
			continue
		}
		name := cp.decode(entry[4 : 4+nameLen])
		idAt := bytes.Index(entry, append(append([]byte{}, blockMark...), 0, 0, 0, 10))
		if idAt < 0 || idAt+16 > len(entry) {
			continue
		}
		id := int(binary.BigEndian.Uint32(entry[idAt+12 : idAt+16]))
		if name != "" && id > 0 {
			out[id] = name
		}
	}
	return out
}

// String is the file's outline, for errors and debugging.
func (f *File) String() string {
	n := 0
	if f.Script != nil {
		n = len(f.Script.Paragraphs)
	}
	return fmt.Sprintf("Final Draft 5–7 script: %d paragraphs, %d element types", n, len(f.Elements))
}

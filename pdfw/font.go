// SPDX-License-Identifier: MIT OR GPL-3.0-or-later

package pdfw

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"sync"
	"unicode/utf16"
	"unsafe"

	gofont "github.com/go-text/typesetting/font"
	ot "github.com/go-text/typesetting/font/opentype"

	"github.com/LaPingvino/lexington/pdfw/cff"
)

// FontFile is a TrueType or OpenType (CFF) font read: what is needed to
// measure, shape and embed it. It does not change once made, and may be
// shared by several documents and goroutines.
type FontFile struct {
	data      []byte
	index     int
	tables    map[ot.Tag][]byte
	font      *gofont.Font // go-text's reading, made when needed (parse)
	face      *gofont.Face
	loader    *ot.Loader
	parseOnce sync.Once
	parseErr  error
	uni       *cmapTable // its Unicode cmap (nil: go-text's)
	isCFF     bool

	// PostScriptName is the font's PostScript name (name ID 6).
	PostScriptName string
	// UnitsPerEm is the font's design units in an em.
	UnitsPerEm int
	// Ascent, Descent (below the baseline: negative), CapHeight, and
	// BBox (x0, y0, x1, y1) in thousandths of an em; ItalicAngle in
	// degrees.
	Ascent, Descent, CapHeight float64
	BBox                       [4]float64
	ItalicAngle                float64
	// UnderlinePosition and UnderlineThickness in thousandths of an em.
	UnderlinePosition, UnderlineThickness float64
	// FixedPitch: all its glyphs are as wide.
	FixedPitch bool
	// NumGlyphs is how many glyphs it has.
	NumGlyphs int

	advances []uint16 // by glyph, in design units

	cmapMu sync.Mutex
	cmap   map[rune]uint16 // looked up so far
}

// ErrFont is a font that cannot be read or embedded.
var ErrFont = errors.New("pdfw: not a font it can embed")

// ParseFont reads a TrueType or OpenType font file, the index-th of a
// collection (TTC).
func ParseFont(data []byte, index int) (*FontFile, error) {
	lds, err := ot.NewLoaders(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrFont, err)
	}
	if index < 0 || index >= len(lds) {
		return nil, fmt.Errorf("%w: no font %d in the collection", ErrFont, index)
	}
	ld := lds[index]
	f := &FontFile{data: data, index: index, tables: map[ot.Tag][]byte{}, cmap: map[rune]uint16{}}
	for _, t := range ld.Tables() {
		if b, terr := ld.RawTable(t); terr == nil {
			f.tables[t] = b
		}
	}
	f.loader = ld
	f.uni = unicodeCmap(f.table("cmap"))
	if f.uni == nil { // a cmap of another kind: go-text's reading of it
		if err = f.parse(); err != nil {
			return nil, err
		}
	}
	_, f.isCFF = f.tables[ot.MustNewTag("CFF ")]
	if !f.isCFF && (f.tables[ot.MustNewTag("glyf")] == nil || f.tables[ot.MustNewTag("loca")] == nil) {
		return nil, fmt.Errorf("%w: no outlines (glyf or CFF)", ErrFont)
	}
	if err := f.readMetrics(); err != nil {
		return nil, err
	}
	return f, nil
}

func (f *FontFile) table(tag string) []byte { return f.tables[ot.MustNewTag(tag)] }

func u16(b []byte, off int) uint16 {
	if off+2 > len(b) {
		return 0
	}
	return binary.BigEndian.Uint16(b[off:])
}

func i16(b []byte, off int) int16 { return int16(u16(b, off)) }

func u32(b []byte, off int) uint32 {
	if off+4 > len(b) {
		return 0
	}
	return binary.BigEndian.Uint32(b[off:])
}

func (f *FontFile) readMetrics() error {
	head, hhea, maxp, hmtx := f.table("head"), f.table("hhea"), f.table("maxp"), f.table("hmtx")
	if len(head) < 54 || len(hhea) < 36 || len(maxp) < 6 {
		return fmt.Errorf("%w: its head, hhea or maxp is missing", ErrFont)
	}
	f.UnitsPerEm = int(u16(head, 18))
	if f.UnitsPerEm == 0 {
		f.UnitsPerEm = 1000
	}
	em := 1000 / float64(f.UnitsPerEm)
	for i := range f.BBox {
		f.BBox[i] = float64(i16(head, 36+2*i)) * em
	}
	f.NumGlyphs = int(u16(maxp, 4))
	f.Ascent = float64(i16(hhea, 4)) * em
	f.Descent = float64(i16(hhea, 6)) * em
	nh := int(u16(hhea, 34))
	f.advances = make([]uint16, f.NumGlyphs)
	var last uint16
	for g := 0; g < f.NumGlyphs; g++ {
		if g < nh {
			last = u16(hmtx, 4*g)
		}
		f.advances[g] = last
	}
	f.CapHeight = f.Ascent
	if os2 := f.table("OS/2"); len(os2) >= 90 && u16(os2, 0) >= 2 {
		if c := i16(os2, 88); c > 0 {
			f.CapHeight = float64(c) * em
		}
	}
	if post := f.table("post"); len(post) >= 16 {
		f.ItalicAngle = float64(int32(u32(post, 4))) / 65536
		f.UnderlinePosition = float64(i16(post, 8)) * em
		f.UnderlineThickness = float64(i16(post, 10)) * em
		f.FixedPitch = u32(post, 12) != 0
	}
	f.PostScriptName = f.nameEntry(6)
	if f.PostScriptName == "" {
		f.PostScriptName = "Font"
	}
	return nil
}

// nameEntry is the name table's entry id, in Unicode (Windows) or Mac
// Roman.
func (f *FontFile) nameEntry(id int) string {
	t := f.table("name")
	if len(t) < 6 {
		return ""
	}
	count, strOff := int(u16(t, 2)), int(u16(t, 4))
	var mac string
	for i := 0; i < count; i++ {
		r := 6 + 12*i
		if r+12 > len(t) {
			break
		}
		plat, enc, nid := u16(t, r), u16(t, r+2), u16(t, r+6)
		length, off := int(u16(t, r+8)), int(u16(t, r+10))
		if int(nid) != id || strOff+off+length > len(t) {
			continue
		}
		raw := t[strOff+off : strOff+off+length]
		switch {
		case plat == 3 && (enc == 1 || enc == 10) || plat == 0:
			us := make([]uint16, len(raw)/2)
			for j := range us {
				us[j] = binary.BigEndian.Uint16(raw[2*j:])
			}
			return psName(string(utf16.Decode(us)))
		case plat == 1 && mac == "":
			mac = psName(string(raw))
		}
	}
	return mac
}

// psName keeps of s what a PDF font name may have.
func psName(s string) string {
	return strings.Map(func(r rune) rune {
		if r <= ' ' || r > '~' || strings.ContainsRune("[](){}<>/%#", r) {
			return -1
		}
		return r
	}, s)
}

// GlyphIndex is the font's glyph for r (its cmap's), and whether it has
// one.
func (f *FontFile) GlyphIndex(r rune) (uint16, bool) {
	f.cmapMu.Lock()
	g, ok := f.cmap[r]
	f.cmapMu.Unlock()
	if ok {
		return g, g != 0
	}
	var gid gofont.GID
	has := false
	if f.uni != nil {
		gid, has = f.uni.lookup(r)
	} else {
		gid, has = f.font.NominalGlyph(r)
	}
	if !has || int(gid) >= f.NumGlyphs || gid > 0xFFFF {
		gid = 0
	}
	f.cmapMu.Lock()
	f.cmap[r] = uint16(gid)
	f.cmapMu.Unlock()
	return uint16(gid), gid != 0
}

// Has reports whether the font has a glyph for r.
func (f *FontFile) Has(r rune) bool {
	_, ok := f.GlyphIndex(r)
	return ok
}

// Advance is glyph gid's advance in thousandths of an em.
func (f *FontFile) Advance(gid uint16) float64 {
	if int(gid) >= len(f.advances) {
		return 0
	}
	return float64(f.advances[gid]) * 1000 / float64(f.UnitsPerEm)
}

// Width is glyph gid's advance in whole thousandths of an em: as the
// PDF's widths have it, and as text is placed by them.
func (f *FontFile) Width(gid uint16) float64 { return math.Round(f.Advance(gid)) }

// AdvanceUnits is glyph gid's advance in the font's design units.
func (f *FontFile) AdvanceUnits(gid uint16) int {
	if int(gid) >= len(f.advances) {
		return 0
	}
	return int(f.advances[gid])
}

// Face is the font for a shaper (go-text/typesetting's), read when first
// asked for (nil if go-text cannot read it).
func (f *FontFile) Face() *gofont.Face {
	if f.parse() != nil {
		return nil
	}
	return f.face
}

// parse reads the font with go-text, once: what shaping needs, and a
// cmap of a kind unicodeCmap does not read.
func (f *FontFile) parse() error {
	f.parseOnce.Do(func() {
		f.font, f.parseErr = gofont.NewFont(f.loader)
		if f.parseErr != nil {
			f.parseErr = fmt.Errorf("%w: %v", ErrFont, f.parseErr)
			return
		}
		f.face = gofont.NewFace(f.font)
	})
	return f.parseErr
}

// Data is the font file's bytes and its index in a collection.
func (f *FontFile) Data() ([]byte, int) { return f.data, f.index }

// IsCFF reports whether the font's outlines are CFF (an OpenType .otf).
func (f *FontFile) IsCFF() bool { return f.isCFF }

// Font is a font file used in a document: the glyphs shown in it are
// embedded, a subset of the file, when the document is written.
type Font struct {
	file *FontFile
	res  string
	obj  int
	text map[uint16]string // the glyphs used and the text each stands for
}

// AddFont is the document's font for a font file (one for each file).
func (d *Document) AddFont(ff *FontFile) *Font {
	for _, f := range d.fonts {
		if f.file == ff {
			return f
		}
	}
	d.nextFont++
	f := &Font{file: ff, res: fmt.Sprintf("F%d", d.nextFont), text: map[uint16]string{}}
	d.fonts = append(d.fonts, f)
	return f
}

// File is the font's file.
func (f *Font) File() *FontFile { return f.file }

func (f *Font) use(gid uint16, text string) {
	if t, ok := f.text[gid]; !ok || t == "" && text != "" {
		f.text[gid] = text
	}
}

func (f *Font) used() bool { return len(f.text) > 0 }

// write writes the font: its Type0 dictionary (f.obj), descendant,
// descriptor, subset file and ToUnicode map.
func (f *Font) write(w *writer) error {
	gids := make([]uint16, 0, len(f.text)+1)
	for g := range f.text {
		gids = append(gids, g)
	}
	slices.Sort(gids)
	keep := map[uint16]bool{0: true}
	for _, g := range gids {
		keep[g] = true
	}
	ff := f.file
	var file []byte
	var gidMap []uint16 // a TrueType subset's glyph for each CID (the original glyph's number)
	var err error
	if ff.isCFF {
		file, err = cff.Subset(ff.table("CFF "), func(g int) bool { return keep[uint16(g)] })
	} else {
		file, gidMap, err = subsetTrueType(ff, keep)
	}
	if err != nil {
		return fmt.Errorf("pdfw: embedding %s: %w", ff.PostScriptName, err)
	}
	h := sha256.New()
	for _, g := range gids {
		h.Write([]byte{byte(g >> 8), byte(g)})
	}
	h.Write([]byte(ff.PostScriptName))
	sum := h.Sum(nil)
	tag := make([]byte, 6)
	for i := range tag {
		tag[i] = 'A' + sum[i]%26
	}
	base := string(tag) + "+" + ff.PostScriptName

	desc, fileObj, cid, toUni := w.alloc(), w.alloc(), w.alloc(), w.alloc()
	w.obj(f.obj, fmt.Sprintf("<< /Type /Font /Subtype /Type0 /BaseFont %s /Encoding /Identity-H "+
		"/DescendantFonts [%s] /ToUnicode %s >>",
		name(base), ref(cid), ref(toUni)))
	sub, fileKey, extra := "/CIDFontType2", "/FontFile2", ""
	if ff.isCFF {
		sub, fileKey = "/CIDFontType0", "/FontFile3"
	} else {
		cidMap := w.alloc()
		m := make([]byte, 2*len(gidMap))
		for c, g := range gidMap {
			binary.BigEndian.PutUint16(m[2*c:], g)
		}
		w.stream(cidMap, "", m, false)
		extra = " /CIDToGIDMap " + ref(cidMap)
	}
	w.obj(cid, fmt.Sprintf("<< /Type /Font /Subtype %s /BaseFont %s "+
		"/CIDSystemInfo << /Registry (Adobe) /Ordering (Identity) /Supplement 0 >> /FontDescriptor %s /DW %s /W %s%s >>",
		sub, name(base), ref(desc), num(ff.Width(0)), f.widths(gids), extra))
	flags := 4 // symbolic
	if ff.FixedPitch {
		flags |= 1
	}
	if ff.ItalicAngle != 0 {
		flags |= 64
	}
	w.obj(desc, fmt.Sprintf("<< /Type /FontDescriptor /FontName %s /Flags %d /FontBBox [%s %s %s %s] "+
		"/ItalicAngle %s /Ascent %s /Descent %s /CapHeight %s /StemV 80 %s %s >>",
		name(base), flags, num(math.Round(ff.BBox[0])), num(math.Round(ff.BBox[1])), num(math.Round(ff.BBox[2])),
		num(math.Round(ff.BBox[3])), num(ff.ItalicAngle), num(math.Round(ff.Ascent)), num(math.Round(ff.Descent)),
		num(math.Round(ff.CapHeight)), fileKey, ref(fileObj)))
	if ff.isCFF {
		w.stream(fileObj, "/Subtype /CIDFontType0C ", file, false)
	} else {
		w.stream(fileObj, fmt.Sprintf("/Length1 %d ", len(file)), file, false)
	}
	w.stream(toUni, "", f.toUnicode(gids), false)
	return nil
}

// widths is the /W array of the glyphs used: runs of consecutive glyphs.
func (f *Font) widths(gids []uint16) string {
	var b strings.Builder
	b.WriteByte('[')
	for i := 0; i < len(gids); {
		j := i + 1
		for j < len(gids) && gids[j] == gids[j-1]+1 {
			j++
		}
		fmt.Fprintf(&b, "%d [", gids[i])
		for k := i; k < j; k++ {
			if k > i {
				b.WriteByte(' ')
			}
			b.WriteString(num(f.file.Width(gids[k])))
		}
		b.WriteString("] ")
		i = j
	}
	b.WriteByte(']')
	return b.String()
}

// toUnicode is the ToUnicode CMap: each glyph used to the text it stands
// for (in UTF-16BE, astral characters as surrogate pairs).
func (f *Font) toUnicode(gids []uint16) []byte {
	var b bytes.Buffer
	b.WriteString("/CIDInit /ProcSet findresource begin\n12 dict begin\nbegincmap\n" +
		"/CIDSystemInfo << /Registry (Adobe) /Ordering (UCS) /Supplement 0 >> def\n" +
		"/CMapName /Adobe-Identity-UCS def\n/CMapType 2 def\n" +
		"1 begincodespacerange\n<0000> <FFFF>\nendcodespacerange\n")
	var entries []string
	for _, g := range gids {
		t := f.text[g]
		if t == "" {
			continue
		}
		var hex strings.Builder
		for _, u := range utf16.Encode([]rune(t)) {
			fmt.Fprintf(&hex, "%04X", u)
		}
		entries = append(entries, fmt.Sprintf("<%04X> <%s>", g, hex.String()))
	}
	for i := 0; i < len(entries); i += 100 {
		chunk := entries[i:min(i+100, len(entries))]
		fmt.Fprintf(&b, "%d beginbfchar\n%s\nendbfchar\n", len(chunk), strings.Join(chunk, "\n"))
	}
	b.WriteString("endcmap\nCMapName currentdict /CMap defineresource pop\nend\nend\n")
	return b.Bytes()
}

// subsetTrueType is the font with only the glyphs kept (and the glyphs
// they are made of), numbered again from 0 in their order, and the new
// number of each glyph by its old one (the PDF's CIDToGIDMap: the text
// keeps the original numbers as its codes).
//
//nolint:gocyclo,funlen // one pass over the tables a subset rewrites: glyf, loca, head, maxp, hhea, hmtx
func subsetTrueType(ff *FontFile, keep map[uint16]bool) (file []byte, gidMap []uint16, err error) {
	head, loca, glyf := ff.table("head"), ff.table("loca"), ff.table("glyf")
	long := i16(head, 50) != 0
	n := ff.NumGlyphs
	at := func(g int) (int, int) {
		if long {
			return int(u32(loca, 4*g)), int(u32(loca, 4*g+4))
		}
		return 2 * int(u16(loca, 2*g)), 2 * int(u16(loca, 2*g+2))
	}
	glyph := func(g int) []byte {
		if g >= n {
			return nil
		}
		a, b := at(g)
		if a >= b || b > len(glyf) {
			return nil
		}
		return glyf[a:b]
	}
	// the components of composite glyphs
	queue := make([]int, 0, len(keep))
	for g := range keep {
		queue = append(queue, int(g))
	}
	all := map[int]bool{}
	for len(queue) > 0 {
		g := queue[len(queue)-1]
		queue = queue[:len(queue)-1]
		if all[g] || g >= n {
			continue
		}
		all[g] = true
		data := glyph(g)
		if len(data) < 10 || i16(data, 0) >= 0 {
			continue
		}
		for off := 10; off+4 <= len(data); {
			flags := u16(data, off)
			queue = append(queue, int(u16(data, off+2)))
			off += 4
			if flags&1 != 0 {
				off += 4
			} else {
				off += 2
			}
			switch {
			case flags&0x8 != 0:
				off += 2
			case flags&0x40 != 0:
				off += 4
			case flags&0x80 != 0:
				off += 8
			}
			if flags&0x20 == 0 {
				break
			}
		}
	}
	// the glyphs kept, numbered from 0 (.notdef) in their order
	order := []int{0}
	for g := range all {
		if g != 0 {
			order = append(order, g)
		}
	}
	slices.Sort(order[1:])
	newID := make(map[int]uint16, len(order))
	for i, g := range order {
		newID[g] = uint16(i)
	}
	count := len(order)
	var newGlyf bytes.Buffer
	newLoca := make([]byte, 4*(count+1))
	for i, g := range order {
		binary.BigEndian.PutUint32(newLoca[4*i:], uint32(newGlyf.Len()))
		newGlyf.Write(renumbered(glyph(g), newID))
		for newGlyf.Len()%4 != 0 {
			newGlyf.WriteByte(0)
		}
	}
	binary.BigEndian.PutUint32(newLoca[4*count:], uint32(newGlyf.Len()))
	gidMap = make([]uint16, order[count-1]+1)
	for i, g := range order {
		gidMap[g] = uint16(i)
	}

	newHead := bytes.Clone(head)
	binary.BigEndian.PutUint16(newHead[50:], 1)
	binary.BigEndian.PutUint32(newHead[8:], 0) // checkSumAdjustment, set below
	maxp := bytes.Clone(ff.table("maxp"))
	binary.BigEndian.PutUint16(maxp[4:], uint16(count))
	hhea := bytes.Clone(ff.table("hhea"))
	nh := int(u16(hhea, 34))
	hmtx := ff.table("hmtx")
	newHmtx := make([]byte, 4*count)
	for i, g := range order {
		var adv, lsb uint16
		switch {
		case g < nh && 4*g+4 <= len(hmtx):
			adv, lsb = u16(hmtx, 4*g), u16(hmtx, 4*g+2)
		case nh > 0 && 4*nh+2*(g-nh)+2 <= len(hmtx):
			adv, lsb = u16(hmtx, 4*(nh-1)), u16(hmtx, 4*nh+2*(g-nh))
		}
		binary.BigEndian.PutUint16(newHmtx[4*i:], adv)
		binary.BigEndian.PutUint16(newHmtx[4*i+2:], lsb)
	}
	binary.BigEndian.PutUint16(hhea[34:], uint16(count))
	tables := map[string][]byte{
		"head": newHead, "hhea": hhea, "maxp": maxp, "hmtx": newHmtx,
		"loca": newLoca, "glyf": newGlyf.Bytes(),
		"post": {0, 3, 0, 0}, // format 3: no glyph names
	}
	if post := ff.table("post"); len(post) >= 32 {
		p := bytes.Clone(post[:32])
		binary.BigEndian.PutUint32(p, 0x00030000)
		tables["post"] = p
	}
	for _, t := range []string{"cvt ", "fpgm", "prep", "OS/2", "name", "gasp"} {
		if b := ff.table(t); b != nil {
			tables[t] = b
		}
	}
	return sfnt(tables), gidMap, nil
}

// renumbered is a glyph's data with the glyphs a composite one is made
// of renumbered (newID); a simple glyph as it is.
func renumbered(data []byte, newID map[int]uint16) []byte {
	if len(data) < 10 || i16(data, 0) >= 0 {
		return data
	}
	data = bytes.Clone(data)
	for off := 10; off+4 <= len(data); {
		flags := u16(data, off)
		binary.BigEndian.PutUint16(data[off+2:], newID[int(u16(data, off+2))])
		off += 4
		if flags&1 != 0 {
			off += 4
		} else {
			off += 2
		}
		switch {
		case flags&0x8 != 0:
			off += 2
		case flags&0x40 != 0:
			off += 4
		case flags&0x80 != 0:
			off += 8
		}
		if flags&0x20 == 0 {
			break
		}
	}
	return data
}

// sfnt is a TrueType file of the tables.
func sfnt(tables map[string][]byte) []byte {
	tags := sortedKeys(tables)
	n := len(tags)
	entrySel := 0
	for 1<<(entrySel+1) <= n {
		entrySel++
	}
	searchRange := (1 << entrySel) * 16
	var out bytes.Buffer
	hdr := make([]byte, 12+16*n)
	binary.BigEndian.PutUint32(hdr, 0x00010000)
	binary.BigEndian.PutUint16(hdr[4:], uint16(n))
	binary.BigEndian.PutUint16(hdr[6:], uint16(searchRange))
	binary.BigEndian.PutUint16(hdr[8:], uint16(entrySel))
	binary.BigEndian.PutUint16(hdr[10:], uint16(n*16-searchRange))
	off := len(hdr)
	var body bytes.Buffer
	headAt := -1
	for i, t := range tags {
		data := tables[t]
		e := hdr[12+16*i:]
		copy(e, t)
		binary.BigEndian.PutUint32(e[4:], checksum(data))
		binary.BigEndian.PutUint32(e[8:], uint32(off+body.Len()))
		binary.BigEndian.PutUint32(e[12:], uint32(len(data)))
		if t == "head" {
			headAt = off + body.Len()
		}
		body.Write(data)
		for body.Len()%4 != 0 {
			body.WriteByte(0)
		}
	}
	out.Write(hdr)
	out.Write(body.Bytes())
	b := out.Bytes()
	if headAt >= 0 {
		binary.BigEndian.PutUint32(b[headAt+8:], 0xB1B0AFBA-checksum(b))
	}
	return b
}

func checksum(b []byte) uint32 {
	var sum uint32
	for i := 0; i < len(b); i += 4 {
		var w [4]byte
		copy(w[:], b[i:])
		sum += binary.BigEndian.Uint32(w[:])
	}
	return sum
}

var (
	fontsByAddr sync.Map // fontAddr to *FontFile
	fontsBySum  sync.Map // [32]byte+index to *FontFile
)

type fontAddr struct {
	p     *byte
	n     int
	index int
}

type fontSum struct {
	sum   [32]byte
	index int
}

// CachedFont is ParseFont's font for data, read once for the same bytes
// (by their address, then their contents) and shared.
func CachedFont(data []byte, index int) (*FontFile, error) {
	if len(data) == 0 {
		return nil, ErrFont
	}
	addr := fontAddr{unsafe.SliceData(data), len(data), index}
	if f, ok := fontsByAddr.Load(addr); ok {
		if ff, ok := f.(*FontFile); ok {
			return ff, nil
		}
	}
	key := fontSum{sha256.Sum256(data), index}
	if f, ok := fontsBySum.Load(key); ok {
		if ff, ok := f.(*FontFile); ok {
			return ff, nil
		}
	}
	ff, err := ParseFont(data, index)
	if err != nil {
		return nil, err
	}
	if prev, loaded := fontsBySum.LoadOrStore(key, ff); loaded {
		if p, ok := prev.(*FontFile); ok {
			ff = p
		}
	}
	fontsByAddr.Store(addr, ff)
	return ff, nil
}

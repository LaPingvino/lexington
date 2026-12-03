package fdr

import (
	"bytes"
	"encoding/binary"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/LaPingvino/lexington/fdx"
)

// ElementStyle is an element type's definition, as its eLEM entry has
// it (docs/fdr-format.md): its type, its paragraph's layout. Indents are
// in inches from the page's left edge (Right where its lines end), First
// the first line's from Left; Before is in lines, Spacing the lines
// one of its lines takes (0: single).
type ElementStyle struct {
	Font                          string
	Size                          float64
	Bold, Italic, Underline, Caps bool
	Left, Right, First            float64
	Before                        int
	Spacing                       float64
	NewPage                       bool
	// Align: 0 left, 1 centred, 2 right, 3 justified.
	Align int
}

// The font flags of an eLEM entry (a u16 after the size).
const (
	flagBold, flagItalic, flagUnderline, flagCaps = 0x0001, 0x0002, 0x0004, 0x8000
)

// elementStyles are the element types' definitions by their numbers,
// from the eLEM table: each entry's font block (a length and the font's
// name, its size, a u16, the flags) and layout block (a block of its
// number twice and a u16, then the first-line, left and right indents
// and the space before, the spacing in 16.16, a page break before, a
// u16, the alignment).
func elementStyles(data []byte, cp codepage) map[int]ElementStyle {
	i := tagged(data, "eLEM")
	if i < 0 || i+12 > len(data) {
		return nil
	}
	count := int(binary.BigEndian.Uint32(data[i+8 : i+12]))
	out := map[int]ElementStyle{}
	p := i + 12
	for k := 0; k < count && p+12 <= len(data) && bytes.Equal(data[p:p+8], blockMark); k++ {
		n := int(binary.BigEndian.Uint32(data[p+8 : p+12]))
		start := p + 12
		if n < 4 || n > len(data)-start {
			break
		}
		entry := data[start : start+n]
		p = start + n
		if id, st, ok := entryStyle(entry, cp); ok {
			out[id] = st
		}
	}
	return out
}

// entryStyle reads an eLEM entry's element number and style.
func entryStyle(entry []byte, cp codepage) (int, ElementStyle, bool) {
	var st ElementStyle
	nameLen := int(binary.BigEndian.Uint32(entry[:4]))
	rest := entry[min(4+nameLen, len(entry)):]
	blocks := splitBlocksAt(rest, 0, len(rest))
	if len(blocks) < 2 {
		return 0, st, false
	}
	font := rest[blocks[0][0]:blocks[0][1]]
	if len(font) >= 4 {
		fl := int(binary.BigEndian.Uint32(font[:4]))
		if 4+fl+8 <= len(font) {
			st.Font = cp.decode(font[4 : 4+fl])
			st.Size = float64(binary.BigEndian.Uint32(font[4+fl : 8+fl]))
			flags := binary.BigEndian.Uint16(font[10+fl : 12+fl])
			st.Bold, st.Italic = flags&flagBold != 0, flags&flagItalic != 0
			st.Underline, st.Caps = flags&flagUnderline != 0, flags&flagCaps != 0
		}
	}
	lay := rest[blocks[1][0]:blocks[1][1]]
	if len(lay) < 48 || !bytes.Equal(lay[:8], blockMark) {
		return 0, st, false
	}
	id := int(binary.BigEndian.Uint32(lay[12:16]))
	i32 := func(at int) int32 { return int32(binary.BigEndian.Uint32(lay[at : at+4])) }
	st.First = float64(i32(22)) / 72
	st.Left = float64(i32(26)) / 72
	st.Right = float64(i32(30)) / 72
	st.Before = int(i32(34))
	if sp := binary.BigEndian.Uint32(lay[38:42]); sp != 0 {
		st.Spacing = float64(sp) / 65536
	}
	st.NewPage = binary.BigEndian.Uint16(lay[42:44]) != 0
	st.Align = int(binary.BigEndian.Uint16(lay[46:48]))
	return id, st, id > 0
}

// settings is the element style as FDX's ElementSettings of a type.
func (s ElementStyle) settings(typ string) fdx.FdxElementSettings {
	var style []string
	for _, x := range []struct {
		on   bool
		name string
	}{{s.Bold, "Bold"}, {s.Italic, "Italic"}, {s.Underline, "Underline"}, {s.Caps, "AllCaps"}} {
		if x.on {
			style = append(style, x.name)
		}
	}
	inch := func(v float64) string { return strconv.FormatFloat(v, 'f', 2, 64) }
	spacing := "1"
	if s.Spacing > 1 {
		spacing = strconv.FormatFloat(s.Spacing, 'f', -1, 64)
	}
	newPage := "No"
	if s.NewPage {
		newPage = "Yes"
	}
	size := s.Size
	if size == 0 {
		size = 12
	}
	return fdx.FdxElementSettings{Type: typ,
		FontSpec: fdx.FdxFontSpec{Font: s.Font, Size: strconv.FormatFloat(size, 'f', -1, 64), Style: strings.Join(style, "+")},
		ParagraphSpec: fdx.FdxParagraphSpec{Alignment: cmpOr(alignments[s.Align], "Left"), FirstIndent: inch(s.First), LeftIndent: inch(s.Left),
			RightIndent: inch(s.Right), SpaceBefore: strconv.Itoa(12 * s.Before), Spacing: spacing, StartsNewPage: newPage}}
}

// styleOf is FDX's ElementSettings of a type as an element style.
func styleOf(e fdx.FdxElementSettings) ElementStyle {
	num := func(s string) float64 {
		v, _ := strconv.ParseFloat(strings.TrimSpace(s), 64)
		return v
	}
	ps := e.ParagraphSpec
	styles := strings.Split(e.FontSpec.Style, "+")
	s := ElementStyle{Font: e.FontSpec.Font, Size: num(e.FontSpec.Size),
		Bold: slices.Contains(styles, "Bold"), Italic: slices.Contains(styles, "Italic"),
		Underline: slices.Contains(styles, "Underline"), Caps: slices.Contains(styles, "AllCaps"),
		Left: num(ps.LeftIndent), Right: num(ps.RightIndent), First: num(ps.FirstIndent),
		Before: int(math.Round(num(ps.SpaceBefore) / 12)), NewPage: ps.StartsNewPage == "Yes",
		Align: alignOf(ps.Alignment)}
	if v := num(ps.Spacing); v > 1 {
		s.Spacing = v
	}
	return s
}

func cmpOr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// patched is an eLEM entry with an element style in it: its font's
// flags (bold, italics, underlining, capitals) and its layout (the
// indents, the space before, the spacing, a page break before, the
// alignment); the font and its size as they were.
func patched(entry []byte, st ElementStyle) []byte {
	out := append([]byte(nil), entry...)
	nameLen := int(binary.BigEndian.Uint32(out[:4]))
	rest := out[4+nameLen:]
	blocks := splitBlocksAt(rest, 0, len(rest))
	if len(blocks) < 2 {
		return out
	}
	font := rest[blocks[0][0]:blocks[0][1]]
	if fl := int(binary.BigEndian.Uint32(font[:4])); 12+fl <= len(font) {
		var flags uint16
		for _, f := range []struct {
			on  bool
			bit uint16
		}{{st.Bold, flagBold}, {st.Italic, flagItalic}, {st.Underline, flagUnderline}, {st.Caps, flagCaps}} {
			if f.on {
				flags |= f.bit
			}
		}
		binary.BigEndian.PutUint16(font[10+fl:], flags)
	}
	lay := rest[blocks[1][0]:blocks[1][1]]
	if len(lay) < 48 {
		return out
	}
	pt := func(in float64) uint32 { return uint32(int32(math.Round(in * 72))) }
	binary.BigEndian.PutUint32(lay[22:], pt(st.First))
	binary.BigEndian.PutUint32(lay[26:], pt(st.Left))
	binary.BigEndian.PutUint32(lay[30:], pt(st.Right))
	binary.BigEndian.PutUint32(lay[34:], uint32(max(st.Before, 0)))
	spacing := uint32(0)
	if st.Spacing > 1 {
		spacing = uint32(math.Round(st.Spacing * 65536))
	}
	binary.BigEndian.PutUint32(lay[38:], spacing)
	pb := uint16(0)
	if st.NewPage {
		pb = 1
	}
	binary.BigEndian.PutUint16(lay[42:], pb)
	binary.BigEndian.PutUint16(lay[46:], uint16(st.Align))
	return out
}

// paraFields are a paragraph style's numbers for an element style: its
// indents (the right one from the page's right edge), its first line's,
// the space before in points, the spacing in 16.16, a page break before.
func (st ElementStyle) paraFields() map[int]int64 {
	pt := func(in float64) int64 { return int64(math.Round(in * 72)) }
	f := map[int]int64{3: pt(st.Left), 4: 612 - pt(st.Right), 5: pt(st.First), 10: int64(12 * st.Before)}
	if st.Spacing > 1 {
		f[6] = int64(math.Round(st.Spacing * 65536))
	}
	if st.NewPage {
		f[31] = 4
	}
	return f
}

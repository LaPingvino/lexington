// Package cff subsets a CFF font program (an OpenType font's 'CFF '
// table) for embedding in a PDF as a CIDFontType0C font program: the
// glyphs not used are emptied, the rest kept as they are, and the font
// made CID-keyed with CID i being glyph i, so that a PDF's content codes
// are glyph IDs (Identity-H).
//
// It has no dependencies outside the standard library.
package cff

import (
	"encoding/binary"
	"errors"
	"fmt"
)

// Dict operators (two-byte ones are 1200 + the second byte).
const (
	opCharset     = 15
	opEncoding    = 16
	opCharStrings = 17
	opPrivate     = 18
	opSubrs       = 19
	opUniqueID    = 13
	opXUID        = 14
	opROS         = 1230
	opCIDCount    = 1234
	opFDArray     = 1236
	opFDSelect    = 1237
	opCharstrType = 1206
)

// endchar is the charstring of an emptied glyph.
var endchar = []byte{0x0e}

// entry is a DICT entry: its operator and operands as written.
type entry struct {
	op       int
	operands []byte
}

// font is a parsed CFF font.
type font struct {
	name        []byte
	top         []entry
	strings     [][]byte
	gsubrs      []byte // the Global Subr INDEX as written
	charstrings [][]byte
	fds         []fontDict // one for a name-keyed font
	fdSelect    []uint8    // each glyph's FD (nil: all 0)
	cid         bool
	// cids are the glyphs' CIDs (their glyph IDs in the font subset),
	// cidCount the CIDs' number (the font's glyphs); set by Subset
	cids     []int
	cidCount int
}

// fontDict is a Font DICT (a CID font's FDArray entry) with its Private
// DICT and local subrs.
type fontDict struct {
	dict    []entry // without Private (CID fonts; nil for name-keyed)
	private []entry // without Subrs
	subrs   []byte  // the local Subr INDEX as written, nil if none
}

// NumGlyphs is the number of glyphs of the CFF font program cff.
func NumGlyphs(cff []byte) (int, error) {
	f, err := parse(cff)
	if err != nil {
		return 0, err
	}
	return len(f.charstrings), nil
}

// Subset returns a CID-keyed CFF (ROS Adobe/Identity/0) of the CFF
// font program cff holding only the glyphs in keep and glyph 0, each
// with its original glyph ID as its CID (the charset maps the subset's
// glyphs to them; CIDCount is the original number of glyphs). The kept
// charstrings are flattened (their subroutine calls replaced by what
// they call) and the subroutines dropped; where calls cannot be followed
// (charstring arithmetic) the subroutines are kept, those no kept glyph
// calls emptied.
// A name-keyed font becomes CID-keyed with one Font DICT (its Private
// DICT, local subrs carried) and every glyph in it; a CID-keyed font
// keeps its FDArray and FDSelect. Encoding is dropped. CFF2 is not
// supported.
//
// The result is for a PDF's FontFile3 /Subtype /CIDFontType0C under a
// CIDFontType0 font whose content codes (CIDs) are the original glyph
// IDs.
func Subset(cff []byte, keep func(gid int) bool) ([]byte, error) {
	return subset(cff, keep, true)
}

// subset is Subset, its charstrings flattened only if flatten.
func subset(cff []byte, keep func(gid int) bool, flatten bool) ([]byte, error) {
	f, err := parse(cff)
	if err != nil {
		return nil, err
	}
	for i := range f.charstrings {
		if i != 0 && (keep == nil || !keep(i)) {
			f.charstrings[i] = endchar
		}
	}
	if err := f.pruneAll(flatten); err != nil {
		return nil, err
	}
	f.cidCount = len(f.charstrings)
	var cs [][]byte
	var sel []uint8
	for i, c := range f.charstrings {
		if i == 0 || keep != nil && keep(i) {
			cs = append(cs, c)
			f.cids = append(f.cids, i)
			if f.fdSelect != nil {
				sel = append(sel, f.fdSelect[i])
			}
		}
	}
	f.charstrings, f.fdSelect = cs, sel
	return f.write()
}

func parse(b []byte) (*font, error) {
	if len(b) < 4 {
		return nil, errors.New("cff: too short")
	}
	if b[0] != 1 {
		return nil, fmt.Errorf("cff: version %d not supported", b[0])
	}
	var idx [4][][]byte
	pos, gstart := int(b[2]), 0
	for i, what := range []string{"Name", "Top DICT", "String", "Global Subr"} {
		if i == 3 {
			gstart = pos
		}
		var err error
		if idx[i], pos, err = readIndex(b, pos); err != nil {
			return nil, fmt.Errorf("cff: %s INDEX: %w", what, err)
		}
	}
	if len(idx[0]) != 1 || len(idx[1]) != 1 {
		return nil, fmt.Errorf("cff: %d fonts, want 1", len(idx[0]))
	}
	f := &font{name: idx[0][0], strings: idx[2], gsubrs: b[gstart:pos]}
	top, err := parseDict(idx[1][0])
	if err != nil {
		return nil, fmt.Errorf("cff: Top DICT: %w", err)
	}
	f.top = top
	o, err := f.topOffsets()
	if err != nil {
		return nil, err
	}
	if f.charstrings, _, err = readIndex(b, o.charStrings); err != nil {
		return nil, fmt.Errorf("cff: CharStrings: %w", err)
	}
	if len(f.charstrings) == 0 {
		return nil, errors.New("cff: no glyphs")
	}
	if !f.cid {
		if len(o.private) != 2 {
			return nil, errors.New("cff: no Private DICT")
		}
		fd, err := readPrivate(b, o.private[1], o.private[0])
		if err != nil {
			return nil, err
		}
		f.fds = []fontDict{fd}
		return f, nil
	}
	return f, f.readFDs(b, o.fdArray, o.fdSelect)
}

// offsets are where the Top DICT puts the font's parts.
type offsets struct {
	charStrings, fdArray, fdSelect int
	private                        []int // size, offset
}

// topOffsets reads the Top DICT's offsets; it notes a CID font.
func (f *font) topOffsets() (offsets, error) {
	o := offsets{-1, -1, -1, nil}
	for _, e := range f.top {
		var err error
		switch e.op {
		case opCharStrings:
			o.charStrings, err = lastInt(e)
		case opFDArray:
			o.fdArray, err = lastInt(e)
		case opFDSelect:
			o.fdSelect, err = lastInt(e)
		case opPrivate:
			o.private, err = ints(e)
		case opROS:
			f.cid = true
		case opCharstrType:
			if v, _ := lastInt(e); v != 2 { //nolint:errcheck // a bad operand is no type 2
				return o, fmt.Errorf("cff: charstring type %d not supported", v)
			}
		}
		if err != nil {
			return o, fmt.Errorf("cff: Top DICT: %w", err)
		}
	}
	if o.charStrings < 0 {
		return o, errors.New("cff: no CharStrings")
	}
	return o, nil
}

// readFDs reads a CID font's FDArray (its Font DICTs and their Private
// DICTs) and FDSelect.
func (f *font) readFDs(b []byte, fdArray, fdSelect int) error {
	if fdArray < 0 || fdSelect < 0 {
		return errors.New("cff: CID font without FDArray or FDSelect")
	}
	dicts, _, err := readIndex(b, fdArray)
	if err != nil {
		return fmt.Errorf("cff: FDArray: %w", err)
	}
	for _, d := range dicts {
		fd, ferr := readFontDict(b, d)
		if ferr != nil {
			return ferr
		}
		f.fds = append(f.fds, fd)
	}
	if f.fdSelect, err = readFDSelect(b, fdSelect, len(f.charstrings)); err != nil {
		return err
	}
	for _, s := range f.fdSelect {
		if int(s) >= len(f.fds) {
			return errors.New("cff: FDSelect past FDArray")
		}
	}
	return nil
}

// readFontDict reads a Font DICT d and its Private DICT.
func readFontDict(b, d []byte) (fontDict, error) {
	var fd fontDict
	es, err := parseDict(d)
	if err != nil {
		return fd, fmt.Errorf("cff: Font DICT: %w", err)
	}
	var p []int
	for _, e := range es {
		if e.op == opPrivate {
			if p, err = ints(e); err != nil {
				return fd, err
			}
			continue
		}
		fd.dict = append(fd.dict, e)
	}
	if len(p) == 2 {
		pd, err := readPrivate(b, p[1], p[0])
		if err != nil {
			return fd, err
		}
		fd.private, fd.subrs = pd.private, pd.subrs
	}
	return fd, nil
}

// pruneAll empties the subroutines the kept glyphs do not call.
func (f *font) pruneAll(flatten bool) error {
	g, _, err := readIndex(f.gsubrs, 0)
	if err != nil {
		return fmt.Errorf("cff: Global Subr INDEX: %w", err)
	}
	local := make([][][]byte, len(f.fds))
	for i, fd := range f.fds {
		if fd.subrs != nil {
			if local[i], _, err = readIndex(fd.subrs, 0); err != nil {
				return fmt.Errorf("cff: Subrs: %w", err)
			}
		}
	}
	if flat := f.flatten(g, local); flatten && flat != nil {
		f.charstrings = flat
		f.gsubrs = writeIndex(nil)
		for i := range f.fds {
			f.fds[i].subrs = nil
		}
		return nil
	}
	g, local = f.pruneSubrs(g, local)
	f.gsubrs = writeIndex(g)
	for i := range f.fds {
		if f.fds[i].subrs != nil {
			f.fds[i].subrs = writeIndex(local[i])
		}
	}
	return nil
}

// readPrivate reads the Private DICT at off, size long, and its Subrs.
func readPrivate(b []byte, off, size int) (fontDict, error) {
	var fd fontDict
	if off < 0 || size < 0 || off+size > len(b) {
		return fd, errors.New("cff: Private DICT out of range")
	}
	es, err := parseDict(b[off : off+size])
	if err != nil {
		return fd, fmt.Errorf("cff: Private DICT: %w", err)
	}
	for _, e := range es {
		if e.op == opSubrs {
			rel, err := lastInt(e)
			if err != nil {
				return fd, err
			}
			start := off + rel
			_, end, err := readIndex(b, start)
			if err != nil {
				return fd, fmt.Errorf("cff: Subrs: %w", err)
			}
			fd.subrs = b[start:end]
			continue
		}
		fd.private = append(fd.private, e)
	}
	return fd, nil
}

func readFDSelect(b []byte, off, n int) ([]uint8, error) {
	if off >= len(b) {
		return nil, errors.New("cff: FDSelect out of range")
	}
	out := make([]uint8, n)
	switch b[off] {
	case 0:
		if off+1+n > len(b) {
			return nil, errors.New("cff: FDSelect out of range")
		}
		copy(out, b[off+1:off+1+n])
	case 3:
		if off+3 > len(b) {
			return nil, errors.New("cff: FDSelect out of range")
		}
		nr := int(binary.BigEndian.Uint16(b[off+1:]))
		p := off + 3
		if p+nr*3+2 > len(b) {
			return nil, errors.New("cff: FDSelect out of range")
		}
		for range nr {
			first := int(binary.BigEndian.Uint16(b[p:]))
			fd := b[p+2]
			next := int(binary.BigEndian.Uint16(b[p+3:])) // the next range's first, or the sentinel
			for g := first; g < next && g < n; g++ {
				out[g] = fd
			}
			p += 3
		}
	default:
		return nil, fmt.Errorf("cff: FDSelect format %d not supported", b[off])
	}
	return out, nil
}

// readIndex reads the INDEX at pos: its items and where it ends.
func readIndex(b []byte, pos int) ([][]byte, int, error) {
	if pos < 0 || pos+2 > len(b) {
		return nil, 0, errors.New("out of range")
	}
	count := int(binary.BigEndian.Uint16(b[pos:]))
	if count == 0 {
		return nil, pos + 2, nil
	}
	if pos+3 > len(b) {
		return nil, 0, errors.New("out of range")
	}
	offSize := int(b[pos+2])
	if offSize < 1 || offSize > 4 {
		return nil, 0, fmt.Errorf("offSize %d", offSize)
	}
	offs := pos + 3
	data := offs + (count+1)*offSize - 1
	if data >= len(b)+1 || offs+(count+1)*offSize > len(b) {
		return nil, 0, errors.New("out of range")
	}
	off := func(i int) int {
		v := 0
		for _, c := range b[offs+i*offSize : offs+(i+1)*offSize] {
			v = v<<8 | int(c)
		}
		return v
	}
	items := make([][]byte, count)
	prev := off(0)
	for i := range count {
		next := off(i + 1)
		if prev < 1 || next < prev || data+next > len(b) {
			return nil, 0, errors.New("bad offsets")
		}
		items[i] = b[data+prev : data+next]
		prev = next
	}
	return items, data + prev, nil
}

// parseDict reads a DICT's entries, keeping their operands as written.
func parseDict(b []byte) ([]entry, error) {
	var out []entry
	start := 0
	for i := 0; i < len(b); {
		c := b[i]
		switch {
		case c <= 21:
			op := int(c)
			n := 1
			if c == 12 {
				if i+1 >= len(b) {
					return nil, errors.New("truncated operator")
				}
				op, n = 1200+int(b[i+1]), 2
			}
			out = append(out, entry{op: op, operands: b[start:i]})
			i += n
			start = i
		default:
			n := operandLen(b[i:])
			if n == 0 {
				return nil, fmt.Errorf("bad operand byte %d", c)
			}
			i += n
		}
		if i > len(b) {
			return nil, errors.New("truncated operand")
		}
	}
	return out, nil
}

// operandLen is the length of the DICT operand b starts with, 0 if it
// starts none.
func operandLen(b []byte) int {
	c := b[0]
	switch {
	case c == 28:
		return 3
	case c == 29:
		return 5
	case c == 30:
		for i := 1; i < len(b); i++ {
			if d := b[i]; d&0x0f == 0x0f || d>>4 == 0x0f {
				return i + 1
			}
		}
		return len(b) + 1
	case c >= 32 && c <= 246:
		return 1
	case c >= 247 && c <= 254:
		return 2
	}
	return 0
}

// ints are an entry's integer operands.
func ints(e entry) ([]int, error) {
	var out []int
	b := e.operands
	for i := 0; i < len(b); {
		c := b[i]
		switch {
		case c >= 32 && c <= 246:
			out = append(out, int(c)-139)
			i++
		case c >= 247 && c <= 250:
			out = append(out, (int(c)-247)*256+int(b[i+1])+108)
			i += 2
		case c >= 251 && c <= 254:
			out = append(out, -(int(c)-251)*256-int(b[i+1])-108)
			i += 2
		case c == 28:
			out = append(out, int(int16(binary.BigEndian.Uint16(b[i+1:]))))
			i += 3
		case c == 29:
			out = append(out, int(int32(binary.BigEndian.Uint32(b[i+1:]))))
			i += 5
		default:
			return nil, fmt.Errorf("operator %d: not an integer operand", e.op)
		}
	}
	return out, nil
}

func lastInt(e entry) (int, error) {
	v, err := ints(e)
	if err != nil {
		return 0, err
	}
	if len(v) == 0 {
		return 0, fmt.Errorf("operator %d: no operand", e.op)
	}
	return v[len(v)-1], nil
}

// int5 is v as a five-byte DICT integer (its length fixed, so offsets
// can be filled in after the layout is known).
func int5(v int) []byte {
	return []byte{29, byte(v >> 24), byte(v >> 16), byte(v >> 8), byte(v)}
}

// intOp is a DICT integer in its shortest form.
func intOp(v int) []byte {
	switch {
	case v >= -107 && v <= 107:
		return []byte{byte(v + 139)}
	case v >= 108 && v <= 1131:
		v -= 108
		return []byte{byte(v>>8 + 247), byte(v)}
	case v >= -1131 && v <= -108:
		v = -v - 108
		return []byte{byte(v>>8 + 251), byte(v)}
	case v >= -32768 && v <= 32767:
		return []byte{28, byte(v >> 8), byte(v)}
	}
	return int5(v)
}

func opBytes(op int) []byte {
	if op >= 1200 {
		return []byte{12, byte(op - 1200)}
	}
	return []byte{byte(op)}
}

func writeDict(es []entry) []byte {
	var out []byte
	for _, e := range es {
		out = append(out, e.operands...)
		out = append(out, opBytes(e.op)...)
	}
	return out
}

// writeIndex is items as an INDEX.
func writeIndex(items [][]byte) []byte {
	if len(items) == 0 {
		return []byte{0, 0}
	}
	total := 1
	for _, it := range items {
		total += len(it)
	}
	offSize := 1
	for total >= 1<<(8*offSize) {
		offSize++
	}
	out := make([]byte, 0, 3+(len(items)+1)*offSize+total)
	out = append(out, byte(len(items)>>8), byte(len(items)), byte(offSize))
	put := func(v int) {
		for s := offSize - 1; s >= 0; s-- {
			out = append(out, byte(v>>(8*s)))
		}
	}
	o := 1
	put(o)
	for _, it := range items {
		o += len(it)
		put(o)
	}
	for _, it := range items {
		out = append(out, it...)
	}
	return out
}

// newStrings are the subset's strings: only those the DICTs name (a
// name-keyed font's glyph names go), and the ROS's registry and
// ordering, with their SIDs; the DICTs renumbered to them.
func (f *font) newStrings() (strs [][]byte, adobe, identity int, err error) {
	sid := func(s string) int {
		for i, have := range strs {
			if string(have) == s {
				return 391 + i
			}
		}
		strs = append(strs, []byte(s))
		return 391 + len(strs) - 1
	}
	if err = f.renumberSIDs(sid); err != nil {
		return nil, 0, 0, err
	}
	return strs, sid("Adobe"), sid("Identity"), nil
}

// sidOps are the DICT operators whose operand is a string (SID).
var sidOps = map[int]bool{0: true, 1: true, 2: true, 3: true, 4: true, 1200: true, 1221: true, 1222: true, 1238: true}

// renumberSIDs gives the DICTs' strings their numbers in a new String
// INDEX (sid adds a string to it).
func (f *font) renumberSIDs(sid func(string) int) error {
	fix := func(es []entry) error {
		for i, e := range es {
			if !sidOps[e.op] {
				continue
			}
			v, err := lastInt(e)
			if err != nil {
				return err
			}
			switch {
			case v < 391: // a standard string: in no INDEX
			case v-391 < len(f.strings):
				es[i].operands = intOp(sid(string(f.strings[v-391])))
			default:
				return fmt.Errorf("cff: string %d out of range", v)
			}
		}
		return nil
	}
	if err := fix(f.top); err != nil {
		return err
	}
	for i := range f.fds {
		if err := fix(f.fds[i].dict); err != nil {
			return err
		}
	}
	return nil
}

// topDict is the subset's Top DICT: ROS (registry and ordering SIDs,
// supplement 0) first, the offsets five-byte (their length fixed, so
// that they can be filled in after the layout is known).
func (f *font) topDict(registry, ordering, charset, fdSelect, charStrings, fdArray int) []byte {
	es := []entry{{op: opROS, operands: append(append(intOp(registry), intOp(ordering)...), intOp(0)...)}}
	for _, e := range f.top {
		if !dropped[e.op] {
			es = append(es, e)
		}
	}
	es = append(es,
		entry{op: opCIDCount, operands: intOp(f.cidCount)},
		entry{op: opCharset, operands: int5(charset)},
		entry{op: opFDSelect, operands: int5(fdSelect)},
		entry{op: opCharStrings, operands: int5(charStrings)},
		entry{op: opFDArray, operands: int5(fdArray)})
	return writeDict(es)
}

// fdSelectOf is a format 3 FDSelect of each glyph's FD (nil: all 0).
func fdSelectOf(sel []uint8, n int) []byte {
	if sel == nil {
		sel = make([]uint8, n)
	}
	var ranges []byte
	nr := 0
	for g := range n {
		if g == 0 || sel[g] != sel[g-1] {
			ranges = append(ranges, byte(g>>8), byte(g), sel[g])
			nr++
		}
	}
	out := append([]byte{3, byte(nr >> 8), byte(nr)}, ranges...)
	return append(out, byte(n>>8), byte(n))
}

// privates are the Font DICTs' Private DICTs as written, each followed
// by its Subrs.
func (f *font) privates() [][]byte {
	privs := make([][]byte, len(f.fds))
	for i, fd := range f.fds {
		es := fd.private
		if fd.subrs != nil {
			// Subrs right after the DICT: its offset is the DICT's length
			l := len(writeDict(es)) + 5 + 1
			es = append(append([]entry(nil), es...), entry{op: opSubrs, operands: int5(l)})
		}
		privs[i] = append(writeDict(es), fd.subrs...)
	}
	return privs
}

// charsetOf is the charset giving glyphs 1… the CIDs cids[1:]: format 0
// (a CID each) or 2 (runs), whichever is smaller.
func charsetOf(cids []int) []byte {
	f0 := []byte{0}
	for _, c := range cids[1:] {
		f0 = append(f0, byte(c>>8), byte(c))
	}
	f2 := []byte{2}
	for i := 1; i < len(cids); {
		j := i
		for j+1 < len(cids) && cids[j+1] == cids[j]+1 && j-i < 0xFFFF {
			j++
		}
		f2 = append(f2, byte(cids[i]>>8), byte(cids[i]), byte((j-i)>>8), byte(j-i))
		i = j + 1
	}
	if len(f2) < len(f0) {
		return f2
	}
	return f0
}

// dropped are the Top DICT operators the subset writes itself or leaves
// out.
var dropped = map[int]bool{
	opCharset: true, opEncoding: true, opCharStrings: true, opPrivate: true, opROS: true,
	opCIDCount: true, opFDArray: true, opFDSelect: true, opUniqueID: true, opXUID: true,
}

func (f *font) write() ([]byte, error) {
	n := len(f.charstrings)
	strs, adobe, identity, err := f.newStrings()
	if err != nil {
		return nil, err
	}

	topDict := func(charset, fdSelect, charStrings, fdArray int) []byte {
		return f.topDict(adobe, identity, charset, fdSelect, charStrings, fdArray)
	}

	header := []byte{1, 0, 4, 4}
	nameIdx := writeIndex([][]byte{f.name})
	topLen := len(writeIndex([][]byte{topDict(0, 0, 0, 0)}))
	strIdx := writeIndex(strs)

	charset := charsetOf(f.cids)
	fdSelect := fdSelectOf(f.fdSelect, n)
	csIdx := writeIndex(f.charstrings)

	offCharset := len(header) + len(nameIdx) + topLen + len(strIdx) + len(f.gsubrs)
	offFDSelect := offCharset + len(charset)
	offCS := offFDSelect + len(fdSelect)
	offFDArray := offCS + len(csIdx)

	// the Private DICTs (each followed by its Subrs) after the FDArray;
	// the FDArray's length does not depend on their offsets (five-byte)
	privs := f.privates()
	fontDicts := func(offs []int) [][]byte {
		out := make([][]byte, len(f.fds))
		for i, fd := range f.fds {
			es := append([]entry(nil), fd.dict...)
			plen := len(privs[i]) - len(fd.subrs)
			es = append(es, entry{op: opPrivate, operands: append(int5(plen), int5(offs[i])...)})
			out[i] = writeDict(es)
		}
		return out
	}
	offs := make([]int, len(f.fds))
	fdArrLen := len(writeIndex(fontDicts(offs)))
	at := offFDArray + fdArrLen
	for i := range privs {
		offs[i] = at
		at += len(privs[i])
	}
	fdArr := writeIndex(fontDicts(offs))
	if len(fdArr) != fdArrLen {
		return nil, errors.New("cff: FDArray length changed")
	}
	topIdx := writeIndex([][]byte{topDict(offCharset, offFDSelect, offCS, offFDArray)})
	if len(topIdx) != topLen {
		return nil, errors.New("cff: Top DICT length changed")
	}

	out := make([]byte, 0, at)
	for _, part := range [][]byte{header, nameIdx, topIdx, strIdx, f.gsubrs, charset, fdSelect, csIdx, fdArr} {
		out = append(out, part...)
	}
	for _, p := range privs {
		out = append(out, p...)
	}
	return out, nil
}

package pdfw

import gofont "github.com/go-text/typesetting/font"

// cmapTable is a font's Unicode cmap subtable, read where it lies: a
// format 12 (groups of characters) or a format 4 (segments of the Basic
// Multilingual Plane). Reading it so is what a PDF's text needs of a
// font, without go-text's reading of the whole font.
type cmapTable struct {
	data   []byte // the subtable
	format uint16
}

// unicodeCmap is the cmap's Unicode subtable (the full repertoire's
// first), nil if it has none of a format read here.
func unicodeCmap(cmap []byte) *cmapTable {
	n := int(u16(cmap, 2))
	best, rank := (*cmapTable)(nil), 0
	for i := range n {
		rec := 4 + 8*i
		platform, encoding, off := u16(cmap, rec), u16(cmap, rec+2), int(u32(cmap, rec+4))
		if off+4 > len(cmap) {
			continue
		}
		sub := cmap[off:]
		format := u16(sub, 0)
		r := 0
		switch {
		case format == 12 && (platform == 3 && encoding == 10 || platform == 0 && (encoding == 4 || encoding == 6)):
			r = 2
		case format == 4 && (platform == 3 && encoding == 1 || platform == 0 && encoding <= 3):
			r = 1
		}
		if r > rank {
			best, rank = &cmapTable{data: sub, format: format}, r
		}
	}
	return best
}

// lookup is r's glyph.
func (c *cmapTable) lookup(r rune) (gofont.GID, bool) {
	d := c.data
	if c.format == 12 {
		lo, hi := 0, int(u32(d, 12))-1
		for lo <= hi {
			m := (lo + hi) / 2
			g := 16 + 12*m
			start, end := rune(u32(d, g)), rune(u32(d, g+4))
			switch {
			case r < start:
				hi = m - 1
			case r > end:
				lo = m + 1
			default:
				gid := u32(d, g+8) + uint32(r-start)
				return gofont.GID(gid), gid != 0
			}
		}
		return 0, false
	}
	if r > 0xFFFF {
		return 0, false
	}
	segs := int(u16(d, 6)) / 2
	ends, starts := 14, 16+2*segs
	deltas, offsets := starts+2*segs, starts+4*segs
	lo, hi := 0, segs-1
	for lo <= hi { // the first segment ending at r or after
		m := (lo + hi) / 2
		if rune(u16(d, ends+2*m)) < r {
			lo = m + 1
		} else {
			hi = m - 1
		}
	}
	if lo >= segs || rune(u16(d, starts+2*lo)) > r {
		return 0, false
	}
	delta, ro := u16(d, deltas+2*lo), int(u16(d, offsets+2*lo))
	var gid uint16
	if ro == 0 {
		gid = uint16(r) + delta
	} else {
		at := offsets + 2*lo + ro + 2*int(uint16(r)-u16(d, starts+2*lo))
		if at+2 > len(d) {
			return 0, false
		}
		if gid = u16(d, at); gid != 0 {
			gid += delta
		}
	}
	return gofont.GID(gid), gid != 0
}

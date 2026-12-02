package pdf

// A CID font's widths (/W and /DW of its descendant, ISO 32000-1 §9.7.4.3),
// for a Type0 font with two-byte codes that are its CIDs (Identity-H or
// Identity-V): without them every glyph of a string was placed where the
// string began, and a line read back to front or twice over.

type cidWidths struct {
	dw    float64
	w     map[int]float64
	ok    bool // a font whose codes this reads (Identity, two bytes)
	known bool // the font has widths of its own (a /W)
}

func (c *cidWidths) width(cid int) float64 {
	if w, ok := c.w[cid]; ok {
		return w
	}
	return c.dw
}

// cidWidthsOf reads f's widths if it is a Type0 font with Identity
// codes; nil otherwise.
func cidWidthsOf(f Font) *cidWidths {
	if f.V.Key("Subtype").Name() != "Type0" {
		return nil
	}
	switch f.V.Key("Encoding").Name() {
	case "Identity-H", "Identity-V":
	default:
		return nil
	}
	d := f.V.Key("DescendantFonts").Index(0)
	if d.IsNull() {
		return nil
	}
	c := &cidWidths{dw: 1000, w: map[int]float64{}, ok: true}
	if dw := d.Key("DW"); !dw.IsNull() {
		c.dw = dw.Float64()
	}
	ws := d.Key("W")
	c.known = ws.Len() > 0
	for i := 0; i < ws.Len(); {
		first := int(ws.Index(i).Int64())
		if i+1 >= ws.Len() {
			break
		}
		if next := ws.Index(i + 1); next.Kind() == Array { // c [w1 w2 ...]
			for k := 0; k < next.Len(); k++ {
				c.w[first+k] = next.Index(k).Float64()
			}
			i += 2
			continue
		}
		if i+2 >= ws.Len() { // c_first c_last w
			break
		}
		last, w := int(ws.Index(i+1).Int64()), ws.Index(i+2).Float64()
		for k := first; k <= last && k-first < 1<<16; k++ {
			c.w[k] = w
		}
		i += 3
	}
	return c
}

package pdf

import "sync"

// fontCache is what is parsed of one font object, once per Reader: its
// encoding (a ToUnicode CMap can be large) and its widths. Without it a
// page's text resolved and re-parsed the font's Widths array at every
// glyph, and its CMap at every Tf: Hope Talks (one font object, many
// short runs) spent 37 of its 40 seconds there.
type fontCache struct {
	encOnce   sync.Once
	enc       TextEncoding
	widthOnce sync.Once
	listed    bool // the font has a Widths array
	first     int
	widths    []float64
}

// font is the font v is, its parsed parts shared with every other use of
// the same object in the document (v indirect); a direct font object is
// parsed as before, at each use.
func (v Value) font() Font {
	if v.r == nil || v.ptr == (objptr{}) {
		return Font{V: v}
	}
	r := v.r
	r.fontsMu.Lock()
	defer r.fontsMu.Unlock()
	if r.fonts == nil {
		r.fonts = map[objptr]*fontCache{}
	}
	c, ok := r.fonts[v.ptr]
	if !ok {
		c = &fontCache{}
		r.fonts[v.ptr] = c
	}
	return Font{V: v, c: c}
}

func (c *fontCache) encoder(f Font) TextEncoding {
	c.encOnce.Do(func() { c.enc = f.getEncoder() })
	return c.enc
}

func (c *fontCache) width(f Font, code int) float64 {
	c.widthOnce.Do(func() {
		w := f.V.Key("Widths")
		if c.listed = w.Len() > 0; !c.listed {
			return
		}
		c.first = f.FirstChar()
		last := f.LastChar()
		for i := 0; i < w.Len() && c.first+i <= last; i++ {
			c.widths = append(c.widths, w.Index(i).Float64())
		}
	})
	if !c.listed {
		return f.width(code) // a standard font's own, or none
	}
	if i := code - c.first; i >= 0 && i < len(c.widths) {
		return c.widths[i]
	}
	return 0
}

// SPDX-License-Identifier: MIT OR GPL-3.0-or-later

package pdfw

import (
	"fmt"

	"golang.org/x/text/encoding/charmap"
)

// StdFont is one of the PDF's standard fonts (Courier, Helvetica,
// Times, each in four styles; ZapfDingbats), which every reader has and
// which are not embedded. Their text is in WinAnsi (code page 1252).
type StdFont struct {
	// Name is its PostScript name ("Helvetica-Bold").
	Name   string
	widths *[256]uint16
	res    string
	obj    int
}

// StdFontNames are the standard fonts' names a document can use.
func StdFontNames() []string { return sortedKeys(stdWidths) }

// StdWidths are a standard font's glyph widths by WinAnsi code, in
// thousandths of the font size; nil if name is none.
func StdWidths(name string) *[256]uint16 { return stdWidths[name] }

// StdFont is the document's standard font named name (one of
// StdFontNames); nil if it is none.
func (d *Document) StdFont(name string) *StdFont {
	w := stdWidths[name]
	if w == nil {
		return nil
	}
	for _, f := range d.stdFonts {
		if f.Name == name {
			return f
		}
	}
	d.nextFont++
	f := &StdFont{Name: name, widths: w, res: fmt.Sprintf("F%d", d.nextFont)}
	d.stdFonts = append(d.stdFonts, f)
	return f
}

// Width is s's width (WinAnsi bytes) in thousandths of the font size.
func (f *StdFont) Width(s string) int {
	w := 0
	for i := 0; i < len(s); i++ {
		w += int(f.widths[s[i]])
	}
	return w
}

func (f *StdFont) write(w *writer) {
	enc := " /Encoding /WinAnsiEncoding"
	if f.Name == "ZapfDingbats" || f.Name == "Symbol" {
		enc = ""
	}
	w.obj(f.obj, fmt.Sprintf("<< /Type /Font /Subtype /Type1 /BaseFont /%s%s >>", f.Name, enc))
}

// WinAnsi is s in code page 1252, what it cannot encode as '?'; and
// whether all could be.
func WinAnsi(s string) (string, bool) {
	enc := charmap.Windows1252.NewEncoder()
	out := make([]byte, 0, len(s))
	ok := true
	for _, r := range s {
		if r < 0x80 {
			out = append(out, byte(r))
			continue
		}
		b, err := enc.Bytes([]byte(string(r)))
		if err != nil || len(b) != 1 {
			out = append(out, '?')
			ok = false
			continue
		}
		out = append(out, b[0])
	}
	return string(out), ok
}

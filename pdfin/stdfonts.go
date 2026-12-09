package pdfin

import (
	"strings"

	"golang.org/x/text/encoding/charmap"

	ipdf "github.com/LaPingvino/lexington/internal/pdf"
	"github.com/LaPingvino/lexington/pdfw"
)

// The PDF's standard fonts (Times, Helvetica, Courier) need not say how
// wide their glyphs are: every reader knows. Without the widths a line's
// end was guessed at Courier's, too far for Times; their metrics are the
// Adobe Core 14's (pdfw has them).

// standardWidth is how wide s is in the standard font named font at size
// points, in inches; 0 if font is not one of them.
func standardWidth(font, s string, size float64) float64 {
	name := strings.ToLower(font)
	if i := strings.IndexByte(name, '+'); i >= 0 { // a subset: ABCDEF+Times-Bold
		name = name[i+1:]
	}
	// the family: the name before its style ("Times-Bold",
	// "Arial,Bold"); another font whose name starts so (Courier Badi,
	// Courier Prime) is not one of them
	base := strings.ReplaceAll(name, " ", "")
	if i := strings.IndexAny(base, "-,"); i >= 0 {
		base = base[:i]
	}
	var family string
	switch strings.TrimSuffix(base, "psmt") {
	case "times", "timesnewroman", "timesroman":
		family = "Times"
	case "helvetica", "arial", "arialmt":
		family = "Helvetica"
	case "courier", "couriernew":
		family = "Courier"
	default:
		return 0
	}
	style := ""
	if strings.Contains(name, "bold") {
		style += "B"
	}
	if strings.Contains(name, "italic") || strings.Contains(name, "oblique") {
		style += "I"
	}
	if size <= 0 {
		size = 12
	}
	t := pdfw.StdWidths(ipdf.StdName(family, style))
	if t == nil {
		return 0
	}
	w := 0.0
	for _, r := range s {
		c := byte('.')
		if r < 0x80 {
			c = byte(r)
		} else if b, ok := charmap.Windows1252.EncodeRune(r); ok && b >= 0x80 {
			c = b
		}
		w += float64(t[c])
	}
	return w / 1000 * size / 72
}

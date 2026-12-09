package pdf

import (
	"strings"

	"github.com/LaPingvino/inquire/pdfw"
)

// The standard fonts (Courier, Helvetica, Times) need not list their
// glyphs' widths: every reader knows them. Without them every glyph of a
// string was drawn where the string began, and a line indented with
// spaces or justified with word spacing (Tw) stood in the wrong place.
// Their metrics are the Adobe Core 14's (pdfw has them).

// standardWidth is the width of the code in the standard font named base
// (a subset's prefix, Arial for Helvetica and Times New Roman for Times
// allowed), in thousandths of the font size; 0 if it is none of them.
func standardWidth(base string, code int) float64 {
	name := strings.ToLower(base)
	if i := strings.IndexByte(name, '+'); i >= 0 {
		name = name[i+1:]
	}
	var family string
	switch {
	case strings.HasPrefix(name, "courier"):
		return 600
	case strings.HasPrefix(name, "times"):
		family = "Times"
	case strings.HasPrefix(name, "helvetica"), strings.HasPrefix(name, "arial"):
		family = "Helvetica"
	default:
		return 0
	}
	if code < 0 || code > 255 {
		return 0
	}
	style := ""
	if strings.Contains(name, "bold") {
		style += "B"
	}
	if strings.Contains(name, "italic") || strings.Contains(name, "oblique") {
		style += "I"
	}
	if code < 32 {
		return 0
	}
	t := pdfw.StdWidths(pdfw.StdName(family, style))
	if t == nil {
		return 0
	}
	return float64(t[code])
}

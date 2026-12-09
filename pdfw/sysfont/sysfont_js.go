//go:build js

package sysfont

// In the browser the PDF writer has no fonts of the computer's to read:
// a character its font lacks has none (fallback.go).

func Glyphs([]rune, bool, string) map[rune]Glyph { return nil }

func Has([]rune) map[rune]bool { return nil }

func SplitFace(face string) (string, int) { return face, 0 }

// Trace writes the fonts looked in (none here).
var Trace bool

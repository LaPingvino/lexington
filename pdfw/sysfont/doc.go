// Package sysfont finds, on the computer, a font for each character a
// document's own fonts have not got: the operating system's own fallback
// first (fontconfig, CoreText, DirectWrite), asked in the text's
// language, then the font folders. It knows nothing of PDFs or of
// Lexington; pdfw's fallback chain asks it.
package sysfont

import "golang.org/x/image/font/sfnt"

// Glyph is where a character's glyph is found: a font, its glyph, and
// its face ("path#index"); the zero Glyph if no font has it.
type Glyph struct {
	Font *sfnt.Font
	GID  sfnt.GlyphIndex
	Face string
}

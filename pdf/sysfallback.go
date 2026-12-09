package pdf

import (
	"os"
	"strings"
	"sync"

	"github.com/LaPingvino/lexington/pdfw"
)

// System fonts as fallbacks at printing time: a character the text's
// font has not got prints in the computer's font for it (sysfont.go
// finds it, in the text's language), embedded beside the text's font and
// subset to what it prints: the text is measured and printed in it, not
// grafted into the text's font.

var sysFiles sync.Map // a face ("path#index") to its *pdfw.FontFile, nil if unreadable

// SystemFont is the computer's font for r in a language (a BCP 47 tag, ""
// the computer's), bold if asked and it has one; nil if none has r (and
// always in the browser).
func SystemFont(r rune, bold bool, lang string) *pdfw.FontFile {
	g, ok := systemGlyphs([]rune{r}, bold, lang)[r]
	if !ok || g.face == "" {
		return nil
	}
	return faceFile(g.face)
}

// faceFile is a face's font file, read once.
func faceFile(face string) *pdfw.FontFile {
	if f, ok := sysFiles.Load(face); ok {
		if ff, ok := f.(*pdfw.FontFile); ok {
			return ff
		}
		return nil
	}
	path, index := splitFace(face)
	var ff *pdfw.FontFile
	if data, err := os.ReadFile(path); err == nil {
		if got, perr := pdfw.ParseFont(data, index); perr == nil {
			ff = got
		}
	}
	sysFiles.Store(face, ff)
	return ff
}

// SystemFallback is a Doc's Fallback from the computer's fonts, in a
// language.
func SystemFallback(lang string) func(r rune, style string) *pdfw.FontFile {
	return func(r rune, style string) *pdfw.FontFile {
		return SystemFont(r, strings.Contains(style, "B"), lang)
	}
}

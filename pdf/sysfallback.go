package pdf

import (
	"os"
	"strings"

	"github.com/LaPingvino/lexington/pdfw"
	"github.com/LaPingvino/lexington/pdfw/sysfont"
)

// System fonts as fallbacks at printing time: a character the text's
// font has not got prints in the computer's font for it (pdfw/sysfont
// finds it, in the text's language), embedded beside the text's font and
// subset to what it prints: the text is measured and printed in it, not
// grafted into the text's font.

func init() {
	if os.Getenv("LEXINGTON_FONT_TRACE") != "" {
		sysfont.Trace = true
	}
}

// SystemFont is the computer's font for r in a language (a BCP 47 tag,
// Lexington's "hekaya", "" the computer's), bold if asked and it has
// one; nil if none has r (and always in the browser).
func SystemFont(r rune, bold bool, lang string) *pdfw.FontFile {
	return sysfont.Font(r, bold, fontLang(lang))
}

// SystemFallback is a Doc's Fallback from the computer's fonts, in a
// language.
func SystemFallback(lang string) func(r rune, style string) *pdfw.FontFile {
	return func(r rune, style string) *pdfw.FontFile {
		return SystemFont(r, strings.Contains(style, "B"), lang)
	}
}

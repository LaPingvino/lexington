package pdf

import (
	"strings"

	"github.com/LaPingvino/lexington/pdfw/sysfont"
	"github.com/LaPingvino/lexington/rules"
)

// The computer's fonts (pdfw/sysfont), asked in a script's language:
// Hekaya's is Arabic.

func systemGlyphs(runes []rune, bold bool, lang string) map[rune]sysGlyph {
	return sysfont.Glyphs(runes, bold, fontLang(lang))
}

func systemHas(runes []rune) map[rune]bool { return sysfont.Has(runes) }

func splitFace(face string) (string, int) { return sysfont.SplitFace(face) }

// fontLang is a language as the computer's fonts are asked in it.
func fontLang(lang string) string {
	if strings.EqualFold(strings.TrimSpace(lang), rules.Hekaya) {
		return "ar"
	}
	return lang
}

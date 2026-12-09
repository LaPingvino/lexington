package pdf

import (
	"os"
	"strings"

	"github.com/LaPingvino/inquire/pdfw/sysfont"

	"github.com/LaPingvino/lexington/rules"
)

func init() {
	if os.Getenv("LEXINGTON_FONT_TRACE") != "" { // (InQuire's is INQUIRE_FONT_TRACE)
		sysfont.Trace = true
	}
}

// fontLang is a script's language as the computer's fonts are asked in
// it (canvas.WithFallback): Hekaya's is Arabic.
func fontLang(lang string) string {
	if strings.EqualFold(strings.TrimSpace(lang), rules.Hekaya) {
		return "ar"
	}
	return lang
}

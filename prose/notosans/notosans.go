// SPDX-License-Identifier: MIT OR GPL-3.0-or-later

// Package notosans is Noto Sans (SIL Open Font License 1.1: OFL.txt) in
// its four styles, as a prose document's PDF text face: the face
// Accolade prints its Markdown documents in (Fyne's own copy there), for
// the command line's. A package of its own, so that what does not print
// with it (the browser build) does not carry it.
package notosans

import (
	_ "embed"

	"github.com/LaPingvino/lexington/prose"
)

var (
	//go:embed NotoSans-Regular.ttf
	regular []byte
	//go:embed NotoSans-Bold.ttf
	bold []byte
	//go:embed NotoSans-Italic.ttf
	italic []byte
	//go:embed NotoSans-BoldItalic.ttf
	boldItalic []byte
)

// Fonts are Noto Sans's four styles.
func Fonts() prose.PDFFonts {
	return prose.PDFFonts{Regular: regular, Bold: bold, Italic: italic, BoldItalic: boldItalic}
}

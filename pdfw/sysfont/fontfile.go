package sysfont

import (
	"os"
	"sync"

	"github.com/LaPingvino/lexington/pdfw"
)

var fontFiles sync.Map // a face ("path#index") to its *pdfw.FontFile, nil if unreadable

// Font is the computer's font for r in a language (a BCP 47 tag, "" the
// computer's), bold if asked and it has one; nil if none has r (and
// always in the browser). For a pdfw.Chain's Fallback, or a writer's.
func Font(r rune, bold bool, lang string) *pdfw.FontFile {
	g, ok := Glyphs([]rune{r}, bold, lang)[r]
	if !ok || g.Face == "" {
		return nil
	}
	return faceFile(g.Face)
}

// faceFile is a face's font file, read once.
func faceFile(face string) *pdfw.FontFile {
	if f, ok := fontFiles.Load(face); ok {
		if ff, ok := f.(*pdfw.FontFile); ok {
			return ff
		}
		return nil
	}
	path, index := SplitFace(face)
	var ff *pdfw.FontFile
	if data, err := os.ReadFile(path); err == nil {
		if got, perr := pdfw.ParseFont(data, index); perr == nil {
			ff = got
		}
	}
	fontFiles.Store(face, ff)
	return ff
}

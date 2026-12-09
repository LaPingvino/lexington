package pdf

import (
	"fmt"
	"slices"

	"github.com/LaPingvino/lexington/lex"
)

// Fallback glyphs (InQuire's canvas.WithFallback) are asked for the
// characters a screenplay prints.

// fallbackRunes are the characters of a screenplay a font may lack: its
// lines' and anything else printed with them (the title page template,
// the rules' words), a superset of what is printed.
func fallbackRunes(s lex.Screenplay, extra ...any) []rune {
	seen := map[rune]bool{}
	add := func(text string) {
		for _, r := range text {
			if r >= 0x80 {
				seen[r] = true
			}
		}
	}
	for _, l := range s {
		add(string(l.Contents))
		add(l.Continued) // the rows printed on its line
	}
	for _, e := range extra {
		add(fmt.Sprintf("%+v", e))
	}
	out := make([]rune, 0, len(seen))
	for r := range seen {
		out = append(out, r)
	}
	slices.Sort(out)
	return out
}

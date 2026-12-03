package pdf_test

import (
	"strings"
	"testing"

	"github.com/LaPingvino/lexington/cli"
	"github.com/LaPingvino/lexington/pdf"
)

// TestDualDialogueUnderTheBlockBand: with colours as a background or a
// marker over the whole block (-colorstyle background|marker -colorscope
// block), the band or marker of a coloured scene covers its dual dialogue
// too, the name printed once included (-dualnames); a scene without a
// colour gets none.
func TestDualDialogueUnderTheBlockBand(t *testing.T) {
	script := "INT. ROOM - DAY [[color blue]]\n\nAnna waits.\n\nBOB\n(IN ESPERANTO)\nSaluton.\n\nBOB ^\n(IN ESPERANTO)\nHello.\n\nANNA\nHi.\n\nAnna leaves.\n\n" +
		"EXT. YARD - DAY\n\nCAT\nMeow.\n\nDOG ^\nWoof.\n"
	for _, c := range []struct {
		style string
		dual  bool
	}{{"background", false}, {"background", true}, {"marker", false}, {"marker", true}} {
		dual := c.dual
		d := whole(t, drawer(t, script, cli.Options{ColorStyle: c.style, ColorScope: "block", DualNames: dual}))
		for _, p := range d.Pages {
			var bands []pdf.Box
			for _, m := range p.Marks {
				if b, ok := m.(pdf.Box); ok && b.Fill && b.Blend == "Multiply" {
					bands = append(bands, b)
				}
			}
			under := func(tx pdf.Text) bool {
				for _, b := range bands {
					if tx.Y > b.Y && tx.Y <= b.Y+b.H+1 && tx.X >= b.X-1 && tx.X+tx.Width <= b.X+b.W+1 {
						return true
					}
				}
				return false
			}
			for _, m := range p.Marks {
				tx, ok := m.(pdf.Text)
				if !ok {
					continue
				}
				w := strings.TrimSpace(tx.Text)
				switch w {
				case "Anna waits.", "BOB", "Saluton.", "(IN ESPERANTO)", "Hello.", "ANNA", "Hi.", "Anna leaves.":
					if !under(tx) {
						t.Errorf("%s, dualnames %v: %q is not under the scene's colour", c.style, dual, w)
					}
				case "CAT", "Meow.", "DOG", "Woof.":
					if under(tx) {
						t.Errorf("%s, dualnames %v: %q outside the block is under a colour", c.style, dual, w)
					}
				}
			}
		}
	}
}

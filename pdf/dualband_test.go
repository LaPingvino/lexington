package pdf_test

import (
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/canvas"
	"github.com/LaPingvino/lexington/cli"
)

// The colour styles and the scope the band test draws in, and names and
// a speech its script has.
const (
	styleBackground, styleMarker, scopeBlock = "background", "marker", "block"
	nameAnna, nameBob, textHi                = "ANNA", "BOB", "Hi."
)

// TestDualDialogueUnderTheBlockBand: with colours as a background or a
// marker over the whole block (-colorstyle background|marker -colorscope
// block), the band or marker of a coloured scene covers its dual dialogue
// too, the name printed once included (-dualnames); a scene without a
// colour gets none.
func TestDualDialogueUnderTheBlockBand(t *testing.T) {
	script := "INT. ROOM - DAY [[color blue]]\n\nAnna waits.\n\nBOB\n(IN ESPERANTO)\nSaluton.\n\n" +
		"BOB ^\n(IN ESPERANTO)\nHello.\n\nANNA\nHi.\n\nAnna leaves.\n\n" +
		"EXT. YARD - DAY\n\nCAT\nMeow.\n\nDOG ^\nWoof.\n"
	for _, c := range []struct {
		style string
		dual  bool
	}{{styleBackground, false}, {styleBackground, true}, {styleMarker, false}, {styleMarker, true}} {
		dual := c.dual
		d := whole(t, drawer(t, script, cli.Options{ColorStyle: c.style, ColorScope: scopeBlock, DualNames: dual}))
		for _, p := range d.Pages {
			var bands []canvas.Box
			for _, m := range p.Marks {
				if b, ok := m.(canvas.Box); ok && b.Fill && b.Blend == "Multiply" {
					bands = append(bands, b)
				}
			}
			under := func(tx canvas.Text) bool {
				for _, b := range bands {
					if tx.Y > b.Y && tx.Y <= b.Y+b.H+1 && tx.X >= b.X-1 && tx.X+tx.Width <= b.X+b.W+1 {
						return true
					}
				}
				return false
			}
			for _, m := range p.Marks {
				tx, ok := m.(canvas.Text)
				if !ok {
					continue
				}
				w := strings.TrimSpace(tx.Text)
				switch w {
				case "Anna waits.", nameBob, "Saluton.", "(IN ESPERANTO)", "Hello.", nameAnna, textHi, "Anna leaves.":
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

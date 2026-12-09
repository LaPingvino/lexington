package pdf_test

import (
	"image/color"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/canvas"
	"github.com/LaPingvino/lexington/cli"
)

// TestDualDialogueTakesTheBlockColour: with colours as text over the
// whole block (-colorstyle text -colorscope block), dual dialogue in a
// coloured scene prints in the scene's colour like the rest of it, with
// and without -dualnames; outside a coloured block it stays black.
func TestDualDialogueTakesTheBlockColour(t *testing.T) {
	script := "INT. ROOM - DAY [[color blue]]\n\nAnna waits.\n\nBOB\nHello.\n\nANNA ^\nHi.\n\n" +
		"EXT. YARD - DAY\n\nCAT\nMeow.\n\nDOG ^\nWoof.\n"
	for _, dual := range []bool{false, true} {
		d := whole(t, drawer(t, script, cli.Options{ColorStyle: "text", ColorScope: "block", DualNames: dual}))
		colour := map[string]color.RGBA{}
		for _, p := range d.Pages {
			for _, m := range p.Marks {
				if tx, ok := m.(canvas.Text); ok {
					colour[strings.TrimSpace(tx.Text)] = tx.Color
				}
			}
		}
		black := color.RGBA{0, 0, 0, 255}
		waits, ok := colour["Anna waits."]
		if !ok || waits == black {
			t.Fatalf("dualnames %v: the action is not coloured (%v): the test sets no colour", dual, waits)
		}
		for _, w := range []string{"BOB", "Hello.", "ANNA", "Hi."} {
			if colour[w] != waits {
				t.Errorf("dualnames %v: %q printed in %v, the block in %v", dual, w, colour[w], waits)
			}
		}
		for _, w := range []string{"CAT", "Meow.", "DOG", "Woof."} {
			if colour[w] != black {
				t.Errorf("dualnames %v: %q outside the block printed in %v", dual, w, colour[w])
			}
		}
	}
}

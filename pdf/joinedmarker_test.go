package pdf_test

import (
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/canvas"
	"github.com/LaPingvino/lexington/cli"
	"github.com/LaPingvino/lexington/rules"
)

// A row printed piece by piece (the speech on its name's line, NAME:
// text) has the marker of its block behind it as any line of the block,
// outside dual dialogue and in its columns.
func TestJoinedRowUnderTheBlockMarker(t *testing.T) {
	conf := rules.TOMLConf{}.WithPresets()
	set := rules.Set{}
	for k, f := range conf.Elements["default"] {
		set[k] = f
	}
	sp := set["speaker"]
	sp.Postfix = ":"
	set["speaker"] = sp
	d := set["dialog"]
	d.Join = rules.JoinIndent
	set["dialog"] = d
	conf.Elements["joined"] = set
	script := "INT. ROOM - DAY [[color blue]]\n\nAnna waits.\n\nBOB\nSaluton.\n\nANNA\nHi.\n\nCAT ^\nPurr.\n"
	o := cli.Options{Conf: &conf, Elements: "joined", ColorStyle: styleMarker, ColorScope: scopeBlock}
	dr := whole(t, drawer(t, script, o))
	for _, p := range dr.Pages {
		var marks []canvas.Box
		for _, m := range p.Marks {
			if b, ok := m.(canvas.Box); ok && b.Fill && b.Blend == "Multiply" {
				marks = append(marks, b)
			}
		}
		for _, m := range p.Marks {
			tx, ok := m.(canvas.Text)
			if !ok {
				continue
			}
			switch w := strings.TrimSpace(tx.Text); w {
			case "Saluton.", textHi, "Purr.":
				under := false
				for _, b := range marks {
					if tx.Y > b.Y && tx.Y <= b.Y+b.H+1 && tx.X >= b.X-1 && tx.X+tx.Width <= b.X+b.W+1 {
						under = true
					}
				}
				if !under {
					t.Errorf("%q, on its name's line, is not under the block's marker", w)
				}
			}
		}
	}
}

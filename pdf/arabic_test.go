package pdf

import (
	"testing"

	"github.com/LaPingvino/inquire/canvas"
	"github.com/LaPingvino/inquire/font"
	"github.com/LaPingvino/lexington/lex"
	"github.com/LaPingvino/lexington/rules"
)

func TestLamAlefMarkOnItsStroke(t *testing.T) {
	pdf := NewDoc("P", "in", "Letter")
	for _, s := range []string{"", "B", "I", "BI"} {
		canvas.AddFont(pdf, "CourierPrime", s, font.GetFont("CourierPrime", s))
	}
	tree := &Tree{PDF: pdf, Rules: rules.Default, Fonts: newFonts(pdf, nil, "")}
	for _, style := range []string{"", "B", "I", "BI"} {
		f := tree.Rules.Get(lex.TypeAction)
		f.Style = style
		_, lines := tree.visualLines(f, "لَا لاَ", true, 6)
		var marks []canvas.PlacedMark
		for _, p := range lines[0] {
			for _, m := range p.Marks {
				if m.Mark == "َ" {
					if r := []rune(p.Text); m.At >= len(r) || r[m.At] != 0xFEFB {
						t.Errorf("%s: the fatha on %+q, want the lam-alef", style, p.Text)
					}
					marks = append(marks, m)
				}
			}
		}
		if len(marks) != 2 {
			t.Fatalf("%s: fathas placed: %+v", style, marks)
		}
		// in visual order: لاَ (the second word) first, at the left
		onAlef, onLam := marks[0], marks[1]
		if onLam.DX < 0.05 || onAlef.DX > -0.05 {
			t.Errorf("%s: the fatha on the lam at %.3f em, on the alef at %.3f em: want the lam's half (> 0.05) and the alef's (< -0.05)",
				style, onLam.DX, onAlef.DX)
		}
	}
}

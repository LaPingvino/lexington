package pdf

import (
	"math"
	"testing"

	"github.com/phpdave11/gofpdf"

	"github.com/LaPingvino/lexington/font"
	"github.com/LaPingvino/lexington/rules"
)

// A format's lines further apart (Spacing) print as the pagination
// counts them: the space between the lines, not after the last.
func TestSpacedLinesAsPrinted(t *testing.T) {
	pdf := gofpdf.New("P", "in", "Letter", "")
	for _, s := range []string{"", "B", "I", "BI"} {
		pdf.AddUTF8FontFromBytes("CourierPrime", s, font.GetFont("CourierPrime", s))
	}
	pdf.SetMargins(1, 1, 1)
	pdf.SetAutoPageBreak(false, 0)
	long := "I never thought it would come to this. We had plans, you know. Big ones. The house by the sea, the boat."
	for _, spacing := range []float64{2, 1.5, 3} {
		set := rules.Set{}
		for k, f := range rules.Default {
			set[k] = f
		}
		d := set["dialog"]
		d.Spacing = spacing
		set["dialog"] = d
		c := set["center"]
		c.Spacing = spacing
		set["center"] = c
		tree := &Tree{PDF: pdf, Rules: set, Fonts: newFonts(pdf, nil, "")}
		for _, key := range []string{"dialog", "center"} {
			for _, text := range []string{"Short.", long, "He says *hello* to **everyone** in _the room_, " + long} {
				pdf.AddPage()
				y := pdf.GetY()
				tree.linePrint(set.Get(key), text)
				got := int(math.Ceil((pdf.GetY()-y)/lineHeight - 1e-6))
				lines := tree.lines(set.Get(key), text, 8.5-set.Get(key).Left-set.Get(key).Right)
				want := tree.height(key, text)
				if got != want || want != spacedHeight(lines, spacing) {
					t.Errorf("%s at %g, %q: prints %d lines, counted %d (%d lines)", key, spacing, text[:min(20, len(text))], got, want, lines)
				}
			}
		}
	}
	if spacedHeight(3, 2) != 5 || spacedHeight(1, 2) != 1 || spacedHeight(3, 1.5) != 4 || spacedHeight(4, 1) != 4 {
		t.Error("spacedHeight")
	}
}

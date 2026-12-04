package pdfin

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LaPingvino/lexington/fountain"
	"github.com/LaPingvino/lexington/lex"
	"github.com/LaPingvino/lexington/pdf"
	"github.com/LaPingvino/lexington/rules"
)

// longSpeech is n sentences of invented speech, in Esperanto or English.
func longSpeech(eo bool, n int) string {
	en := []string{"The kettle sings on the stove and the window fogs over again.", "Nobody in the house remembers who first put it there.",
		"We wait for the bus that never comes on Sundays.", "My aunt counts the spoons twice before she sleeps.",
		"The river is higher than last spring, and colder."}
	if eo {
		en = []string{"La kaldrono kantas sur la forno kaj la fenestro denove nebuliĝas.", "Neniu en la domo memoras, kiu unue metis ĝin tien.",
			"Ni atendas la buson, kiu neniam venas dimanĉe.", "Mia onklino kalkulas la kulerojn dufoje antaŭ ol dormi.",
			"La rivero estas pli alta ol la lastan printempon, kaj pli malvarma."}
	}
	var b []string
	for i := range n {
		b = append(b, en[i%len(en)])
	}
	return strings.Join(b, " ")
}

// A dual dialogue broken over pages reads back as the one dual dialogue
// it was, whatever its columns had again under NAME (CONT'D) (DualContd's
// name, labels or parens), with the name once (DualNames) or not: no
// head repeated in it, no (MORE) left, its columns' rests joined to them.
func TestDualOverPagesRoundTrip(t *testing.T) {
	heads := map[bool][2]string{
		true:  {"BIZIMA (Esperanto)\n(on the phone)", "BIZIMA (English) ^\n(on the phone)"},
		false: {"IVO\n(on the phone)", "PIM ^\n(on the phone)"},
	}
	for _, names := range []bool{true, false} {
		for _, mode := range []lex.DualContd{lex.DualContdName, lex.DualContdLabels, lex.DualContdParens} {
			h := heads[names]
			src := around + "INT. HARBOUR OFFICE - NIGHT\n\nRain against the glass.\n\n" +
				h[0] + "\n" + longSpeech(true, 40) + "\n\n" + h[1] + "\n" + longSpeech(false, 40) +
				"\n\nThe phone goes quiet.\n\n" + around
			orig := fountain.Parse(scenes, strings.NewReader(src))
			file := filepath.Join(t.TempDir(), "dual.pdf")
			w := &pdf.PDFWriter{OutputFile: file, Elements: rules.Default, DualNames: names, DualContd: mode}
			if err := w.Write(nil, orig); err != nil {
				t.Fatal(err)
			}
			pages, err := Pages(file)
			if err != nil {
				t.Fatal(err)
			}
			if len(pages) < 4 {
				t.Fatalf("names %v, %s: %d pages; want the dialogue over pages", names, mode, len(pages))
			}
			got, err := ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			if a, b := fountainOf(t, got), fountainOf(t, orig); a != b {
				t.Errorf("names %v, %s: read back:\n%s\n\nwant:\n%s", names, mode, a, b)
			}
		}
	}
}

// around is a scene of a script around a long dual dialogue (most of a
// script is action and speeches of one column, from which its margins
// are learnt).
var around = func() string {
	var b strings.Builder
	for i := range 6 {
		fmt.Fprintf(&b, "EXT. QUAY %d - DAY\n\nGulls wheel over the boats while the men haul the nets in, slow and steady, "+
			"and the light goes from grey to gold across the water.\n\nDOMINIK\nIt is later than you think. %s\n\n", i+1, longSpeech(false, 3))
	}
	return b.String()
}()

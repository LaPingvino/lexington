package pdfin

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/pdfread"

	"github.com/LaPingvino/lexington/fountain"
	"github.com/LaPingvino/lexington/lex"
	"github.com/LaPingvino/lexington/pdf"
	"github.com/LaPingvino/lexington/rules"
)

// longSpeech is n sentences of invented speech, in Esperanto or English.
func longSpeech(eo bool, n int) string {
	en := []string{"The kettle sings on the stove and the window fogs over again.",
		"Nobody in the house remembers who first put it there.",
		"We wait for the bus that never comes on Sundays.", "My aunt counts the spoons twice before she sleeps.",
		"The river is higher than last spring, and colder."}
	if eo {
		en = []string{"La kaldrono kantas sur la forno kaj la fenestro denove nebuliĝas.",
			"Neniu en la domo memoras, kiu unue metis ĝin tien.",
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
	dualRoundTrip(t, "(on the phone)", 40, 40)
}

// So it does where one column goes on past the page's foot alone, the
// other ended (the left one longer, or the right), and where the
// parenthetical its head has again wraps over lines.
func TestDualOverPagesOneColumn(t *testing.T) {
	dualRoundTrip(t, "(on the phone)", 40, 8)
	dualRoundTrip(t, "(on the phone)", 8, 40)
}

func TestDualOverPagesWrappedParen(t *testing.T) {
	dualRoundTrip(t, "(on the phone to the harbour master, who keeps him waiting while the rain goes on)", 40, 40)
}

// dualRoundTrip prints a dual dialogue of nl and nr sentences a side
// (with paren under each name) in every DualContd mode, with the name
// once or over each column, and reads it back.
func dualRoundTrip(t *testing.T, paren string, nl, nr int) {
	t.Helper()
	heads := map[bool][2]string{
		true:  {"BIZIMA (Esperanto)\n" + paren, "BIZIMA (English) ^\n" + paren},
		false: {"IVO\n" + paren, "PIM ^\n" + paren},
	}
	for _, names := range []bool{true, false} {
		for _, mode := range []lex.DualContd{lex.DualContdName, lex.DualContdLabels, lex.DualContdParens} {
			h := heads[names]
			src := around + "INT. HARBOUR OFFICE - NIGHT\n\nRain against the glass.\n\n" +
				h[0] + "\n" + longSpeech(true, nl) + "\n\n" + h[1] + "\n" + longSpeech(false, nr) +
				"\n\nThe phone goes quiet.\n\n" + around
			orig := fountain.Parse(scenes, strings.NewReader(src))
			file := filepath.Join(t.TempDir(), "dual.pdf")
			w := &pdf.PDFWriter{OutputFile: file, Elements: rules.Default, DualNames: names, DualContd: mode}
			if err := w.Write(nil, orig); err != nil {
				t.Fatal(err)
			}
			pages, err := pdfread.Pages(file)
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
				t.Errorf("%d/%d sentences, names %v, %s: read back:\n%s\n\nwant:\n%s", nl, nr, names, mode, a, b)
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
			"and the light goes from grey to gold across the water.\n\nDOMINIK\nIt is later than you think. %s\n\n"+
			"MARTA\n(pulling her coat closer)\nThen we go home.\n\n", i+1, longSpeech(false, 3))
	}
	return b.String()
}()

// A (MORE) beside a column's last line (the other column going on) is
// none of the column's text.
func TestSideSkipsMore(t *testing.T) {
	s := newSide()
	s.add([]run{at(4.4, "The rain stops.")}, 1.0, 0.19)
	s.add([]run{at(4.9, "(MORE)")}, 1.19, 0.19)
	if len(s.lines) != 1 || s.lines[0].Contents != "The rain stops." {
		t.Errorf("side read as %+v", s.lines)
	}
}

// A parenthetical in a column of dual dialogue goes on over the lines it
// wraps onto, where one of the next few closes it; not one never closed
// (a misread bracket), nor a bracket with no words.
func TestWrappedParen(t *testing.T) {
	for _, c := range []struct {
		p    string
		rest []string
		want bool
	}{
		{"(on the phone to the", []string{"harbour master, who", "keeps him waiting)", "Hello?"}, true},
		{"(waving", []string{"You must be joking,", "surely.", "Come in."}, false},
		{"(J", []string{"<1: II)"}, false},
		{"(on the phone to the", []string{"harbour master", "(aside)"}, false},
		{"(on the phone)", []string{"Hello?"}, false},
	} {
		if got := wrappedParen(c.p, c.rest); got != c.want {
			t.Errorf("wrappedParen(%q, %q) = %v, want %v", c.p, c.rest, got, c.want)
		}
	}
}

// A name again with (CONT'D) at a page's top after dual dialogue, its
// speech at the script's own speech indent under it, is that name's
// speech going on, not one column of the dual: dualGoesOn leaves it.
func TestDualGoesOnNotASpeech(t *testing.T) {
	out := lex.Screenplay{{Type: lex.TypeDualOpen}, {Type: lex.TypeSpeaker, Contents: "IVO"},
		{Type: lex.TypeDialog, Contents: "We left at dawn."}, {Type: lex.TypeDualNext},
		{Type: lex.TypeSpeaker, Contents: "PIM"}, {Type: lex.TypeDialog, Contents: "We did."}, {Type: lex.TypeDualClose}}
	ls := []line{
		ln(1, 9.0, at(2.0, "IVO"), at(4.6, "PIM")),
		ln(1, 9.19, at(2.0, "We left at dawn."), at(4.6, "We did.")),
		ln(2, 1.0, at(3.7, "IVO (CONT'D)")),
		ln(2, 1.19, at(2.0, "And the boat was gone by noon.")),
	}
	owner := []int{1, 2}
	pg := page{margin: 1.5, width: 8.5, step: 0.19, speech: 2.0}
	if j, side, _ := dualGoesOn(ls, 2, out, owner, pg); j != 2 || side != -1 {
		t.Errorf("dualGoesOn = %d, side %d; want the speech left as it is (2, -1)", j, side)
	}
	// at a column's own place, not the speech's, it is that column's rest
	ls[3] = ln(2, 1.19, at(4.6, "And the boat was gone by noon."))
	if j, side, x := dualGoesOn(ls, 2, out, owner, pg); j != 3 || side != 1 || x != 4.6 {
		t.Errorf("dualGoesOn = %d, side %d at %v; want the right column going on (3, 1, 4.6)", j, side, x)
	}
}

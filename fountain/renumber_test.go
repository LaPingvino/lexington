package fountain

import (
	"strings"
	"testing"

	"github.com/LaPingvino/lexington/lex"
	"github.com/LaPingvino/lexington/rules"
)

// strategyScript is a locked script: an A-scene, a gap, two OMITTED
// scenes one after the other, another A-scene and a gap at the end (as
// Accolade's renumber tests have it).
func strategyScript() string {
	o4, _ := OmitScene("INT. D - DAY #4#\n\nDee.\n\n")
	o5, _ := OmitScene("INT. E - DAY #5#\n\nEe.\n\n")
	return "INT. A - DAY #1#\n\nAy.\n\nINT. B - DAY #1A#\n\nBee.\n\nINT. C - DAY #3#\n\nSee.\n\n" + o4 + o5 +
		"INT. F - DAY #6#\n\nEff.\n\nINT. G - DAY #6A#\n\nGee.\n\nINT. H - DAY #9#\n\nAitch.\n\n" +
		"/* Production\nscene numbers: locked, 10A\nnumbered before the lock: 9\n*/\n"
}

// english is the standard language.
var english = rules.DefaultConf().Language("en")

// headsOf is the headings' numbers, an OMITTED one's with O.
func headsOf(text string) string {
	_, body := EndBlocks(text)
	var out []string
	for _, h := range SceneHeads(text[:body], english) {
		n := h.Number
		if h.Omitted() {
			n = "O" + n
		}
		out = append(out, n)
	}
	return strings.Join(out, " ")
}

func TestSceneHeadsSkipOmittedScenes(t *testing.T) {
	text := strategyScript()
	if got, want := headsOf(text), "1 1A 3 O4 O5 6 6A 9"; got != want {
		t.Fatalf("heads %q, want %q", got, want)
	}
	lines := strings.Split(text, "\n")
	_, body := EndBlocks(text)
	for _, h := range SceneHeads(text[:body], english) {
		if lines[h.Line] != h.Text {
			t.Errorf("heading %q on line %d is %q", h.Text, h.Line, lines[h.Line])
		}
	}
}

func TestRenumberText(t *testing.T) {
	for _, c := range []struct {
		name string
		s    lex.RenumberStrategy
		want string
		prod string
	}{
		{"clean", lex.RenumberStrategy{}, "1 2 3 4 5 6", "numbered before the lock: none"},
		{"keep", lex.RenumberStrategy{List: lex.ListKeep, Numbers: "9", Omitted: lex.OmittedKeep},
			"1 2 3 O4 O5 6 7 9", "numbered before the lock: 9"},
		{"letters", lex.RenumberStrategy{KeepLetters: true, Omitted: lex.OmittedPrintRuns},
			"1 1A 2 O4 O5 6 6A 7", "omitted runs: print as one"},
		{"range", lex.RenumberStrategy{Scope: lex.RenumberRange, From: 5, To: 7},
			"1 1A 3 O4 O5 6 7 8", "scene numbers: locked, 10A"},
	} {
		res, bad := RenumberText(strategyScript(), english, c.s)
		if len(bad) > 0 {
			t.Fatalf("%s: %v", c.name, bad)
		}
		if got := headsOf(res.Text); got != c.want {
			t.Errorf("%s: %q, want %q\n%s", c.name, got, c.want, res.Text)
		}
		if !strings.Contains(res.Text, c.prod) {
			t.Errorf("%s: no %q in\n%s", c.name, c.prod, res.Text)
		}
	}
	res, _ := RenumberText(strategyScript(), english, lex.RenumberStrategy{})
	if !strings.Contains(res.Text, "/* Omitted scene\nINT. D - DAY\n") || strings.Contains(res.Text, "/* Omitted 4") {
		t.Errorf("dropped OMITTED scenes not kept as boneyard:\n%s", res.Text)
	}
	backwards := lex.RenumberStrategy{Scope: lex.RenumberRange, From: 3, To: 1}
	if _, bad := RenumberText(strategyScript(), english, backwards); len(bad) != 1 {
		t.Errorf("a backwards range: %v", bad)
	}
	endless := lex.RenumberStrategy{List: lex.ListOnly, Numbers: "1-99"}
	if _, bad := RenumberText(strategyScript(), english, endless); len(bad) != 1 {
		t.Errorf("a list with an end missing: %v", bad)
	}
}

func TestRenumberTextUnlocked(t *testing.T) {
	text := "INT. A - DAY #3#\n\nAy.\n\nINT. B - DAY\n\nBee.\n"
	res, bad := RenumberText(text, english, lex.RenumberStrategy{Omitted: lex.OmittedPrintRuns})
	want := "INT. A - DAY #1#\n\nAy.\n\nINT. B - DAY #2#\n\nBee.\n\n/* Production\nomitted runs: print as one\n*/\n"
	if len(bad) > 0 || res.Text != want {
		t.Errorf("%v %q", bad, res.Text)
	}
}

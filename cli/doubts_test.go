package cli

import (
	"strings"
	"testing"

	"github.com/LaPingvino/lexington/lex"
)

// -doubts list lists a script's import notes by group; -doubts with
// numbers takes those only (-dryrun: says what they would change).
func TestDoubtsCommand(t *testing.T) {
	n := func(d lex.Doubt) string { return "[[" + d.Note() + "]]" }
	word := lex.Doubt{Kind: lex.DoubtProperNoun, Reason: "small capitals hide the case",
		Reading: "martian", Alternatives: []string{"Martian"}}
	paren := lex.Doubt{Kind: lex.DoubtParenCase, Scope: "speeches", Reason: "read as typed",
		Reading: "(Softly)", Alternatives: []string{"(softly)", "(SOFTLY)"}}
	script := "EXT. DOCK - NIGHT\n\nA martian " + n(word) + " ship lands.\n\nTwo martian " + n(word) + " dogs bark.\n\n" +
		"ZED\n(Softly) " + n(paren) + "\nHello.\n"
	p := writeTemp(t, "dock.fountain", script)
	report, err := fixRun(t, "-doubts", "list", flagIn, p)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"3 import notes in 2 groups",
		"proper-noun/martian (2)", "  1. line 3: \"martian\" → \"Martian\"",
		"paren-case/speeches (1)", "  3. line 8: \"(Softly)\" → \"(softly)\" | \"(Softly)\" → \"(SOFTLY)\""} {
		if !strings.Contains(report, want) {
			t.Errorf("no %q in\n%s", want, report)
		}
	}
	if report, err = fixRun(t, "-doubts", "2,3", "-dryrun", flagIn, p); err != nil ||
		!strings.Contains(report, "2. line 5, proper-noun/martian: \"martian\" → \"Martian\"") || readFile(t, p) != script {
		t.Errorf("dry run: %v\n%s", err, report)
	}
	out := p + ".out.fountain"
	if _, err := fixRun(t, "-doubts", "2,3", flagIn, p, flagOut, out); err != nil {
		t.Fatal(err)
	}
	want := "EXT. DOCK - NIGHT\n\nA martian " + n(word) + " ship lands.\n\nTwo Martian dogs bark.\n\n" +
		"ZED\n(softly)\nHello.\n"
	if got := readFile(t, out); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
	if _, err := fixRun(t, "-doubts", "4", flagIn, p, flagOut, out); err == nil {
		t.Error("a note that is not there taken")
	}
}

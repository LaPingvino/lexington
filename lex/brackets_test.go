package lex

import (
	"reflect"
	"testing"
)

// "\[[" is printed double brackets, no note: kept by StripNotes, printed
// without its backslash, passed over by the readers of notes.
func TestPrintedBrackets(t *testing.T) {
	s := `Dark. \[[SFX: a door slams]] Anna [[todo]] wakes.`
	if got := StripNotes(s); got != `Dark. \[[SFX: a door slams]] Anna wakes.` {
		t.Errorf("StripNotes: %q", got)
	}
	if got := Notes(s); !reflect.DeepEqual(got, []string{"todo"}) {
		t.Errorf("Notes: %q", got)
	}
	if got := Unstyled(StripNotes(s)); got != "Dark. [[SFX: a door slams]] Anna wakes." {
		t.Errorf("Unstyled: %q", got)
	}
	if got := Unstyled(`*\[[x]]* \[y`); got != `[[x]] \[y` {
		t.Errorf("Unstyled: %q", got)
	}
	if at := WordAt(s, "door", 0); at != 16 {
		t.Errorf("WordAt door: %d", at)
	}
	if at := WordAt(s, "todo", 0); at != -1 {
		t.Errorf("WordAt in a note: %d", at)
	}
	if got := EscapeNotes(`a [[x]] \[[y]] [[[z]]`); got != `a \[[x]] \[[y]] \[[[z]]` {
		t.Errorf("EscapeNotes: %q", got)
	}
	if got := Notes(`\[[[z]]`); got != nil {
		t.Errorf("Notes after an escape: %q", got)
	}
	if got := SplitRows("\\[[a\nb]]"); len(got) != 2 {
		t.Errorf("SplitRows: %q", got)
	}
	for s, want := range map[string]int{
		"INT. HALL #1# [[red]] [[x]] ": 13, "INT. HALL": -1, "[[x]]": 0,
		`INT. HALL \[[x]]`: -1, `INT. HALL \[[x]] [[y]]`: 16, "[[x]] HALL": -1,
	} {
		if got := EndNotes(s); got != want {
			t.Errorf("EndNotes(%q) = %d, want %d", s, got, want)
		}
	}
}

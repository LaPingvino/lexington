// SPDX-License-Identifier: MIT OR GPL-3.0-or-later

package syntax

import (
	"strings"
	"testing"

	"github.com/LaPingvino/lexington/fountain"
	"github.com/LaPingvino/lexington/rules"
)

func TestClassify(t *testing.T) {
	script := []struct {
		line string
		kind Kind
	}{
		{"Title: The Barn", TitlePage},
		{"Contact:", TitlePage},
		{"    1 Writer's Lane", TitlePage},
		{"", Empty},
		{"FADE IN:", Action},
		{"", Empty},
		{"INT. BARN - DAY", SceneHeading},
		{"", Empty},
		{"Rain hammers the roof.", Action},
		{"", Empty},
		{"                                     JOHN (V.O.)", Character},
		{"                               (beat)", Parenthetical},
		{"                         It's coming.", Dialogue},
		{"", Empty},
		{"[[remember the dog]]", Note},
		{"# Act One", Section},
		{"= John finds out.", Synopsis},
		{"===", PageBreak},
		{"> THE END <", Centered},
		{"", Empty},
		{"CUT TO:", Transition},
		{"", Empty},
		{"> FADE OUT.", Transition},
		{"", Empty},
		{".FLASHBACK", SceneHeading},
		{"", Empty},
		{"BANG!", Action},
		{"", Empty},
		{"MARY", Action}, // no dialogue after it: action in all caps
	}
	var lines []string
	for _, l := range script {
		lines = append(lines, l.line)
	}
	got := Classify(lines)
	for i, l := range script {
		if got[i] != l.kind {
			t.Errorf("line %d %q: kind %d, want %d", i, l.line, got[i], l.kind)
		}
	}
}

func TestNoTitlePage(t *testing.T) {
	got := Classify(strings.Split("INT. LAB: NIGHT\n\nJOHN\nHi.", "\n"))
	want := []Kind{SceneHeading, Empty, Character, Dialogue}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("line %d: %d, want %d", i, got[i], want[i])
		}
	}
}

func TestClassifyTyping(t *testing.T) {
	lines := []string{"Anna waits.", "", "ANNA", "", "BRAM enters."}
	if k := ClassifyTyping(lines, nil, 3); k[2] != Character || k[3] != Dialogue {
		t.Errorf("after a name: %v", k)
	}
	if k := ClassifyTyping(lines, nil, 1); k[2] != Action {
		t.Errorf("elsewhere: %v", k)
	}
	lines = []string{"ANNA", "Hi.", ""}
	if k := ClassifyTyping(lines, nil, 2); k[2] != Empty {
		t.Errorf("after dialogue: %v", k)
	}
}

// Lyrics (~) are sung, under a name or on their own, and dialogue goes on
// after them.
func TestLyrics(t *testing.T) {
	kinds := ClassifyWith([]string{"ANNA", "~Who took the biscuit?", "~Who? Who?", "Not me.", "", "~La la la"}, nil)
	want := []Kind{Character, Lyrics, Lyrics, Dialogue, Empty, Lyrics}
	for i, k := range want {
		if kinds[i] != k {
			t.Errorf("line %d: %v, want %v", i, kinds[i], k)
		}
	}
}

// Scripts without capitals count as small letters: a cue in Hebrew or
// Arabic is marked with @.
func TestUncasedCues(t *testing.T) {
	kinds := ClassifyWith([]string{"سارة", "مرحبا", "", "@سارة", "مرحبا", "", "SARA (V.O.)", "Hi."}, nil)
	if kinds[0] == Character || kinds[3] != Character || kinds[6] != Character {
		t.Errorf("cues: %v", kinds)
	}
}

// The four points where Fountain's spec is stricter than a quick reading
// (and Lexington before 1.19): as Lexington reads them now.
func TestSpecBlankLines(t *testing.T) {
	for _, c := range []struct {
		lines []string
		kinds []Kind
	}{
		{[]string{"Bob waits.", "INT. HOUSE - DAY"}, []Kind{Action, Action}},
		{[]string{"Bob waits.", "BOB", "Hello."}, []Kind{Action, Action, Action}},
		{[]string{"Bob waits.", "", "cut to:", ""}, []Kind{Action, Empty, Action, Empty}},
		{[]string{"Bob waits.", "", "CUT TO:", "INT. HOUSE"}, []Kind{Action, Empty, Action, Action}}, // (Lexington: a name)
		{[]string{"Bob waits.", "", "CUT TO:", "", "INT. HOUSE"}, []Kind{Action, Empty, Transition, Empty, SceneHeading}},
		{[]string{"BOB", "Hello.", "  ", "Goodbye."}, []Kind{Character, Dialogue, Dialogue, Dialogue}},
		{[]string{"BOB", "Hello.", "  ", "INT. HOUSE"}, []Kind{Character, Dialogue, Dialogue, Dialogue}},
		{[]string{"Bob waits.", "  ", "BOB", "Hello."}, []Kind{Action, Empty, Character, Dialogue}},
		{[]string{"BOB", "INT. HOUSE", "", ".INSIDE"}, []Kind{Character, Dialogue, Empty, SceneHeading}},
		{[]string{"BOB", ".INT. HOUSE"}, []Kind{Character, SceneHeading}},
	} {
		got := Classify(c.lines)
		for i := range c.lines {
			if got[i] != c.kinds[i] {
				t.Errorf("%q: line %d is %d, want %d", c.lines, i, got[i], c.kinds[i])
				break
			}
		}
	}
}

// A note on a line is not its element's text: a cue, a parenthetical
// with an import note after it are a cue and a parenthetical still.
func TestNoteOnTheLine(t *testing.T) {
	lines := []string{
		"INT. HARBOUR - NIGHT", "",
		`FURHMANN [[import name-variant: a name a letter off FUHRMANN — "FURHMANN" → "FUHRMANN"]]`,
		`(in German) [[import paren-case/speeches: read as typed — "(in German)" → "(IN GERMAN)"]]`,
		"Dann warten wir.", "",
		"[[a note of its own]]",
	}
	want := []Kind{SceneHeading, Empty, Character, Parenthetical, Dialogue, Empty, Note}
	for _, got := range [][]Kind{Classify(lines), ClassifyIn(lines, nil, fountain.NewDialect(rules.Words(nil)))} {
		for i := range want {
			if got[i] != want[i] {
				t.Errorf("line %d %q: kind %d, want %d", i, lines[i], got[i], want[i])
			}
		}
	}
}

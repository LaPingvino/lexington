// SPDX-License-Identifier: MIT OR GPL-3.0-or-later

package syntax

import (
	"strings"
	"testing"

	isyntax "github.com/LaPingvino/inquire/syntax"
	"github.com/LaPingvino/lexington/fountain"
	"github.com/LaPingvino/lexington/rules"
)

func TestClassify(t *testing.T) {
	script := []struct {
		line string
		kind isyntax.Kind
	}{
		{"Title: The Barn", TitlePage},
		{"Contact:", TitlePage},
		{"    1 Writer's Lane", TitlePage},
		{"", isyntax.Empty},
		{"FADE IN:", isyntax.Action},
		{"", isyntax.Empty},
		{"INT. BARN - DAY", SceneHeading},
		{"", isyntax.Empty},
		{"Rain hammers the roof.", isyntax.Action},
		{"", isyntax.Empty},
		{"                                     JOHN (V.O.)", Character},
		{"                               (beat)", Parenthetical},
		{"                         It's coming.", Dialogue},
		{"", isyntax.Empty},
		{"[[remember the dog]]", Note},
		{"# Act One", Section},
		{"= John finds out.", Synopsis},
		{"===", PageBreak},
		{"> THE END <", Centered},
		{"", isyntax.Empty},
		{"CUT TO:", Transition},
		{"", isyntax.Empty},
		{"> FADE OUT.", Transition},
		{"", isyntax.Empty},
		{".FLASHBACK", SceneHeading},
		{"", isyntax.Empty},
		{"BANG!", isyntax.Action},
		{"", isyntax.Empty},
		{"MARY", isyntax.Action}, // no dialogue after it: action in all caps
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
	want := []isyntax.Kind{SceneHeading, isyntax.Empty, Character, Dialogue}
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
	if k := ClassifyTyping(lines, nil, 1); k[2] != isyntax.Action {
		t.Errorf("elsewhere: %v", k)
	}
	lines = []string{"ANNA", "Hi.", ""}
	if k := ClassifyTyping(lines, nil, 2); k[2] != isyntax.Empty {
		t.Errorf("after dialogue: %v", k)
	}
}

// Lyrics (~) are sung, under a name or on their own, and dialogue goes on
// after them.
func TestLyrics(t *testing.T) {
	kinds := ClassifyWith([]string{"ANNA", "~Who took the biscuit?", "~Who? Who?", "Not me.", "", "~La la la"}, nil)
	want := []isyntax.Kind{Character, Lyrics, Lyrics, Dialogue, isyntax.Empty, Lyrics}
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
	type ks = []isyntax.Kind
	act, emp := isyntax.Action, isyntax.Empty
	for _, c := range []struct {
		lines []string
		kinds []isyntax.Kind
	}{
		{[]string{"Bob waits.", "INT. HOUSE - DAY"}, ks{act, act}},
		{[]string{"Bob waits.", "BOB", "Hello."}, ks{act, act, act}},
		{[]string{"Bob waits.", "", "cut to:", ""}, ks{act, emp, act, emp}},
		{[]string{"Bob waits.", "", "CUT TO:", "INT. HOUSE"}, ks{act, emp, act, act}}, // (Lexington: a name)
		{[]string{"Bob waits.", "", "CUT TO:", "", "INT. HOUSE"}, ks{act, emp, Transition, emp, SceneHeading}},
		{[]string{"BOB", "Hello.", "  ", "Goodbye."}, ks{Character, Dialogue, Dialogue, Dialogue}},
		{[]string{"BOB", "Hello.", "  ", "INT. HOUSE"}, ks{Character, Dialogue, Dialogue, Dialogue}},
		{[]string{"Bob waits.", "  ", "BOB", "Hello."}, ks{act, emp, Character, Dialogue}},
		{[]string{"BOB", "INT. HOUSE", "", ".INSIDE"}, ks{Character, Dialogue, emp, SceneHeading}},
		{[]string{"BOB", ".INT. HOUSE"}, ks{Character, SceneHeading}},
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
	want := []isyntax.Kind{SceneHeading, isyntax.Empty, Character, Parenthetical, Dialogue, isyntax.Empty, Note}
	for _, got := range [][]isyntax.Kind{Classify(lines), ClassifyIn(lines, nil, fountain.NewDialect(rules.Words(nil)))} {
		for i := range want {
			if got[i] != want[i] {
				t.Errorf("line %d %q: kind %d, want %d", i, lines[i], got[i], want[i])
			}
		}
	}
}

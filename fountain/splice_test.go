package fountain

import (
	"strings"
	"testing"

	"github.com/LaPingvino/lexington/lex"
	"github.com/LaPingvino/lexington/rules"
)

// A cue or a heading spliced in right under a speech gets the blank line
// before it that it needs there (within a speech its @ or . is text),
// counted with its rows; one after a blank line, or under action, gets
// none; the rows after the edit read as the edit leaves them.
func TestSpliceUnderSpeech(t *testing.T) {
	lang := rules.Words(en)
	text := "INT. ROOM - DAY\n\nBOB\nHello.\nANNA\nHi.\n\nThe end.\n"
	speaker := lex.Line{Type: lex.TypeSpeaker, Contents: "ANNA"}
	for _, c := range []struct {
		name  string
		edit  RowEdit
		want  string
		count int
	}{
		{"a cue under a speech", RowEdit{From: 4, To: 5, Rows: lex.Screenplay{speaker}},
			"speaker: BOB\ndialog: Hello.\nspeaker: ANNA\ndialog: Hi.\naction: The end.", 2},
		{"a cue and its speech in place of a line", RowEdit{From: 4, To: 6, Rows: lex.Screenplay{speaker,
			{Type: lex.TypeDialog, Contents: "Hi."}}},
			"speaker: BOB\ndialog: Hello.\nspeaker: ANNA\ndialog: Hi.\naction: The end.", 3},
		{"a heading under a speech", RowEdit{From: 4, To: 5, Rows: lex.Screenplay{{Type: lex.TypeScene,
			Contents: "INT. HALL - DAY"}}},
			"speaker: BOB\ndialog: Hello.\nscene: INT. HALL - DAY\naction: Hi.\naction: The end.", 2},
		{"dialogue under a speech", RowEdit{From: 4, To: 5, Rows: lex.Screenplay{{Type: lex.TypeDialog,
			Contents: "@noon"}}},
			"speaker: BOB\ndialog: Hello.\ndialog: @noon\ndialog: Hi.\naction: The end.", 1},
		{"a cue after a blank line", RowEdit{From: 2, To: 3, Rows: lex.Screenplay{{Type: lex.TypeSpeaker,
			Contents: "ROB"}}},
			"speaker: ROB\ndialog: Hello.\ndialog: ANNA\ndialog: Hi.\naction: The end.", 1},
		{"a cue under a lyric in a speech", RowEdit{From: 3, To: 4, Rows: lex.Screenplay{
			{Type: lex.TypeLyrics, Contents: "la la"}, speaker}},
			"speaker: BOB\nlyrics: la la\nspeaker: ANNA\ndialog: ANNA\ndialog: Hi.\naction: The end.", 3},
	} {
		got, counts := SpliceLines(text, lang, []RowEdit{c.edit})
		if r := rowsOf(ParseIn(lang, strings.NewReader(got))); r != "scene: INT. ROOM - DAY\n"+c.want {
			t.Errorf("%s:\n%s\nread:\n%s", c.name, got, r)
		}
		if len(counts) != 1 || counts[0] != c.count {
			t.Errorf("%s: counts %v, want %d:\n%s", c.name, counts, c.count, got)
		}
		spareMarks(t, got, en)
	}
}

// A two-speakers doubt taken that splits a speech (a name read as a
// line of it): the name reads as a cue, its line as its speech.
func TestApplyDoubtSplitsSpeech(t *testing.T) {
	lang := rules.Words(en)
	d := lex.Doubt{Kind: lex.DoubtTwoSpeakers, Reason: "a name inside a speech", Rows: true,
		Reading:      lex.RowsText(lex.Screenplay{{Type: lex.TypeDialog, Contents: "ANNA"}}),
		Alternatives: []string{lex.RowsText(lex.Screenplay{{Type: lex.TypeSpeaker, Contents: "ANNA"}})}}
	text := "INT. ROOM - DAY\n\nBOB\nHello.\nANNA [[" + d.Note() + "]]\nHi.\n\nThe end.\n"
	ds := Doubts(text)
	if len(ds) != 1 {
		t.Fatalf("%d doubts", len(ds))
	}
	got, err := ApplyDoubt(text, lang, ds[0], 0)
	if err != nil {
		t.Fatal(err)
	}
	want := "scene: INT. ROOM - DAY\nspeaker: BOB\ndialog: Hello.\nspeaker: ANNA\ndialog: Hi.\naction: The end."
	if r := rowsOf(ParseIn(lang, strings.NewReader(got))); r != want {
		t.Errorf("written:\n%s\nread:\n%s", got, r)
	}
}

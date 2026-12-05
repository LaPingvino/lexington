package fountain

import (
	"bytes"
	"fmt"
	"strings"
	"testing"

	"github.com/LaPingvino/lexington/lex"
)

// Every element whose text Fountain would read as another one is written
// so that it reads back as itself: a cue that starts with a mark or
// looks like a transition, action in capitals or starting with a mark,
// a heading without a scene word, a centred line, lyrics, a line that
// starts as a boneyard or a note would; written, read back the same.
// (Not: a heading that starts with a dot, which ".." makes action; a
// transition or a centred line not in capitals, which the reading puts
// in capitals.)
func TestEscapedRoundTrip(t *testing.T) {
	starts := []string{".", "..", "!", "@", "~", "=", "#", ">", "<", "/*", "*/", "[[x]] ", "===", "^", "(", // marks
		`\`, `\#`, // a backslash
		"INT. ", "CUT TO:"} // and words
	var cases []lex.Screenplay
	speech := func(cue, dialog string) lex.Screenplay {
		return lex.Screenplay{{Type: lex.TypeSpeaker, Contents: cue}, {Type: lex.TypeDialog, Contents: dialog}}
	}
	for _, s := range starts {
		cases = append(cases,
			lex.Screenplay{{Type: lex.TypeAction, Contents: s + "JIMMY"}},
			lex.Screenplay{{Type: lex.TypeAction, Contents: s + "the door opens."}},
			speech(s+"JIMMY", "Hi."),
			speech("BOB", s+"hi there."),
			lex.Screenplay{{Type: lex.TypeScene, Contents: strings.TrimLeft(s, ".") + "HALL"}},
			lex.Screenplay{{Type: lex.TypeTrans, Contents: s + "CUT TO:"}},
			lex.Screenplay{{Type: lex.TypeCenter, Contents: s + "THE END"}},
			lex.Screenplay{{Type: lex.TypeLyrics, Contents: s + "la la"}},
		)
	}
	cases = append(cases,
		speech("CUT TO:", "Hi."), speech("FADE TO:", "Hi."), speech("INT. HALL", "Hi."),
		lex.Screenplay{{Type: lex.TypeAction, Contents: "CUT TO:"}},
		lex.Screenplay{{Type: lex.TypeAction, Contents: "INT. HALL - DAY"}},
		lex.Screenplay{{Type: lex.TypeAction, Contents: "BANG"}, {Type: lex.TypeAction, Contents: "It falls."}},
		lex.Screenplay{{Type: lex.TypeScene, Contents: "THE HALL"}},
		lex.Screenplay{{Type: lex.TypeTrans, Contents: "FADE OUT."}},
		// a backslash escaped; . and @ text within a speech
		speech("BOB", `\#3 on the list.`), speech("BOB", `\ two`), speech("BOB", `\\ two`),
		speech("BOB", `\*not\* italic`), speech("BOB", "@noon, then."), speech("BOB", ".22 calibre."),
		lex.Screenplay{{Type: lex.TypeAction, Contents: `\#3 on the list.`}},
		// a speech goes on after a lyric within it; a cue or a heading
		// right under a speech gets its blank line
		append(speech("BOB", "Hi."), lex.Line{Type: lex.TypeLyrics, Contents: "la la la"},
			lex.Line{Type: lex.TypeDialog, Contents: "Back to talk."}),
		append(speech("BOB", "Hi."), lex.Line{Type: lex.TypeLyrics, Contents: "la la la"},
			lex.Line{Type: lex.TypeAction, Contents: "He stops."}),
		append(speech("BOB", "Hi."), lex.Line{Type: lex.TypeLyrics, Contents: "la la la"},
			lex.Line{Type: lex.TypeSpeaker, Contents: "ANNA"}, lex.Line{Type: lex.TypeDialog, Contents: "Stop."}),
		append(speech("BOB", "Hi."), lex.Line{Type: lex.TypeScene, Contents: "INT. HALL - DAY"}),
		append(speech("BOB", "Hi."), lex.Line{Type: lex.TypeScene, Contents: "THE HALL"}),
	)
	scenes := []string{"INT", "EXT"}
	for _, c := range cases {
		in := append(lex.Screenplay{{Type: lex.TypeScene, Contents: "INT. ROOM - DAY"}, {Type: lex.TypeEmpty}}, c...)
		in = append(in, lex.Line{Type: lex.TypeEmpty}, lex.Line{Type: lex.TypeAction, Contents: "The end */ of it."},
			lex.Line{Type: lex.TypeEmpty}, lex.Line{Type: lex.TypeSpeaker, Contents: "ANNA"},
			lex.Line{Type: lex.TypeDialog, Contents: "Bye."})
		var b bytes.Buffer
		if err := (&FountainWriter{SceneConfig: scenes}).Write(&b, in); err != nil {
			t.Fatal(err)
		}
		got := Parse(scenes, strings.NewReader(b.String()))
		if a, w := rowsOf(got), rowsOf(in); a != w {
			t.Errorf("%s\nwritten:\n%s\nread back:\n%s", rowsOf(c), b.String(), a)
		}
		spareMarks(t, b.String(), scenes)
	}
}

// spareMarks fails for each force mark in text that the reading does
// not need: without it, text reads the same.
func spareMarks(t *testing.T, text string, scenes []string) {
	t.Helper()
	want := rowsOf(Parse(scenes, strings.NewReader(text)))
	lines := strings.Split(text, "\n")
	for i, l := range lines {
		n := 0
		switch {
		case strings.HasPrefix(l, "> ") && !strings.HasSuffix(l, "<"):
			n = 2
		case l != "" && strings.ContainsRune("@.!\\", rune(l[0])) && !strings.HasPrefix(l, ".."):
			n = 1
		}
		if n == 0 {
			continue
		}
		try := append([]string(nil), lines...)
		try[i] = l[n:]
		if rowsOf(Parse(scenes, strings.NewReader(strings.Join(try, "\n")))) == want {
			t.Errorf("a mark the reading does not need, line %d %q:\n%s", i+1, l, text)
		}
	}
}

// A mark put back for a line that another mark then made read right is
// taken off again: dual dialogue, a cue right under a speech, action
// right under the next (as an import gives them, no blank line between).
func TestNoSpareMarks(t *testing.T) {
	scenes := []string{"INT", "EXT"}
	in := lex.Screenplay{
		{Type: lex.TypeScene, Contents: "INT. ROOM - DAY"}, {Type: lex.TypeEmpty},
		{Type: lex.TypeAction, Contents: "Bartek waits."}, {Type: lex.TypeEmpty},
		{Type: lex.TypeDualOpen},
		{Type: lex.TypeSpeaker, Contents: "BARTEK"}, {Type: lex.TypeDialog, Contents: "Kiel vi kreskis!"},
		{Type: lex.TypeDualNext},
		{Type: lex.TypeSpeaker, Contents: "BARTEK"}, {Type: lex.TypeDialog, Contents: "How you have grown!"},
		{Type: lex.TypeDualClose},
		{Type: lex.TypeDualOpen},
		{Type: lex.TypeSpeaker, Contents: "AMOS"}, {Type: lex.TypeDialog, Contents: "Morta."},
		{Type: lex.TypeDualNext},
		{Type: lex.TypeSpeaker, Contents: "AMOS"}, {Type: lex.TypeDialog, Contents: "Dead."},
		{Type: lex.TypeDualClose},
		{Type: lex.TypeAction, Contents: "BARTEK's joy gives way."}, {Type: lex.TypeEmpty},
		{Type: lex.TypeSpeaker, Contents: "ZAMENHOF"}, {Type: lex.TypeDialog, Contents: "Yes."},
		{Type: lex.TypeSpeaker, Contents: "BOURLET"}, {Type: lex.TypeDialog, Contents: "No."},
		{Type: lex.TypeAction, Contents: "ZAMENHOF is touched."},
	}
	var b bytes.Buffer
	if err := (&FountainWriter{SceneConfig: scenes}).Write(&b, in); err != nil {
		t.Fatal(err)
	}
	if got, want := rowsOf(Parse(scenes, strings.NewReader(b.String()))), rowsOf(in); got != want {
		t.Fatalf("written:\n%s\nread back:\n%s", b.String(), got)
	}
	spareMarks(t, b.String(), scenes)
}

func rowsOf(s lex.Screenplay) string {
	var out []string
	for _, l := range s {
		if l.Type != lex.TypeEmpty {
			out = append(out, fmt.Sprintf("%s: %s", l.Type, l.Contents))
		}
	}
	return strings.Join(out, "\n")
}

// A /* that no */ closes opens no boneyard: the line and the cues after
// it read as they are. One that is closed does; rows of a boneyard left
// open are written closed, so they read back as a boneyard.
func TestStrayBoneyard(t *testing.T) {
	scenes := []string{"INT", "EXT"}
	s := Parse(scenes, strings.NewReader("INT. A - DAY\n\n/* not yet, he says.\n\nBOB\nHi.\n"))
	if got := rowsOf(s); got != "scene: INT. A - DAY\naction: /* not yet, he says.\nspeaker: BOB\ndialog: Hi." {
		t.Errorf("stray /*:\n%s", got)
	}
	open := lex.Screenplay{{Type: lex.TypeAction, Contents: "Rain."}, {Type: lex.TypeEmpty},
		{Type: TypeBoneyard, Contents: "/* old"}, {Type: TypeBoneyard, Contents: "scene"}, {Type: lex.TypeEmpty},
		{Type: lex.TypeSpeaker, Contents: "BOB"}, {Type: lex.TypeDialog, Contents: "Hi."}}
	var b bytes.Buffer
	if err := (&FountainWriter{SceneConfig: scenes}).Write(&b, open); err != nil {
		t.Fatal(err)
	}
	want := "action: Rain.\nboneyard: /* old\nboneyard: scene\nboneyard: */\nspeaker: BOB\ndialog: Hi."
	if got := rowsOf(Parse(scenes, strings.NewReader(b.String()))); got != want {
		t.Errorf("written:\n%s\nread back:\n%s", b.String(), got)
	}
}

// A speech's line that starts with a mark is written with it escaped
// (\#), and read back without the backslash; a backslash before
// anything else is text ("\*" emphasis's escape).
func TestEscapedSpeech(t *testing.T) {
	s := Parse([]string{"INT"}, strings.NewReader("BOB\n\\#3 is mine.\n\\*not\\* italic\n\n\\.5 seconds, he says.\n"))
	want := "speaker: BOB\ndialog: #3 is mine.\ndialog: \\*not\\* italic\naction: .5 seconds, he says."
	if got := rowsOf(s); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

// Within a speech (no blank line since its cue): a leading \\ is one
// backslash; . and @ are text; a lyric keeps the speech going, where
// action (!) and a synopsis (=) end it. A lyric outside a speech does
// not start one.
func TestSpeechText(t *testing.T) {
	for _, c := range []struct{ text, want string }{
		{"BOB\n\\\\#3 is mine.\n\\\\ two\n", "speaker: BOB\ndialog: \\#3 is mine.\ndialog: \\ two"},
		{"BOB\n@noon.\n.22 calibre.\n", "speaker: BOB\ndialog: @noon.\ndialog: .22 calibre."},
		{"BOB\n~la la la\nBack to talk.\n", "speaker: BOB\nlyrics: la la la\ndialog: Back to talk."},
		{"BOB\nHi.\n~la la la\n(softly)\nBack.\n",
			"speaker: BOB\ndialog: Hi.\nlyrics: la la la\nparen: (softly)\ndialog: Back."},
		{"BOB\nHi.\n!He stops.\nAnd waits.\n", "speaker: BOB\ndialog: Hi.\naction: He stops.\naction: And waits."},
		{"BOB\nHi.\n= a synopsis\nAnd waits.\n", "speaker: BOB\ndialog: Hi.\nsynopse: a synopsis\naction: And waits."},
		{"Rain.\n\n~la la la\nAnd waits.\n", "action: Rain.\nlyrics: la la la\naction: And waits."},
		{"BOB\nHi.\n\n.22 calibre.\n", "speaker: BOB\ndialog: Hi.\nscene: 22 calibre."},
	} {
		if got := rowsOf(Parse([]string{"INT"}, strings.NewReader(c.text))); got != c.want {
			t.Errorf("%q:\ngot:\n%s\nwant:\n%s", c.text, got, c.want)
		}
	}
}

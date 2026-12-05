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
	starts := []string{".", "..", "!", "@", "~", "=", "#", ">", "<", "/*", "*/", "[[x]] ", "===", "^", "(", "INT. ", "CUT TO:"}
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
	}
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

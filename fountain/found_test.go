package fountain

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/LaPingvino/lexington/lex"
	"github.com/LaPingvino/lexington/rules"
)

// Printed double brackets ("\[[") read as text where they stand, in
// action and in a speech, are written back as they are, and printed
// without the backslash.
func TestPrintedBracketsRoundTrip(t *testing.T) {
	for _, text := range []string{
		"INT. HOUSE - DAY\n\nDark. \\[[SFX: a door slams]] [[todo]]\n\nAnna wakes.\n",
		"INT. HOUSE - DAY\n\n\\[[SFX: a door slams]]\n\nAnna wakes.\n",
		"INT. HOUSE - DAY\n\nBOB\n\\[[SFX: a door slams]]\nWho's there?\n",
		"INT. HOUSE - DAY\n\nBOB\nWho's there? \\[[a\nknock]]\n\nAnna wakes.\n",
	} {
		rows := Parse(Scene, strings.NewReader(text))
		var b bytes.Buffer
		if err := (&FountainWriter{SceneConfig: Scene}).Write(&b, rows); err != nil {
			t.Fatal(err)
		}
		again := Parse(Scene, strings.NewReader(b.String()))
		if a, w := rowsOf(again), rowsOf(rows); a != w {
			t.Errorf("%q written:\n%s\nread back:\n%s\nwas\n%s", text, b.String(), a, w)
		}
		printed := ""
		for _, l := range lex.Printable(rows, nil) {
			printed += lex.Unstyled(l.Contents) + "\n"
		}
		if !strings.Contains(printed, "[[") || strings.Contains(printed, `\[[`) || strings.Contains(printed, "todo") {
			t.Errorf("%q printed:\n%s", text, printed)
		}
	}
	// the speech goes on over the printed line
	rows := Parse(Scene, strings.NewReader("BOB\n\\[[SFX: a door slams]]\nWho's there?\n"))
	if rows[1].Type != lex.TypeDialog || rows[1].Contents != `\[[SFX: a door slams]]` {
		t.Errorf("rows %v", rows)
	}
}

// A note that reads as a sound or music cue is offered as printed text,
// found or noted; other notes are not, nor one only in capitals.
func TestNotesMeantPrinted(t *testing.T) {
	text := "INT. HOUSE - DAY [[blue]]\n\n[[SFX: a door slams]]\n\n" +
		"Anna wakes. [[Music swells]] [[check this]]\n\n[[SOUND: THUNDER]] [[TODO FIX THIS]] [[TODO]]\n"
	ds := NotesMeantPrinted(text)
	var got []string
	for _, d := range ds {
		got = append(got, d.Reading)
		if d.Kind != lex.DoubtNoteText || d.At != d.End || d.Alternatives[0] != `\`+d.Reading {
			t.Errorf("doubt %+v", d)
		}
	}
	if want := "[[SFX: a door slams]]|[[Music swells]]|[[SOUND: THUNDER]]"; strings.Join(got, "|") != want {
		t.Fatalf("found %q, want %q", got, want)
	}
	if ds[1].Line != 5 {
		t.Errorf("line %d", ds[1].Line)
	}
	lang := rules.Words(Scene)
	// taken as found
	one, err := ApplyDoubt(text, lang, ds[1], 0)
	if err != nil || !strings.Contains(one, `Anna wakes. \[[Music swells]] [[check this]]`) {
		t.Errorf("applied %v:\n%s", err, one)
	}
	if again, dropErr := DropDoubt(text, ds[1]); dropErr != nil || again != text {
		t.Errorf("dropped %v:\n%s", dropErr, again)
	}
	if _, staleErr := ApplyDoubt(text[1:], lang, ds[1], 0); !errors.Is(staleErr, ErrStale) {
		t.Errorf("stale: %v", staleErr)
	}
	// noted, read back and taken
	noted := NoteDoubts(text, ds)
	read := Doubts(noted)
	if len(read) != 3 {
		t.Fatalf("noted doubts %+v in\n%s", read, noted)
	}
	if got := lex.StripNotes(noted); got != lex.StripNotes(text) {
		t.Errorf("the notes change the text:\n%s", got)
	}
	take := map[int]int{}
	for _, d := range read {
		take[d.At] = 0
	}
	all, err := ApplyDoubts(noted, lang, take)
	if err != nil {
		t.Fatal(err)
	}
	want := "INT. HOUSE - DAY [[blue]]\n\n\\[[SFX: a door slams]]\n\n" +
		"Anna wakes. \\[[Music swells]] [[check this]]\n\n\\[[SOUND: THUNDER]] [[TODO FIX THIS]] [[TODO]]\n"
	if all != want {
		t.Errorf("all taken:\n%s\nwant\n%s", all, want)
	}
	if len(NotesMeantPrinted(all)) != 0 {
		t.Errorf("still offered: %+v", NotesMeantPrinted(all))
	}
}

// Each place the old reading differs is a doubt: its line, the elements
// both ways, the edit KeepLoose makes; all of them taken are KeepLoose,
// and each taken alone makes its line read as it does in KeepLoose's
// text (as the old reading did, but where the spec has no way to: a
// heading right under a cue).
func TestLoosePlaces(t *testing.T) {
	lang := rules.Words(Scene)
	for _, text := range []string{
		"Bob waits.\nINT. HOUSE - DAY\n\nHe sits.",
		"Bob waits.\nBOB\nHello.",
		"Bob waits.\n\ncut to:\n\nINT. HOUSE",
		"INT. HOUSE\n\nWe fade and DISSOLVE TO:\n\nINT. GARDEN",
		"BOB\nHello.\n  \nHe goes.",
		"BOB\nINT. HOUSE - DAY",
		"INT. HOUSE\nBOB\nHello.\nINT. GARDEN\n\nBob waits.",
		"INT. HOUSE\n\nBOB\nHello.",
		"BOB\nHello.\nCUT TO:\nGoodbye.\n",
		"Bob waits.\n\n[[todo]]\nINT. HOUSE - DAY\n",
	} {
		kept, places := KeepLoose(text, Scene)
		ds := LoosePlaces(text, Scene)
		if len(ds) != places {
			t.Errorf("%q: %d doubts, %d places", text, len(ds), places)
		}
		want, spec := elementsOf(text, lang, true), elementsOf(text, lang, false)
		inKept := elementsOf(kept, lang, false)
		lines := strings.Split(text, "\n")
		// where a doubt's line is once its alternative is taken: after the
		// blank lines it adds before it (none for a line emptied)
		own := func(d lex.Doubt) int {
			if strings.TrimSpace(lines[d.Line-1]) == "" {
				return 0
			}
			return len(d.Alternatives[0]) - len(strings.TrimLeft(d.Alternatives[0], "\n"))
		}
		added := func(line int) int { // the lines the doubts before line add
			n := 0
			for _, d := range ds {
				if d.Line < line {
					n += strings.Count(d.Alternatives[0], "\n") - strings.Count(d.Reading, "\n")
				}
			}
			return n
		}
		all := text
		for k := len(ds) - 1; k >= 0; k-- {
			d := ds[k]
			if was, is := LooseTypes(d); was != want[d.Line] || is != spec[d.Line] || was == is {
				t.Errorf("%q line %d: %s>%s, want %s>%s", text, d.Line, was, is, want[d.Line], spec[d.Line])
			}
			if !strings.HasPrefix(strings.Join(lines[d.Line-1:], "\n"), d.Reading) || d.Kind != lex.DoubtLoose {
				t.Errorf("%q: doubt %+v", text, d)
			}
			one, err := ApplyDoubt(text, lang, d, 0)
			if err != nil {
				t.Fatal(err)
			}
			if got, w := elementsOf(one, lang, false)[d.Line+own(d)], inKept[d.Line+added(d.Line)+own(d)]; got != w {
				t.Errorf("%q taken alone at line %d:\n%s\nreads %s, in KeepLoose's %s", text, d.Line, one, got, w)
			}
			if all, err = ApplyDoubt(all, lang, d, 0); err != nil {
				t.Fatal(err)
			}
		}
		if all != kept {
			t.Errorf("%q: all taken\n%q\nKeepLoose\n%q", text, all, kept)
		}
		// noted: the notes change neither reading, and taken they are KeepLoose
		noted := NoteDoubts(text, ds)
		if !sameElements(elementsOf(noted, lang, true), want) || !sameElements(elementsOf(noted, lang, false), spec) {
			t.Errorf("%q: noted it reads otherwise:\n%s", text, noted)
		}
		take := map[int]int{}
		for _, d := range Doubts(noted) {
			take[d.At] = 0
		}
		if len(take) != len(ds) {
			t.Errorf("%q: %d notes read back of %d", text, len(take), len(ds))
		}
		if got, err := ApplyDoubts(noted, lang, take); err != nil || got != kept {
			t.Errorf("%q: noted and taken %v\n%q\nKeepLoose\n%q", text, err, got, kept)
		}
	}
}

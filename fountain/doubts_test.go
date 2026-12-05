package fountain

import (
	"bytes"
	"strings"
	"testing"

	"github.com/LaPingvino/lexington/lex"
	"github.com/LaPingvino/lexington/rules"
)

// withNote is a row's contents with the doubt's note at the end.
func withNote(c string, d lex.Doubt) string { return c + " [[" + d.Note() + "]]" }

// An importer's notes written as Fountain read back as the doubts they
// were, and taking an alternative puts its text in, the note gone; the
// script then reads as that alternative says.
func TestDoubtsRoundTrip(t *testing.T) {
	proper := lex.Doubt{Kind: lex.DoubtProperNoun, Reason: `small capitals hide the case; "Martian" elsewhere`,
		Reading: "martian", Alternatives: []string{"Martian"}}
	start := lex.Doubt{Kind: lex.DoubtSentenceCase, Reason: "capital as the other column has one",
		Reading: "Well", Alternatives: []string{"well"}}
	heading := lex.Doubt{Kind: lex.DoubtHeading, Reason: "a centred line with no speech under it", Rows: true,
		Reading: lex.RowsText(lex.Screenplay{{Type: lex.TypeCenter, Contents: "INTERMISSION"},
			{Type: lex.TypeCenter, Contents: "(Over music)"}}),
		Alternatives: []string{lex.RowsText(lex.Screenplay{{Type: lex.TypeSpeaker, Contents: "INTERMISSION"},
			{Type: lex.TypeParen, Contents: "(Over music)"}})}}
	labels := lex.Doubt{Kind: lex.DoubtLabels, Reason: "two labels over the columns, read as extensions", Rows: true,
		Reading: lex.RowsText(lex.Screenplay{{Type: lex.TypeSpeaker, Contents: "OLGA (IN DUTCH) ^"}}),
		Alternatives: []string{lex.RowsText(lex.Screenplay{{Type: lex.TypeSpeaker, Contents: "OLGA ^"},
			{Type: lex.TypeParen, Contents: "(IN DUTCH)"}})}}
	two := lex.Doubt{Kind: lex.DoubtTwoSpeakers, Reason: "one name over two columns", Reading: "PIM AND POM",
		Alternatives: []string{"POM"}}
	join := lex.Doubt{Kind: lex.DoubtPageJoin, Reason: "a paragraph ends at a page's foot without a full stop",
		Reading: "corner\n\n", Alternatives: []string{"corner "}}
	odd := lex.Doubt{Kind: lex.DoubtNameVariant, Reason: "a letter off OLAG] ] [ [x", Reading: `"OLAF" ]] [[`,
		Alternatives: []string{"OLGA", "OLGA\nNEW"}}

	s := lex.Screenplay{
		{Type: lex.TypeScene, Contents: "INT. DOCK - NIGHT #3# [[Blue]]"},
		{Type: lex.TypeEmpty},
		{Type: lex.TypeAction, Contents: withNote("Rain falls on the martian", proper) + " ship. A dog barks at the corner"},
		{Type: lex.TypeEmpty},
		{Type: lex.TypeAction, Contents: "[[" + join.Note() + "]] Then it stops."},
		{Type: lex.TypeEmpty},
		{Type: lex.TypeCenter, Contents: withNote("INTERMISSION", heading)},
		{Type: lex.TypeCenter, Contents: "(Over music)"},
		{Type: lex.TypeEmpty},
		{Type: lex.TypeDualOpen},
		{Type: lex.TypeSpeaker, Contents: "OLGA (IN ENGLISH)"},
		{Type: lex.TypeDialog, Contents: withNote("Well", start) + ", here we are."},
		{Type: lex.TypeDualNext},
		{Type: lex.TypeSpeaker, Contents: withNote("OLGA (IN DUTCH)", labels)},
		{Type: lex.TypeDialog, Contents: "Nou, hier zijn we dan."},
		{Type: lex.TypeDualClose},
		{Type: lex.TypeEmpty},
		{Type: lex.TypeDualOpen},
		{Type: lex.TypeSpeaker, Contents: "PIM AND POM"},
		{Type: lex.TypeDialog, Contents: "Hello."},
		{Type: lex.TypeDualNext},
		{Type: lex.TypeSpeaker, Contents: withNote("PIM AND POM", two)},
		{Type: lex.TypeDialog, Contents: "Hallo."},
		{Type: lex.TypeDualClose},
		{Type: lex.TypeEmpty},
		{Type: lex.TypeAction, Contents: "The sign says " + withNote(`"OLAF" ]] [[`, odd)},
	}
	var b bytes.Buffer
	if err := (&FountainWriter{}).Write(&b, s); err != nil {
		t.Fatal(err)
	}
	text := b.String()
	lang := rules.Words(en)
	ds := Doubts(text)
	want := []lex.Doubt{proper, join, heading, start, labels, two, odd}
	if len(ds) != len(want) {
		t.Fatalf("%d doubts read back, want %d:\n%s", len(ds), len(want), text)
	}
	for k, d := range ds {
		w := want[k]
		if d.Kind != w.Kind || d.Reason != w.Reason || d.Reading != w.Reading || d.Rows != w.Rows ||
			strings.Join(d.Alternatives, "|") != strings.Join(w.Alternatives, "|") {
			t.Errorf("doubt %d read back as %+v, want %+v", k, d, w)
		}
		if got := strings.Split(text, "\n")[d.Line-1]; !strings.Contains(got, "[[import "+d.Kind) {
			t.Errorf("doubt %d: line %d is %q", k, d.Line, got)
		}
	}
	// the notes do not change what the rows are
	plain := ParseIn(lang, strings.NewReader(text))
	for k, r := range plain {
		plain[k].Contents = strings.TrimSpace(lex.StripNotes(r.Contents))
	}
	for _, c := range []struct {
		kind string
		alt  int
		has  string
		rows lex.Screenplay // rows the text must read as (in order, others between)
	}{
		{lex.DoubtProperNoun, 0, "Rain falls on the Martian ship.", nil},
		{lex.DoubtPageJoin, 0, "barks at the corner Then it stops.", nil},
		{lex.DoubtHeading, 0, "", lex.Screenplay{{Type: lex.TypeSpeaker, Contents: "INTERMISSION"},
			{Type: lex.TypeParen, Contents: "(Over music)"}}},
		{lex.DoubtSentenceCase, 0, "well, here we are.", nil},
		{lex.DoubtLabels, 0, "", lex.Screenplay{{Type: lex.TypeDualNext}, {Type: lex.TypeSpeaker, Contents: "OLGA"},
			{Type: lex.TypeParen, Contents: "(IN DUTCH)"}, {Type: lex.TypeDialog, Contents: "Nou, hier zijn we dan."}}},
		{lex.DoubtTwoSpeakers, 0, "", lex.Screenplay{{Type: lex.TypeDualNext}, {Type: lex.TypeSpeaker, Contents: "POM"}}},
		{lex.DoubtNameVariant, 1, "The sign says OLGA\nNEW", nil},
	} {
		var d lex.Doubt
		for _, x := range ds {
			if x.Kind == c.kind {
				d = x
			}
		}
		got, err := ApplyDoubt(text, lang, d, c.alt)
		if err != nil {
			t.Errorf("%s: %v", c.kind, err)
			continue
		}
		if strings.Contains(got, "[[import "+c.kind) {
			t.Errorf("%s: the note stayed:\n%s", c.kind, got)
		}
		if len(Doubts(got)) != len(ds)-1 {
			t.Errorf("%s: %d doubts after, want %d", c.kind, len(Doubts(got)), len(ds)-1)
		}
		if c.has != "" && !strings.Contains(got, c.has) {
			t.Errorf("%s: no %q in\n%s", c.kind, c.has, got)
		}
		if c.rows != nil {
			read := ParseIn(lang, strings.NewReader(got))
			k := 0
			for _, r := range read {
				if k < len(c.rows) && r.Type == c.rows[k].Type &&
					strings.TrimSpace(lex.StripNotes(r.Contents)) == c.rows[k].Contents {
					k++
				} else if k > 0 && k < len(c.rows) {
					k = 0
				}
			}
			if k < len(c.rows) {
				t.Errorf("%s: the rows %v not read from\n%s", c.kind, c.rows, got)
			}
		}
		// the rest of the script reads as before
		if c.kind == lex.DoubtProperNoun {
			if _, err := ApplyDoubt(got, lang, d, 0); err != ErrStale {
				t.Errorf("a doubt applied twice: %v, want ErrStale", err)
			}
		}
		if dropped, err := DropDoubt(text, d); err != nil || strings.Contains(dropped, "[[import "+c.kind) {
			t.Errorf("%s: DropDoubt: %v", c.kind, err)
		}
	}
	// a row's other notes stay on it
	got, err := ApplyDoubt(text, lang, ds[2], 0)
	if err != nil || !strings.Contains(got, "INTERMISSION") {
		t.Fatalf("heading: %v", err)
	}
	// the reading edited since: stale
	edited := strings.Replace(text, "PIM AND POM [[import", "PIM & POM [[import", 1)
	for _, d := range Doubts(edited) {
		if d.Kind == lex.DoubtTwoSpeakers {
			if _, err := ApplyDoubt(edited, lang, d, 0); err != ErrStale {
				t.Errorf("edited reading: %v, want ErrStale", err)
			}
		}
	}
}

// A note that is no import note, or one not written right, is no doubt.
func TestDoubtsNotes(t *testing.T) {
	text := "Text [[a note]] and [[import: no kind]] and [[import x: no quotes — a → b]] and " +
		"[[import x: r — \"a\"]] and a [[import x: r — \"a\" → \"b\"]]."
	ds := Doubts(text)
	if len(ds) != 1 || ds[0].Reading != "a" || ds[0].Alternatives[0] != "b" {
		t.Fatalf("got %+v", ds)
	}
	got, err := ApplyDoubt(text, rules.Words(en), ds[0], 0)
	if err != nil || !strings.HasSuffix(got, "and b.") {
		t.Errorf("got %q, %v", got, err)
	}
}

// Doubts of one group are taken one by one: one left out keeps its line
// and its note.
func TestApplyDoubtsSelective(t *testing.T) {
	d := lex.Doubt{Kind: lex.DoubtProperNoun, Reason: "small capitals hide the case",
		Reading: "martian", Alternatives: []string{"Martian"}}
	p := lex.Doubt{Kind: lex.DoubtParenCase, Scope: "speeches", Reason: "parentheticals are in lower case",
		Reading: "(In martian)", Alternatives: []string{"(in martian)", "(IN MARTIAN)"}}
	text := "INT. DOCK - NIGHT\n\nA martian [[" + d.Note() + "]] ship lands.\n\n" +
		"Two martian [[" + d.Note() + "]] dogs bark.\n\n" +
		"ZED\n(In martian) [[" + p.Note() + "]]\nThe martian [[" + d.Note() + "]] way.\n"
	ds := Doubts(text)
	keys, groups := DoubtGroups(ds)
	if strings.Join(keys, " ") != "proper-noun/martian paren-case/speeches" || len(groups["proper-noun/martian"]) != 3 {
		t.Fatalf("groups %v %v", keys, groups)
	}
	g := groups["proper-noun/martian"]
	got, err := ApplyDoubts(text, rules.Words(en), map[int]int{g[0].At: 0, g[2].At: 0})
	if err != nil {
		t.Fatal(err)
	}
	want := "INT. DOCK - NIGHT\n\nA Martian ship lands.\n\n" +
		"Two martian [[" + d.Note() + "]] dogs bark.\n\n" +
		"ZED\n(In martian) [[" + p.Note() + "]]\nThe Martian way.\n"
	if got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
	if left := Doubts(got); len(left) != 2 || left[0].Group() != "proper-noun/martian" || left[1].Scope != "speeches" {
		t.Errorf("left %+v", left)
	}
	if _, err := ApplyDoubts(text, rules.Words(en), map[int]int{3: 0}); err == nil {
		t.Error("a place with no note taken")
	}
}

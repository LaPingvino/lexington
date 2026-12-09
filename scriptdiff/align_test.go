// SPDX-License-Identifier: MIT OR GPL-3.0-or-later

package scriptdiff

import (
	"fmt"
	"strings"
	"testing"
)

// rowsOf is rows as kind letters and texts: = same, ≈ the same but for
// form, - removed, + added, ~ changed; o an outline row, h a heading.
func rowsOf(rows []Row) string {
	var b strings.Builder
	for _, r := range rows {
		k := map[Kind]string{Same: "=", Removed: "-", Added: "+", Changed: "~"}[r.Kind]
		if r.Form {
			k = "≈"
		}
		if r.Outline {
			k += "o"
		}
		if r.Heading {
			k += "h"
		}
		fmt.Fprintf(&b, "%s[%s|%s] ", k, strings.ReplaceAll(r.Old, "\n", "/"), strings.ReplaceAll(r.New, "\n", "/"))
	}
	return strings.TrimSpace(b.String())
}

func diffTexts(a, b string) []Row { return Diff(Split(a, heading), Split(b, heading)) }

// A copy retyped (a print read back, or typed anew): what differs only
// in form is the same element, its words told apart (Form).
func TestDiffFormOnly(t *testing.T) {
	for _, c := range [][2]string{
		{"ADAM runs to the door.", "Adam runs to the door."},
		{"He says “stop” – then ‘no’…", `He says "stop" - then 'no'...`},
		{"He says stop -- then no.", "He says stop — then no."},
		{"Rain falls\non the roses.", "Rain falls on the roses."},
		{"Rain  falls on the roses .", "Rain falls on the roses."},
		{"Rain falls on *the* roses.", "Rain falls on the roses."},
		{"Rain falls on the roses. [[check this]]", "Rain falls on the roses."},
		{"ANNA (CONT'D)\nHello there.", "ANNA\nHello there."},
		{"ANNA (CONT’D)\nHello there.", "ANNA (cont'd)\nHello there."},
		{"The well- dressed men wait.", "The well-dressed men wait."},
		{"@McCLANE\nYippee.", "McCLANE\nYippee."},
		{">THE END<", "THE END"},
	} {
		rows := diffTexts("INT. HOUSE - DAY\n\n"+c[0]+"\n", "INT. HOUSE - DAY\n\n"+c[1]+"\n")
		want := fmt.Sprintf("=h[INT. HOUSE - DAY|INT. HOUSE - DAY] ≈[%s|%s]",
			strings.ReplaceAll(c[0], "\n", "/"), strings.ReplaceAll(c[1], "\n", "/"))
		if got := rowsOf(rows); got != want {
			t.Errorf("%q → %q: %s", c[0], c[1], got)
		}
		if r := rows[1]; r.Kind != Same || len(r.Words) == 0 {
			t.Errorf("%q: %+v", c[0], r)
		}
		if removed, added, changed := Count(rows); removed+added+changed != 0 {
			t.Errorf("%q: counted %d %d %d", c[0], removed, added, changed)
		}
	}
	// made a section: the same, of the outline now
	got := rowsOf(diffTexts("CREDITS\n\nRain.\n", "# CREDITS\n\nRain.\n"))
	if got != "≈o[CREDITS|# CREDITS] =[Rain.|Rain.]" {
		t.Errorf("a section: %s", got)
	}
	// a heading retyped: its number, its notes, its INT's dash or dot
	for _, c := range [][2]string{
		{"INT – HOUSE - DAY #12# [[Blue]]", "INT. HOUSE - DAY"},
		{".INT – HOUSE – DAY (1930s)", "INT. HOUSE - DAY (1930S)"},
		{"EXT/INT – HOUSE - DAY", "INT./EXT. HOUSE - DAY"},
	} {
		h := func(l string) bool { return heading(l) || strings.HasPrefix(l, ".INT") || strings.HasPrefix(l, "EXT/") }
		rows := Diff(Split(c[0]+"\n\nRain.\n", h), Split(c[1]+"\n\nRain.\n", h))
		if got := rowsOf(rows); got != fmt.Sprintf("≈h[%s|%s] =[Rain.|Rain.]", c[0], c[1]) {
			t.Errorf("%q → %q: %s", c[0], c[1], got)
		}
	}
	// a real change stays one, and a word a different word
	if got := rowsOf(diffTexts("Rain falls.\n", "Rain fell.\n")); got != "~[Rain falls.|Rain fell.]" {
		t.Errorf("changed: %s", got)
	}
}

// Between two anchors, the elements left pair with the one most alike,
// however far into the stretch (no fixed window), in order.
func TestDiffPairsBySimilarity(t *testing.T) {
	old := []string{"INT. HOUSE - DAY"}
	new := []string{"INT. HOUSE - DAY"}
	for i := range 6 {
		old = append(old, fmt.Sprintf("Cut line number %d is gone for good.", i))
	}
	old = append(old, "Anna opens the door and looks out at the rain.")
	for i := range 6 {
		new = append(new, fmt.Sprintf("Brand new line %d, another one written.", i))
	}
	new = append(new, "Anna opens the old door and looks out at the rain.")
	rows := diffTexts(strings.Join(old, "\n\n"), strings.Join(new, "\n\n"))
	removed, added, changed := Count(rows)
	if removed != 6 || added != 6 || changed != 1 {
		t.Fatalf("removed %d added %d changed %d: %s", removed, added, changed, rowsOf(rows))
	}
	// the pair is the one most alike, not the first alike enough
	rows = diffTexts("A man walks the dog in the park at noon.\n\nA man walks the cat in the park at night.\n",
		"A man walks the cat in the park at noon.\n")
	if got := rowsOf(rows); got != "-[A man walks the dog in the park at noon.|] ~[A man walks the cat in the park at "+
		"night.|A man walks the cat in the park at noon.]" &&
		got != "~[A man walks the dog in the park at noon.|A man walks the cat in the park at noon.] -[A man walks the cat "+
			"in the park at night.|]" {
		t.Errorf("most alike: %s", got)
	}
	// unlike elements are no pair: removed, then added
	if got := rowsOf(diffTexts("Rain falls on the roses.\n", "Tom waits by the door.\n")); got !=
		"-[Rain falls on the roses.|] +[|Tom waits by the door.]" {
		t.Errorf("unlike: %s", got)
	}
}

// One version's element the other has in pieces: a heading run into its
// action (a print read back), two paragraphs joined; each piece is a row
// against its part, the outline between them added; the heading starts
// its scene.
func TestDiffPieces(t *testing.T) {
	h := func(l string) bool { return heading(l) || strings.HasPrefix(l, "INT –") }
	old := "INT – HOUSE - DAY [[Green]]\nANNA opens the door. She looks out.\n\nRain falls.\n"
	new := "INT. HOUSE - DAY\n\n= Anna looks at the rain.\n\nAnna opens the door. She looks out.\n\nRain falls.\n"
	rows := Diff(Split(old, h), Split(new, h))
	want := "≈h[INT – HOUSE - DAY [[Green]]|INT. HOUSE - DAY] +o[|= Anna looks at the rain.] ≈[ANNA opens the door. She " +
		"looks out.|Anna opens the door. She looks out.] =[Rain falls.|Rain falls.]"
	if got := rowsOf(rows); got != want {
		t.Errorf("a heading run in:\n got %s\nwant %s", got, want)
	}
	if sc := Group(rows); len(sc) != 1 || sc[0].Heading != "INT. HOUSE - DAY" {
		t.Errorf("scenes %+v", sc)
	}
	// the other way: two paragraphs joined in the new, one changed a little
	rows = diffTexts("INT. HOUSE - DAY\n\nSoaking wet boots run through the streets.\n\n"+
		"Black screen, line of credit.\n\nTom waits.\n",
		"INT. HOUSE - DAY\n\nSoaking wet boots run through the wet streets. Black screen, line of credit.\n\nTom waits.\n")
	want = "=h[INT. HOUSE - DAY|INT. HOUSE - DAY] ~[Soaking wet boots run through the streets.|Soaking wet boots run " +
		"through the wet streets.] ≈[Black screen, line of credit.|Black screen, line of credit.] =[Tom waits.|Tom waits.]"
	if got := rowsOf(rows); got != want {
		t.Errorf("joined:\n got %s\nwant %s", got, want)
	}
}

// An element both versions have many times over (a "Black screen.")
// anchors nowhere by itself: it goes where the stretch around it lines
// up best, the pieces of an element with it.
func TestDiffRepeatedElements(t *testing.T) {
	old := strings.Join([]string{
		"EXT. STREET - NIGHT", "Boots run through the wet streets of the town.", "Black screen.",
		"INT. BEDROOM - DAY\nA teenager writes in his notebooks all night long.", "Black screen.",
		"INT. LARGE BEDROOM - DAY\nTwo children open a package with an old book.", "Black screen.",
		"EXT. STREET - NIGHT", "Folders fall on the wet street and he stops.",
	}, "\n\n")
	new := strings.Join([]string{
		"EXT. STREET - NIGHT", "Boots run through the wet streets of the town. Black screen.",
		"INT. BEDROOM - DAY", "= He writes.", "A teenager writes in his notebooks all night long.", "Black screen.",
		"INT. LARGE BEDROOM - DAY", "= They read.", "Two children open a package with an old book.", "Black screen.",
		"EXT. STREET - NIGHT", "Folders fall on the wet street and he stops.",
	}, "\n\n")
	rows := diffTexts(old, new)
	for _, r := range rows {
		if r.Kind != Same && !r.Outline {
			t.Errorf("not the same: %s", rowsOf([]Row{r}))
		}
	}
	if sc := Group(rows); len(sc) != 4 {
		t.Errorf("%d scenes: %s", len(sc), rowsOf(rows))
	}
}

// The outline pairs only with its own kind: a synopsis with a synopsis,
// never with the action; every paragraph of the boneyard is of it.
func TestDiffOutline(t *testing.T) {
	rows := diffTexts("INT. HOUSE - DAY\n\n= Anna opens the door to the rain.\n\nAnna opens the door.\n\n"+
		"/* old\n\nstill old */\n",
		"INT. HOUSE - DAY\n\n= Anna opens the door to the storm.\n\nAnna opens the door to the rain.\n")
	want := "=h[INT. HOUSE - DAY|INT. HOUSE - DAY] ~o[= Anna opens the door to the rain.|= Anna opens the door to the " +
		"storm.] ~[Anna opens the door.|Anna opens the door to the rain.] -o[/* old|] -o[still old */|]"
	if got := rowsOf(rows); got != want {
		t.Errorf("\n got %s\nwant %s", got, want)
	}
}

// Two long versions with much changed still line up where they agree:
// past Myers' reach, they are anchored on what each has once.
func TestDiffPastMyers(t *testing.T) {
	var a, b []string
	for i := range 3000 {
		a = append(a, fmt.Sprint("keep ", i))
		b = append(b, fmt.Sprint("keep ", i))
		if i%2 == 0 {
			a = append(a, fmt.Sprint("old ", i))
			b = append(b, fmt.Sprint("new ", i))
		}
	}
	ops := diff(a, b)
	apply(t, a, b, ops)
	same := 0
	for _, op := range ops {
		if op == Same {
			same++
		}
	}
	if same != 3000 {
		t.Errorf("%d the same of 3000", same)
	}
	// and the elements of two such drafts
	rows := Diff(Split(strings.Join(a, "\n\n"), nil), Split(strings.Join(b, "\n\n"), nil))
	n := 0
	for _, r := range rows {
		if r.Kind == Same {
			n++
		}
	}
	if n != 3000 {
		t.Errorf("%d elements the same of 3000", n)
	}
}

// cut gives each part the words of the whole that are its, the whole's
// own text kept.
func TestCut(t *testing.T) {
	got := cut("INT – HOUSE [[Green]]\nANNA opens the door, slowly.", []string{"INT. HOUSE", "Anna opens the door."})
	if strings.Join(got, "|") != "INT – HOUSE [[Green]]|ANNA opens the door, slowly." {
		t.Errorf("%q", got)
	}
	got = cut("One two three.", []string{"One two three.", "Four five."})
	if strings.Join(got, "|") != "One two three.|" {
		t.Errorf("%q", got)
	}
}

// A merge offers every change of theirs: one only in form (case) too;
// two elements they joined are a change each (the source pane puts such
// pieces together), together taken as theirs.
func TestMergeFormAndPieces(t *testing.T) {
	base := "INT. KITCHEN - DAY\n\nBRAM cooks a stew for the family.\n\nHe tastes it.\n\n" +
		"The pot boils over on the stove.\n\nINT. SHED - DAY\n\nTom waits.\n"
	theirs := strings.Replace(base, "BRAM cooks", "Bram cooks", 1)
	theirs = strings.Replace(theirs, "He tastes it.\n\nThe pot boils over on the stove.",
		"He tastes it. The pot boils over on the stove.", 1)
	m := NewMerge(base, base, theirs, MergeOptions{IsHeading: heading})
	var got []string
	for _, c := range m.Changes {
		got = append(got, fmt.Sprintf("%d/%d %q→%q", c.Kind, c.Row, c.Ours, c.Theirs))
	}
	want := []string{
		`0/3 "BRAM cooks a stew for the family."→"Bram cooks a stew for the family."`,
		`0/1 "He tastes it."→""`,
		`0/3 "The pot boils over on the stove."→"He tastes it. The pot boils over on the stove."`,
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("changes:\n%s", strings.Join(got, "\n"))
	}
	all := map[int]bool{}
	for _, c := range m.Changes {
		all[c.ID] = true
	}
	if text, _, _ := m.Apply(all, nil); text != theirs {
		t.Errorf("all taken:\n%s", text)
	}
	if text, _, _ := m.Apply(nil, nil); text != base {
		t.Errorf("none taken:\n%s", text)
	}
}

// LineWords: a changed line is the old line out and the new one in,
// the lines alike kept, each with its line break.
func TestLineWords(t *testing.T) {
	var b strings.Builder
	for _, w := range LineWords("ANNA\n(softly)\nHello there.", "ANNA\nHello there, Tom.") {
		fmt.Fprintf(&b, "%d[%s]", w.Kind, w.Text)
	}
	if b.String() != "0[ANNA\n]1[(softly)\nHello there.\n]2[Hello there, Tom.]" {
		t.Errorf("%q", b.String())
	}
}

// Summarize says what kind of change a row is, with its words.
func TestSummarize(t *testing.T) {
	ch := func(o, n string) Row {
		rows := Diff(Split(o, nil), Split(n, nil))
		if len(rows) != 1 {
			t.Fatalf("%q → %q: %d rows", o, n, len(rows))
		}
		return rows[0]
	}
	for _, c := range []struct {
		r    Row
		want Summary
	}{
		{ch("Lidia waits.", "Lidia waits."), Summary{Kind: SumSame}},
		{ch("LIDIA waits.", "Lidia waits."), Summary{Kind: SumCase}},
		{ch("Lidia waits…", "Lidia waits..."), Summary{Kind: SumPunctuation}},
		{ch("Lidia\nwaits.", "Lidia waits."), Summary{Kind: SumSpacing}},
		{ch("Lidia waits. [[blue]]", "Lidia waits."), Summary{Kind: SumForm}},
		{ch("Lidia waits by the door.", "Lydia waits by the door."),
			Summary{Kind: SumReplaced, Old: "Lidia", New: "Lydia", Removed: 1, Added: 1, Stretches: 1}},
		{ch("Lidia waits by the door.", "Lidia waits by the old red door."),
			Summary{Kind: SumWordsAdded, New: "old red", Added: 2, Stretches: 1}},
		{ch("Lidia waits by the old red door.", "Lidia waits by the door."),
			Summary{Kind: SumWordsCut, Old: "old red", Removed: 2, Stretches: 1}},
		{ch("Lidia waits by the door at noon.", "Lydia waits by the door at night."),
			Summary{Kind: SumRewritten, Removed: 2, Added: 2, Stretches: 2}},
		{ch("Lidia Kowal waits by the door.", "Lydia Kowalska waits by the door."),
			Summary{Kind: SumReplaced, Old: "Lidia Kowal", New: "Lydia Kowalska", Removed: 2, Added: 2, Stretches: 1}},
	} {
		if got := Summarize(c.r); got != c.want {
			t.Errorf("%q → %q: %+v, want %+v", c.r.Old, c.r.New, got, c.want)
		}
	}
	// a cut, a new and a moved element; a piece of one joined
	rows := diffTexts("Rain falls on the old roses.\n\nTom waits by the shed.\n\nAnna sings.\n",
		"Tom waits by the shed.\n\nRain falls on the old roses.\n\nA dog barks.\n")
	var got []string
	for _, r := range rows {
		s := Summarize(r)
		got = append(got, fmt.Sprintf("%d/%d/%d", s.Kind, s.Removed, s.Added))
	}
	want := fmt.Sprintf("%d/0/5 %d/0/0 %d/5/0 %d/2/0 %d/0/3", SumMoved, SumSame, SumMoved, SumCut, SumNew)
	if strings.Join(got, " ") != want {
		t.Errorf("moved: %s, want %s: %s", strings.Join(got, " "), want, rowsOf(rows))
	}
	rows = diffTexts("Boots run through the wet streets of the town.\n\nBlack screen, line of credit.\n",
		"Boots run through the wet streets of the town. Black screen, line of credit.\n")
	s0, s1 := Summarize(rows[0]), Summarize(rows[1])
	if s0.Piece != JoinsNext || s1.Piece != JoinsPrev || s0.Kind != SumSame {
		t.Errorf("joined: %+v %+v: %s", s0, s1, rowsOf(rows))
	}
}

// PairAlike pairs the most alike, not the first alike enough, anywhere
// in the run.
func TestPairAlike(t *testing.T) {
	got := PairAlike(
		[]string{"A man walks the dog in the park at noon.", "Cut for good.", "A man walks the cat in the park at night."},
		[]string{"Something else entirely here.", "Another new line.", "More new words.", "Yet more.",
			"A man walks the cat in the park at noon."})
	if fmt.Sprint(got) != "[[0 4]]" && fmt.Sprint(got) != "[[2 4]]" {
		t.Errorf("%v", got)
	}
	if got := PairAlike([]string{"Rain falls."}, []string{"Tom waits."}); len(got) != 0 {
		t.Errorf("unlike paired: %v", got)
	}
}

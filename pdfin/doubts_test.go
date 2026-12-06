package pdfin

import (
	"bytes"
	"strings"
	"testing"

	"github.com/LaPingvino/lexington/fountain"
	"github.com/LaPingvino/lexington/lex"
	"github.com/LaPingvino/lexington/rules"
)

// noted reads the pages as Options.ImportNotes does: the doubts written
// as notes. Without them it must read as classify does.
func noted(t *testing.T, pages [][]line, width float64) lex.Screenplay {
	t.Helper()
	s, ds, _, _ := classify(pages, width, scenePrefix, nil, lex.RevisionSequences[0], lex.ParenMergeNever, writer{})
	s = writeDoubts(s, ds)
	plain := classified(pages, width, scenePrefix, nil)
	if len(plain) != len(s) {
		t.Fatalf("with notes %d rows, without %d", len(s), len(plain))
	}
	for k := range s {
		if c := strings.Join(strings.Fields(lex.StripNotes(s[k].Contents)), " "); s[k].Type != plain[k].Type ||
			c != strings.Join(strings.Fields(plain[k].Contents), " ") {
			t.Errorf("row %d with notes %s %q, without %s %q", k, s[k].Type, s[k].Contents, plain[k].Type, plain[k].Contents)
		}
	}
	return s
}

// sc is a run in small capitals.
func sc(r run) run { r.SmallCaps = true; return r }

// doubtsOf are the script's doubts, read back from it as Fountain, and
// the Fountain text.
func doubtsOf(t *testing.T, s lex.Screenplay) ([]lex.Doubt, string) {
	t.Helper()
	var b bytes.Buffer
	if err := (&fountain.FountainWriter{}).Write(&b, s); err != nil {
		t.Fatal(err)
	}
	return fountain.Doubts(b.String()), b.String()
}

// applied is text with each doubt of kind's first alternative taken, one
// after the other, the doubts read again after each.
func applied(t *testing.T, text, kind string) string {
	t.Helper()
	lang := rules.Words(scenes)
	for {
		var d *lex.Doubt
		for _, x := range fountain.Doubts(text) {
			if x.Kind == kind {
				d = &x
				break
			}
		}
		if d == nil {
			return text
		}
		got, err := fountain.ApplyDoubt(text, lang, *d, 0)
		if err != nil {
			t.Fatalf("%s at line %d: %v\n%s", kind, d.Line, err, text)
		}
		text = got
	}
}

// count is how many of ds are of kind.
func count(ds []lex.Doubt, kind string) int {
	n := 0
	for _, d := range ds {
		if d.Kind == kind {
			n++
		}
	}
	return n
}

// A speech's first word in small capitals read in lower case, as typed,
// is in doubt: a note offers its capital (where the other column starts
// with one or not).
func TestDoubtSentenceCase(t *testing.T) {
	page := bilingual(
		[]run{},
		[]run{bold(ctr("MILO"))},
		[]run{},
		[]run{at(1.2, "Nu, bone. Tio"), small(at(4.4, "well, then. That"))},
		[]run{at(1.2, "ja veras."), at(4.4, "is true.")},
		[]run{},
		[]run{bold(ctr("TESSA"))},
		[]run{},
		[]run{at(1.2, "kaj la teo"), small(at(4.4, "and the tea"))},
		[]run{at(1.2, "malvarmiĝas."), at(4.4, "goes cold.")},
	)
	ds, text := doubtsOf(t, noted(t, [][]line{page}, 8.27))
	if count(ds, lex.DoubtSentenceCase) != 2 {
		t.Fatalf("doubts %+v in\n%s", ds, text)
	}
	got := applied(t, text, lex.DoubtSentenceCase)
	for _, want := range []string{"Well, then. That is true.", "And the tea goes cold."} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in\n%s", want, got)
		}
	}
}

// A word read in lower case from small capitals is in doubt where the
// script writes it with a capital inside sentences elsewhere and never
// in lower case, where it is a language's name, or where it is paired
// with a name ("Oona and vreni", over a line's end); others are not.
func TestDoubtProperNoun(t *testing.T) {
	const step = 1.0 / 6
	page := []line{
		ln(1, 1.0, at(1.5, "INT. HARBOUR - DAY")),
		ln(1, 1.0+2*step, sc(at(1.5, "the crew of the zephyr shouts in german at the gulls."))),
		ln(1, 1.0+4*step, at(1.5, "Later the Zephyr sails and the Zephyr sinks; the gulls stay.")),
		ln(1, 1.0+6*step, at(1.5, "Gulls are no gulls on the Zephyr.")),
		ln(1, 1.0+8*step, sc(at(1.5, "Two of the crew of the Zephyr on deck that morning, Oona and"))),
		ln(1, 1.0+9*step, sc(at(1.5, "vreni, wave back while the door opens and Oona waits."))),
		ln(1, 1.0+11*step, at(1.5, "The gulls sit by Oona, and then by Oona again.")),
	}
	ds, text := doubtsOf(t, noted(t, [][]line{page}, 8.5))
	var words []string
	for _, d := range ds {
		if d.Kind == lex.DoubtProperNoun {
			words = append(words, d.Reading)
		}
	}
	if strings.Join(words, " ") != "zephyr german vreni" {
		t.Fatalf("doubts on %v, want zephyr german vreni:\n%s", words, text)
	}
	if !strings.Contains(text, "“Oona and vreni” (the script writes Oona elsewhere)") {
		t.Errorf("no evidence for vreni in\n%s", text)
	}
	got := strings.Join(strings.Fields(applied(t, text, lex.DoubtProperNoun)), " ")
	for _, want := range []string{"the crew of the Zephyr shouts in German at the gulls.", "Oona and Vreni, wave"} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in\n%s", want, got)
		}
	}
}

// A paragraph cut at a page's foot is joined where its sentence clearly
// goes on (a full line, the next page in lower case); where it only may,
// it stays apart, in doubt; one that ends a sentence stays apart.
func TestDoubtPageJoin(t *testing.T) {
	const step = 1.0 / 6
	para := func(page int, y float64, last string) []line {
		return []line{
			ln(page, y, at(1.5, "The boats rock in the harbour and the old crane swings")),
			ln(page, y+step, at(1.5, "slowly over the quay, where a fisherman counts his nets")),
			ln(page, y+2*step, at(1.5, last)),
		}
	}
	joined := "action: The boats rock in the harbour and the old crane swings slowly over the quay, " +
		"where a fisherman counts his nets " // para's first lines
	for _, c := range []struct {
		name, last, next string
		want             string // the rows after
		doubt            bool
	}{
		{"clear", "and a gull waits beside him for the scraps of the", "morning catch.",
			joined + "and a gull waits beside him for the scraps of the morning catch.", false},
		{"unclear", "and a gull waits beside him for the scraps from Harbour", "Master Quill stares.",
			joined + "and a gull waits beside him for the scraps from Harbour Master Quill stares.", true},
		{"ended", "and a gull waits beside him for the scraps of fish.", "Night falls.", "", false},
	} {
		page1 := []line{ln(1, 1.0, at(1.5, "EXT. HARBOUR - DAY"))}
		for y := 1.0 + 2*step; y < 8.8; y += 2 * step { // a full page
			page1 = append(page1, ln(1, y, at(1.5, "The tide comes in.")))
		}
		page1 = append(append(page1, para(1, 9.0, c.last)...), ln(1, 10.2, at(7.0, "1.")))
		page2 := []line{ln(2, 1.0, at(1.5, c.next)), ln(2, 1.0+2*step, at(1.5, "The tide goes out."))}
		s := noted(t, [][]line{page1, page2}, 8.5)
		ds, text := doubtsOf(t, s)
		if got := count(ds, lex.DoubtPageJoin); got != map[bool]int{true: 1}[c.doubt] {
			t.Errorf("%s: %d doubts in\n%s", c.name, got, text)
		}
		joined := kinds(s)
		if c.doubt {
			joined = kinds(fountain.Parse(scenes, strings.NewReader(applied(t, text, lex.DoubtPageJoin))))
		}
		if c.want != "" && !strings.Contains(joined, c.want) {
			t.Errorf("%s: no %q in\n%s", c.name, c.want, joined)
		}
		if c.want == "" && !strings.Contains(joined, "action: Night falls.") {
			t.Errorf("%s: joined:\n%s", c.name, joined)
		}
	}
}

// Two short labels over a speech's columns, read as the names'
// extensions, may open the speeches; read as openers, they may be the
// extensions.
func TestDoubtLabels(t *testing.T) {
	for _, c := range []struct {
		left, right string
		want        []string // rows of the text with the alternatives taken
	}{
		{"(In Dutch)", "(In English)",
			[]string{"speaker: TESSA", "paren: (In Dutch)", "speaker: TESSA", "paren: (In English)"}},
		{"(in dutch)", "(in english)", []string{"speaker: TESSA (IN DUTCH)", "speaker: TESSA (IN ENGLISH)"}},
	} {
		page := bilingual(
			[]run{},
			[]run{bold(ctr("TESSA"))},
			[]run{at(1.2, c.left), at(4.4, c.right)},
			[]run{at(1.2, "Nu, bone. Tio"), at(4.4, "Well, then. That")},
			[]run{at(1.2, "ja veras."), at(4.4, "is true.")},
		)
		ds, text := doubtsOf(t, noted(t, [][]line{page}, 8.27))
		if count(ds, lex.DoubtLabels) != 2 {
			t.Fatalf("%s: doubts %+v in\n%s", c.left, ds, text)
		}
		got := kinds(fountain.Parse(scenes, strings.NewReader(applied(t, text, lex.DoubtLabels))))
		at := 0
		for _, w := range c.want {
			k := strings.Index(got[at:], w+"\n")
			if k < 0 {
				t.Errorf("%s: no %q in order in\n%s", c.left, w, got)
				break
			}
			at += k + len(w)
		}
	}
}

// mid is a run centred between the margins of a page 8.5" wide.
func mid(text string) run { return at(4.5-0.05*float64(len([]rune(text))), text) }

// A name with no speech under it is read as a heading; it may be a
// name only where the script shows it is a character's (introduced in
// capitals in the action), not because a parenthetical follows it.
func TestDoubtHeading(t *testing.T) {
	const step = 1.0 / 6
	for _, intro := range []bool{false, true} {
		first := "The lights go down over the long and empty hall, row after row."
		if intro {
			first = "The lights go down. THE USHER waits by the long and empty hall."
		}
		name := "INTERMISSION"
		if intro {
			name = "THE USHER"
		}
		page := []line{
			ln(1, 1.0, at(1.5, "INT. HALL - NIGHT")),
			ln(1, 1.0+2*step, at(1.5, first)),
			ln(1, 1.0+4*step, mid(name)),
			ln(1, 1.0+5*step, mid("(over a slow waltz)")),
			ln(1, 1.0+7*step, at(1.5, "The lights come up again over the long hall, and the seats fill.")),
			ln(1, 1.0+8*step, at(1.5, "Somebody coughs at the back of the hall, and then everyone does.")),
			ln(1, 1.0+10*step, at(3.7, "ANNA")),
			ln(1, 1.0+11*step, at(2.5, "Shh.")),
		}
		s := noted(t, [][]line{page}, 8.5)
		ds, text := doubtsOf(t, s)
		if !strings.Contains(text, ">"+name) {
			t.Fatalf("%s not read as a heading:\n%s", name, text)
		}
		want := 0
		if intro {
			want = 1
		}
		if count(ds, lex.DoubtHeading) != want {
			t.Fatalf("%s: doubts %+v in\n%s", name, ds, text)
		}
		if !intro {
			continue
		}
		got := kinds(fountain.Parse(scenes, strings.NewReader(applied(t, text, lex.DoubtHeading))))
		if !strings.Contains(got, "speaker: THE USHER\nparen: (over a slow waltz)\n") {
			t.Errorf("applied:\n%s", got)
		}
	}
}

// One name over two columns that is two names may be two speakers; a
// name used once a letter off one used often may be that one.
func TestDoubtTwoSpeakersAndVariants(t *testing.T) {
	page := bilingual(
		[]run{},
		[]run{bold(ctr("MILO AND TESSA"))},
		[]run{},
		[]run{at(1.2, "Bonan nokton."), at(4.4, "Good night.")},
		[]run{},
		[]run{bold(ctr("MILO"))},
		[]run{at(2.0, "Sleep well.")},
		[]run{},
		[]run{bold(ctr("MILLO"))},
		[]run{at(2.0, "Sleep well, all of you.")},
	)
	ds, text := doubtsOf(t, noted(t, [][]line{page}, 8.27))
	if count(ds, lex.DoubtTwoSpeakers) != 2 || count(ds, lex.DoubtNameVariant) != 1 {
		t.Fatalf("doubts %+v in\n%s", ds, text)
	}
	taken := applied(t, applied(t, text, lex.DoubtTwoSpeakers), lex.DoubtNameVariant)
	got := kinds(fountain.Parse(scenes, strings.NewReader(taken)))
	for _, w := range []string{"speaker: MILO\ndialog: Bonan nokton.", "speaker: TESSA\ndialog: Good night.",
		"speaker: MILO\ndialog: Sleep well"} {
		if !strings.Contains(got, w) {
			t.Errorf("no %q in\n%s", w, got)
		}
	}
	// names a digit apart, or two letters, are no variants
	for _, c := range []struct {
		a, b string
		want bool
	}{{"FURHMANN", "FUHRMANN", true}, {"EDELIN", "EDELINE", true}, {"DOMIMIK", "DOMINIK", true},
		{"GUARD 1", "GUARD 2", false}, {"JAMES", "JAMIE", false}, {"MARC", "MARKUS", false}} {
		if oneEdit(c.a, c.b) != c.want {
			t.Errorf("oneEdit(%s, %s) is %v", c.a, c.b, !c.want)
		}
	}
}

// Parentheticals in small capitals are read as typed, a note offering
// the standard's lower case (names and I kept) where the typist gave
// them another, and the capitals the script shows them in second; one
// never closed is in doubt too. A word of a cue is kept only as a name
// ("Ben"), not the "and" of "ANNA AND BEN".
func TestDoubtParens(t *testing.T) {
	const step = 1.0 / 6
	page := []line{ln(1, 1.0, at(1.5, "INT. HALL - NIGHT")),
		ln(1, 1.0+2*step, at(1.5, "Anna waits by the door and Ben comes in."))}
	y := 1.0 + 2*step
	for _, p := range []string{"(In Dutch)", "(Softly)", "(smiling)", "(To Ben)", "(I'm sorry)", "(PUZZLED, TO BEN)"} {
		y += 2 * step
		page = append(page, ln(1, y, at(3.7, "ANNA")), ln(1, y+step, sc(at(3.1, p))),
			ln(1, y+2*step, at(2.5, "Hello there.")), ln(1, y+4*step, at(1.5, "Ben nods.")))
		y += 4 * step
	}
	y += 2 * step
	page = append(page, ln(1, y, at(3.4, "ANNA AND BEN")), ln(1, y+step, sc(at(3.1, "(GETTING UP AND LEAVING)"))),
		ln(1, y+2*step, at(2.5, "Bye now.")), ln(1, y+4*step, at(1.5, "The door shuts.")))
	y += 6 * step
	page = append(page, ln(1, y, at(3.7, "BEN")), ln(1, y+step, sc(at(3.1, "(without looking"))),
		ln(1, y+2*step, at(2.5, "Bye.")))
	s := noted(t, [][]line{page}, 8.5)
	ds, text := doubtsOf(t, s)
	if count(ds, lex.DoubtParenCase) != 5 || count(ds, lex.DoubtParenOpen) != 1 || !strings.Contains(text, "(In Dutch)") {
		t.Fatalf("doubts %+v in\n%s", ds, text)
	}
	for _, d := range ds {
		if up := strings.ToUpper(d.Reading); d.Kind == lex.DoubtParenCase && up != d.Reading &&
			(len(d.Alternatives) != 2 || d.Alternatives[1] != up) {
			t.Errorf("%q: alternatives %q, not the standard and the capitals", d.Reading, d.Alternatives)
		}
	}
	got := applied(t, applied(t, text, lex.DoubtParenOpen), lex.DoubtParenCase)
	for _, w := range []string{"(in Dutch)\nHello there.", "(softly)", "(smiling)", "(to Ben)", "(I'm sorry)",
		"(puzzled, to Ben)", "(getting up and leaving)\nBye now.", "(without looking)\nBye."} {
		if !strings.Contains(got, w) {
			t.Errorf("no %q in\n%s", w, got)
		}
	}
}

// The standard's form of a parenthetical: lower case, the pronoun I and
// the words kept (names) with their capital.
func TestStandardParen(t *testing.T) {
	keep := func(w string) bool { return w == "english" || w == "anna" }
	for _, c := range []struct{ in, want string }{
		{"(In English)", "(in English)"},
		{"(IN ENGLISH)", "(in English)"},
		{"(laughs)", "(laughs)"},
		{"(Anna's turn)", "(Anna's turn)"},
		{"(TO ANNA, AS I'M LEAVING)", "(to Anna, as I'm leaving)"},
		{"(Looks at DOMINIK)", "(looks at DOMINIK)"},
		{"(I know)", "(I know)"},
	} {
		if got := standardParen(c.in, keep); got != c.want {
			t.Errorf("standardParen(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

// An opener centred over a speech's two columns goes to both sides; a
// note offers it to the left one only.
func TestDoubtOpenerBoth(t *testing.T) {
	page := bilingual(
		[]run{},
		[]run{bold(ctr("TESSA"))},
		[]run{ctr("(whispering)")},
		[]run{at(1.2, "Nu, bone. Tio"), at(4.4, "Well, then. That")},
		[]run{at(1.2, "ja veras."), at(4.4, "is true.")},
	)
	ds, text := doubtsOf(t, noted(t, [][]line{page}, 8.27))
	if count(ds, lex.DoubtOpenerBoth) != 1 || strings.Count(lex.StripNotes(text), "(whispering)") != 2 {
		t.Fatalf("doubts %+v in\n%s", ds, text)
	}
	got := applied(t, text, lex.DoubtOpenerBoth)
	if strings.Count(got, "(whispering)") != 1 || !strings.Contains(got, "TESSA ^\nWell, then.") {
		t.Errorf("applied:\n%s", got)
	}
}

// A page that ends early (a forced page break) is no paragraph cut by it.
func TestPageCutAfterForcedBreak(t *testing.T) {
	const step = 1.0 / 6
	var page1 []line
	for y := 1.0; y < 9.5; y += 2 * step {
		page1 = append(page1, ln(1, y, at(1.5, "The tide comes in and the tide goes out again.")))
	}
	page2 := []line{ln(2, 1.0, at(1.5, "The boats rock in the harbour and the old crane swings over the"))}
	page3 := []line{ln(3, 1.0, at(1.5, "quay, where a fisherman counts his nets."))}
	got := kinds(noted(t, [][]line{page1, page2, page3}, 8.5))
	if !strings.Contains(got, "newpage") {
		t.Errorf("no forced page break:\n%s", got)
	}
}

// A heading's line full to the margin and the line under it: one heading
// where all says it wrapped ("… HARBOUR WALL" / "OF VELLA - NIGHT"); kept
// apart, a note offering the join, where the line under it is a sentence
// of its own; a paragraph in capitals under it (a shot's action) neither.
func TestWrapJoin(t *testing.T) {
	const step = 1.0 / 6
	full := "Gulls wheel over the grey water and the boats knock about."
	var page []line
	y := 1.0
	add := func(ls ...line) {
		page = append(page, ls...)
	}
	body := func() {
		y += step
		for k := 0; k < 2; k++ {
			y += step
			add(ln(1, y, at(1.5, full)))
		}
		y += 2 * step
	}
	// (the heading's words end where the next word would pass the margin)
	add(ln(1, y, at(1.5, "INT. HARBOUR MASTER'S OFFICE ON THE OLD NORTH HARBOUR WALL")))
	y += step
	add(ln(1, y, at(1.5, "OF VELLA - NIGHT")))
	body()
	add(ln(1, y, at(1.5, "EXT. QUAY BESIDE THE LIGHTHOUSE AND THE FISH MARKET OF THE")))
	y += step
	add(ln(1, y, at(1.5, "NETS LIE IN HEAPS EVERYWHERE ON THE STONES.")))
	body()
	add(ln(1, y, at(1.5, "EXT. QUAY BESIDE THE LIGHTHOUSE AND THE FISH MARKET OF THE")))
	y += step
	add(ln(1, y, at(1.5, "OLD TOWN WHERE THE NETS LIE DRYING IN HEAPS ON THE STONES")))
	y += step
	add(ln(1, y, at(1.5, "AND THE GULLS FIGHT OVER WHAT THE BOATS LEFT BEHIND.")))
	body()
	s := noted(t, [][]line{page}, 8.5)
	ds, text := doubtsOf(t, s)
	if !strings.Contains(text, "INT. HARBOUR MASTER'S OFFICE ON THE OLD NORTH HARBOUR WALL OF VELLA - NIGHT\n") ||
		count(ds, lex.DoubtWrapJoin) != 1 || strings.Count(text, "\nOLD TOWN WHERE") != 1 {
		t.Fatalf("doubts %+v in\n%s", ds, text)
	}
	got := applied(t, text, lex.DoubtWrapJoin)
	if !strings.Contains(got, "FISH MARKET OF THE NETS LIE IN HEAPS EVERYWHERE ON THE STONES.\n") {
		t.Errorf("not joined:\n%s", got)
	}
}

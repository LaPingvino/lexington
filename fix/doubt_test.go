package fix

import (
	"strings"
	"testing"

	"github.com/LaPingvino/lexington/fountain"
	"github.com/LaPingvino/lexington/lex"
	"github.com/LaPingvino/lexington/rules"
)

// The notes an import with -importnotes writes (pdfin), as they read;
// a parenthetical in capitals.
const (
	inCapitals  = "(IN GERMAN)"
	inLower     = "(in German)"
	variantNote = `[[import name-variant: a name a letter off FUHRMANN, which has 8 speeches — "FURHMANN" → "FUHRMANN"]]`
	properNote  = `[[import proper-noun: small capitals hide the case; a name of a language, people or faith, ` +
		`a month or a day — "esperanto" → "Esperanto"]]`
)

// doubtOf is the doubt of a note as Doubts reads it.
func doubtOf(t *testing.T, note string) lex.Doubt {
	t.Helper()
	d, err := lex.ParseDoubt(strings.TrimSuffix(strings.TrimPrefix(note, "[["), "]]"))
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// A name variant's choice, for all like it: the cues of that name, their
// extensions kept and the note gone; not a longer name ("YOUNG
// FURHMANN", "FURHMANNS"), nor the name in the action or in another
// note.
func TestFromDoubtNameVariant(t *testing.T) {
	c, ok := FromDoubt(doubtOf(t, variantNote), 0)
	if !ok {
		t.Fatal("no correction")
	}
	if got, want := c.Words(), "On character cues, reading exactly “FURHMANN”: rewrite it as “FUHRMANN”."; got != want {
		t.Errorf("in words: %q, want %q", got, want)
	}
	text := "INT. HALL - DAY\n\nAnna waits.\n\nFUHRMANN\nWho?\n\n" +
		"FURHMANN " + variantNote + " (V.O.)\nMe.\n\nFURHMANN\nAgain.\n\nFURHMANNS\nWe are.\n\nYOUNG FURHMANN\nMe too.\n\n" +
		"Anna sees FURHMANN at the door. [[FURHMANN, really?]]\n"
	got, n := fix1(t, text, c)
	want := strings.NewReplacer("FURHMANN "+variantNote+" (V.O.)", "FUHRMANN (V.O.)",
		"FURHMANN\nAgain.", "FUHRMANN\nAgain.").Replace(text)
	if got != want || n != 2 {
		t.Errorf("%d changes:\n%s\nwant:\n%s", n, got, want)
	}
	if again, n := fix1(t, got, c); n != 0 || again != got {
		t.Errorf("applied twice: %d changes", n)
	}
}

// A proper noun's choice: the word everywhere, as written and as a word
// (not "esperantist", not "ESPERANTO"); its notes go, another's stays.
func TestFromDoubtProperNoun(t *testing.T) {
	c, ok := FromDoubt(doubtOf(t, properNote), 0)
	if !ok {
		t.Fatal("no correction")
	}
	if got, want := c.Words(), "On every line, with the word “esperanto”: write the word as “Esperanto”."; got != want {
		t.Errorf("in words: %q, want %q", got, want)
	}
	text := "EXT. ESPERANTO SQUARE - DAY\n\nThey speak esperanto " + properNote + ", an esperantist's esperanto.\n\n" +
		"ANNA\n(in *esperanto*)\nMi parolas esperanton [[import proper-noun: x — \"esperanton\" → \"Esperanton\"]].\n"
	got, n := fix1(t, text, c)
	want := "EXT. ESPERANTO SQUARE - DAY\n\nThey speak Esperanto, an esperantist's Esperanto.\n\n" +
		"ANNA\n(in *Esperanto*)\nMi parolas esperanton [[import proper-noun: x — \"esperanton\" → \"Esperanton\"]].\n"
	if got != want || n != 2 {
		t.Errorf("%d changes:\n%s\nwant:\n%s", n, got, want)
	}
}

// Words are found as words in any script: no letter (ŝ, é) right before
// or after them.
func TestWordBoundaries(t *testing.T) {
	c := rules.Correction{Word: "ŝi", Result: "Ŝi"}
	got, _ := fix1(t, "Ŝia hundo; ŝi venas, kaj ŝia kato. Diŝi ŝi.\n", c)
	if want := "Ŝia hundo; Ŝi venas, kaj ŝia kato. Diŝi Ŝi.\n"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	c = rules.Correction{On: []string{"action"}, Word: "café", Case: rules.CaseUpper}
	if got, _ := fix1(t, "A café, cafés.\n", c); got != "A CAFÉ, cafés.\n" {
		t.Errorf("case on the word: %q", got)
	}
}

// Text: an element whose whole text is exactly that (its notes aside; a
// cue's name, its extensions aside), in its case: the cue "FURHMANN" and
// "FURHMANN (V.O.)", not "Furhmann"; the rest of the line kept.
func TestExactText(t *testing.T) {
	c := rules.Correction{On: []string{lex.TypeSpeaker}, Text: "FURHMANN", Result: "FUHRMANN"}
	if got, want := c.Words(), "On character cues, reading exactly “FURHMANN”: rewrite it as “FUHRMANN”."; got != want {
		t.Errorf("in words: %q, want %q", got, want)
	}
	text := "FURHMANN " + variantNote + "\nOne.\n\nFURHMANN (V.O.)\nTwo.\n\n@Furhmann\nThree.\n\n" +
		"FURHMANN [[a note of one's own]]\nFour.\n"
	got, n := fix1(t, text, c)
	want := "FUHRMANN\nOne.\n\nFUHRMANN (V.O.)\nTwo.\n\n@Furhmann\nThree.\n\nFUHRMANN [[a note of one's own]]\nFour.\n"
	if got != want || n != 3 {
		t.Errorf("%d changes:\n%s\nwant:\n%s", n, got, want)
	}
	c = rules.Correction{On: []string{"action"}, Text: "Rain - again.", Result: "Rain again."}
	if got, n := fix1(t, "Rain - again.\n\nRain – again.\n\nRain - again. And sun.\n", c); n != 1 ||
		got != "Rain again.\n\nRain – again.\n\nRain - again. And sun.\n" {
		t.Errorf("as written: %d %q", n, got)
	}
}

// A choice that holds for its place only makes no rule: a sentence's
// first word, rows; nor an alternative the doubt has not.
func TestFromDoubtNone(t *testing.T) {
	for _, d := range []lex.Doubt{
		{Kind: lex.DoubtSentenceCase, Reading: "esperanto", Alternatives: []string{"Esperanto"}},
		{Kind: lex.DoubtTwoSpeakers, Reading: "ANNA AND BEN", Alternatives: []string{"ANNA"}},
		{Kind: lex.DoubtHeading, Rows: true, Reading: "scene: MIRA", Alternatives: []string{"speaker: MIRA"}},
	} {
		if c, ok := FromDoubt(d, 0); ok {
			t.Errorf("%s: %+v", d.Kind, c)
		}
	}
	if _, ok := FromDoubt(doubtOf(t, variantNote), 1); ok {
		t.Error("a second alternative it has not")
	}
	paren := lex.Doubt{Kind: lex.DoubtParenCase, Reading: "(In German)", Alternatives: []string{inLower, inCapitals}}
	c, ok := FromDoubt(paren, 0)
	if !ok {
		t.Fatal("a parenthetical's case")
	}
	got, _ := fix1(t, "ANNA\n(In German)\nJa.\n\nBEN\n(In German) Nein.\n", c)
	if want := "ANNA\n(in German)\nJa.\n\nBEN\n(in German) Nein.\n"; got != want {
		t.Errorf("got %q", got)
	}
}

// The rule is kept as the script's other corrections are (its Fix-Up
// block) and read back the same, to apply again after a re-import; to
// the rows a re-import reads, too.
func TestFromDoubtKept(t *testing.T) {
	c, _ := FromDoubt(doubtOf(t, variantNote), 0)
	block, err := rules.ScriptCorrectionsBlock([]rules.Correction{c})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(block, `Text = "FURHMANN"`) {
		t.Errorf("block:\n%s", block)
	}
	_, back, err := rules.ScriptCorrections(block)
	if err != nil || len(back) != 1 || back[0].Words() != c.Words() || back[0].Text != c.Text ||
		back[0].Result != c.Result {
		t.Fatalf("read back %v: %+v", err, back)
	}
	rows := lex.Screenplay{
		{Type: lex.TypeSpeaker, Contents: "FURHMANN " + variantNote + " (V.O.)"},
		{Type: lex.TypeDialog, Contents: "Me."},
		{Type: lex.TypeEmpty},
		{Type: lex.TypeAction, Contents: "FURHMANN waits."},
	}
	out, res, err := Apply(rows, []string{"1"}, back, Env{})
	if err != nil || len(res[0].Matched) != 1 || len(res[0].Changes) != 1 {
		t.Fatalf("%v %+v", err, res)
	}
	if out[0].Contents != "FUHRMANN (V.O.)" || out[3].Contents != "FURHMANN waits." {
		t.Errorf("%+v", out)
	}
}

// Text and Word go alone, without spaces around them.
func TestExactValidate(t *testing.T) {
	for _, c := range []rules.Correction{
		{Word: "x", Pattern: "<text>", Result: "y"},
		{Text: "x", Regexp: "x", Result: "y"},
		{Text: "x", Word: "x", Result: "y"},
		{Word: " x", Result: "y"},
	} {
		if c.Validate() == nil {
			t.Errorf("valid: %+v", c)
		}
	}
	if err := (rules.Correction{Word: "x", Result: "y"}).Validate(); err != nil {
		t.Error(err)
	}
}

// The other import notes on a line the rule changes come along: a
// reading that has the word rewritten as the text is (it still applies),
// one the rewrite settles taken out; a rows note's rows corrected as
// the script's.
func TestNotesComeAlong(t *testing.T) {
	note := func(d lex.Doubt) string { return "[[" + d.Note() + "]]" }
	paren := note(lex.Doubt{Kind: lex.DoubtParenCase, Scope: "speeches", Reason: "as typed",
		Reading: "(In german)", Alternatives: []string{inLower, inCapitals}})
	german := note(lex.Doubt{Kind: lex.DoubtProperNoun, Reason: "small capitals", Reading: "german",
		Alternatives: []string{"German"}})
	speakers := note(lex.Doubt{Kind: lex.DoubtProperNoun, Reason: "small capitals", Reading: "german-speakers",
		Alternatives: []string{"German-speakers"}})
	text := "ANNA\n(In german) " + paren + "\nFor german " + german + " and german-speakers " + speakers + ".\n"
	c, _ := FromDoubt(doubtOf(t, german), 0)
	got, n := fix1(t, text, c)
	wantParen := note(lex.Doubt{Kind: lex.DoubtParenCase, Scope: "speeches", Reason: "as typed",
		Reading: "(In German)", Alternatives: []string{inLower, inCapitals}})
	want := "ANNA\n(In German) " + wantParen + "\nFor German and German-speakers.\n"
	if got != want || n != 2 {
		t.Fatalf("%d changes:\n%s\nwant:\n%s", n, got, want)
	}
	for _, d := range fountain.Doubts(got) {
		if _, err := fountain.ApplyDoubt(got, en, d, 0); err != nil {
			t.Errorf("%s: %v", d.Group(), err)
		}
	}
	// a rows note with the cue in its rows
	rows := note(lex.Doubt{Kind: lex.DoubtOpenerBoth, Reason: "both sides", Rows: true,
		Reading: "speaker: FURHMANN\nparen: (aside)", Alternatives: []string{"speaker: FURHMANN"}})
	c, _ = FromDoubt(doubtOf(t, variantNote), 0)
	got, _ = fix1(t, "FURHMANN "+variantNote+" "+rows+"\n(aside)\nHi.\n", c)
	wantRows := note(lex.Doubt{Kind: lex.DoubtOpenerBoth, Reason: "both sides", Rows: true,
		Reading: "speaker: FUHRMANN\nparen: (aside)", Alternatives: []string{"speaker: FUHRMANN"}})
	if want := "FUHRMANN " + wantRows + "\n(aside)\nHi.\n"; got != want {
		t.Errorf("rows note:\n%s\nwant:\n%s", got, want)
	}
}

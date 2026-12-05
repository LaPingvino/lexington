package fix

import (
	"slices"
	"strings"
	"testing"

	"github.com/LaPingvino/lexington/fountain"
	"github.com/LaPingvino/lexington/lex"
	"github.com/LaPingvino/lexington/rules"
)

var en = rules.DefaultConf().Language("en")

// The texts the tests have more than once: a transition, a numbered
// heading's pattern and its result.
const (
	cutTo          = "CUT TO:"
	scenePattern   = "Scene <number> - <text>"
	numberedResult = "<text> #<number>#"
)

// fix1 is text with the correction applied, and how many places it changed.
func fix1(t *testing.T, text string, c rules.Correction) (string, int) {
	t.Helper()
	out, res, err := CorrectText(text, en, c)
	if err != nil {
		t.Fatal(err)
	}
	return out, len(res.Changes)
}

func preset(t *testing.T, key string) rules.Correction {
	t.Helper()
	c, ok := rules.CorrectionPresets()[key]
	if !ok {
		t.Fatalf("no preset %q", key)
	}
	return c
}

func TestNumberedSceneHeadings(t *testing.T) {
	text := "Title: The Kite\n\nScene 3 - int. kitchen, morning\n\nPia waits.\n\n" +
		"Scene 4 - ext. & int.\n\nShe runs.\n\nScene 5 - on the roof & elsewhere -\nThe wind.\n"
	c := rules.Correction{Pattern: scenePattern, Result: numberedResult, Case: rules.CaseUpper, Element: "heading"}
	got, n := fix1(t, text, c)
	want := "Title: The Kite\n\nINT. KITCHEN, MORNING #3#\n\nPia waits.\n\n" +
		"EXT. & INT. #4#\n\nShe runs.\n\n.ON THE ROOF & ELSEWHERE #5#\n\nThe wind.\n"
	if got != want || n != 3 {
		t.Errorf("got %d changes:\n%s\nwant:\n%s", n, got, want)
	}
	if again, n := fix1(t, got, c); n != 0 || again != got {
		t.Errorf("applied twice: %d changes", n)
	}
}

func TestNumberedIntExt(t *testing.T) {
	text := "3. EXT – MARKET SQUARE – DAY\n\nCROWDS.\n\n4. INT – BAKERY – NIGHT\n\nBREAD.\n"
	c := rules.Correction{Pattern: "<number>. <int/ext> – <text>",
		Result: "<int/ext> <text> #<number>#", Element: lex.TypeScene}
	got, _ := fix1(t, text, c)
	if !strings.Contains(got, "EXT. MARKET SQUARE – DAY #3#\n") || !strings.Contains(got, "INT. BAKERY – NIGHT #4#\n") {
		t.Errorf("got\n%s", got)
	}
}

func TestSplitGluedCues(t *testing.T) {
	text := "Rain.\n\nTHE GUARD(quietly)\nWho goes there?\n\nTHE GUARD (V.O.)\nStop.\n"
	got, n := fix1(t, text, preset(t, "split-glued-cues"))
	want := "Rain.\n\nTHE GUARD\n(quietly)\nWho goes there?\n\nTHE GUARD (V.O.)\nStop.\n"
	if got != want || n != 1 {
		t.Errorf("got %d:\n%q", n, got)
	}
	// with a space, as a format with the parenthetical on the cue's line prints it
	text = "BOB (quietly)\nHi.\n\nBOB (V.O.)\nHo.\n"
	got, n = fix1(t, text, preset(t, "paren-own-line"))
	if want := "BOB\n(quietly)\nHi.\n\nBOB (V.O.)\nHo.\n"; got != want || n != 1 {
		t.Errorf("paren on the cue's line: %d %q", n, got)
	}
}

func TestSplitNameColon(t *testing.T) {
	text := "Rain.\n\nBOB: Who goes there?\n\nANNA: Me.\n"
	got, n := fix1(t, text, preset(t, "split-name-colon"))
	if want := "Rain.\n\nBOB\nWho goes there?\n\nANNA\nMe.\n"; got != want || n != 2 {
		t.Errorf("got %d %q", n, got)
	}
}

func TestCentredCues(t *testing.T) {
	text := "THE TWO WALK ON.\n\n>MIRA<\n\nWhere now?\n\n>TOMAS<\n\n>Home.<\n\n" +
		"!(LAUGHS)\n\n>MIRA<\n!(SMILES)\n\nGood.\n\n>(IN SPANISH) WE GO HOME TOMORROW, ALL OF US.<\n"
	c := rules.Correction{On: []string{"centered"}, Pattern: "<NAME>", Element: "cue"}
	got, n := fix1(t, text, c)
	want := "THE TWO WALK ON.\n\nMIRA\nWhere now?\n\nTOMAS\nHome.\n\n" +
		"!(LAUGHS)\n\nMIRA\n(SMILES)\nGood.\n\n>(IN SPANISH) WE GO HOME TOMORROW, ALL OF US.<\n"
	if got != want || n != 3 {
		t.Errorf("got %d:\n%q\nwant\n%q", n, got, want)
	}
}

func TestJoinAcrossBlankLines(t *testing.T) {
	// a paragraph that goes on in small letters; not a heading's next
	// paragraph, nor one that starts a sentence of its own
	text := "Scene 3 - int. room\n\nThe clock on the wall ticks\n\n" +
		"slowly, and nobody looks\n\nat it.\n\nPIA\nHello.\n\nA door\n\nOpens.\n"
	got, n := fix1(t, text, preset(t, "join-blank"))
	want := "Scene 3 - int. room\n\nThe clock on the wall ticks slowly, and nobody looks at it.\n\n" +
		"PIA\nHello.\n\nA door\n\nOpens.\n"
	if got != want || n != 1 {
		t.Errorf("got %d:\n%q", n, got)
	}
}

func TestDropDebris(t *testing.T) {
	text := "Pia waits.\n\n12.\n\nShe runs.\n\n13.\n\nShe stops.\n\n(MORE)\n"
	got, n := fix1(t, text, preset(t, "drop-page-numbers"))
	if want := "Pia waits.\n\nShe runs.\n\nShe stops.\n\n(MORE)\n"; got != want || n != 2 {
		t.Errorf("got %d:\n%q", n, got)
	}
	got, n = fix1(t, got, preset(t, "drop-more-contd"))
	if want := "Pia waits.\n\nShe runs.\n\nShe stops.\n"; got != want || n != 1 {
		t.Errorf("(MORE): %d %q", n, got)
	}
}

func TestCollapseSpaces(t *testing.T) {
	got, n := fix1(t, "She   looks    out at\nthe  sea.\n", preset(t, "collapse-spaces"))
	if got != "She looks out at\nthe sea.\n" || n != 2 {
		t.Errorf("got %d %q", n, got)
	}
}

func TestHyphens(t *testing.T) {
	text := "The sol- diers wait. More soldiers come.\n\n" +
		"A self- portrait of the portrait painter, in a quarter-\nmile line.\n"
	got, n := fix1(t, text, preset(t, "join-hyphens"))
	want := "The soldiers wait. More soldiers come.\n\nA self-portrait of the portrait painter, in a quarter-mile line.\n"
	if got != want || n != 2 {
		t.Errorf("got %d:\n%q\nwant\n%q", n, got, want)
	}
}

func TestNarration(t *testing.T) {
	text := "Pia at the window.\n\n\"She was nine when the kite\nflew away.\"\n\nShe turns.\n"
	got, _ := fix1(t, text, rules.Correction{Pattern: "\"<text>", Cue: narrator})
	if want := "Pia at the window.\n\nNARRATOR (V.O.)\n" +
		"\"She was nine when the kite\nflew away.\"\n\nShe turns.\n"; got != want {
		t.Errorf("got %q", got)
	}
}

func TestVoiceOverCue(t *testing.T) {
	text := ".VOICE OVER\n\n\"One.\"\n\nRain.\n\n.VOICE OVER\n\n\"Two.\"\n\n.VOICE OVER\n\"Three.\"\n"
	c := rules.Correction{On: []string{lex.TypeScene}, Pattern: "VOICE OVER", Result: narrator, Element: "cue"}
	got, n := fix1(t, text, c)
	if want := "NARRATOR (V.O.)\n\"One.\"\n\n" +
		"Rain.\n\nNARRATOR (V.O.)\n\"Two.\"\n\nNARRATOR (V.O.)\n\"Three.\"\n"; got != want || n != 3 {
		t.Errorf("got %d %q", n, got)
	}
}

func TestShots(t *testing.T) {
	text := "A RED FLAG—\n\n—waves.\n\n17 A GLASS OF WATER—\n\n—full.\n"
	got, _ := fix1(t, text, rules.Correction{Pattern: "<number> <CAPITALS>—",
		Result: "<CAPITALS> #<number>#", Element: lex.TypeScene})
	if !strings.Contains(got, "\n.A GLASS OF WATER #17#\n") || !strings.HasPrefix(got, "A RED FLAG—\n") {
		t.Errorf("got %q", got)
	}
}

// The title page, a boneyard and the end blocks are no lines a
// correction looks at.
func TestLeavesTitleAndBlocks(t *testing.T) {
	text := "Title: 12\n\n12\n\nPia.\n\n/* an old\n12\n*/\n\n/* Notes\n12\n*/\n"
	got, res, err := CorrectText(text, en, rules.Correction{Pattern: "<number>", Drop: true})
	if err != nil || len(res.Matched) != 1 || res.Matched[0] != 2 {
		t.Fatalf("matched %v %v", res.Matched, err)
	}
	if want := "Title: 12\n\nPia.\n\n/* an old\n12\n*/\n\n/* Notes\n12\n*/\n"; got != want {
		t.Errorf("got %q", got)
	}
}

func TestBadRegexp(t *testing.T) {
	if _, _, err := CorrectText("x\n", en, rules.Correction{Regexp: "(oops", Drop: true}); err == nil {
		t.Error("no error")
	}
	if err := (rules.Correction{Pattern: "x"}).Validate(); err == nil {
		t.Error("a correction that does nothing")
	}
	if err := (rules.Correction{Drop: true, Case: rules.CaseUpper}).Validate(); err == nil {
		t.Error("Drop with another action")
	}
	if err := (rules.Correction{On: []string{"nonsense"}, Drop: true}).Validate(); err == nil {
		t.Error("an element that is none")
	}
}

func TestRemoveEmphasis(t *testing.T) {
	text := "**INT. HOUSE - DAY**\n\nPia waits, *very* still.\n\n> _CUT TO:_\n\n" +
		"**EXT. GARDEN - NIGHT**\n\nThe 2\\*4 _plank_.\n\n> _DISSOLVE TO:_\n\n_FADE OUT._\n"
	under := rules.Correction{On: []string{"transition", lex.TypeAction},
		Pattern: "<CAPITALS>", Emphasis: rules.EmphasisUnderline, RemoveEmphasis: rules.EmphasisUnderline}
	got, n := fix1(t, text, under)
	want := "**INT. HOUSE - DAY**\n\nPia waits, *very* still.\n\nCUT TO:\n\n" +
		"**EXT. GARDEN - NIGHT**\n\nThe 2\\*4 _plank_.\n\nDISSOLVE TO:\n\nFADE OUT.\n"
	if got != want || n != 3 {
		t.Fatalf("got %d changes:\n%q\nwant\n%q", n, got, want)
	}
	got, n = fix1(t, got, preset(t, "remove-emphasis"))
	if n != 4 || !strings.HasPrefix(got, "!INT. HOUSE - DAY\n") { // action still, as it was read
		t.Fatalf("all emphasis: %d\n%s", n, got)
	}
	for _, sp := range lex.Emphasis(got) {
		if sp.Bold || sp.Italic || sp.Underline {
			t.Errorf("emphasis left: %q", sp.Text)
		}
	}
	for in, want := range map[string]string{
		"Pia waits, *very* still.": "Pia waits, very still.",
		"The 2\\*4 _plank_.":       "The 2*4 plank.", // reads the same: no escape needed
		"_**CUT TO:**_":            cutTo,
		"***Loud*** and **bold**":  "Loud and bold",
		"snake * case * stays":     "snake * case * stays",
		"_A_ line [[a _note_]]":    "A line [[a _note_]]",
	} {
		if got := RemoveEmphasis(in, rules.RemoveAll); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
	for in, want := range map[string]string{
		"_**ACT ONE**_":     "**ACT ONE**",
		"***bold italic***": "***bold italic***",
		"*a* _b_":           "*a* b",
	} {
		if got := RemoveEmphasis(in, rules.EmphasisUnderline); got != want {
			t.Errorf("underline %q: %q, want %q", in, got, want)
		}
	}
	if got := RemoveEmphasis("***bold italic***", rules.EmphasisItalic); got != "**bold italic**" {
		t.Errorf("italic off: %q", got)
	}
}

// A correction leaves every line it does not change as it was, byte for
// byte: force marks, notes, a boneyard, dual dialogue, a centred line,
// the end blocks; and one that matches nothing the whole text.
func TestUntouchedLinesStay(t *testing.T) {
	text := "Title: Mess\nAuthor: Me\n\n.flashback   [[note]]\n\n!SHOUTING IN ACTION\n\nBOB ^\nHi.\n\n" +
		"ANNA\n(quietly)\n_Hello_  there.\n\n/* old\nscene 12\n*/\n\n>  THE END  <\n\n" +
		"scene 12 - int. hall\n\n   indented action\n\n" +
		"@mcGREGOR\nYes.\n\n/* Fix-Up\nheading: Scene <number> - <text>\n*/\n"
	same, res, err := CorrectText(text, en, rules.Correction{Pattern: "Nothing like this", Drop: true})
	if err != nil || same != text || len(res.Changes) != 0 {
		t.Fatalf("a correction that matches nothing changed the text: %v\n%s", err, same)
	}
	got, n := fix1(t, text, rules.Correction{Pattern: "scene <number> - <text>",
		Result: numberedResult, Case: rules.CaseUpper, Element: lex.TypeScene})
	if n != 1 {
		t.Fatalf("%d changes:\n%s", n, got)
	}
	a, b := strings.Split(text, "\n"), strings.Split(got, "\n")
	if len(a) != len(b) {
		t.Fatalf("%d lines, were %d:\n%s", len(b), len(a), got)
	}
	for i := range a {
		if a[i] != b[i] && a[i] != "scene 12 - int. hall" {
			t.Errorf("line %d: %q, was %q", i+1, b[i], a[i])
		}
	}
	if !strings.Contains(got, "\nINT. HALL #12#\n") {
		t.Errorf("the heading:\n%s", got)
	}
}

// What a change is, line by line, for a preview.
func TestTextChanges(t *testing.T) {
	text := "Rain.\n\nTHE GUARD(quietly)\nWho goes there?\n"
	_, res, err := CorrectText(text, en, preset(t, "split-glued-cues"))
	if err != nil || len(res.Changes) != 1 {
		t.Fatal(err, res)
	}
	c := res.Changes[0]
	if c.Line != 2 || strings.Join(c.Before, "|") != "THE GUARD(quietly)" ||
		strings.Join(c.After, "|") != "THE GUARD|(quietly)" {
		t.Errorf("%+v", c)
	}
	if len(res.Matched) != 1 || res.Matched[0] != 2 {
		t.Errorf("matched %v", res.Matched)
	}
}

// On rows, as the command line has them from any format.
func TestApplyRows(t *testing.T) {
	s := lex.Screenplay{
		{Type: lex.TypeScene, Contents: "_INT. HOUSE - DAY_"},
		{Type: lex.TypeEmpty},
		{Type: lex.TypeAction, Contents: "Anna waits.", Element: "Shot"},
		{Type: lex.TypeEmpty},
		{Type: lex.TypeTrans, Contents: "_CUT TO:_", Revision: "Blue"},
	}
	out, res, err := Apply(s, []string{"remove-underlines"}, []rules.Correction{preset(t, "remove-underlines")}, EnvOf(en))
	if err != nil || len(res) != 1 || len(res[0].Changes) != 2 {
		t.Fatalf("%v %+v", err, res)
	}
	if out[0].Contents != "INT. HOUSE - DAY" || out[4].Contents != cutTo ||
		out[4].Revision != "Blue" || out[2].Element != "Shot" {
		t.Errorf("%+v", out)
	}
	// a type of another program's goes when the element changes
	toScene := rules.Correction{On: []string{lex.TypeAction}, Element: lex.TypeScene, Case: rules.CaseUpper}
	out, _, err = Apply(out, nil, []rules.Correction{toScene}, EnvOf(en))
	if err != nil {
		t.Fatal(err)
	}
	if out[2].Type != lex.TypeScene || out[2].Element != "" || out[2].Contents != "ANNA WAITS." {
		t.Errorf("%+v", out[2])
	}
}

func TestLegacyRules(t *testing.T) {
	block := "heading: Scene <number> - <text> → <text> #<number>#\ndrop: /^\\*/ \\d+$/\n" +
		"join: <unfinished>\nemphasis: > _<text>_ <\nsplit cue: <NAME>(<text>)\n" +
		"narration: \"<text> → NARRATOR (V.O.)\"\nnot a rule\n"
	keys, cs, err := rules.ScriptCorrections(block)
	if err != nil || len(cs) != 6 || len(keys) != 6 {
		t.Fatalf("%v %d %v", err, len(cs), keys)
	}
	if c := cs[0]; c.Element != lex.TypeScene || c.Case != rules.CaseUpper ||
		c.Result != numberedResult || c.Pattern != scenePattern {
		t.Errorf("heading: %+v", c)
	}
	if c := cs[1]; !c.Drop || c.Regexp != `^\*/ \d+$` {
		t.Errorf("drop: %+v", c)
	}
	if c := cs[3]; c.Emphasis != rules.EmphasisUnderline || c.RemoveEmphasis != rules.RemoveAll || c.Pattern != "<text>" ||
		len(c.On) != 1 || c.On[0] != "center" {
		t.Errorf("emphasis: %+v", c)
	}
	if c := cs[4]; c.Split != rules.SplitParen || c.Element != lex.TypeSpeaker {
		t.Errorf("split cue: %+v", c)
	}
	out, res, err := CorrectTextAll("Scene 2 - ext. yard\n\nRain on the\n\nroof.\n", en, keys, cs)
	if err != nil || out != "EXT. YARD #2#\n\nRain on the roof.\n" ||
		len(res[0].Changes) != 1 || len(res[2].Changes) != 1 {
		t.Errorf("applied: %v %q", err, out)
	}
	// written back as TOML, read the same
	b, err := rules.ScriptCorrectionsBlock(cs)
	if err != nil {
		t.Fatal(err)
	}
	_, back, err := rules.ScriptCorrections(b)
	if err != nil || len(back) != len(cs) {
		t.Fatalf("%v\n%s", err, b)
	}
	for i := range cs {
		if cs[i].Words() != back[i].Words() {
			t.Errorf("%d: %s, read back %s", i, cs[i].Words(), back[i].Words())
		}
	}
	if _, _, err := rules.ScriptCorrections("[[Correction]]\nPatern = \"x\"\nDrop = true\n"); err == nil {
		t.Error("a misspelt field read")
	}
}

func TestWords(t *testing.T) {
	c := preset(t, "split-glued-cues")
	want := "On character cues, action, like “<NAME>(<text>)”: put a parenthetical at its end on a line of its own; " +
		"make it a character cue, the lines under it its speech."
	if got := c.Words(); got != want {
		t.Errorf("%s\nwant\n%s", got, want)
	}
	for _, p := range rules.CorrectionPresetKeys() {
		for _, ph := range rules.CorrectionPresets()[p].Phrases() {
			found := false
			for _, f := range rules.PhraseFormats() {
				found = found || f == ph.Format
			}
			if !found {
				t.Errorf("%s: %q is not among PhraseFormats", p, ph.Format)
			}
		}
	}
}

func TestInverts(t *testing.T) {
	set := rules.Set{lex.TypeParen: {Join: rules.JoinAfter}, lex.TypeSpeaker: {}}
	if got := rules.CorrectionsInverting(set, rules.CorrectionPresets()); len(got) != 1 || got[0] != "paren-own-line" {
		t.Errorf("%v", got)
	}
	if got := rules.CorrectionsInverting(rules.Default, rules.CorrectionPresets()); len(got) != 0 {
		t.Errorf("the screenplay: %v", got)
	}
}

// The rows a text is read as, for a look at a fixture.
func rowsOf(text string) lex.Screenplay { return fountain.ParseLinesIn(en, strings.NewReader(text)) }

var _ = rowsOf

// A Windows text keeps its line ends, the changed lines' too.
func TestCRLF(t *testing.T) {
	text := "Rain.\r\n\r\nTHE GUARD(quietly)\r\nWho goes there?\r\n"
	got, n := fix1(t, text, preset(t, "split-glued-cues"))
	if want := "Rain.\r\n\r\nTHE GUARD\r\n(quietly)\r\nWho goes there?\r\n"; got != want || n != 1 {
		t.Errorf("%d %q", n, got)
	}
}

// The script's own are written as tables, which no Fountain reader
// takes for a note ([[…]]), and read back in their order.
func TestScriptBlockNoNotes(t *testing.T) {
	cs := []rules.Correction{preset(t, "drop-page-numbers"), preset(t, "split-glued-cues"), preset(t, "join-blank")}
	b, err := rules.ScriptCorrectionsBlock(cs)
	if err != nil || strings.Contains(b, "[[") || !strings.HasPrefix(b, "[Corrections.1]\n") {
		t.Fatalf("%v\n%s", err, b)
	}
	keys, back, err := rules.ScriptCorrections(b)
	if err != nil || len(back) != 3 || keys[2] != "3" ||
		back[1].Split != rules.SplitParen || back[2].Join != rules.JoinBlank {
		t.Errorf("%v %v %+v", err, keys, back)
	}
}

// A correction that splits a speech, a name read as a line of it made a
// cue (Element) or a cue put above a line (Cue): the cue gets the blank
// line it needs there, the change's lines count it, and the text reads
// as the correction says.
func TestSplitSpeech(t *testing.T) {
	for _, c := range []struct {
		text  string
		corr  rules.Correction
		after string
	}{
		{"INT. ROOM - DAY\n\nBOB\nHello.\nANNA\nHi.\n\nThe end.\n",
			rules.Correction{On: []string{lex.TypeDialog}, Text: "ANNA", Element: lex.TypeSpeaker}, "|ANNA|Hi."},
		{"INT. ROOM - DAY\n\nBOB\nHello.\nHi.\n\nThe end.\n",
			rules.Correction{On: []string{lex.TypeDialog}, Text: "Hi.", Cue: "ANNA"}, "|ANNA|Hi."},
	} {
		got, res, err := CorrectText(c.text, en, c.corr)
		if err != nil || len(res.Changes) != 1 {
			t.Fatalf("%+v: %v %+v", c.corr, err, res)
		}
		want := "scene: INT. ROOM - DAY\nspeaker: BOB\ndialog: Hello.\nspeaker: ANNA\ndialog: Hi.\naction: The end."
		var rows []string
		for _, r := range fountain.ParseIn(en, strings.NewReader(got)) {
			if r.Type != lex.TypeEmpty {
				rows = append(rows, r.Type+": "+r.Contents)
			}
		}
		if r := strings.Join(rows, "\n"); r != want {
			t.Errorf("%+v:\n%s\nread:\n%s", c.corr, got, r)
		}
		if a := strings.Join(res.Changes[0].After, "|"); a != c.after {
			t.Errorf("%+v: after %q, want %q", c.corr, a, c.after)
		}
	}
}

// A long parenthetical that is really a direction becomes action where
// a script would have it: above the cue before the speech's words (two
// of them in a row, one paragraph), between two speeches inside them
// (the rest under the name with (CONT'D)), after the speech at its end.
// A short one stays.
func TestLongParensAsAction(t *testing.T) {
	long := "(TO IMAGES OF JACOB, IN JERUSALEM, TEACHING A GROUP OF KIDS, WHO ARE SITTING ON THE FLOOR, LAUGHING)"
	more := "(… AND OF MUHAMMAD HELPING JAMIE AND NADIFA UNDERSTAND EACH OTHER AS THEY STUDY FROM THE SMALL BOOK)"
	text := "Rain.\n\nZAMENHOF (V.O.)\n" + long + "\n" + more + "\nCome to us.\n\n" +
		"ANNA\nI know.\n" + long + "\nI do.\n\nBOB\n(quietly)\nGo.\n" + long + "\n\nThe end.\n"
	got, n := fix1(t, text, preset(t, "long-parens-action"))
	// (the first in capitals over a line forced to be action: !)
	want := "Rain.\n\n!" + long[1:len(long)-1] + "\n" + more[1:len(more)-1] + "\n\nZAMENHOF (V.O.)\nCome to us.\n\n" +
		"ANNA\nI know.\n\n" + long[1:len(long)-1] + "\n\nANNA (CONT'D)\nI do.\n\n" +
		"BOB\n(quietly)\nGo.\n\n" + long[1:len(long)-1] + "\n\nThe end.\n"
	if got != want || n != 3 {
		t.Errorf("got %d:\n%s\nwant\n%s", n, got, want)
	}
}

// In dual dialogue (a speech and its translation side by side) the
// direction goes above the two columns, which run together; a row of
// either column made action at the end goes after them.
func TestLongParensAsActionDual(t *testing.T) {
	long := "(To images of international meetings, United Nations, European Union, and smaller ones, " +
		"showing people talking)"
	s := lex.Screenplay{
		{Type: lex.TypeAction, Contents: "Rain."}, {Type: lex.TypeEmpty},
		{Type: lex.TypeDualOpen},
		{Type: lex.TypeSpeaker, Contents: "ZAMENHOF (voiceover)"},
		{Type: lex.TypeParen, Contents: "(voiceover)"},
		{Type: lex.TypeParen, Contents: long + " [[import note: kept]]"},
		{Type: lex.TypeDialog, Contents: "Ofte kunvenas personoj."},
		{Type: lex.TypeDualNext},
		{Type: lex.TypeSpeaker, Contents: "ZAMENHOF (voiceover)"},
		{Type: lex.TypeDialog, Contents: "Often people meet."},
		{Type: lex.TypeDualClose}, {Type: lex.TypeEmpty},
		{Type: lex.TypeAction, Contents: "The end."},
	}
	got, res, err := Apply(s, nil, []rules.Correction{preset(t, "long-parens-action")}, Env{})
	if err != nil {
		t.Fatal(err)
	}
	want := lex.Screenplay{
		{Type: lex.TypeAction, Contents: "Rain."}, {Type: lex.TypeEmpty},
		{Type: lex.TypeAction, Contents: long[1:len(long)-1] + " [[import note: kept]]"}, {Type: lex.TypeEmpty},
		{Type: lex.TypeDualOpen},
		{Type: lex.TypeSpeaker, Contents: "ZAMENHOF (voiceover)"},
		{Type: lex.TypeParen, Contents: "(voiceover)"},
		{Type: lex.TypeDialog, Contents: "Ofte kunvenas personoj."},
		{Type: lex.TypeDualNext},
		{Type: lex.TypeSpeaker, Contents: "ZAMENHOF (voiceover)"},
		{Type: lex.TypeDialog, Contents: "Often people meet."},
		{Type: lex.TypeDualClose}, {Type: lex.TypeEmpty},
		{Type: lex.TypeAction, Contents: "The end."},
	}
	if !slices.Equal(got, want) || len(res[0].Changes) != 1 {
		t.Errorf("got\n%v\nwant\n%v", got, want)
	}
}

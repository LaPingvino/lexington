package fix

import (
	"strings"
	"testing"

	"github.com/LaPingvino/lexington/lex"
	"github.com/LaPingvino/lexington/rules"
)

// rowAt is the row of text read from its line that has want.
func rowAt(t *testing.T, text, want string) (lex.Line, lex.Screenplay) {
	t.Helper()
	rows := rowsOf(text)
	for _, r := range rows {
		if strings.Contains(r.Contents, want) {
			return r, rows
		}
	}
	t.Fatalf("no row with %q", want)
	return lex.Line{}, nil
}

func TestPropose(t *testing.T) {
	for _, c := range []struct {
		text, line string
		want       rules.Correction
	}{
		{"Scene 3 - int. kitchen, morning\n\nPia.\n", "Scene 3",
			rules.Correction{On: []string{lex.TypeAction}, Pattern: scenePattern,
				Result: numberedResult, Element: lex.TypeScene, Case: rules.CaseUpper}},
		{"3. EXT – MARKET SQUARE – DAY\n\nCROWDS.\n", "MARKET",
			rules.Correction{On: []string{lex.TypeAction}, Pattern: "<number>. <int/ext> – <text>",
				Result: "<int/ext> <text> #<number>#", Element: lex.TypeScene, Case: rules.CaseUpper}},
		{"Rain.\n\nTHE GUARD(quietly)\nWho?\n", "GUARD",
			rules.Correction{On: []string{lex.TypeSpeaker}, Pattern: "<NAME>(<text>)", Split: rules.SplitParen}},
		{"Pia waits.\n\n12.\n\nShe runs.\n", "12",
			rules.Correction{On: []string{lex.TypeAction}, Pattern: "<number>.", Drop: true}},
		{"Pia.\n\n> _CUT TO:_\n\nRain.\n", "CUT",
			rules.Correction{On: []string{lex.TypeTrans}, Emphasis: rules.EmphasisUnderline, RemoveEmphasis: rules.RemoveAll}},
		{"The clock ticks\n\nslowly.\n", "clock",
			rules.Correction{On: []string{lex.TypeAction}, Pattern: "<unfinished>", Join: rules.JoinBlank}},
		{"Pia at the window.\n\n\"She was nine.\"\n", "nine",
			rules.Correction{On: []string{lex.TypeAction}, Pattern: "\"<text>", Cue: narrator}},
	} {
		row, rows := rowAt(t, c.text, c.line)
		if got := Propose(row, rows); got.Words() != c.want.Words() {
			t.Errorf("%q:\n%s\nwant\n%s", c.line, got.Words(), c.want.Words())
		}
	}
}

func TestLearn(t *testing.T) {
	env := EnvOf(en)
	for _, c := range []struct {
		before string
		after  lex.Screenplay
		want   rules.Correction
	}{
		// a heading with its number, written by hand
		{"Scene 3 - int. hall", lex.Screenplay{{Type: lex.TypeScene, Contents: "INT. HALL #3#"}},
			rules.Correction{On: []string{lex.TypeAction}, Pattern: scenePattern,
				Result: numberedResult, Case: rules.CaseUpper, Element: lex.TypeScene}},
		// a glued cue split
		{"THE GUARD(quietly)", lex.Screenplay{{Type: lex.TypeSpeaker, Contents: "THE GUARD"},
			{Type: lex.TypeParen, Contents: "(quietly)"}},
			rules.Correction{On: []string{lex.TypeSpeaker}, Pattern: "<NAME>(<text>)", Split: rules.SplitParen}},
		// an underlined transition, its underlining taken off
		{"> _CUT TO:_", lex.Screenplay{{Type: lex.TypeTrans, Contents: cutTo}},
			rules.Correction{On: []string{lex.TypeTrans}, Emphasis: rules.EmphasisUnderline,
				RemoveEmphasis: rules.EmphasisUnderline}},
		// a page number taken out
		{"12.", nil, rules.Correction{On: []string{lex.TypeAction}, Pattern: "<number>.", Drop: true}},
		// the same words, another text
		{".VOICE OVER", lex.Screenplay{{Type: lex.TypeSpeaker, Contents: narrator}},
			rules.Correction{On: []string{lex.TypeScene}, Pattern: "VOICE OVER", Result: narrator, Element: lex.TypeSpeaker}},
	} {
		text := "Rain.\n\n" + c.before + "\nWho?\n"
		if c.after == nil || c.after[0].Type != lex.TypeSpeaker {
			text = "Rain.\n\n" + c.before + "\n\nWho?\n"
		}
		row, _ := rowAt(t, text, strings.Trim(c.before, "._> ")[:2])
		got, ok := Learn(row, c.after, env)
		if !ok || got.Words() != c.want.Words() {
			t.Errorf("%q (%v):\n%s\nwant\n%s", c.before, ok, got.Words(), c.want.Words())
		}
	}
}

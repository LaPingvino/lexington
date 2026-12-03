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
		{"Scene 3 - int. kitchen, morning\n\nPia.\n", "Scene 3", rules.Correction{On: []string{"action"}, Pattern: "Scene <number> - <text>",
			Result: "<text> #<number>#", Element: "scene", Case: "upper"}},
		{"3. EXT – MARKET SQUARE – DAY\n\nCROWDS.\n", "MARKET", rules.Correction{On: []string{"action"}, Pattern: "<number>. <int/ext> – <text>",
			Result: "<int/ext> <text> #<number>#", Element: "scene", Case: "upper"}},
		{"Rain.\n\nTHE GUARD(quietly)\nWho?\n", "GUARD", rules.Correction{On: []string{"speaker"}, Pattern: "<NAME>(<text>)", Split: "paren", Element: "speaker"}},
		{"Pia waits.\n\n12.\n\nShe runs.\n", "12", rules.Correction{On: []string{"action"}, Pattern: "<number>.", Drop: true}},
		{"Pia.\n\n> _CUT TO:_\n\nRain.\n", "CUT", rules.Correction{On: []string{"trans"}, Emphasis: "underline", RemoveEmphasis: "all"}},
		{"The clock ticks\n\nslowly.\n", "clock", rules.Correction{On: []string{"action"}, Pattern: "<unfinished>", Join: "blank"}},
		{"Pia at the window.\n\n\"She was nine.\"\n", "nine", rules.Correction{On: []string{"action"}, Pattern: "\"<text>", Cue: "NARRATOR (V.O.)"}},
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
		{"Scene 3 - int. hall", lex.Screenplay{{Type: "scene", Contents: "INT. HALL #3#"}},
			rules.Correction{On: []string{"action"}, Pattern: "Scene <number> - <text>", Result: "<text> #<number>#", Case: "upper", Element: "scene"}},
		// a glued cue split
		{"THE GUARD(quietly)", lex.Screenplay{{Type: "speaker", Contents: "THE GUARD"}, {Type: "paren", Contents: "(quietly)"}},
			rules.Correction{On: []string{"speaker"}, Pattern: "<NAME>(<text>)", Split: "paren"}},
		// an underlined transition, its underlining taken off
		{"> _CUT TO:_", lex.Screenplay{{Type: "trans", Contents: "CUT TO:"}},
			rules.Correction{On: []string{"trans"}, Emphasis: "underline", RemoveEmphasis: "underline"}},
		// a page number taken out
		{"12.", nil, rules.Correction{On: []string{"action"}, Pattern: "<number>.", Drop: true}},
		// the same words, another text
		{".VOICE OVER", lex.Screenplay{{Type: "speaker", Contents: "NARRATOR (V.O.)"}},
			rules.Correction{On: []string{"scene"}, Pattern: "VOICE OVER", Result: "NARRATOR (V.O.)", Element: "speaker"}},
	} {
		text := "Rain.\n\n" + c.before + "\nWho?\n"
		if c.after == nil || c.after[0].Type != "speaker" {
			text = "Rain.\n\n" + c.before + "\n\nWho?\n"
		}
		row, _ := rowAt(t, text, strings.Trim(c.before, "._> ")[:2])
		got, ok := Learn(row, c.after, env)
		if !ok || got.Words() != c.want.Words() {
			t.Errorf("%q (%v):\n%s\nwant\n%s", c.before, ok, got.Words(), c.want.Words())
		}
	}
}

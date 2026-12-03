package layout

import (
	"strings"
	"testing"

	"github.com/LaPingvino/lexington/lex"
	"github.com/LaPingvino/lexington/rules"
)

// Rows joined to a line (rules.Format.Join) are laid out on it, as the
// PDF prints them: the speech at its indent on the name's line, its next
// lines there; the transition at the right of the action.
func TestLayJoined(t *testing.T) {
	set := rules.Set{}
	for k, f := range rules.Default {
		set[k] = f
	}
	set["speaker"] = rules.Format{Left: 1.5, Right: 1, Postfix: ":"}
	set["dialog"] = rules.Format{Left: 3, Right: 1, Join: rules.JoinIndent}
	set["trans"] = rules.Format{Left: 1.5, Right: 1, Join: rules.JoinRight}
	script := lex.Screenplay{
		{Type: lex.TypeAction, Contents: "She waits."}, {Type: lex.TypeEmpty},
		{Type: lex.TypeTrans, Contents: "CUT TO:"}, {Type: lex.TypeEmpty},
		{Type: lex.TypeSpeaker, Contents: "ANNA"},
		{Type: lex.TypeDialog, Contents: "I never thought it would come to this. We had plans, you know."},
	}
	var got []string
	for _, l := range Lay(script, set) {
		got = append(got, strings.TrimRight(l.Padded(), " "))
	}
	want := []string{
		"She waits.                                           CUT TO:",
		"",
		"ANNA:          I never thought it would come to this. We had",
		"               plans, you know.",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("laid out\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	ps := Paragraphs(script, set)
	if len(ps[0].Joined) != 1 || ps[0].Joined[0].Join != rules.JoinRight || len(ps[2].Joined) != 1 {
		t.Errorf("paragraphs %+v", ps)
	}
}

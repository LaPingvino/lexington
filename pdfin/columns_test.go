package pdfin

import (
	"strings"
	"testing"
)

// layoutScript is a page of n exchanges between ADA and BEN: a line of
// action at the margin (1.5"), then a name, a parenthetical and two
// lines of speech at the indents given (inches from the margin; paren
// < 0 for none), the speech's lines speechGap steps apart.
func layoutScript(n int, speech, paren, name, speechGap float64) ([]line, string) {
	const step = 1.0 / 6
	var ls []line
	var want []string
	y := 1.0
	add := func(x float64, text string, gap float64) {
		ls = append(ls, ln(1, y, at(1.5+x, text))) // (one long page)
		y += gap * step
	}
	for i := range n {
		who := []string{"ADA", "BEN"}[i%2]
		add(0, "They wait.", 2)
		want = append(want, "action: They wait.")
		add(name, who, 1)
		want = append(want, "speaker: "+who)
		if paren >= 0 {
			add(paren, "(quietly)", 1)
			want = append(want, "paren: (quietly)")
		}
		add(speech, "Is anyone there? Nobody comes", speechGap)
		add(speech, "here at this hour.", 2)
		want = append(want, "dialog: Is anyone there? Nobody comes here at this hour.")
	}
	return ls, strings.Join(want, "\n")
}

// A script's own columns, outside the usual windows, learnt from its
// names over their speeches: the speech 0.5" in (jurassic-park), the
// parentheticals deeper than the names (other-side-of-the-wind), the
// names in the speech's column (once-upon-a-time-in-america), the names
// 1.3" in and the speech double-spaced (a sitcom's).
func TestOwnColumns(t *testing.T) {
	for _, c := range []struct {
		name                    string
		speech, paren, cue, gap float64
	}{
		{"speech half an inch in", 0.5, 1.0, 1.5, 1},
		{"parentheticals deeper than names", 2.14, 3.3, 2.6, 1},
		{"names in the speech's column", 3.75, -1, 3.75, 1},
		{"sitcom", 0.8, -1, 1.35, 2},
	} {
		ls, want := layoutScript(24, c.speech, c.paren, c.cue, c.gap)
		if got := kinds(classify([][]line{ls}, 8.5, scenePrefix, nil)); got != want {
			t.Errorf("%s: got:\n%s\nwant:\n%s", c.name, got, want)
		}
	}
}

// A script in the usual columns has no model of its own: nothing moves.
func TestUsualColumnsStay(t *testing.T) {
	ls, _ := layoutScript(14, 1.0, 1.5, 2.2, 1)
	if c := learnColumns(ls, 1.5, 1.0/6, scenePrefix); len(c.moves) != 0 {
		t.Errorf("moves %v, want none", c.moves)
	}
}

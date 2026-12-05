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
		if got := kinds(classified([][]line{ls}, 8.5, scenePrefix, nil)); got != want {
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

// A name at the margin that its extension says is one ("HICCUP
// (CONT'D)"), or over a parenthetical, and a parenthetical in capitals
// as deep as the names, a blank line before it or not: a name and a
// parenthetical, not action and a name.
func TestMarginCueAndCapitalParenthetical(t *testing.T) {
	const step = 1.0 / 6
	page := []line{
		ln(1, 1.0, at(1.5, "INT. HALL - DAY")),
		ln(1, 1.0+2*step, at(3.5, "HICCUP")),
		ln(1, 1.0+3*step, at(2.5, "And...")),
		ln(1, 1.0+4*step, at(3.5, "(DREAMY)")),
		ln(1, 1.0+5*step, at(2.5, "Astrid.")),
		ln(1, 1.0+7*step, at(3.5, "(SIGHS)")),
		ln(1, 1.0+8*step, at(2.5, "Again.")),
		ln(1, 1.0+10*step, at(1.5, "She walks past.")),
		ln(1, 1.0+12*step, at(1.5, "HICCUP (CONT'D)")),
		ln(1, 1.0+14*step, at(3.5, "(PLEADING)")),
		ln(1, 1.0+15*step, at(2.5, "Let me out.")),
		ln(1, 1.0+17*step, at(1.5, "STOICK")),
		ln(1, 1.0+19*step, at(3.5, "(RELIEVED)")),
		ln(1, 1.0+20*step, at(2.5, "Good.")),
	}
	want := `scene: INT. HALL - DAY
speaker: HICCUP
dialog: And...
paren: (DREAMY)
dialog: Astrid.
paren: (SIGHS)
dialog: Again.
action: She walks past.
speaker: HICCUP
paren: (PLEADING)
dialog: Let me out.
speaker: STOICK
paren: (RELIEVED)
dialog: Good.`
	if got := kinds(classified([][]line{page}, 8.5, scenePrefix, nil)); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

// A speech 1.3" in, as deep as the usual parentheticals: the line after
// a parenthetical closed on its line is speech, not the parenthetical's
// second line.
func TestSpeechAfterClosedParenthetical(t *testing.T) {
	const step = 1.0 / 6
	page := []line{
		ln(1, 1.0, at(1.2, "INT. HALL - DAY")),
		ln(1, 1.0+2*step, at(1.2, "Legasov waits by the door, looking at the floor.")),
		ln(1, 1.0+4*step, at(3.7, "LEGASOV")),
		ln(1, 1.0+5*step, at(2.5, "A just world is a sane world.")),
		ln(1, 1.0+6*step, at(3.1, "( beat )")),
		ln(1, 1.0+7*step, at(2.5, "Madness.")),
	}
	want := `scene: INT. HALL - DAY
action: Legasov waits by the door, looking at the floor.
speaker: LEGASOV
dialog: A just world is a sane world.
paren: ( beat )
dialog: Madness.`
	if got := kinds(classified([][]line{page}, 8.5, scenePrefix, nil)); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

// What a scan's text layer reads where nothing is printed: an
// apostrophe a little above its line read as "1" or "1 1" ("I m",
// "didn t"), a mark at the paper's edge, and a scene number whose twin
// stands in its heading's row.
func TestStrayMarks(t *testing.T) {
	const step = 1.0 / 6
	page := []line{
		ln(1, 1.0, at(1.5, "INT. HALL - DAY")),
		ln(1, 1.0+2*step-0.04, at(2.1, "1")),
		ln(1, 1.0+2*step, at(1.5, "Ada waits. I m sure she does.")),
		ln(1, 1.0+3*step-0.04, at(2.3, "1 1")),
		ln(1, 1.0+3*step, at(1.5, "She didn t say a word to anyone.")),
		ln(1, 1.0+4*step, at(8.2, "0")),
		ln(1, 1.0+6*step-0.04, at(7.4, "4")),
		ln(1, 1.0+6*step, at(0.9, "4"), at(1.5, "THE YARD")),
		ln(1, 1.0+8*step, at(1.5, "Rain falls.")),
	}
	want := `scene: INT. HALL - DAY
action: Ada waits. I m sure she does. She didn t say a word to anyone.
scene: THE YARD #4#
action: Rain falls.`
	if got := kinds(classified([][]line{page}, 8.5, scenePrefix, nil)); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
	// a CONTINUED line's twin goes too, and the line is no heading
	cont := strayNumbers([]line{
		ln(1, 2.0-0.04, at(7.4, "5")),
		ln(1, 2.0, at(0.9, "5"), at(1.5, "CONTINUED :")),
	})
	if len(cont) != 1 || cont[0].numbered {
		t.Errorf("CONTINUED's twin: got %d lines (numbered %v), want 1, not numbered",
			len(cont), len(cont) > 0 && cont[0].numbered)
	}
}

// A speech's "(more)" at a page's foot in lower case goes, as "(MORE)"
// does, and an OCR layer's "(MORE )".
func TestLowerCaseMore(t *testing.T) {
	const step = 1.0 / 6
	pages := [][]line{{
		ln(1, 1.0, at(1.5, "INT. HALL - DAY")),
		ln(1, 1.0+2*step, at(1.5, "Ada waits.")),
		ln(1, 1.0+4*step, at(3.7, "ADA")),
		ln(1, 1.0+5*step, at(2.5, "Is anyone there?")),
		ln(1, 1.0+6*step, at(3.7, "(more)")),
	}, {
		ln(2, 1.0, at(3.7, "ADA (CONT'D)")),
		ln(2, 1.0+step, at(2.5, "Hello?")),
		ln(2, 1.0+2*step, at(3.7, "(MORE )")),
	}, {
		ln(3, 1.0, at(3.7, "ADA (CONT'D)")),
		ln(3, 1.0+step, at(2.5, "Anyone?")),
		ln(3, 1.0+3*step, at(1.5, "Nobody answers.")),
	}}
	want := `scene: INT. HALL - DAY
action: Ada waits.
speaker: ADA
dialog: Is anyone there? Hello? Anyone?
action: Nobody answers.`
	if got := kinds(classified(pages, 8.5, scenePrefix, nil)); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

// A typescript's names in one column 1.8" in, on the edge of the names'
// window, a scan's jitter taking some just short of it: all are names.
func TestNamesOnWindowEdge(t *testing.T) {
	const step = 1.0 / 6
	var pages [][]line
	who := []string{"ANNA", "BEN", "CARLA", "DAVID"}
	for p := 1; p <= 6; p++ {
		y := 1.0
		var ls []line
		add := func(x float64, text string) {
			ls = append(ls, ln(p, y, at(x, text)))
			y += step
		}
		add(1.5, "INT. A KITCHEN - DAY")
		y += step
		for k := range 8 {
			jitter := []float64{-0.08, -0.03, 0, 0.03}[k%4]
			add(1.5, "Somebody crosses the kitchen to the window.")
			y += step
			add(3.3+jitter, who[k%4])
			add(2.5, "Words of a speech, and more of them.")
			y += step
		}
		pages = append(pages, ls)
	}
	got := kinds(classified(pages, 8.5, scenePrefix, nil))
	if n := strings.Count(got, "speaker: "); n != 48 {
		t.Errorf("%d names, want 48:\n%s", n, got)
	}
}

// A script typed in two layouts: its first pages' speech 1.5" in and
// names 3.3" (past the names' window), the rest at the usual indents
// (born-on-the-fourth-of-july): each part read by a model of its own.
func TestColumnsByStretch(t *testing.T) {
	first, want1 := layoutScript(16, 1.55, -1, 3.3, 1)
	rest, want2 := layoutScript(16, 1.0, -1, 2.2, 1)
	for i := range rest {
		rest[i].Page = 2
	}
	got := kinds(classified([][]line{first, rest}, 8.5, scenePrefix, nil))
	if want := want1 + "\n" + want2; got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

// A heading whose time of day stands at the right of its line (a format
// that places the heading's parts apart) is one heading, the time after
// a dash, its scene number kept after them; not two names side by side.
func TestHeadingTimeAtRight(t *testing.T) {
	runs := headingTime([]run{at(1.5, "INT. KITCHEN"), at(7.1, "DAY"), at(7.4, "#12#")}, scenePrefix)
	if len(runs) != 2 || runs[0].Text != "INT. KITCHEN - DAY" || runs[1].Text != "#12#" {
		t.Errorf("got %+v", runs)
	}
	// a name beside a name, or a time close by, stays as it is
	for _, rs := range [][]run{{at(1.5, "ANNA"), at(5.0, "DAY")}, {at(1.5, "INT. HALL"), at(2.6, "DAY")}} {
		if got := headingTime(rs, scenePrefix); len(got) != 2 {
			t.Errorf("%+v joined: %+v", rs, got)
		}
	}
}

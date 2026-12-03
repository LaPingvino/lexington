package pdfin

import (
	"regexp"
	"strings"
	"testing"

	"github.com/LaPingvino/lexington/lex"
)

// A word processor's layout: names centred and in bold, parentheticals
// under them at the margin (on one line or more), speeches that open
// with their parenthetical inline, a short speech centred under its
// name, a long name further left, a short note at the margin over a
// speech.
func TestCentredNamesMarginParentheticals(t *testing.T) {
	const step = 0.19
	y := 1.0
	next := func(lines float64) float64 { y += lines * step; return y }
	page := []line{
		ln(1, y, at(1.2, "INT. OFFICE - DAY")),
		ln(1, next(2), at(1.2, "Rain on the windows. The meeting drags on and on.")),
		ln(1, next(2), ctr("DOMINIK")),
		ln(1, next(1), at(1.2, "(A BIT DISTRAUGHT AND PUT DOWN, HE KEEPS")),
		ln(1, next(1), at(1.2, "TRYING)")),
		ln(1, next(2), ctr("No, they don’t…")),
		ln(1, next(2), ctr("BUSINESSMAN")),
		ln(1, next(2), at(2.0, "(IN GERMAN) But isn’t English already this")),
		ln(1, next(1), at(2.0, "language, Mr. Nowak?")),
		ln(1, next(2), ctr("ZAMENHOF (voice-over)(con’t)")),
		ln(1, next(2), at(2.0, "… My studies move steadily here.")),
		ln(1, next(2), ctr("GUARD")),
		ln(1, next(1), at(1.2, "(To Amos, who is still kneeling)")),
		ln(1, next(1), at(1.2, "(no caption)")),
		ln(1, next(2), at(2.0, "Stand up, boy.")),
		ln(1, next(2), ctr("FUHRMANN")),
		ln(1, next(1), at(1.2, "No caption.")),
		ln(1, next(2), at(2.0, "(In German) Take off your watch.")),
	}
	want := `scene: INT. OFFICE - DAY
action: Rain on the windows. The meeting drags on and on.
speaker: DOMINIK
paren: (A BIT DISTRAUGHT AND PUT DOWN, HE KEEPS TRYING)
dialog: No, they don’t…
speaker: BUSINESSMAN
dialog: (IN GERMAN) But isn’t English already this language, Mr. Nowak?
speaker: ZAMENHOF (voice-over)
dialog: … My studies move steadily here.
speaker: GUARD
paren: (To Amos, who is still kneeling)
paren: (no caption)
dialog: Stand up, boy.
speaker: FUHRMANN
paren: (No caption.)
dialog: (In German) Take off your watch.`
	if got := trimmed(kinds(classify([][]line{page}, 8.27, scenePrefix, nil))); got != trimmed(want) {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

// A speech in two columns under one centred name, its translation on
// the right: dual dialogue with the name on both sides, what is under
// the name before the columns with the first. The left column may start
// a line higher, end lower, or stand centred in its half; a blank line
// between rows of both columns is a new paragraph of the speech.
func TestTranslationColumns(t *testing.T) {
	const step = 0.19
	y := 1.0
	next := func(lines float64) float64 { y += lines * step; return y }
	page := []line{
		ln(1, y, at(1.2, "INT. AIRPORT - DAY")),
		ln(1, next(2), at(1.2, "BIZIMA steals the phone.")),
		ln(1, next(2), ctr("BIZIMA")),
		ln(1, next(1), ctr("(IN ESPERANTO)")),
		ln(1, next(2), at(1.2, "Saluton, kara avo de")),
		ln(1, next(1), at(1.2, "Dominik! Jes! Jes, mi"), at(4.4, "Hello, Dominik’s grandpa!")),
		ln(1, next(1), at(1.2, "venis kun li."), at(4.4, "Yes! I came along.")),
		ln(1, next(1), at(4.4, "Yes.")),
		ln(1, next(2), at(1.2, "Zorgu pri ŝi."), at(4.4, "Take care of her.")),
		ln(1, next(2), at(1.2, "Dominik takes the phone back.")),
		ln(1, next(2), ctr("ADELE")),
		ln(1, next(1), at(1.2, "(WHISPERS)")),
		ln(1, next(2), at(3.2, "Bonege!"), at(4.4, "That’s great!")),
	}
	want := `scene: INT. AIRPORT - DAY
action: BIZIMA steals the phone.
dualspeaker_open:
speaker: BIZIMA
paren: (IN ESPERANTO)
dialog: Saluton, kara avo de Dominik! Jes! Jes, mi venis kun li.
dialog: Zorgu pri ŝi.
dualspeaker_next:
speaker: BIZIMA
dialog: Hello, Dominik’s grandpa! Yes! I came along. Yes.
dialog: Take care of her.
dualspeaker_close:
action: Dominik takes the phone back.
dualspeaker_open:
speaker: ADELE
paren: (WHISPERS)
dialog: Bonege!
dualspeaker_next:
speaker: ADELE
dialog: That’s great!
dualspeaker_close: `
	if got := trimmed(kinds(classify([][]line{page}, 8.27, scenePrefix, nil))); got != trimmed(want) {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

// ctr is text centred between the margins at 1.2" and 7.27", as at
// sets it.
func ctr(text string) run { return at(4.235-0.05*float64(len([]rune(text))), text) }

// trimmed is text without the spaces its lines end with.
func trimmed(text string) string {
	return regexp.MustCompile(`(?m) +$`).ReplaceAllString(text, "")
}

// A parenthetical across both columns between their rows goes to the
// first side, or to both as the merge setting says.
func TestTranslationParenMerge(t *testing.T) {
	const step = 0.19
	page := []line{
		ln(1, 1.0, at(1.2, "INT. HALL - DAY")),
		ln(1, 1.0+2*step, ctr("ZAMENHOF")),
		ln(1, 1.0+4*step, at(1.2, "Estimataj sinjoroj."), at(4.4, "Esteemed gentlemen.")),
		ln(1, 1.0+6*step, run{X: 2.5, End: 5.8, Text: "(TO IMAGES OF THE CROWD)"}),
		ln(1, 1.0+8*step, at(1.2, "Mi salutas vin."), at(4.4, "I greet you.")),
	}
	for _, c := range []struct {
		merge lex.ParenMerge
		both  int
	}{{lex.ParenMergeNever, 1}, {lex.ParenMergeSpeaker, 2}, {lex.ParenMergeAlways, 2}} {
		s, _ := classifyRevisions([][]line{page}, 8.27, scenePrefix, nil, lex.RevisionSequences[0], c.merge)
		if n := strings.Count(kinds(s), "paren: (TO IMAGES OF THE CROWD)"); n != c.both {
			t.Errorf("%s: the parenthetical %d times, want %d:\n%s", c.merge, n, c.both, kinds(s))
		}
	}
}

// A justified speech's line, its words spread wide, is no row of two
// columns; nor is one at the speech's indent with a wide gap.
func TestJustifiedSpeechNoColumns(t *testing.T) {
	l := ln(1, 1, run{X: 1.97, End: 3.07, Text: "infinitely"}, run{X: 3.45, End: 3.95, Text: "more"},
		run{X: 4.32, End: 5.32, Text: "difficult"}, run{X: 5.70, End: 6.10, Text: "for"})
	if _, ok := columnRow(l, page{1.18, 8.27, 0.19, 0}); ok {
		t.Errorf("a justified line read as two columns")
	}
	l = ln(1, 1, run{X: 3.03, End: 4.28, Text: "John Catron"}, run{X: 4.66, End: 6.02, Text: "South; slave"})
	if _, ok := columnRow(l, page{1.5, 8.5, 0.17, 3.03}); ok {
		t.Errorf("a speech's line read as two columns")
	}
}

// Small capitals (a word processor's small caps: lower case drawn as
// smaller capitals) are read back in lower case; capitals at one size
// alone, or a font with too few such words on the page, stay.
func TestSmallCapitals(t *testing.T) {
	type g struct {
		x    float64
		size float64
		s    string
		font string
	}
	var gs []g
	word := func(x float64, font string, letters ...any) float64 {
		for k := 0; k+1 < len(letters); k += 2 {
			gs = append(gs, g{x, letters[k].(float64), letters[k+1].(string), font})
			x += 0.1
		}
		gs = append(gs, g{x, 12, " ", font})
		return x + 0.1
	}
	x := 1.0
	for _, w := range []string{"Bizima", "Steals", "The"} {
		args := []any{12.0, string(w[0])}
		for _, c := range strings.ToUpper(w[1:]) {
			args = append(args, 9.4, string(c))
		}
		x = word(x, "Times", args...)
	}
	x = word(x, "Times", 9.4, "P", 9.4, "H", 9.4, "O", 9.4, "N", 9.4, "E")
	word(x, "Times", 12.0, "N", 12.0, "A", 12.0, "S", 12.0, "A")
	word(1, "Arial", 12.0, "A", 9.4, "B")
	smallCapitals(len(gs), func(i int) (float64, float64, float64, string, string) {
		return gs[i].x, 1, gs[i].size, gs[i].s, gs[i].font
	}, func(i int, full float64) { gs[i].s, gs[i].size = strings.ToLower(gs[i].s), full })
	var b strings.Builder
	for _, c := range gs {
		b.WriteString(c.s)
	}
	if got, want := b.String(), "Bizima Steals The phone NASA AB "; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

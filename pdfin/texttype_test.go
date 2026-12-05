package pdfin

import (
	"fmt"
	"strings"
	"testing"
)

// Fixtures for a typescript's own ways, written for these tests.

// readTextFountain reads a .txt (or a page) and gives its Fountain.
func readTextFountain(t *testing.T, text string, page bool) string {
	t.Helper()
	read := ReadText
	if page {
		read = ReadHTML
	}
	s, _, err := read([]byte(text), Options{})
	if err != nil {
		t.Fatal(err)
	}
	return fountainOf(t, s)
}

func checkFountain(t *testing.T, got, want string) {
	t.Helper()
	if got != want && (!strings.HasSuffix(want, "\n") || !strings.HasPrefix(got, want)) {
		t.Errorf("read:\n%s\n\nwant:\n%s", got, want)
	}
}

// A title typed at the action's margin, as the script is, its credit
// line among its first lines: a title page, centred.
func TestMarginTitle(t *testing.T) {
	page := "<html><body><pre>\n\tTHE LAST BISCUIT\n\n\tby\n\n\tAnna Example\n\n\n\n" +
		"\tOVER BLACK.\n\n\tA tin opens with a sigh.\n\n\tINT. OFFICE KITCHEN - DAY\n\n" +
		"\tA biscuit tin on the counter. ANNA, 30s, eyes it as if it\n\tmight bite.\n\n" +
		"\t\t\t\tANNA\n\t\tJust one left.\n</pre></body></html>"
	checkFountain(t, readTextFountain(t, page, true), `Title: THE LAST BISCUIT
Credit: by
Author: Anna Example

OVER BLACK.

A tin opens with a sigh.

INT. OFFICE KITCHEN - DAY

A biscuit tin on the counter. ANNA, 30s, eyes it as if it might bite.

ANNA
Just one left.`)
	// a <center> in a <pre>: centred on the paper
	page = "<html><body><pre>\n<center>T H E   B I S C U I T</center>\n\n\t\t\t\tWritten by\n\n\t\t\t\tAnna Example\n\n" +
		"\t\t\t\tJune 1, 1999\n\nFADE IN:\n\nINT. KITCHEN - DAY\n\n" +
		"A tin on a counter, its lid off, and nobody near it at all.\n</pre></body></html>"
	checkFountain(t, readTextFountain(t, page, true), `Title: THE BISCUIT
Credit: Written by
Author: Anna Example
Draft date: June 1, 1999

FADE IN:

INT. KITCHEN - DAY

A tin on a counter, its lid off, and nobody near it at all.`)
}

// What a script is based on, on its title page's lines, is its source;
// a draft's date under the author is not the author's.
func TestSourceLines(t *testing.T) {
	text := `                               "THE LAST BISCUIT"
                                       by
                                  Anna Example
                               Based on the novel
                                       by
                                  Bram Example
                                  FIRST DRAFT
               FADE IN:
               INT. OFFICE KITCHEN - DAY
               A biscuit tin on the counter. ANNA, 30s, eyes it as if
               it might bite.
` + spacedSpeeches
	checkFountain(t, firstLines(readTextFountain(t, text, false), 6), `Title: "THE LAST BISCUIT"
Credit: by
Author: Anna Example
Source: Based on the novel by Bram Example
Draft date: FIRST DRAFT
`)
	pad := func(n int, s string) string { return strings.Repeat(" ", n) + s + "\n" }
	text = strings.Replace(text, pad(31, "Based on the novel")+pad(39, "by"),
		pad(35, "Based on:")+pad(33, "A Short Story")+strings.Repeat(" ", 36)+"by", 1)
	checkFountain(t, firstLines(readTextFountain(t, text, false), 7), `Title: "THE LAST BISCUIT"
Credit: by
Author: Anna Example
Source: Based on:
    A Short Story by Bram Example
Draft date: FIRST DRAFT
`)
}

// spacedSpeeches are a dozen names over their speeches, so that a text is
// read as laid out.
var spacedSpeeches = strings.Repeat(`
                                     ANNA
                         Mine.

                                     BRAM
                         No, mine.
`, 6)

// firstLines are the first n lines of s, each ended.
func firstLines(s string, n int) string {
	ls := strings.SplitAfter(s, "\n")
	return strings.Join(ls[:min(n, len(ls))], "")
}

// Dual dialogue typed side by side: its right column short of the
// paper's middle, or starting a row under the left's name.
func TestTypedDual(t *testing.T) {
	text := `               INT. BAKERY - NIGHT

               Wren counts the trays.

                     WREN                           OTTO
          It is not!                    It is too!

               They glare.

                     WREN
          It is warm, I tell             OTTO
          you.                    It is stone cold.

               They laugh.
` + spacedSpeeches
	checkFountain(t, firstLines(readTextFountain(t, text, false), 20), `INT. BAKERY - NIGHT

Wren counts the trays.

WREN
It is not!

OTTO ^
It is too!

They glare.

WREN
It is warm, I tell you.

OTTO ^
It is stone cold.

They laugh.
`)
}

// A typescript's scene numbers only in its right margin, its shots'
// letters there too: a line in capitals at the margin numbered so is a
// heading; the letters go, one typed a space after a long line too.
func TestRightMarks(t *testing.T) {
	text := `     FADE IN:                                               1
     EXT. BAKERY - NIGHT

     Rain on the window.

     AT THE COUNTER                                         2

             A tin stands on the counter, its lid off       A
             and crumbs all round it.

             Wren comes in from the yard, flour on the coat B
             she wears for the oven.

     THE OVEN - CLOSE SHOT                                  3

     It ticks as it cools.

     THE TIN - CLOSE SHOT                                   4

     Empty.

     WREN AND OTTO                                          5

     They look at each other.
` + spacedSpeeches
	checkFountain(t, firstLines(readTextFountain(t, text, false), 26), `!FADE IN:
.EXT. BAKERY - NIGHT #1#

Rain on the window.

.AT THE COUNTER #2#

A tin stands on the counter, its lid off and crumbs all round it.

Wren comes in from the yard, flour on the coat she wears for the oven.

.THE OVEN - CLOSE SHOT #3#

It ticks as it cools.

.THE TIN - CLOSE SHOT #4#

Empty.

.WREN AND OTTO #5#

They look at each other.
`)
}

// An AV script typed in two columns, its shots numbered on the lines
// above them, a date and page at each page's foot, a transcriber's note
// before its title page: the note after the title page, each shot's
// picture before its sound, the numbered shots headings, the feet gone.
func TestTwoColumnTypescript(t *testing.T) {
	rule := strings.Repeat("-", 60) + "\n"
	var b strings.Builder
	b.WriteString("A note from the typist: this was typed from a paper copy\nfound in a drawer, its pages kept.\n\n" +
		"Enjoy it.\n" + rule + "\t\t\tTHE BISCUIT\n\n\t\t\t    by\n\n\t\t\tAnna Example\n" + rule)
	for i, place := range []string{"BAKERY AT DAWN", "YARD", "SHOP FRONT", "BACK ROOM"} {
		b.WriteString(fmt.Sprintf("A%d\nTHE %s\n\n", i+1, place) +
			"THE OVEN, COLD\t\t\t\t\t\tWREN\n" +
			"WREN COUNTS\t\t\t\t\tTwelve trays, and the oven\n" +
			"THE TRAYS\t\t\t\t\tcold as stone.\n\n" +
			"\t\t\t\t\t\tOTTO\n\t\t\t\t\tThen light it.\n\n" +
			strings.Repeat("\t\t\t\t\t\tWREN\n\t\t\t\t\tIt is lit.\n\n\t\t\t\t\t\tOTTO\n\t\t\t\t\tGood.\n\n", 2) +
			"1/2/65\t\t\t\t\t\t\ta" + string(rune('1'+i)) + "\n" + rule)
	}
	got := readTextFountain(t, b.String(), false)
	want := `Title: THE BISCUIT
Credit: by
Author: Anna Example

!A note from the typist: this was typed from a paper copy found in a drawer, its pages kept.

Enjoy it.

.THE BAKERY AT DAWN #A1#

THE OVEN, COLD WREN COUNTS THE TRAYS

WREN
Twelve trays, and the oven cold as stone.

OTTO
Then light it.
`
	checkFountain(t, firstLines(got, 19), want)
	if strings.Contains(got, "1/2/65") {
		t.Error("a page's foot is kept")
	}
}

// Underlining wrapped over a sentence's lines: its line in capitals is
// emphasis, not a heading, and one stretch of it.
func TestUnderlineWrap(t *testing.T) {
	page := "<html><body><pre>\n\tINT. BAKERY - NIGHT\n\n\tThe oven pings... <u>THEN THE</u>\n" +
		"\t<u>WHOLE KITCHEN GOES DARK AND THE TIN</u>\n\t<u>RATTLES</u>.  Silence.\n\n" +
		"\t\t\t\tANNA\n\t\tPlay it <u>again</u>.\n</pre></body></html>"
	checkFountain(t, readTextFountain(t, page, true), `INT. BAKERY - NIGHT

The oven pings... _THEN THE WHOLE KITCHEN GOES DARK AND THE TIN RATTLES_. Silence.

ANNA
Play it _again_.`)
}

// A script set out as usual, its headings with a revision's mark or the
// time typed far right, is no AV script: its lines stay as they are.
func TestNotTwoColumns(t *testing.T) {
	var b strings.Builder
	for i := range 9 {
		b.WriteString(fmt.Sprintf("               INT. KITCHEN %d                                  *\n\n", i) +
			"               EXT. YARD                                    NIGHT\n\n" +
			"               Wren counts the trays, flour to her elbows.\n\n" +
			"                                     WREN\n                         Twelve, and the oven cold.\n\n" +
			"                                                       CUT TO:\n\n")
	}
	rows := plainRows(b.String())
	ls := layoutRows(rows, tabWidth(rows))
	got := avColumns(ls, actionColumn(ls))
	if len(got) != len(ls) {
		t.Fatalf("%d lines, not %d: read as an AV script", len(got), len(ls))
	}
	for i := range ls {
		if got[i].text() != ls[i].text() {
			t.Errorf("line %d: %q, not %q", i, got[i].text(), ls[i].text())
		}
	}
}

// Letters typed apart in a speech stay apart: only a title page's title
// closes up.
func TestLetterSpacedSpeech(t *testing.T) {
	text := "               INT. HALL - NIGHT\n\n                                     WREN\n" +
		"                         B I N G O!\n" + spacedSpeeches
	if got := readTextFountain(t, text, false); !strings.Contains(got, "B I N G O!") {
		t.Errorf("read:\n%s", firstLines(got, 6))
	}
}

package pdfin

import (
	"strings"
	"testing"

	"golang.org/x/text/encoding/charmap"
	xunicode "golang.org/x/text/encoding/unicode"
)

// Fixtures in the layouts of the web's script archives, written for
// these tests: a script typed with tabs in a page's <pre> (the action a
// tab in, the speech two, parentheticals three, names four), one typed
// with spaces in a .txt with its page numbers, (MORE) and (CONT'D), and
// one in <pre> with <b> around its names and headings.

const tabbedPage = `<!-- saved from url=(0040)https://example.org/scripts/biscuits.html -->
<html><script src="ads.js"></script><head><title>Biscuits</title>
<style>.ad { display: none }</style></head>
<body>
<pre>			BISCUITS

			by Anna &amp; Bram

	FADE IN:

	INT. OFFICE KITCHEN - DAY

	A biscuit tin on the counter.  ANNA, 30s, eyes it as if it
	might bite.

				ANNA
		Just one left.

				BRAM
			(mouth full)
		I didn't take it.  I <u>never</u> take
		the last one.

	Anna lifts the lid.  Crumbs.

	 		     ANNA
		Then who did?

					CUT TO:

	EXT. CAR PARK - NIGHT

	Rain.  Bram runs to his car, a tin under his coat.
</pre>
<script>window.ads = 1</script>
</body></html>
`

const tabbedWant = `Title: BISCUITS
Author: by Anna & Bram

FADE IN:

INT. OFFICE KITCHEN - DAY

A biscuit tin on the counter. ANNA, 30s, eyes it as if it might bite.

ANNA
Just one left.

BRAM
(mouth full)
I didn't take it. I _never_ take the last one.

Anna lifts the lid. Crumbs.

ANNA
Then who did?

CUT TO:

EXT. CAR PARK - NIGHT

Rain. Bram runs to his car, a tin under his coat.`

func TestTabbedPre(t *testing.T) {
	s, _, err := ReadHTML([]byte(tabbedPage), Options{})
	if err != nil {
		t.Fatal(err)
	}
	if got := fountainOf(t, s); got != tabbedWant {
		t.Errorf("read:\n%s\n\nwant:\n%s", got, tabbedWant)
	}
}

// spacedText is a typescript set with spaces: action 15 in, speech 25,
// parentheticals 30, names 37; its pages numbered at the right and
// ruled off, a speech going on over the break, a scene numbered on both
// sides, a revision's mark at the right, dual dialogue side by side.
const spacedText = `



                         THE LAST BISCUIT

                            Written by

                           Anna Example




               FADE IN:

          1    INT. OFFICE KITCHEN - DAY                             1

               A biscuit tin on the counter. ANNA, 30s, eyes it as if
               it might bite.

                                     ANNA
                         Just one left. And I have been
                         waiting for it since the morning
                         meeting, which ran long, as they do.
                                     (MORE)
------------------------------------------------------------------
                                                            2.

                                     ANNA (CONT'D)
                         So nobody touch it.

               Bram strolls in, whistling.                           *

                                     BRAM
                              (innocent)
                         Touch what?

               ANNA                      BRAM
               It's mine.                It's mine.

          2    EXT. CAR PARK - NIGHT                                 2

               Rain. Bram runs to his car.

                                                            CUT TO:
------------------------------------------------------------------
                                                            3.

          3    INT. BRAM'S CAR - NIGHT                               3

               He opens the tin. Empty.

                                     BRAM
                         Anna!

                                                         FADE OUT.
`

const spacedWant = `Title: THE LAST BISCUIT
Credit: Written by
Author: Anna Example

FADE IN:

INT. OFFICE KITCHEN - DAY #1#

A biscuit tin on the counter. ANNA, 30s, eyes it as if it might bite.

ANNA
Just one left. And I have been waiting for it since the morning meeting, which ran long, as they do. So nobody touch it.

Bram strolls in, whistling.

BRAM
(innocent)
Touch what?

ANNA
It's mine.

BRAM ^
It's mine.

EXT. CAR PARK - NIGHT #2#

Rain. Bram runs to his car.

CUT TO:

INT. BRAM'S CAR - NIGHT #3#

He opens the tin. Empty.

BRAM
Anna!

> FADE OUT.`

func TestSpacedText(t *testing.T) {
	s, _, err := ReadText([]byte(spacedText), Options{})
	if err != nil {
		t.Fatal(err)
	}
	if got := fountainOf(t, s); got != spacedWant {
		t.Errorf("read:\n%s\n\nwant:\n%s", got, spacedWant)
	}
	revised := false
	for _, l := range s {
		if strings.HasPrefix(l.Contents, "Bram strolls in") {
			revised = l.Revision != ""
		}
	}
	if !revised {
		t.Error("the line with a revision's mark is not marked revised")
	}
}

// boldPage is a <pre> as IMSDb sets one: its names and headings in <b>,
// a heading without INT. or EXT. among them.
const boldPage = `<html><body><table><tr><td><a href="/">Home</a> | <a href="/a">Scripts</a></td></tr></table>
<pre>
<b>                                    THE LAST BISCUIT</b>

<b>                                       Written by</b>

<b>                                      Anna Example</b>



<b>     INT. OFFICE KITCHEN - DAY</b>

     A biscuit tin on the counter.  ANNA, 30s, eyes it as if
     it might bite.

<b>                         ANNA</b>
               Just one left.

<b>                         BRAM</b>
               Is it?  Mine, then.

<b>     THE CAR PARK</b>

     Rain.  Bram runs to his car, a tin under his coat.

<b>                         BRAM</b>
               Ha!
</pre>
<div class="ad">Buy biscuits!</div></body></html>`

const boldWant = `Title: THE LAST BISCUIT
Credit: Written by
Author: Anna Example

INT. OFFICE KITCHEN - DAY

A biscuit tin on the counter. ANNA, 30s, eyes it as if it might bite.

ANNA
Just one left.

BRAM
Is it? Mine, then.

.THE CAR PARK

Rain. Bram runs to his car, a tin under his coat.

BRAM
Ha!`

func TestBoldPre(t *testing.T) {
	s, _, err := ReadHTML([]byte(boldPage), Options{})
	if err != nil {
		t.Fatal(err)
	}
	if got := fountainOf(t, s); got != boldWant {
		t.Errorf("read:\n%s\n\nwant:\n%s", got, boldWant)
	}
}

// classPage is a page whose paragraphs say what they are, as some
// archives (and Lexington's HTML) set a script.
const classPage = `<html><head><title>x</title></head><body>
<div class="page"><div class="title-page"><div class="title-centre"><h1>BISCUITS</h1><p>by Anna</p></div></div></div>
<div class="newpage"></div>
<div class="page">
<p id="slug">INT. OFFICE KITCHEN - DAY</p>
<p id="act">A biscuit tin on the counter.</p>
<p id="speaker">ANNA</p>
<p id="paren">(to Bram)</p>
<p id="dia">Just one left.</p>
<table class="dual-dialogue"><tr><td><div class="speaker">ANNA</div><div class="dialogue">Mine.</div></td>
<td><div class="speaker">BRAM</div><div class="dialogue">Mine!</div></td></tr></table>
<div class="transition">CUT TO:</div>
</div></body></html>`

const classWant = `Title: BISCUITS
Author: by Anna

INT. OFFICE KITCHEN - DAY

A biscuit tin on the counter.

ANNA
(to Bram)
Just one left.

ANNA
Mine.

BRAM ^
Mine!

CUT TO:`

func TestClassedParagraphs(t *testing.T) {
	s, _, err := ReadHTML([]byte(classPage), Options{})
	if err != nil {
		t.Fatal(err)
	}
	if got := fountainOf(t, s); got != classWant {
		t.Errorf("read:\n%s\n\nwant:\n%s", got, classWant)
	}
}

// A short scene, each paragraph one line, keeps its blank lines: a
// text's lines are a sixth of an inch apart, however few there are.
func TestShortScene(t *testing.T) {
	page := "<html><body><pre>\n\tINT. BAKERY - NIGHT\n\n\tWren counts the trays.\n\n" +
		"\t\t\t\tWREN\n\t\tTwelve.\n\n\tShe sighs.\n</pre></body></html>"
	s, _, err := ReadHTML([]byte(page), Options{})
	if err != nil {
		t.Fatal(err)
	}
	want := "INT. BAKERY - NIGHT\n\nWren counts the trays.\n\nWREN\nTwelve.\n\nShe sighs."
	if got := fountainOf(t, s); got != want {
		t.Errorf("read:\n%s\n\nwant:\n%s", got, want)
	}
}

func TestTabWidth(t *testing.T) {
	// names typed with five tabs, and four and four spaces: at stops of
	// 4 they line up
	var b strings.Builder
	for range 6 {
		b.WriteString("\t\t\t\t\tNAME\n\t\t\t\t    NAME\n")
	}
	if got := tabWidth(plainRows(b.String())); got != 4 {
		t.Errorf("tabs that line up at 4: %d", got)
	}
	// a cue set off with spaces from three tabs lines up with nothing
	b.Reset()
	for range 6 {
		b.WriteString("\t\t\t\tANNA\n\t\tSpeech.\n\t\t\t     BRAM\n")
	}
	if got := tabWidth(plainRows(b.String())); got != 8 {
		t.Errorf("no evidence: %d, want 8", got)
	}
}

func TestDecodeText(t *testing.T) {
	want := "café\nnaïve"
	u16, err := xunicode.UTF16(xunicode.LittleEndian, xunicode.UseBOM).NewEncoder().String("café\r\nnaïve")
	if err != nil {
		t.Fatal(err)
	}
	latin, err := charmap.Windows1252.NewEncoder().String("café\rnaïve")
	if err != nil {
		t.Fatal(err)
	}
	for name, in := range map[string]string{"UTF-16": u16, "Windows-1252": latin, "UTF-8": "\ufeffcafé\nnaïve"} {
		if got := DecodeText([]byte(in)); got != want {
			t.Errorf("%s: %q", name, got)
		}
	}
}

func TestRunsOf(t *testing.T) {
	cs := cellsOf("     12   INT. HOUSE - DAY.  Later        12")
	runs := runsOf(cs, false)
	var got []string
	for _, r := range runs {
		got = append(got, r.text)
	}
	if strings.Join(got, "|") != "12 INT. HOUSE - DAY. Later|12" {
		// (three spaces are text: a run ends at four)
		t.Errorf("runs: %q", got)
	}
	if runs[0].col != 5 || runs[1].col != len("     12   INT. HOUSE - DAY.  Later        ") {
		t.Errorf("columns: %d, %d", runs[0].col, runs[1].col)
	}
	// styles: a run all bold is bold; underlining of part of it is
	// emphasis, a heading's in capitals all through is not
	under := func(s string, from, to int) []cell {
		cs := cellsOf(s)
		for i := from; i < to; i++ {
			cs[i].underline = true
		}
		return cs
	}
	if r := styledRun(under("I never do", 2, 7), 0, false); r.text != "I _never_ do" || r.bold {
		t.Errorf("part underlined: %+v", r)
	}
	if r := styledRun(under("EXT. HILL", 0, 9), 0, false); r.text != "EXT. HILL" || !r.bold {
		t.Errorf("a heading underlined: %+v", r)
	}
	bold := cellsOf("ANNA")
	for i := range bold {
		bold[i].bold = true
	}
	if r := styledRun(bold, 0, false); r.text != "ANNA" || !r.bold {
		t.Errorf("all bold: %+v", r)
	}
}

func TestLaidOut(t *testing.T) {
	more := strings.Repeat("\n                                     ANNA\n                         Yes.\n", 12)
	if !LaidOut([]byte(spacedText + more)) {
		t.Error("a typescript is not laid out")
	}
	fountain := strings.Repeat("INT. HOUSE - DAY\n\nAnna waits.\n\nANNA\nYes.\n\n\tBRAM\n\tNo.\n\n", 20)
	if LaidOut([]byte(fountain)) {
		t.Error("Fountain is laid out")
	}
	// Fountain with its speeches indented, as it may: by what only
	// Fountain has
	indented := strings.Repeat("INT. HOUSE - DAY\n\nAnna waits.\n\n\t\t\t\tBRAM\n\t\tNo.\n\n", 20)
	if !LaidOut([]byte(indented)) {
		t.Error("indented speeches are not laid out")
	}
	if LaidOut([]byte("Title: Biscuits\nAuthor: Anna\n\n" + indented)) {
		t.Error("Fountain with a title page is laid out")
	}
	for _, mark := range []string{"# ACT ONE\n\n", "= The tin is empty.\n\n",
		"[[a note]]\n", "/* cut\n*/\n"} {
		if LaidOut([]byte(indented[:40] + mark + indented[40:])) {
			t.Errorf("Fountain with %q is laid out", mark)
		}
	}
}

func TestHTMLRows(t *testing.T) {
	page := `<html><head><title>T</title></head><body><!-- <pre>no</pre> -->
<pre>  ONE &amp; TWO</pre><img src="a.jpg"><pre>
  THREE&nbsp;&nbsp;<i>four</i>
</pre></body></html>`
	var got []string
	for _, r := range htmlRows(page) {
		var b strings.Builder
		for _, c := range r.cells {
			b.WriteRune(c.r)
		}
		got = append(got, b.String())
	}
	want := []string{"  ONE & TWO", "  THREE\u00a0\u00a0four", ""}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("rows: %q, want %q", got, want)
	}
	if !IsHTML([]byte(page)) || IsHTML([]byte("INT. HOUSE - DAY\n\n<not a page>")) ||
		IsHTML([]byte(`<?xml version="1.0"?><project><para/></project>`)) {
		t.Error("IsHTML")
	}
}

// A name of initials ends on a full stop and is a name all the same
// ("K.T.", "VOICE OVER P.A."), not a sentence's end; a typescript's
// CUT TO, set at the right without its colon, is a transition.
func TestInitialsAndBareCutTo(t *testing.T) {
	src := `
               INT. BAKERY - NIGHT

               Wren counts the trays, flour to her elbows, the oven
               ticking as it cools.

                                     WREN
                         Twelve trays. There were
                         thirteen this morning.

                                     K.T.
                         Maybe the oven ate one.

                                     VOICE OVER P.A.
                         The market closes in ten minutes.

                                                         CUT TO

               EXT. MARKET SQUARE - DAY

               The stalls are empty.
`
	s, _, err := ReadText([]byte(src), Options{})
	if err != nil {
		t.Fatal(err)
	}
	want := `INT. BAKERY - NIGHT

Wren counts the trays, flour to her elbows, the oven ticking as it cools.

WREN
Twelve trays. There were thirteen this morning.

K.T.
Maybe the oven ate one.

VOICE OVER P.A.
The market closes in ten minutes.

> CUT TO

EXT. MARKET SQUARE - DAY

The stalls are empty.`
	if got := fountainOf(t, s); got != want {
		t.Errorf("read:\n%s\n\nwant:\n%s", got, want)
	}
}

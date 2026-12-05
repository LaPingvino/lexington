package pdfin

import (
	"bytes"
	"regexp"
	"strings"
	"testing"
	"unicode"

	"github.com/LaPingvino/lexington/lex"
	"github.com/phpdave11/gofpdf"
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
		ln(1, next(2), bold(ctr("DOMINIK"))),
		ln(1, next(1), at(1.2, "(A BIT DISTRAUGHT AND PUT DOWN, HE KEEPS")),
		ln(1, next(1), at(1.2, "TRYING)")),
		ln(1, next(2), ctr("No, they don’t…")),
		ln(1, next(2), bold(ctr("BUSINESSMAN"))),
		ln(1, next(2), at(2.0, "(IN GERMAN) But isn’t English already this")),
		ln(1, next(1), at(2.0, "language, Mr. Nowak?")),
		ln(1, next(2), bold(ctr("ZAMENHOF (voice-over)(con’t)"))),
		ln(1, next(2), at(2.0, "… My studies move steadily here.")),
		ln(1, next(2), bold(ctr("GUARD"))),
		ln(1, next(1), at(1.2, "(To Amos, who is still kneeling)")),
		ln(1, next(1), at(1.2, "(no caption)")),
		ln(1, next(2), at(2.0, "Stand up, boy.")),
		ln(1, next(2), bold(ctr("FUHRMANN"))),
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
	if got := trimmed(kinds(classified([][]line{page}, 8.27, scenePrefix, nil))); got != trimmed(want) {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

// A speech in two columns under one centred name, its translation on
// the right: dual dialogue with the name on both sides; what is under
// the name before the columns goes with the side it sits over, both when
// centred across them ("(IN ESPERANTO)"), the left one's at the margin
// ("(WHISPERS)"). The left column may start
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
		ln(1, next(1), at(1.2, "Ŝi estas sola."), at(4.4, "She is alone.")),
		ln(1, next(1), at(1.2, "Ĝis, avo."), at(4.4, "Bye, grandpa.")),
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
dialog: Zorgu pri ŝi. Ŝi estas sola. Ĝis, avo.
dualspeaker_next:
speaker: BIZIMA
paren: (IN ESPERANTO)
dialog: Hello, Dominik’s grandpa! Yes! I came along. Yes.
dialog: Take care of her. She is alone. Bye, grandpa.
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
	if got := trimmed(kinds(classified([][]line{page}, 8.27, scenePrefix, nil))); got != trimmed(want) {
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
		ln(1, 1.0+9*step, at(1.2, "Ĝis."), at(4.4, "Bye.")),
		ln(1, 1.0+10*step, at(1.2, "Dankon."), at(4.4, "Thanks.")),
		ln(1, 1.0+11*step, at(1.2, "Ĝis revido."), at(4.4, "See you.")),
		ln(1, 1.0+12*step, at(1.2, "Ĝis morgaŭ."), at(4.4, "Till tomorrow.")),
	}
	for _, c := range []struct {
		merge lex.ParenMerge
		both  int
	}{{lex.ParenMergeNever, 1}, {lex.ParenMergeSpeaker, 2}, {lex.ParenMergeAlways, 2}} {
		s, _ := classifiedRevisions([][]line{page}, 8.27, scenePrefix, nil, lex.RevisionSequences[0], c.merge)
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
	if _, ok := columnRow(l, page{margin: 1.18, width: 8.27, step: 0.19}); ok {
		t.Errorf("a justified line read as two columns")
	}
	l = ln(1, 1, run{X: 3.03, End: 4.28, Text: "John Catron"}, run{X: 4.66, End: 6.02, Text: "South; slave"})
	if _, ok := columnRow(l, page{margin: 1.5, width: 8.5, step: 0.17, speech: 3.03}); ok {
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
	}, func(i int, full float64, lower bool) {
		if lower {
			gs[i].s = strings.ToLower(gs[i].s)
		}
		gs[i].size = full
	})
	var b strings.Builder
	for _, c := range gs {
		b.WriteString(c.s)
	}
	if got, want := b.String(), "Bizima Steals The phone NASA AB "; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// bold is a run in bold.
func bold(r run) run { r.Bold = true; return r }

// Where a script sets its names bold and centred, a name so set in other
// case is a name too ("Dr. Javal"); a name at a page's foot has its
// parenthetical (at the margin) and speech at the next page's top.
func TestBoldCentredNames(t *testing.T) {
	const step = 0.19
	var pages [][]line
	var page []line
	pg, y := 1, 1.0
	add := func(lines float64, r run) {
		y += lines * step
		page = append(page, ln(pg, y, r))
	}
	turn := func() { pages, page, pg, y = append(pages, page), nil, pg+1, 1.0 }
	add(0, at(1.2, "INT. CONGRESS - DAY"))
	for k := 0; k < 22; k++ {
		if k%8 == 7 {
			turn()
		}
		add(2, at(1.2, "They look at each other, and wait."))
		add(2, bold(ctr([]string{"MARC", "LIDIA"}[k%2])))
		add(1, at(2.0, "Saluton."))
	}
	add(2, at(1.2, "The doctor comes in."))
	add(2, bold(ctr("Dr. Javal")))
	add(1, at(2.0, "Ho, jes."))
	add(2, at(1.2, "Dominik laughs at him."))
	y = 9.8
	add(0, bold(ctr("DOMINIK")))
	turn()
	add(0, at(1.2, "(Laughs)"))
	add(2, at(2.0, "Yeah, almost like a pro."))
	add(2, at(1.2, "They go."))
	turn()
	got := trimmed(kinds(classified(pages, 8.27, scenePrefix, nil)))
	for _, w := range []string{"speaker: Dr. Javal\ndialog: Ho, jes.", "speaker: DOMINIK\nparen: (Laughs)\ndialog: Yeah, almost like a pro."} {
		if !strings.Contains(got, w) {
			t.Errorf("no %q in:\n%s", w, got)
		}
	}
}

// Rows of two columns a line at a time here and there (a scan's gutter,
// a wide gap) are no column of the script's; rows of a speech in two
// columns, one under the other, are.
func TestColumnBins(t *testing.T) {
	pg := page{margin: 1.2, width: 8.27, step: 0.19}
	var scattered, speech []line
	for k := 0; k < 8; k++ {
		y := 1.0 + float64(k)*4*0.19
		scattered = append(scattered, ln(1, y, at(1.2, "Geordi puts his"), at(4.3, "tricorder away")))
		speech = append(speech, ln(1, 1.0+float64(k)*0.19, at(1.2, "Saluton, amiko."), at(4.4, "Hello, friend.")))
	}
	if bins := columnBins(scattered, pg); len(bins) > 0 {
		t.Errorf("scattered rows give columns %v", bins)
	}
	if bins := columnBins(speech, pg); !bins[88] {
		t.Errorf("a speech's rows give columns %v, want 4.4\"", bins)
	}
}

// A scanned page's text layer (an OCR's) has gaps that say nothing of
// columns: no row of two columns is read there.
func TestNoColumnsOnScans(t *testing.T) {
	l := ln(1, 1, at(1.2, "Saluton, amiko."), at(4.4, "Hello, friend."))
	pg := page{margin: 1.2, width: 8.27, step: 0.19}
	if _, ok := columnRow(l, pg); !ok {
		t.Fatalf("a row of two columns not read")
	}
	l.scanned = true
	if _, ok := columnRow(l, pg); ok {
		t.Errorf("a scan's row read as two columns")
	}
}

// columnsPDF is a speech and its translation in two columns under a
// name printed once (as a word processor's table prints them, and as
// Hope Talks does) that fills its page and goes on at the next one's
// top, without the name again: the left column in the middle of a
// sentence, the right one after a full stop.
func columnsPDF(t *testing.T) []byte {
	t.Helper()
	f := gofpdf.New("P", "pt", "A4", "")
	f.SetAutoPageBreak(false, 0)
	f.SetFont("Courier", "", 12)
	const step = 13.7
	text := func(x, y float64, s string) { f.Text(x, y, s) }
	f.AddPage()
	y := 80.0
	text(72, y, "INT. HALL - DAY")
	y += 2 * step
	text(72, y, "The hall fills with people from every corner of the land.")
	y += 2 * step
	text(72+(451-7.2*8)/2, y, "ZAMENHOF")
	y += 2 * step
	for n := 0; y < 760; n++ {
		left, right := "ni parolas pri la paco,", "WE SPEAK OF THE PEACE."
		if n%4 == 3 {
			left, right = "kaj pri la homoj.", "AND OF THE PEOPLE."
		}
		text(72, y, left)
		text(316, y, right)
		y += step
	}
	text(72, y, "kaj")
	text(316, y, "THE END OF THE PAGE.")
	f.AddPage()
	y = 80
	text(72, y, "ankaux pri la lingvo.")
	text(316, y, "AND OF THE LANGUAGE,")
	y += step
	text(72, y, "Dankon.")
	text(316, y, "THANK YOU.")
	y += 2 * step
	text(72, y, "The crowd cheers.")
	var b bytes.Buffer
	if err := f.Output(&b); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// Two columns at a page's top, right after the dual dialogue the page
// before ended with, go on with both its sides: one dual dialogue, not
// a line of action with both columns' words.
func TestTranslationColumnsAcrossPages(t *testing.T) {
	data := columnsPDF(t)
	s, err := Read(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	got := kinds(s)
	if n := strings.Count(got, "dualspeaker_open"); n != 1 {
		t.Errorf("%d dual dialogues, want 1:\n%s", n, got)
	}
	for _, want := range []string{
		// the left column goes on in its sentence; the right one's next
		// sentence is a line of its own
		"pri la homoj. kaj ankaux pri la lingvo. Dankon.\n",
		"THE END OF THE PAGE.\ndialog: AND OF THE LANGUAGE, THANK YOU.\ndualspeaker_close:",
		"dualspeaker_close: \naction: The crowd cheers.",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in:\n%s", want, got)
		}
	}
	if strings.Contains(got, "action: ankaux") {
		t.Errorf("the next page's columns read as action:\n%s", got)
	}
}

// smallCapsPDF prints lines of action in small caps, as a word
// processor does: the text's capitals at the full size, its lower case
// as smaller capitals; typed in lower case after a full stop, where
// small caps show no difference.
func smallCapsPDF(t *testing.T, lines ...string) []byte {
	t.Helper()
	f := gofpdf.New("P", "pt", "A4", "")
	f.SetAutoPageBreak(false, 0)
	f.AddPage()
	f.SetFont("Courier", "", 12)
	f.Text(72, 80, "INT. OFFICE - DAY")
	tr := f.UnicodeTranslatorFromDescriptor("") // (“…” in the core font's encoding)
	y := 80 + 2*13.7
	for _, l := range lines {
		x := 72.0
		for _, r := range l {
			size := 12.0
			if unicode.IsLower(r) {
				size = 9.6
			}
			f.SetFont("Courier", "", size)
			f.Text(x, y, tr(strings.ToUpper(string(r))))
			x += 0.6 * size
		}
		y += 13.7
	}
	var b bytes.Buffer
	if err := f.Output(&b); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// A word in small caps after a full stop, a question or an exclamation
// mark, on its line or the next, is read as typed, in lower case; a note
// offers its capital (after an ellipsis, a closing quote or an
// abbreviation none).
func TestSmallCapitalsSentenceStart(t *testing.T) {
	data := smallCapsPDF(t,
		"Bizima steals the phone. subscribers call from all over",
		"the World! even Rome calls, and Paris, in 1905. then it rains.",
		"they ring… and ring, “Who?” said Max, e.g. this one, etc. and",
		"so on.")
	s, err := ReadWith(bytes.NewReader(data), int64(len(data)), Options{ImportNotes: true})
	if err != nil {
		t.Fatal(err)
	}
	ds, text := doubtsOf(t, s)
	var words []string
	for _, d := range ds {
		words = append(words, d.Kind+" "+d.Reading)
	}
	if strings.Join(words, ", ") != "sentence-case subscribers, sentence-case even, sentence-case then, sentence-case they" {
		t.Errorf("doubts: %s\n%s", strings.Join(words, ", "), text)
	}
	plain := "Bizima steals the phone. subscribers call from all over the World! " +
		"even Rome calls, and Paris, in 1905. then it rains. " +
		"they ring… and ring, “Who?” said Max, e.g. this one, etc. and so on."
	if !strings.Contains(lex.StripNotes(text), plain) {
		t.Errorf("read:\n%s\nwant:\n%s", lex.StripNotes(text), plain)
	}
	want := "Bizima steals the phone. Subscribers call from all over the World! " +
		"Even Rome calls, and Paris, in 1905. Then it rains. " +
		"They ring… and ring, “Who?” said Max, e.g. this one, etc. and so on."
	if got := applied(t, text, lex.DoubtSentenceCase); !strings.Contains(got, want) {
		t.Errorf("applied:\n%s\nwant:\n%s", got, want)
	}
}

// Paragraphs of a speech in two columns go on after a parenthetical on
// its own line between them (at the margin, short of the right column),
// and where the left column starts a line above the right one.
func TestTranslationParagraphs(t *testing.T) {
	const step = 0.19
	y := 1.0
	next := func(lines float64) float64 { y += lines * step; return y }
	page := []line{
		ln(1, y, at(1.2, "INT. HALL - DAY")),
		ln(1, next(2), ctr("ADELE")),
		ln(1, next(2), at(1.2, "Li diris ke vi"), at(4.4, "He said that you")),
		ln(1, next(1), at(1.2, "similas al li."), at(4.4, "look like him.")),
		ln(1, next(2), at(1.2, "(AND THEN EXPLAINS)")),
		ln(1, next(2), at(1.2, "Li estas amiko"), at(4.4, "He is a friend")),
		ln(1, next(1), at(1.2, "de ŝi."), at(4.4, "of hers.")),
		ln(1, next(2), at(1.2, "Vi certe havis")),
		ln(1, next(1), at(1.2, "amikojn antaŭ ol"), at(4.4, "You surely had friends")),
		ln(1, next(1), at(1.2, "tio."), at(4.4, "before that.")),
		ln(1, next(2), at(1.2, "Adele leaves.")),
	}
	want := `scene: INT. HALL - DAY
dualspeaker_open:
speaker: ADELE
dialog: Li diris ke vi similas al li.
paren: (AND THEN EXPLAINS)
dialog: Li estas amiko de ŝi.
dialog: Vi certe havis amikojn antaŭ ol tio.
dualspeaker_next:
speaker: ADELE
dialog: He said that you look like him.
dialog: He is a friend of hers.
dialog: You surely had friends before that.
dualspeaker_close:
action: Adele leaves.`
	if got := trimmed(kinds(classified([][]line{page}, 8.27, scenePrefix, nil))); got != trimmed(want) {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

// A short note at the margin under a name's parenthetical, its speech
// after a blank line, is the speech's parenthetical too: the speech is
// not lost to action.
func TestNoteUnderParenthetical(t *testing.T) {
	const step = 0.19
	y := 1.0
	next := func(lines float64) float64 { y += lines * step; return y }
	page := []line{
		ln(1, y, at(1.2, "EXT. FIELD - NIGHT")),
		ln(1, next(2), at(1.2, "A shadow waits by the fence.")),
		ln(1, next(2), bold(ctr("OSKAR"))),
		ln(1, next(1), at(1.2, "(CALLS TO THE SHADOW)")),
		ln(1, next(1), at(1.2, "No caption.")),
		ln(1, next(2), at(2.0, "(In German) Over here, quickly!")),
		ln(1, next(2), at(1.2, "Oskar turns away.")),
		ln(1, next(2), bold(ctr("IDA"))),
		ln(1, next(2), at(2.0, "He will not come back.")),
		ln(1, next(2), bold(ctr("OSKAR"))),
		ln(1, next(2), at(2.0, "Then we wait.")),
	}
	want := `speaker: OSKAR
paren: (CALLS TO THE SHADOW)
paren: (No caption.)
dialog: (In German) Over here, quickly!
action: Oskar turns away.`
	if got := trimmed(kinds(classified([][]line{page}, 8.27, scenePrefix, nil))); !strings.Contains(got, want) {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

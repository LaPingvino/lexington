package pdfin

import (
	"bytes"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/pdfread"

	"github.com/LaPingvino/lexington/pdf"
)

// bilingual is a page of a script in a word processor's layout, its
// speeches at 2.0" and one speech and its translation in two columns
// (the right one at 4.4", rows enough for the script's columns to be
// learnt), then rows: what the test is about. step is a line's.
func bilingual(rows ...[]run) []line {
	const step = 0.19
	y := 1.0
	next := func(lines float64) float64 { y += lines * step; return y }
	page := []line{
		ln(1, y, at(1.2, "INT. KITCHEN - NIGHT")),
		ln(1, next(2), at(1.2, "The kettle hums. Two cups wait on the table.")),
	}
	for _, name := range []string{"MILO", "TESSA", "MILO"} {
		page = append(page,
			ln(1, next(2), bold(ctr(name))),
			ln(1, next(2), at(2.0, "The bus was late again, and the rain")),
			ln(1, next(1), at(2.0, "came in through my left shoe.")))
	}
	page = append(page, ln(1, next(2), bold(ctr("TESSA"))))
	for range 3 {
		page = append(page,
			ln(1, next(2), at(1.2, "La buso denove"), at(4.4, "The bus was late")),
			ln(1, next(1), at(1.2, "malfruis, kaj la"), at(4.4, "again, and the rain")),
			ln(1, next(1), at(1.2, "pluvo envenis."), at(4.4, "came in.")))
	}
	for _, r := range rows {
		if len(r) == 0 {
			next(1) // a blank line
			continue
		}
		page = append(page, ln(1, next(1), r...))
	}
	return page
}

// A speech in two columns whose first row is short, its left side
// centred in its column where the speech's indent happens to be (as a
// word processor's table cell centres it), the right one where the
// script's columns start, is two columns all the same: not a line of
// speech with both sides' words.
func TestShortCentredFirstRow(t *testing.T) {
	page := bilingual(
		[]run{},
		[]run{bold(ctr("MILO"))},
		[]run{},
		[]run{at(2.0, "Tio ja veras."), at(4.4, "That is true.")},
		[]run{},
		[]run{at(1.2, "(HE LOOKS AWAY)")},
		[]run{},
		[]run{at(1.2, "Sed la buso"), at(4.4, "But the bus")},
		[]run{at(1.2, "venos morgaŭ."), at(4.4, "comes tomorrow.")},
		[]run{},
		[]run{at(1.2, "Milo drinks his tea.")},
	)
	want := `dualspeaker_open:
speaker: MILO
dialog: Tio ja veras.
paren: (HE LOOKS AWAY)
dialog: Sed la buso venos morgaŭ.
dualspeaker_next:
speaker: MILO
dialog: That is true.
dialog: But the bus comes tomorrow.
dualspeaker_close:
action: Milo drinks his tea.`
	got := trimmed(kinds(classified([][]line{page}, 8.27, scenePrefix, nil)))
	if !strings.HasSuffix(got, trimmed(want)) {
		t.Errorf("got:\n%s\nwant it to end:\n%s", got, want)
	}
	// a speech's line at the indent, a gap in it as wide, is no row of
	// two columns where the script has none there
	l := ln(1, 1, at(2.0, "Tio ja veras."), at(4.4, "That is true."))
	if _, ok := columnRow(l, page_(nil)); ok {
		t.Errorf("a speech's line read as two columns without the script's columns")
	}
	if _, ok := columnRow(l, page_(map[int]bool{88: true})); !ok {
		t.Errorf("a short centred row not read as two columns at the script's column")
	}
	// (not one off centre in the left column)
	off := ln(1, 1, at(1.95, "Ne."), at(4.4, "No."))
	if _, ok := columnRow(off, page_(map[int]bool{88: true})); ok {
		t.Errorf("a short row off centre at the speech's indent read as two columns")
	}
}

// page_ is a page with the margin at 1.2", speeches at 2.0" and the
// script's right columns at cols.
func page_(cols map[int]bool) page {
	return page{margin: 1.2, width: 8.27, step: 0.19, speech: 2.0, cols: cols}
}

// typedColumnsPDF is a page of a speech and its translation in two
// columns, then a speech under a name for two whose two columns are
// one line each, set apart with typed spaces (one run of text, as a
// word processor writes a line it centred both halves of), a blank line
// under the name's parenthetical.
func typedColumnsPDF(t *testing.T) []byte {
	t.Helper()
	f := pdf.NewDoc("P", "pt", "A4")
	f.SetAutoPageBreak(false, 0)
	f.AddPage()
	f.SetFont("Courier", "", 12)
	const step = 13.7
	y := 80.0
	text := func(x float64, s string) { f.Text(x, y, s) }
	text(72, "INT. HALL - DAY")
	y += 2 * step
	text(72, "The hall fills with people from every corner of the land.")
	y += 2 * step
	f.SetFont("Courier", "B", 12)
	text(72+(451-7.2*8)/2, "ZAMENHOF")
	f.SetFont("Courier", "", 12)
	y += 2 * step
	for n := range 12 {
		left, right := "ni parolas pri la paco,", "we speak of the peace,"
		if n%3 == 2 {
			left, right = "kaj pri la homoj.", "and of the people."
		}
		text(72, left)
		text(316, right)
		y += step
	}
	y += step
	f.SetFont("Courier", "B", 12)
	text(72+(451-7.2*14)/2, "IVO AND MARTA")
	f.SetFont("Courier", "", 12)
	y += step
	text(72, "(both, out of breath)")
	y += 2 * step
	text(108, "(In Esperanto) Saluton!"+strings.Repeat(" ", 12)+"Saluton!")
	y += step
	text(180, "(Hello!)"+strings.Repeat(" ", 15)+"(Hello!)")
	y += 2 * step
	text(72, "They sit down.")
	var b bytes.Buffer
	if err := f.Output(&b); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// Two columns typed apart with spaces, in a script with columns, are
// two columns, each side its own: not one line with both sides' words.
// The name over them may have its parenthetical and a blank line before
// the rows; columns centred in their halves start where they do.
func TestTypedColumns(t *testing.T) {
	data := typedColumnsPDF(t)
	s, err := Read(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	want := `dualspeaker_open:
speaker: IVO AND MARTA
paren: (both, out of breath)
dialog: (In Esperanto) Saluton!
paren: (Hello!)
dualspeaker_next:
speaker: IVO AND MARTA
dialog: Saluton!
paren: (Hello!)
dualspeaker_close:
action: They sit down.`
	if got := trimmed(kinds(s)); !strings.HasSuffix(got, trimmed(want)) {
		t.Errorf("got:\n%s\nwant it to end:\n%s", got, want)
	}
}

// A run's typed spaces as wide as a gutter are where splitWide parts
// it; narrower ones (a typist's two after a full stop) are not.
func TestSplitWide(t *testing.T) {
	l := ln(1, 1, run{X: 1.5, End: 6.5, Text: "Two words.  Three more here",
		Wide: []pdfread.WideGap{{Words: 2, End: 2.6, Start: 4.4, Small: true}}})
	a := splitWide(l)
	if len(a.Runs) != 2 || a.Runs[0].Text != "Two words." || a.Runs[1].Text != "Three more here" ||
		a.Runs[0].End != 2.6 || a.Runs[1].X != 4.4 || !a.Runs[1].SmallFirst {
		t.Errorf("split into %+v", a.Runs)
	}
	if b := splitWide(ln(1, 1, at(1.5, "One run, no gaps"))); len(b.Runs) != 1 {
		t.Errorf("a run without gaps split into %+v", b.Runs)
	}
}

// small is a run whose first letter was a small capital read in lower
// case (run.SmallFirst).
func small(r run) run { r.SmallFirst = true; return r }

// A speech in two columns whose side in small caps starts in lower case
// (typed so: small caps show no difference) stays so, whatever the other
// side starts with (a note offers the capital: TestDoubtSentenceCase).
func TestSmallCapsSpeechStart(t *testing.T) {
	page := bilingual(
		[]run{},
		[]run{bold(ctr("MILO"))},
		[]run{},
		[]run{at(1.2, "Nu, bone. Tio"), small(at(4.4, "well, then. That"))},
		[]run{at(1.2, "ja veras."), at(4.4, "is true.")},
		[]run{},
		[]run{bold(ctr("TESSA"))},
		[]run{},
		[]run{at(1.2, "kaj la teo"), small(at(4.4, "and the tea"))},
		[]run{at(1.2, "malvarmiĝas."), at(4.4, "goes cold.")},
	)
	got := kinds(classified([][]line{page}, 8.27, scenePrefix, nil))
	for _, want := range []string{"dialog: well, then. That is true.", "dialog: and the tea goes cold."} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in:\n%s", want, got)
		}
	}
}

// Two columns going on at a page's top: a side's first line that starts
// a paragraph after a sentence's end stays a paragraph of its own (its
// small capital in lower case, as typed); one in the middle of a
// sentence goes on it.
func TestSmallCapsAtPageTop(t *testing.T) {
	page1 := bilingual(
		[]run{},
		[]run{bold(ctr("MILO"))},
		[]run{},
		[]run{at(1.2, "Mi atendis la"), at(4.4, "I waited for the")},
		[]run{at(1.2, "buson. Kaj"), at(4.4, "bus.")},
	)
	page2 := []line{
		ln(2, 1.0, at(1.2, "ankoraŭ atendas."), small(at(4.4, "and I still wait."))),
		ln(2, 1.19, at(1.2, "Ĉiuj atendas."), at(4.4, "Everyone waits.")),
		ln(2, 1.57, at(1.2, "Milo sighs.")),
	}
	got := kinds(classified([][]line{page1, page2}, 8.27, scenePrefix, nil))
	for _, want := range []string{
		"dialog: Mi atendis la buson. Kaj ankoraŭ atendas. Ĉiuj atendas.",
		"dialog: I waited for the bus.\ndialog: and I still wait. Everyone waits.",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in:\n%s", want, got)
		}
	}
}

// A full stop before a small capital, as fullStop has it: not an
// ellipsis, a closing quote, an initial or an abbreviation.
func TestFullStop(t *testing.T) {
	for text, want := range map[string]bool{
		"We waited for the bus.": true, "Did it come?": true, "It came!": true,
		"We waited…": false, "He said “wait.”": false, "Ask Dr.": false, "pens, pencils etc.": false,
		"signed J.": false, "and so": false, "the year 1905.": true,
	} {
		if got := fullStop(text); got != want {
			t.Errorf("fullStop(%q) = %v, want %v", text, got, want)
		}
	}
}

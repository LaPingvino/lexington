package pdfin

import (
	"bytes"
	"fmt"
	"strings"
	"testing"
)

// streamPDF is a one-page PDF with the content stream given, its font F1
// the dictionary font (a Courier without widths, say), the page's
// dictionary with extra entries if any ("/Rotate 180").
func streamPDF(content, font string, extra ...string) []byte {
	return objectsPDF(content, font, nil, extra...)
}

// objectsPDF is streamPDF with more objects after the font (6 0 R on).
func objectsPDF(content, font string, more []string, extra ...string) []byte {
	objs := []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Resources << /Font << /F1 5 0 R >> >> /Contents 4 0 R " +
			strings.Join(extra, " ") + ">>",
		fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(content), content),
		font,
	}
	objs = append(objs, more...)
	var b bytes.Buffer
	b.WriteString("%PDF-1.4\n")
	offs := make([]int, len(objs))
	for i, o := range objs {
		offs[i] = b.Len()
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", i+1, o)
	}
	xref := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", len(objs)+1)
	for _, o := range offs {
		fmt.Fprintf(&b, "%010d 00000 n \n", o)
	}
	fmt.Fprintf(&b, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objs)+1, xref)
	return b.Bytes()
}

const (
	courierNoWidths = "<< /Type /Font /Subtype /Type1 /BaseFont /Courier-Bold >>"
	courierWidths   = "<< /Type /Font /Subtype /Type1 /BaseFont /Courier /FirstChar 32 /LastChar 126 /Widths [" +
		"600 600 600 600 600 600 600 600 600 600 600 600 600 600 600 600 600 600 600 600 600 600 600 600 600 " +
		"600 600 600 600 600 600 600 600 600 600 600 600 600 600 600 600 600 600 600 600 600 600 600 600 600 " +
		"600 600 600 600 600 600 600 600 600 600 600 600 600 600 600 600 600 600 600 600 600 600 600 600 600 " +
		"600 600 600 600 600 600 600 600 600 600 600 600 600 600 600 600 600 600 600 600] >>"
)

func readStream(t *testing.T, content, font string, extra ...string) string {
	t.Helper()
	data := streamPDF(content, font, extra...)
	s, err := Read(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	return kinds(s)
}

// Every line drawn from the margin, its indent made of spaces in a
// standard font that lists no widths (as Ghostscript and old Windows
// drivers print a typescript): names and speeches stand where their text
// does, not where their spaces begin.
func TestSpaceIndentedLines(t *testing.T) {
	sp := func(n int) string { return strings.Repeat(" ", n) }
	content := "BT /F1 12 Tf 12 TL 90 700 Td\n" +
		"(INT. HALL - DAY)Tj T* T*\n" +
		"(Ada waits by the door.)Tj T* T*\n" +
		"(" + sp(20) + "ADA)Tj T*\n" +
		"(" + sp(10) + "Is anyone there?)Tj T* T*\n" +
		"(Nobody answers.)Tj\nET"
	want := `scene: INT. HALL - DAY
action: Ada waits by the door.
speaker: ADA
dialog: Is anyone there?
action: Nobody answers.`
	if got := readStream(t, content, courierNoWidths); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

// A line set with word spacing (Tw), its indent a space widened by it, as
// some word processors justify: the space is as wide as Tw makes it, and
// the words keep their order.
func TestWordSpacing(t *testing.T) {
	content := "BT /F1 12 Tf 12 TL 90 700 Td\n" +
		"(INT. HALL - DAY)Tj T* T*\n" +
		"(Ada waits by the door.)Tj T* T*\n" +
		"125 Tw ( ADA)Tj 0 Tw T*\n" +
		"50 Tw ( Is anyone there?)Tj 0 Tw T* T*\n" +
		"30 Tw [( FADE )-1000 (OUT.)]TJ 0 Tw\nET"
	got := readStream(t, content, courierWidths)
	for _, w := range []string{"speaker: ADA\n", "dialog: Is anyone there?", "FADE OUT."} {
		if !strings.Contains(got, w) {
			t.Errorf("no %q in:\n%s", w, got)
		}
	}
}

// Text printed twice over itself (a word processor's bold, a page drawn
// twice) is read once.
func TestOverprintedTextOnce(t *testing.T) {
	content := "BT /F1 12 Tf 12 TL 90 700 Td\n" +
		"(INT. HALL - DAY)Tj 0 0 Td (INT. HALL - DAY)Tj T* T*\n" +
		"(Ada waits by the door.)Tj T* T*\n" +
		"144 0 Td (ADA)Tj 0.3 0 Td (ADA)Tj -0.3 0 Td -72 -12 Td\n" +
		"(Is anyone there?)Tj T*\nET"
	want := `scene: INT. HALL - DAY
action: Ada waits by the door.
speaker: ADA
dialog: Is anyone there?`
	if got := readStream(t, content, courierWidths); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

// A parenthetical whose second line is indented as far as the names, its
// first line deep under the name (as typescripts set them).
func TestDeepParenthetical(t *testing.T) {
	const step = 1.0 / 6
	page := []line{
		ln(1, 1.0, at(1.5, "INT. HALL - DAY")),
		ln(1, 1.0+2*step, at(1.5, "Ada waits by the door.")),
		ln(1, 1.0+4*step, at(3.9, "ADA")),
		ln(1, 1.0+5*step, at(3.2, "(turning to the")),
		ln(1, 1.0+6*step, at(3.35, "window)")),
		ln(1, 1.0+7*step, at(2.5, "Is anyone there?")),
		ln(1, 1.0+9*step, at(1.5, "Nobody answers.")),
	}
	want := `scene: INT. HALL - DAY
action: Ada waits by the door.
speaker: ADA
paren: (turning to the window)
dialog: Is anyone there?
action: Nobody answers.`
	if got := kinds(classified([][]line{page}, 8.5, scenePrefix, nil)); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

// Names 1.8" in from an action margin of 1.25", which is found as 1.3"
// (to a tenth of an inch): names still.
func TestNamesNearTheirIndent(t *testing.T) {
	const step = 1.0 / 6
	page := []line{
		ln(1, 1.0, at(1.25, "INT. HALL - DAY")),
		ln(1, 1.0+2*step, at(1.25, "Ada waits by the door.")),
		ln(1, 1.0+4*step, at(3.07, "ADA")),
		ln(1, 1.0+5*step, at(2.17, "Is anyone there?")),
		ln(1, 1.0+7*step, at(1.25, "Nobody answers.")),
	}
	want := `scene: INT. HALL - DAY
action: Ada waits by the door.
speaker: ADA
dialog: Is anyone there?
action: Nobody answers.`
	if got := kinds(classified([][]line{page}, 8.5, scenePrefix, nil)); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

// A page shown upside down (/Rotate 180), its text drawn upside down with
// it (as some scans' OCR layers are): read as it is shown.
func TestUpsideDownPage(t *testing.T) {
	// each line at (x, y) as shown is drawn at (612-x, 792-y), turned
	line := func(x, y float64, text string) string {
		return fmt.Sprintf("-1 0 0 -1 %g %g Tm (%s)Tj\n", 612-x, 792-y, text)
	}
	content := "BT /F1 12 Tf\n" +
		line(90, 700, "INT. HALL - DAY") +
		line(90, 676, "Ada waits by the door.") +
		line(234, 652, "ADA") +
		line(162, 640, "Is anyone there?") +
		line(90, 616, "Nobody answers.") + "ET"
	want := `scene: INT. HALL - DAY
action: Ada waits by the door.
speaker: ADA
dialog: Is anyone there?
action: Nobody answers.`
	if got := readStream(t, content, courierWidths, "/Rotate 180"); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

// A parenthetical's words in capitals on its second line, a little short
// of where names stand, go on with it.
func TestParentheticalCapitalsNoCue(t *testing.T) {
	const step = 1.0 / 6
	page := []line{
		ln(1, 1.0, at(1.5, "INT. HALL - DAY")),
		ln(1, 1.0+2*step, at(1.5, "Ada waits by the door.")),
		ln(1, 1.0+4*step, at(3.9, "ADA")),
		ln(1, 1.0+5*step, at(3.2, "(with a nod to")),
		ln(1, 1.0+6*step, at(3.27, "THE DOOR")),
		ln(1, 1.0+7*step, at(3.27, "behind her)")),
		ln(1, 1.0+8*step, at(2.5, "Is anyone there?")),
		ln(1, 1.0+10*step, at(1.5, "Nobody answers.")),
	}
	want := `scene: INT. HALL - DAY
action: Ada waits by the door.
speaker: ADA
paren: (with a nod to THE DOOR behind her)
dialog: Is anyone there?
action: Nobody answers.`
	if got := kinds(classified([][]line{page}, 8.5, scenePrefix, nil)); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

// A header with a space before its line end ("%PDF-1.2 \r", as an old
// Mac driver wrote it) is a PDF's.
func TestHeaderWithSpace(t *testing.T) {
	data := streamPDF("BT /F1 12 Tf 90 700 Td (INT. HALL - DAY)Tj ET", courierWidths)
	data = bytes.Replace(data, []byte("%PDF-1.4\n"), []byte("%PDF-1.2 \r"), 1)
	s, err := Read(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	if got := kinds(s); got != "scene: INT. HALL - DAY" {
		t.Errorf("got %q", got)
	}
}

// A PDF encrypted with AES-256 (/V 5 /R 6) and no user password, made by
// qpdf --encrypt "" owner 256: read.
func TestAES256(t *testing.T) {
	s, err := ReadFile("testdata/aes256.pdf")
	if err != nil {
		t.Fatal(err)
	}
	if got := kinds(s); got != "scene: INT. HALL - DAY\naction: Ada waits by the door." {
		t.Errorf("got %q", got)
	}
}

// A script mostly talk: its action under a seventh of the lines, the
// dialogue's indent the leftmost that many lines have. The headings say
// where the action's margin is.
func TestTalkyScriptMargin(t *testing.T) {
	const step = 1.0 / 6
	var page []line
	y := 0.5
	add := func(x float64, text string, gap float64) {
		y += gap * step
		page = append(page, ln(1, y, at(x, text)))
	}
	var want []string
	for i := 0; i < 6; i++ {
		h := fmt.Sprintf("INT. HALL %d - DAY", i+1)
		add(1.5, h, 2)
		add(1.5, "They come in.", 2)
		want = append(want, "scene: "+h, "action: They come in.")
		for _, sp := range []string{"ADA", "BEN", "ADA", "BEN"} {
			add(3.5, sp, 2)
			add(2.5, "We keep on talking, as people", 1)
			add(2.5, "in these scripts always do.", 1)
			want = append(want, "speaker: "+sp, "dialog: We keep on talking, as people in these scripts always do.")
		}
	}
	add(1.5, "They leave.", 2)
	want = append(want, "action: They leave.")
	if got := kinds(classified([][]line{page}, 8.5, scenePrefix, nil)); got != strings.Join(want, "\n") {
		t.Errorf("got:\n%s", got)
	}
}

// What a page carries that is not the script, a little further in than
// before: a page number at 1.1" (or 1.4" in the far corner), a running
// header at 1.1", CONTINUED with its scene numbers in the same run.
func TestPageFurniture(t *testing.T) {
	const step = 1.0 / 6
	var pages [][]line
	for p := 1; p <= 3; p++ {
		pages = append(pages, []line{
			ln(p, 0.6, at(1.5, "Hall Script - Second Draft - 1 May")),
			ln(p, 1.1, at(7.0, fmt.Sprintf("%d.", p+1))),
			ln(p, 1.4, at(1.5, fmt.Sprintf("%d CONTINUED: (2) %d", p+10, p+10))),
			ln(p, 1.4+2*step, at(1.5, fmt.Sprintf("Ada waits by door %d.", p))),
			ln(p, 10.3, at(4.1, fmt.Sprintf("%d.", p+1))),
		})
	}
	pages[1][0] = ln(2, 1.1, at(1.5, "Hall Script - Second Draft - 1 May"))
	pages[2][1] = ln(3, 1.4, at(7.4, "4."))
	pages[2][2] = ln(3, 1.6, at(1.5, "13 CONTINUED: (2) 13"))
	want := `action: Ada waits by door 1.
action: Ada waits by door 2.
action: Ada waits by door 3.`
	if got := kinds(classified(pages, 8.5, scenePrefix, nil)); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

// A CID font (Type0, Identity-H) with its widths in /W: a line indented
// with spaces stands where its text does, and a string shown twice over
// itself is read once.
func TestCIDFontWidths(t *testing.T) {
	hex := func(s string) string {
		var b strings.Builder
		b.WriteString("<")
		for _, r := range s {
			fmt.Fprintf(&b, "%04X", r)
		}
		return b.String() + ">"
	}
	sp := strings.Repeat(" ", 20)
	content := "BT /F1 12 Tf 12 TL 90 700 Td\n" +
		hex("INT. HALL - DAY") + "Tj T* T*\n" +
		hex("Ada waits by the door.") + "Tj T* T*\n" +
		hex(sp+"ADA") + "Tj 0 0 Td " + hex(sp+"ADA") + "Tj T*\n" +
		hex(sp[:10]+"Is anyone there?") + "Tj\nET"
	cmap := "/CIDInit /ProcSet findresource begin 12 dict begin begincmap\n" +
		"1 begincodespacerange <0000> <FFFF> endcodespacerange\n" +
		"1 beginbfrange <0000> <00FF> <0000> endbfrange\nendcmap end end"
	data := objectsPDF(content,
		"<< /Type /Font /Subtype /Type0 /BaseFont /Mono /Encoding /Identity-H /DescendantFonts [6 0 R] /ToUnicode 7 0 R >>",
		[]string{
			"<< /Type /Font /Subtype /CIDFontType2 /BaseFont /Mono /DW 1000 /W [0 255 600] >>",
			fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(cmap), cmap),
		})
	s, err := Read(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	want := `scene: INT. HALL - DAY
action: Ada waits by the door.
speaker: ADA
dialog: Is anyone there?`
	if got := kinds(s); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

// A typescript's scene numbers before its headings stand left of the
// action: the headings do not move the margin there.
func TestNumberedHeadingsKeepMargin(t *testing.T) {
	const step = 1.0 / 6
	var page []line
	y := 0.5
	add := func(x float64, text string, gap float64) {
		y += gap * step
		page = append(page, ln(1, y, at(x, text)))
	}
	for i := 0; i < 6; i++ {
		add(0.9, fmt.Sprintf("%d INT. HALL - DAY", i+1), 2)
		add(1.7, "Ada waits by the door, then opens it.", 2)
		add(3.7, "ADA", 2)
		add(2.4, "Is anyone there?", 1)
	}
	got := kinds(classified([][]line{page}, 8.5, scenePrefix, nil))
	if strings.Count(got, "speaker: ADA") != 6 || strings.Count(got, "dialog: Is anyone there?") != 6 {
		t.Errorf("got:\n%s", got)
	}
}

// A character whose name is a number ("22"), over a speech.
func TestNumberCue(t *testing.T) {
	const step = 1.0 / 6
	page := []line{
		ln(1, 1.0, at(1.5, "INT. HALL - DAY")),
		ln(1, 1.0+2*step, at(1.5, "Ada waits by the door.")),
		ln(1, 1.0+4*step, at(3.7, "22")),
		ln(1, 1.0+5*step, at(2.5, "Is anyone there?")),
		ln(1, 1.0+7*step, at(3.7, "22 (O.S.)")),
		ln(1, 1.0+8*step, at(2.5, "HELLO?")),
	}
	want := `scene: INT. HALL - DAY
action: Ada waits by the door.
speaker: 22
dialog: Is anyone there?
speaker: 22 (O.S.)
dialog: HELLO?`
	if got := kinds(classified([][]line{page}, 8.5, scenePrefix, nil)); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

// An animated show's element numbers in the right margin ("RICK   3A")
// are not a second name beside the first, nor text; an OCR layer's
// scene numbers set a little above or below their heading are its
// numbers.
func TestMarginNumbers(t *testing.T) {
	const step = 1.0 / 6
	page := []line{
		ln(1, 1.0, at(1.5, "INT. HALL - DAY")),
		ln(1, 1.0+2*step, at(1.5, "Ada waits by the door."), at(7.0, "3")),
		ln(1, 1.0+4*step, at(3.5, "ADA"), at(7.0, "3A")),
		ln(1, 1.0+5*step, at(2.5, "Is anyone there?")),
		ln(1, 1.0+7*step-0.05, at(0.8, "4")),
		ln(1, 1.0+7*step, at(1.5, "THE YARD")),
		ln(1, 1.0+7*step+0.06, at(7.2, "4")),
		ln(1, 1.0+9*step, at(1.5, "Rain falls.")),
	}
	want := `scene: INT. HALL - DAY
action: Ada waits by the door.
speaker: ADA
dialog: Is anyone there?
scene: THE YARD #4#
action: Rain falls.`
	if got := kinds(classified([][]line{page}, 8.5, scenePrefix, nil)); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

// A revision's star placed among the words, short of the margin, is a
// mark; stars around words ("** INTERCUT **") stay.
func TestStarsAmongWords(t *testing.T) {
	const step = 1.0 / 6
	page := []line{
		ln(1, 1.0, at(1.5, "INT. HALL - DAY")),
		ln(1, 1.0+2*step, at(1.5, "Ada climbs to the second"), at(4.0, "*")),
		ln(1, 1.0+3*step, at(1.5, "floor. * She opens the door")),
		ln(1, 1.0+4*step, at(1.5, "and looks out at the yard,")),
		ln(1, 1.0+5*step, at(1.5, "where the rain falls.")),
		ln(1, 1.0+7*step, at(1.5, "** INTERCUT **")),
	}
	want := `scene: INT. HALL - DAY
action: Ada climbs to the second floor. She opens the door and looks out at the yard, where the rain falls.
action: ** INTERCUT **`
	if got := kinds(classified([][]line{page}, 8.5, scenePrefix, nil)); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

// A page's number drawn twice on its line ("3. 3.") is a page number.
func TestDoubledPageNumber(t *testing.T) {
	const step = 1.0 / 6
	page := []line{
		ln(1, 0.4, at(6.5, "3. 3.")),
		ln(1, 1.0, at(1.5, "INT. HALL - DAY")),
		ln(1, 1.0+2*step, at(1.5, "Ada waits by the door.")),
	}
	want := "scene: INT. HALL - DAY\naction: Ada waits by the door."
	if got := kinds(classified([][]line{page}, 8.5, scenePrefix, nil)); got != want {
		t.Errorf("got:\n%s", got)
	}
}

// Two stars around words in a speech ("* sigh *") are the writer's, and
// a numbered shot's number on the right, the same as on the left, is not
// an element number.
func TestPairedStarsAndNumbers(t *testing.T) {
	const step = 1.0 / 6
	page := []line{
		ln(1, 1.0, at(1.5, "INT. HALL - DAY")),
		ln(1, 1.0+2*step, at(0.9, "20"), at(1.5, "ADA SITS DOWN."), at(7.1, "20")),
		ln(1, 1.0+4*step, at(3.5, "ADA")),
		ln(1, 1.0+5*step, at(2.5, "Well. * sigh * Here we are.")),
		ln(1, 1.0+7*step, at(1.5, "* They sit down, a bullet of a list.")),
	}
	got := kinds(classified([][]line{page}, 8.5, scenePrefix, nil))
	if !strings.Contains(got, "#20#") || !strings.Contains(got, "dialog: Well. * sigh * Here we are.") ||
		!strings.Contains(got, "action: * They sit down") {
		t.Errorf("got:\n%s", got)
	}
}

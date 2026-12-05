package pdfin

import (
	"bytes"
	"fmt"
	"strings"
	"testing"

	"github.com/LaPingvino/lexington/lex"
)

// colouredLine is a line of a content stream at x, y (points) in a fill
// colour ("" black).
func colouredLine(x, y float64, rgb, text string) string {
	if rgb == "" {
		rgb = "0 0 0"
	}
	return fmt.Sprintf("BT /F1 12 Tf %s rg %g %g Td (%s)Tj ET\n", rgb, x, y, text)
}

// A scene in one colour gets it, with its name as a tag; words in
// another colour (set with rg, or cs and sc as Quartz does) tag their
// element; black gives nothing; a coloured line with a revision's mark
// is a revision of the set its colour names, not a colour.
func TestColouredScenes(t *testing.T) {
	const blue, pink = "0 0 1", "1 0.63 0.78"
	content := colouredLine(90, 700, "", "INT. HALL - DAY") +
		colouredLine(90, 676, blue, "Ada waits by the door, looking out") +
		colouredLine(90, 664, blue, "at the rain, which goes on and on.") +
		colouredLine(90, 640, blue, "Nothing moves in the garden. Nothing.") +
		"BT /F1 12 Tf 0 0 1 rg 90 628 Td (A bird sings) Tj 0 0.5 0 rg /DeviceRGB cs 0 0.5 0 sc ( in the garden.)Tj ET\n" +
		colouredLine(90, 604, "", "EXT. GARDEN - DAY") +
		colouredLine(90, 580, "", "The garden is quiet, the bird") +
		colouredLine(90, 568, "", "has flown.") +
		colouredLine(90, 544, pink, "A new line, in the pink pages.") + colouredLine(560, 544, pink, "*") +
		colouredLine(90, 532, pink, "Pink too.") + colouredLine(560, 532, pink, "*")
	data := streamPDF(content, courierWidths)
	s, sets, err := ReadRevisions(bytes.NewReader(data), int64(len(data)), Options{})
	if err != nil {
		t.Fatal(err)
	}
	got := kinds(s)
	for _, w := range []string{
		"scene: INT. HALL - DAY [[Blue]]",
		"in the garden. [[Green]]",
		"scene: EXT. GARDEN - DAY\n",
		"action: A new line, in the pink pages. Pink too.",
	} {
		if !strings.Contains(got+"\n", w) {
			t.Errorf("no %q in:\n%s", w, got)
		}
	}
	if strings.Contains(got, "[[Pink]]") || strings.Count(got, "[[Blue]]") != 1 || strings.Contains(got, "[[#0000ff]]") {
		t.Errorf("tags where there should be none:\n%s", got)
	}
	revised := ""
	for _, l := range s {
		if strings.HasPrefix(l.Contents, "A new line") {
			revised = l.Revision
		}
	}
	if revised != "Pink" || len(sets) != 1 || sets[0].Name != "Pink" {
		t.Errorf("the marked line's set %q, sets %v; want Pink", revised, sets)
	}
}

// A script all in one colour has it as its default, as black is; the
// many shades of an OCR layer's text, and grays, are no colours.
func TestDefaultAndNoiseInks(t *testing.T) {
	blueOnly := colouredLine(90, 700, "0 0 1", "INT. HALL - DAY") +
		colouredLine(90, 676, "0 0 1", "Ada waits by the door, looking out") +
		colouredLine(90, 664, "0 0 1", "at the rain, which goes on and on.")
	gray := colouredLine(90, 700, "", "INT. HALL - DAY") +
		colouredLine(90, 676, "0.4 0.4 0.4", "Ada waits by the door, looking out") +
		colouredLine(90, 664, "0.4 0.4 0.4", "at the rain, which goes on and on.")
	shades := colouredLine(90, 700, "", "INT. HALL - DAY")
	for k := 0; k < 14; k++ {
		shades += colouredLine(90, 676-12*float64(k), fmt.Sprintf("0.%d 0.25 0.1", 30+3*k), "Ada waits by the door, looking out")
	}
	for name, content := range map[string]string{"one colour": blueOnly, "gray": gray, "shades": shades} {
		if got := readStream(t, content, courierWidths); strings.Contains(got, "[[") {
			t.Errorf("%s: colour notes in:\n%s", name, got)
		}
	}
}

// TestOneNotePerColour: a colour gives one note, both its colour and its
// tag: the plain name when a colour note knows it, else the colour itself
// (Joop: a name and a code was one too many).
func TestOneNotePerColour(t *testing.T) {
	for ink, want := range map[string]string{
		"#0000ff": "Blue",    // a name colour notes know
		"#943634": "#943634", // "Dark Red": no colour note knows it
	} {
		if got := tagOf(ink); got != want {
			t.Errorf("tagOf(%s) = %q, want %q", ink, got, want)
		}
		if _, ok := lex.ColorRGB(tagOf(ink)); !ok {
			t.Errorf("tagOf(%s) = %q is no colour", ink, tagOf(ink))
		}
	}
}

package pdfin

import (
	"context"
	"image"
	"os"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/pdfread"
)

// A page of the tester's script as both OCRs read it, told its
// resolution (150 dpi): the scene numbers in the left margin (which
// Tesseract puts in one line, a page apart) go with their headings; the
// cue's misread extension, (V.0.) or (V.0O.), is put right and stays
// the cue's; the list and the speech's two lines keep their breaks.
func TestOCRPageOfTheTester(t *testing.T) {
	want := `scene: INT. HARBOUR OFFICE - DAWN #1#
action: Mara sits by the radio, a mug of cold tea in her hand.
speaker: MARA
paren: (quietly)
dialog: Come on, Jonas. Answer.
speaker: JONAS (V.O.)
dialog: Mara, it's Jonas. The tide was against me. ` + "%s" + ` grabs the radio.
speaker: MARA
dialog: Where are you?
speaker: JONAS (V.O.)
dialog: Past the breakwater.
dialog: Engine's gone quiet.
dualspeaker_open: 
speaker: MARA
dialog: Stay on this channel.
dualspeaker_next: 
speaker: JONAS
dialog: I'm not going anywhere.
dualspeaker_close: 
trans: CUT TO:
scene: EXT. BREAKWATER - CONTINUOUS #2#
action: - Mara pulls on her coat.
action: - The radio crackles, unanswered.
action: - The lighthouse beam sweeps the water.
center: THE END`
	for _, c := range []struct{ file, she string }{
		{"testdata/av-page2-tesseract.hocr", "she"}, // (Tesseract's own misreading)
		{"testdata/av-page2-ocrwasm.hocr", "She"},
	} {
		h, err := os.ReadFile(c.file)
		if err != nil {
			t.Fatal(err)
		}
		ls := fromRead(pdfread.HOCRLines(2, string(h), 150))
		// FADE IN: aside, which a page of its own reads as a heading's
		got := kinds(classified([][]line{ls[1:]}, 8.5, scenePrefix, nil))
		if w := strings.Replace(want, "%s", c.she, 1); got != w {
			t.Errorf("%s:\n%s\nwant:\n%s", c.file, got, w)
		}
	}
}

// A misread extension is put right, to one of the script's language or
// English's: its digits read as the letters they look like, a letter read
// twice as one; text with a text layer is not guessed at.
func TestSnapExtension(t *testing.T) {
	for _, c := range []struct {
		text string
		exts []string
		ocr  bool
		want string
	}{
		{"V.O.", nil, false, "V.O."},
		{"v.o", nil, false, "V.O."},
		{"V.0O.", nil, true, "V.O."},
		{"V.0.", nil, true, "V.O."},
		{"0.S.", nil, true, "O.S."},
		{"V.0O.", nil, false, ""}, // printed so: as it is
		{"O.O.", nil, true, ""},   // O.S.? O.C.? neither
		{"MOS", nil, true, ""},    // without sound, not O.S.
		{"quietly", nil, true, ""},
		{"H.V,", []string{"H.V."}, true, "H.V."},
		{"OFF", []string{"OFF"}, false, "OFF"},
	} {
		if got := snapExtension(c.text, c.exts, c.ocr); got != c.want {
			t.Errorf("snapExtension(%q, %v, %v) = %q, want %q", c.text, c.exts, c.ocr, got, c.want)
		}
	}
}

// A parenthetical on a cue's line at the names' indent is its extension,
// whatever it says, in capitals or not, as printed; on a line of its own,
// a parenthetical.
func TestCueLineParenthetical(t *testing.T) {
	const step = 1.0 / 6
	page := []line{
		ln(1, 1.0, at(1.5, "INT. HALL - DAY")),
		ln(1, 1.0+2*step, at(1.5, "The phone rings.")),
		ln(1, 1.0+4*step, at(3.7, "MIRA (ON PHONE)")),
		ln(1, 1.0+5*step, at(2.5, "Hello?")),
		ln(1, 1.0+7*step, at(3.7, "TOMAS")),
		ln(1, 1.0+8*step, at(3.1, "(on phone)")),
		ln(1, 1.0+9*step, at(2.5, "Here.")),
		ln(1, 1.0+11*step, at(3.7, "MIRA (on phone)")),
		ln(1, 1.0+12*step, at(2.5, "Good. Stay there.")),
		ln(1, 1.0+14*step, at(3.7, "TOMAS (VO)")),
		ln(1, 1.0+15*step, at(2.5, "I will.")),
	}
	want := `scene: INT. HALL - DAY
action: The phone rings.
speaker: MIRA (ON PHONE)
dialog: Hello?
speaker: TOMAS
paren: (on phone)
dialog: Here.
speaker: MIRA (on phone)
dialog: Good. Stay there.
speaker: TOMAS (VO)
dialog: I will.`
	if got := kinds(classified([][]line{page}, 8.5, scenePrefix, nil)); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

// Lines broken on purpose keep their breaks: a list's items, a speech's
// line that ends well before where its wrapped lines end, where the next
// one's first word would have fitted; wrapped lines are joined, a number
// at a wrapped line's start too.
func TestKeptBreaks(t *testing.T) {
	const step = 1.0 / 6
	page := []line{
		ln(1, 1.0, at(1.5, "INT. HALL - DAY")),
		ln(1, 1.0+2*step, at(1.5, "- Coats.")),
		ln(1, 1.0+3*step, at(1.5, "- Hats.")),
		ln(1, 1.0+5*step, at(1.5, "The war that had started for the town in the spring was over in")),
		ln(1, 1.0+6*step, at(1.5, "1945. Nobody came back.")),
		ln(1, 1.0+8*step, at(3.7, "MIRA")),
		ln(1, 1.0+9*step, at(2.5, "Nothing on the radio for an hour, and the")),
		ln(1, 1.0+10*step, at(2.5, "tide turns soon. We wait here, by the")),
		ln(1, 1.0+11*step, at(2.5, "boats.")),
		ln(1, 1.0+12*step, at(2.5, "Past the breakwater.")),
		ln(1, 1.0+13*step, at(2.5, "Engine's gone quiet.")),
	}
	want := `scene: INT. HALL - DAY
action: - Coats.
action: - Hats.
action: The war that had started for the town in the spring was over in 1945. Nobody came back.
speaker: MIRA
dialog: Nothing on the radio for an hour, and the tide turns soon. We wait here, by the boats.
dialog: Past the breakwater.
dialog: Engine's gone quiet.`
	if got := kinds(classified([][]line{page}, 8.5, scenePrefix, nil)); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

// dpiOCR records the resolution it is told.
type dpiOCR struct{ dpi float64 }

func (o *dpiOCR) HOCR(context.Context, image.Image) (string, error) { return "", nil }
func (o *dpiOCR) HOCRAt(_ context.Context, _ image.Image, dpi float64) (string, error) {
	o.dpi = dpi
	return "", nil
}

// An OCR that can be told a scan's resolution is told it.
func TestOCRToldResolution(t *testing.T) {
	o := &dpiOCR{}
	ReadFileWith("testdata/scanned-av-test.pdf", Options{OCR: o, MaxPages: 1})
	if o.dpi < 149 || o.dpi > 151 {
		t.Errorf("told %v dpi, want 150", o.dpi)
	}
}

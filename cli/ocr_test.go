//go:build !(js && wasm)

package cli

import (
	"bytes"
	"context"
	"log"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A PDF without a text layer is read with OCR by itself, the built-in one
// where no tesseract is installed, and says so; -ocr=off leaves it
// unread, an error as before.
func TestScannedPDFReadWithOCR(t *testing.T) {
	if testing.Short() {
		t.Skip("the built-in OCR takes seconds")
	}
	t.Setenv("PATH", "") // no tesseract: the built-in OCR
	var logs bytes.Buffer
	log.SetOutput(&logs)
	defer log.SetOutput(os.Stderr)
	src := filepath.Join("..", "pdfin", "testdata", "scanned-av-test.pdf")
	out := filepath.Join(t.TempDir(), "out.lex")
	if code := Main(context.Background(), []string{"-i", src, "-to", "lex", "-o", out}); code != 0 {
		t.Fatalf("exit %d: %s", code, logs.String())
	}
	if !strings.Contains(logs.String(), "no text layer: reading with OCR…") {
		t.Errorf("not said: %s", logs.String())
	}
	got, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"scene: INT. HARBOUR OFFICE - DAWN #1#\n",
		"speaker: JONAS (V.O.)\ndialog: Mara, it's Jonas.",
		"dialog: Past the breakwater.\ndialog: Engine's gone quiet.\n",
		"action: - Mara pulls on her coat.\naction: - The radio crackles, unanswered.\n",
	} {
		if !bytes.Contains(got, []byte(want)) {
			t.Errorf("no %q in:\n%s", want, got)
		}
	}
	if bytes.Contains(got, []byte("paren: (V.")) {
		t.Errorf("the extension a parenthetical:\n%s", got)
	}

	// -ocr redo reads such a page the same (and a scan's own text layer
	// again, which this one has none of)
	logs.Reset()
	if code := Main(context.Background(), []string{"-ocr=redo", "-i", src, "-to", "lex", "-o", out, "-f"}); code != 0 ||
		!strings.Contains(logs.String(), "reading the scanned pages with OCR…") {
		t.Errorf("-ocr=redo: exit %d: %s", code, logs.String())
	} else if again, _ := os.ReadFile(out); !bytes.Equal(again, got) {
		t.Errorf("-ocr=redo read otherwise:\n%s", again)
	}
	if code := Main(context.Background(), []string{"-ocr=again", "-i", src, "-to", "lex", "-o", out, "-f"}); code == 0 ||
		!strings.Contains(logs.String(), "auto, redo or off") {
		t.Errorf("-ocr=again: exit %d: %s", code, logs.String())
	}

	logs.Reset()
	if code := Main(context.Background(), []string{"-ocr=off", "-i", src, "-to", "lex", "-o", out}); code == 0 ||
		!strings.Contains(logs.String(), "a scanned document needs OCR") || strings.Contains(logs.String(), "reading with OCR") {
		t.Errorf("-ocr=off: exit %d: %s", code, logs.String())
	}
}

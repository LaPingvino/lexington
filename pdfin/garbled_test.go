package pdfin

import (
	"bytes"
	"compress/zlib"
	"context"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/pdfread"

	"github.com/LaPingvino/lexington/fountain"
	"github.com/LaPingvino/lexington/pdf"
	"github.com/LaPingvino/lexington/rules"
)

// Every page Lexington prints scores 1, in every script it prints, and
// none counts as garbled.
func TestCleanLayersScoreOne(t *testing.T) {
	files, _ := filepath.Glob("../examples/*.fountain")
	scripts := map[string]string{}
	for _, f := range files {
		src, _ := os.ReadFile(f)
		scripts[filepath.Base(f)] = string(src)
	}
	scripts["languages"] = `INT. КУХНЯ - ДЕНЬ

Анна ставит чайник. "Hello," she says — to nobody.

ANNA
Доброе утро! Сколько стоит 1,50 €?

EXT. ΑΓΟΡΑ - NIGHT

Ἐν ἀρχῇ ἦν ὁ λόγος. Rue de l'Église, n° 12 : « Tiens ! »

ДАВИД
בראשית ברא אלהים את השמים ואת הארץ.

Über Straßen, señor, ¿qué? Ĉu vi ŝatas ĝin?
`
	for name, src := range scripts {
		file := filepath.Join(t.TempDir(), "x.pdf")
		if err := (&pdf.PDFWriter{OutputFile: file, Elements: rules.Default}).Write(nil, fountain.Parse(scenes, strings.NewReader(src))); err != nil {
			t.Fatal(err)
		}
		layers, err := pdfread.TextLayers(file)
		if err != nil {
			t.Fatal(err)
		}
		for _, pt := range layers {
			if pt.Quality.Score() != 1 || pt.Scan {
				t.Errorf("%s page %d: %+v scores %.3f", name, pt.Page, pt, pt.Quality.Score())
			}
		}
		if g, _, err := pdfread.GarbledPages(file); g != 0 || err != nil {
			t.Errorf("%s: %d garbled (%v)", name, g, err)
		}
	}
}

// garbledLines are a scan's text layer as a poor OCR made it: stray
// marks of the scan at the lines' ends, a word broken, glued punctuation.
var garbledLines = []string{
	"_ MARTA (softly) ol ruen",
	"The boat is late again. We wait by the pier. |",
	"(she folds the map ond puts it away) }",
	"CUT TO: -",
	"a THE OLD“MILL” AT DUSK :",
	"Rain on the roof. Ivo and the dog come ~",
	"in from the yard, shaking off the water, |",
	"and sit down by the stove. _",
	"Ivo_(pointing at the clock on the wall)",
	"Half past six and still no word from her —",
	"Maybe the road is closed, maybe she is |",
	"still at the mar- | ket in the town.",
}

// scanPDF is a one-page PDF as a scanner makes it: a page-sized image
// (blank, 100 dots an inch) with lines over it as its text layer, drawn
// invisible (an OCR's).
func scanPDF(lines ...string) []byte {
	const w, h = 850, 1100
	var pix bytes.Buffer
	z := zlib.NewWriter(&pix)
	z.Write(bytes.Repeat([]byte{0xff}, w*h))
	z.Close()
	var content strings.Builder
	content.WriteString("q 612 0 0 792 0 0 cm /Im0 Do Q\nBT 3 Tr /F1 12 Tf 14 TL 72 700 Td\n")
	for _, l := range lines {
		l = strings.NewReplacer(`\`, `\\`, "(", `\(`, ")", `\)`).Replace(l)
		fmt.Fprintf(&content, "(%s) Tj T*\n", l)
	}
	content.WriteString("ET")
	objs := []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Resources << /Font << /F1 5 0 R >> /XObject << /Im0 6 0 R >> >> /Contents 4 0 R >>",
		fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", content.Len(), content.String()),
		"<< /Type /Font /Subtype /Type1 /BaseFont /Courier /FirstChar 32 /LastChar 126 /Widths [" +
			strings.Repeat("600 ", 95) + "] >>",
		fmt.Sprintf("<< /Type /XObject /Subtype /Image /Width %d /Height %d /ColorSpace /DeviceGray /BitsPerComponent 8 /Filter /FlateDecode /Length %d >>\nstream\n%s\nendstream",
			w, h, pix.Len(), pix.String()),
	}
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

// wordsOCR reads every scan as one line of words.
type wordsOCR string

func (o wordsOCR) HOCR(context.Context, image.Image) (string, error) {
	return `<div class='ocr_page'><span class='ocr_line' title="bbox 100 100 600 112"><span class='ocrx_word' title='bbox 100 100 600 112'>` +
		string(o) + `</span></span></div>`, nil
}

// A scan whose text layer is garbled is read by OCR in place of the
// layer with OCRText, and its layer without (pdfread counts the garbled
// pages).
func TestGarbledScan(t *testing.T) {
	dir := t.TempDir()
	garbled := filepath.Join(dir, "garbled.pdf")
	os.WriteFile(garbled, scanPDF(garbledLines...), 0o600)
	read := func(opts Options) string {
		got, err := ReadFileWith(garbled, opts)
		if err != nil {
			t.Fatal(err)
		}
		return kinds(got)
	}
	if got := read(Options{OCR: wordsOCR("READ BY OCR"), OCRText: true}); !strings.Contains(got, "READ BY OCR") || strings.Contains(got, "MARTA") {
		t.Errorf("OCRText read:\n%s", got)
	}
	if got := read(Options{OCR: wordsOCR("READ BY OCR")}); strings.Contains(got, "READ BY OCR") || !strings.Contains(got, "MARTA") {
		t.Errorf("without OCRText read:\n%s", got)
	}
}

// The pieces of a line a scan's layer prints at two heights are one line
// again; the next line, and a word under another, are not joined.
func TestJoinSplitLines(t *testing.T) {
	ls := []line{
		ln(1, 1.00, at(1.0, "the kettle sings on")),
		ln(1, 1.04, at(2.95, "the stove.")), // a little lower, beside it
		ln(1, 1.17, at(1.0, "Nobody comes")),
		ln(1, 1.34, at(1.0, "to the door,")),
		ln(1, 1.36, at(1.2, "x")),   // under the line's words: not a piece
		ln(1, 1.37, at(0.2, "C ,")), // a speck far left of it: not either
		ln(1, 1.51, at(1.0, "and the")),
		ln(1, 1.49, at(1.75, "lamp goes out.")), // a little higher
		ln(1, 1.68, at(1.0, "Morning.")),
	}
	for i := range ls {
		ls[i].scanned = true
	}
	var got []string
	for _, l := range joinSplitLines(ls) {
		got = append(got, l.text())
	}
	want := []string{"the kettle sings on the stove.", "Nobody comes", "to the door,", "x", "C ,", "and the lamp goes out.", "Morning."}
	if !slices.Equal(got, want) {
		t.Errorf("got %q", got)
	}
}

// A heading's pieces joined keep its scene number at the end, the number
// printed again at the other piece's end going.
func TestJoinPiecesNumber(t *testing.T) {
	a := []run{at(1.5, "INT. HARBOUR"), {X: 2.7, End: 2.7, Text: "#30#"}}
	b := []run{at(2.75, "OFFICE - NIGHT 30")}
	if got := pdfread.JoinRuns(joinPieces(a, b)); got != "INT. HARBOUR OFFICE - NIGHT #30#" {
		t.Errorf("got %q", got)
	}
}

//go:build !(js && wasm)

package cli

import (
	"context"
	"fmt"
	"io"
	"log"

	"github.com/LaPingvino/inquire/pdfread"

	"github.com/LaPingvino/lexington/ocrwasm"
)

// pdfOCR reads scanned pages in lang (Lexington's code, "" English):
// tesseract if it is installed (with lang's data if it has it), else the
// built-in one (slower, English only); done frees it.
func pdfOCR(lang string) (ocr pdfread.OCR, done func()) {
	if t, ok := pdfread.InstalledTesseract(); ok {
		if lang != "" && lang != "en" && !t.UseLanguage(lang) {
			log.Printf("Tesseract has no %s: scanned pages are read as English (install its traineddata)", lang)
		}
		return t, func() {}
	}
	o := ocrwasm.New()
	return o, func() { o.Close(context.Background()) }
}

// listOCRLanguages lists the languages OCR reads scans in, for
// -ocrlanguages: tesseract's installed ones, else the built-in English.
func listOCRLanguages(w io.Writer) {
	t, ok := pdfread.InstalledTesseract()
	if !ok {
		fmt.Fprintln(w, "en  (tesseract is not installed: the built-in OCR reads English only)")
		return
	}
	for _, l := range t.Languages() {
		fmt.Fprintln(w, l)
	}
}

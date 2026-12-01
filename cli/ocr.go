//go:build !(js && wasm)

package cli

import (
	"context"
	"log"

	"github.com/LaPingvino/lexington/ocrwasm"
	"github.com/LaPingvino/lexington/pdfin"
)

// pdfOCR reads scanned pages in lang (Lexington's code, "" English):
// tesseract if it is installed (with lang's data if it has it), else the
// built-in one (slower, English only); done frees it.
func pdfOCR(lang string) (ocr pdfin.OCR, done func()) {
	if t, ok := pdfin.InstalledTesseract(); ok {
		if lang != "" && lang != "en" && !t.UseLanguage(lang) {
			log.Printf("Tesseract has no %s: scanned pages are read as English (install its traineddata)", lang)
		}
		return t, func() {}
	}
	o := ocrwasm.New()
	return o, func() { o.Close(context.Background()) }
}

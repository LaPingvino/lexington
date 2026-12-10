//go:build js && wasm

package cli

import (
	"fmt"
	"io"

	"github.com/LaPingvino/inquire/pdfread"
)

// pdfOCR: none in the browser (the built-in OCR is a WebAssembly program
// itself, several megabytes).
func pdfOCR(string) (pdfread.OCR, func()) { return nil, nil }

// listOCRLanguages: none in the browser.
func listOCRLanguages(w io.Writer) { fmt.Fprintln(w, "(no OCR in the browser)") }

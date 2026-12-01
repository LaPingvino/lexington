//go:build js && wasm

package cli

import "github.com/LaPingvino/lexington/pdfin"

// pdfOCR: none in the browser (the built-in OCR is a WebAssembly program
// itself, several megabytes).
func pdfOCR(string) (pdfin.OCR, func()) { return nil, nil }

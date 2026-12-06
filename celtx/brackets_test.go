package celtx

import (
	"bytes"
	"testing"

	"github.com/LaPingvino/lexington/internal/formattest"
)

// TestPrintedBrackets: Celtx has no Fountain notes (its notes are an
// element of their own): double brackets in its text are printed,
// written as they print and read back escaped; a note stays a note.
func TestPrintedBrackets(t *testing.T) {
	orig := formattest.Read(formattest.Brackets)
	for _, w := range []*CeltxWriter{{}, {Kind: KindTheatre}} {
		back, err := Parse(bytes.NewReader(write(t, w, orig)))
		if err != nil {
			t.Fatal(err)
		}
		formattest.PrintedBrackets(t, scriptHTML(w, orig), back, true)
	}
}

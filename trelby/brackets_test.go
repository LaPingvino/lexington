package trelby

import (
	"testing"

	"github.com/LaPingvino/lexington/internal/formattest"
)

// TestPrintedBrackets: Trelby has no Fountain notes (a note is an element
// of its own): double brackets in its text are printed, written as they
// print and read back escaped; a note stays a note.
func TestPrintedBrackets(t *testing.T) {
	data := write(t, formattest.Read(formattest.Brackets))
	formattest.PrintedBrackets(t, []byte(data), parse(t, data), true)
}

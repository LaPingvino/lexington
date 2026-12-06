package kitsp

import (
	"testing"

	"github.com/LaPingvino/lexington/internal/formattest"
)

// TestPrintedBrackets: KIT Scenarist has no Fountain notes (its comments
// are its notes): double brackets in its text are printed, written as
// they print and read back escaped; a note stays a note.
func TestPrintedBrackets(t *testing.T) {
	data := write(t, formattest.Read(formattest.Brackets))
	formattest.PrintedBrackets(t, data, parse(t, data), true)
}

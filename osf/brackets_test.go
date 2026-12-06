package osf

import (
	"testing"

	"github.com/LaPingvino/lexington/internal/formattest"
)

// TestPrintedBrackets: OSF (and Fade In) has no Fountain notes: double
// brackets in its text are printed, written as they print and read back
// escaped, in every version; a paragraph's note stays a note.
func TestPrintedBrackets(t *testing.T) {
	orig := formattest.Read(formattest.Brackets)
	for _, v := range []string{"1.2", "2.0", "4.0"} {
		t.Run(v, func(t *testing.T) {
			data := (&OSFWriter{Version: v}).Document(orig)
			formattest.PrintedBrackets(t, data, parse(t, string(data)), true)
		})
	}
}

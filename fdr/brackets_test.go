package fdr

import (
	"bytes"
	"testing"

	"github.com/LaPingvino/lexington/internal/formattest"
)

// TestPrintedBrackets: Final Draft 5–7 has no Fountain notes: double
// brackets in its text are printed, read back escaped; its script notes
// stay notes.
func TestPrintedBrackets(t *testing.T) {
	var b bytes.Buffer
	if err := (&FDRWriter{}).Write(&b, formattest.Read(formattest.Brackets)); err != nil {
		t.Fatal(err)
	}
	formattest.PrintedBrackets(t, b.Bytes(), parse(t, b.Bytes()), true)
}

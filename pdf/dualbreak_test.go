package pdf_test

import (
	"testing"

	"github.com/LaPingvino/lexington/lex"
	"github.com/LaPingvino/lexington/pdf"
	"github.com/LaPingvino/lexington/rules"
)

// A page break within dual dialogue prints the columns so far and goes
// on after it with the rest, each row once.
func TestDualDialogueOverAPageBreak(t *testing.T) {
	s := lex.Screenplay{
		{Type: lex.TypeScene, Contents: "INT. ROOM - DAY"}, {Type: lex.TypeEmpty},
		{Type: lex.TypeDualOpen}, {Type: lex.TypeSpeaker, Contents: nameAnna}, {Type: lex.TypeDialog, Contents: "First."},
		{Type: lex.TypeNewPage}, {Type: lex.TypeDialog, Contents: "Second."},
		{Type: lex.TypeDualNext}, {Type: lex.TypeSpeaker, Contents: nameBob}, {Type: lex.TypeDialog, Contents: "Third."},
		{Type: lex.TypeDualClose},
	}
	seen := map[string]int{}
	for _, l := range (&pdf.PDFWriter{Elements: rules.Default}).Lines(s) {
		seen[l.Text()]++
	}
	for _, w := range []string{"First.", "Second.", "Third."} {
		if seen[w] != 1 {
			t.Errorf("%q printed %d times", w, seen[w])
		}
	}
}

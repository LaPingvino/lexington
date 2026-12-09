package pdf_test

import (
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/canvas"
	"github.com/LaPingvino/lexington/lex"
	"github.com/LaPingvino/lexington/pdf"
	"github.com/LaPingvino/lexington/rules"
)

// drawn is the texts a writer draws of a script, page by page.
func drawn(t *testing.T, w pdf.PDFWriter, s lex.Screenplay) [][]canvas.Text {
	t.Helper()
	var d canvas.Drawing
	w.Elements, w.Record = rules.Default, &d
	if _, err := w.Render(s); err != nil {
		t.Fatal(err)
	}
	var out [][]canvas.Text
	for _, p := range d.Pages {
		var page []canvas.Text
		for _, m := range p.Marks {
			if tx, ok := m.(canvas.Text); ok {
				page = append(page, tx)
			}
		}
		out = append(out, page)
	}
	return out
}

const noNumbers = "none"

// A scene's number prints in the margins SceneNumbers names: both, the
// left one, the right one, or neither.
func TestSceneNumberSides(t *testing.T) {
	s := lex.Screenplay{{Type: lex.TypeScene, Contents: "INT. HOUSE - DAY #7#"}, {Type: lex.TypeEmpty},
		{Type: lex.TypeAction, Contents: "Rain."}}
	for _, c := range []struct {
		sides       string
		left, right bool
	}{{"", true, true}, {"both", true, true}, {"left", true, false}, {"right", false, true}, {noNumbers, false, false}} {
		var left, right bool
		for _, tx := range drawn(t, pdf.PDFWriter{SceneNumbers: c.sides}, s)[0] {
			if strings.TrimSpace(tx.Text) == "7" {
				left, right = left || tx.X < 100, right || tx.X > 6*72
			}
		}
		if left != c.left || right != c.right {
			t.Errorf("%q: the number left %v, right %v; want %v, %v", c.sides, left, right, c.left, c.right)
		}
	}
}

// A speech broken over a page gets the More and Contd texts given.
func TestMoreContdTexts(t *testing.T) {
	const speaker = "ANNA"
	long := strings.Repeat("We had plans, you know. Big ones. ", 12)
	all := func(w pdf.PDFWriter, s lex.Screenplay) string {
		var b strings.Builder
		for _, p := range drawn(t, w, s) {
			for _, tx := range p {
				b.WriteString(tx.Text + "\n")
			}
		}
		return b.String()
	}
	for pad := 30; pad <= 50; pad++ {
		s := lex.Screenplay{{Type: lex.TypeScene, Contents: "INT. LEAD - DAY"}, {Type: lex.TypeEmpty}}
		for k := 0; k < pad; k++ {
			s = append(s, lex.Line{Type: lex.TypeAction, Contents: "Pad."})
		}
		s = append(s, lex.Line{Type: lex.TypeEmpty}, lex.Line{Type: lex.TypeSpeaker, Contents: speaker},
			lex.Line{Type: lex.TypeDialog, Contents: long})
		if std := all(pdf.PDFWriter{}, s); !strings.Contains(std, "(MORE)") || !strings.Contains(std, speaker+" (CONT'D)") {
			continue
		}
		got := all(pdf.PDFWriter{More: "(MEER)", Contd: "(VERVOLG)"}, s)
		if !strings.Contains(got, "(MEER)") || !strings.Contains(got, speaker+" (VERVOLG)") ||
			strings.Contains(got, "(MORE)") {
			t.Errorf("%d lines before: the texts given are not printed:\n%s", pad, got)
		}
		return
	}
	t.Fatal("the speech was never broken with (MORE) and CONT'D")
}

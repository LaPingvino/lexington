package pdf

import (
	"math"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/canvas"
	"github.com/LaPingvino/inquire/font"
	"github.com/LaPingvino/lexington/lex"
	"github.com/LaPingvino/lexington/rules"
)

// A row with others on its line prints as many lines as the pagination
// counts, each joined row where its Join puts it.
func TestJoinedRowsAsPrinted(t *testing.T) {
	pdf := NewDoc("P", "in", "Letter")
	for _, s := range []string{"", "B", "I", "BI"} {
		pdf.AddUTF8FontFromBytes("CourierPrime", s, font.GetFont("CourierPrime", s))
	}
	pdf.SetMargins(1, 1, 1)
	pdf.SetAutoPageBreak(false, 0)
	set := rules.Set{}
	for k, f := range rules.Default {
		set[k] = f
	}
	set["speaker"] = rules.Format{Left: 1.5, Right: 1, Postfix: ":"}
	set["dialog"] = rules.Format{Left: 3, Right: 1, Join: rules.JoinIndent}
	set["paren"] = rules.Format{Left: 3, Right: 1.5, Style: "i", Join: rules.JoinAfter}
	set["trans"] = rules.Format{Left: 1.5, Right: 1, Join: rules.JoinRight}
	set["time"] = rules.Format{Left: 1.5, Right: 1, Join: rules.JoinRight, Style: "b"}
	tree := &Tree{PDF: pdf, Rules: set, Fonts: newFonts(pdf, nil, "")}
	long := "I never thought it would come to this. We had plans, you know. Big ones. The house by the sea."
	join := func(l lex.Line, parts ...lex.Line) lex.Line {
		for _, p := range parts {
			l.Continue(p.Type, p.Contents)
		}
		return l
	}
	rows := []struct {
		row   lex.Line
		lines int
	}{
		{join(lex.Line{Type: lex.TypeSpeaker, Contents: "ANNA"}, lex.Line{Type: lex.TypeDialog, Contents: "Hello."}), 1},
		{join(lex.Line{Type: lex.TypeSpeaker, Contents: "ANNA"}, lex.Line{Type: lex.TypeDialog, Contents: long}), 3},
		{join(lex.Line{Type: lex.TypeSpeaker, Contents: "A NAME LONGER THAN THE INDENT"}, lex.Line{Type: lex.TypeDialog, Contents: "Hi."}), 1},
		{join(lex.Line{Type: lex.TypeSpeaker, Contents: "ANNA"}, lex.Line{Type: lex.TypeParen, Contents: "(softly)"}), 1},
		{join(lex.Line{Type: lex.TypeAction, Contents: "She waits."}, lex.Line{Type: lex.TypeTrans, Contents: "CUT TO:"}), 1},
		{join(lex.Line{Type: lex.TypeAction, Contents: long + " And waits and waits until the end of the line"},
			lex.Line{Type: lex.TypeTrans, Contents: "CUT TO:"}), 3},
		{join(lex.Line{Type: lex.TypeScene, Contents: "INT. HOUSE"}, lex.Line{Type: "time", Contents: "NIGHT"}), 1},
	}
	for _, r := range rows {
		pdf.AddPage()
		y := pdf.GetY()
		tree.pr(r.row)
		got := int(math.Round((pdf.GetY() - y) / lineHeight))
		if want := tree.rowHeight(r.row); got != want || want != r.lines {
			t.Errorf("%q + %q: prints %d lines, counted %d, want %d", r.row.Contents, r.row.Continued, got, want, r.lines)
		}
	}
	// the pieces: the speech at the dialogue's indent on the name's line,
	// its next lines there too; the transition against the right margin
	pieces, _ := tree.joinedPieces(rows[1].row, tree.pageBox())
	if len(pieces) < 3 || pieces[1].line != 0 || math.Abs(pieces[1].x-3) > 1e-6 || pieces[2].line != 1 || math.Abs(pieces[2].x-3) > 1e-6 {
		t.Errorf("speech pieces %+v", pieces)
	}
	pieces, _ = tree.joinedPieces(rows[4].row, tree.pageBox())
	last := pieces[len(pieces)-1]
	if last.line != 0 || math.Abs(last.x+tree.spansWidth(last.f, last.font, last.spans)+2*pdf.GetCellMargin()-7.5) > 1e-6 {
		t.Errorf("transition piece %+v", last)
	}
}

// A script printed with a format that joins: the text is all there, on
// as few lines.
func TestJoinedScript(t *testing.T) {
	set := rules.Set{}
	for k, f := range rules.Default {
		set[k] = f
	}
	set["dialog"] = rules.Format{Left: 3, Right: 1, Join: rules.JoinIndent}
	set["trans"] = rules.Format{Left: 1.5, Right: 1, Join: rules.JoinRight}
	script := lex.Screenplay{
		{Type: lex.TypeScene, Contents: "INT. HOUSE - NIGHT"}, {Type: lex.TypeEmpty},
		{Type: lex.TypeAction, Contents: "She waits."}, {Type: lex.TypeEmpty},
		{Type: lex.TypeTrans, Contents: "CUT TO:"}, {Type: lex.TypeEmpty},
		{Type: lex.TypeSpeaker, Contents: "ANNA"}, {Type: lex.TypeDialog, Contents: "Hello there."}, {Type: lex.TypeEmpty},
		{Type: lex.TypeTrans, Contents: "FADE OUT."}, {Type: lex.TypeEmpty},
	}
	var d canvas.Drawing
	if _, err := (&PDFWriter{Elements: set, Record: &d}).Render(script); err != nil {
		t.Fatal(err)
	}
	y := map[string]float64{}
	for _, p := range d.Pages {
		for _, m := range p.Marks {
			if tx, ok := m.(canvas.Text); ok {
				y[strings.TrimSpace(tx.Text)] = tx.Y
			}
		}
	}
	for _, pair := range [][2]string{{"ANNA", "Hello there."}, {"She waits.", "CUT TO:"}} {
		a, okA := y[pair[0]]
		b, okB := y[pair[1]]
		if !okA || !okB || math.Abs(a-b) > 0.01 {
			t.Errorf("%q at %v, %q at %v: not on one line (%v)", pair[0], a, pair[1], b, y)
		}
	}
	if y["FADE OUT."] <= y["Hello there."] { // after a speech: a line of its own
		t.Errorf("FADE OUT. at %v", y["FADE OUT."])
	}
}

// A heading's time at the right of its line ends where a transition set
// against the right margin does: the parts of a heading placed apart
// line up with the rest of the page.
func TestJoinedRightEdge(t *testing.T) {
	set := rules.Set{}
	for k, f := range rules.Default {
		set[k] = f
	}
	set["time"] = rules.Format{Join: rules.JoinRight}
	set["trans"] = rules.Format{Left: set["scene"].Left, Right: set["scene"].Right, Align: "R"}
	script := lex.Screenplay{
		{Type: lex.TypeScene, Contents: "INT. HOUSE - NIGHT"}, {Type: lex.TypeEmpty},
		{Type: lex.TypeAction, Contents: "She waits."}, {Type: lex.TypeEmpty},
		{Type: lex.TypeTrans, Contents: "CUT TO:"}, {Type: lex.TypeEmpty},
	}
	var d canvas.Drawing
	if _, err := (&PDFWriter{Elements: set, Record: &d}).Render(script); err != nil {
		t.Fatal(err)
	}
	end := map[string]float64{}
	for _, p := range d.Pages {
		for _, m := range p.Marks {
			if tx, ok := m.(canvas.Text); ok {
				end[strings.TrimSpace(tx.Text)] = tx.X + tx.Width
			}
		}
	}
	night, cut := end["NIGHT"], end["CUT TO:"]
	if night == 0 || cut == 0 || math.Abs(night-cut) > 0.01 {
		t.Errorf("NIGHT ends at %.3f, CUT TO: at %.3f (%v)", night, cut, end)
	}
}

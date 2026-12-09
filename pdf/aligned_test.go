package pdf_test

import (
	"math"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/canvas"
	"github.com/LaPingvino/lexington/fountain"
	"github.com/LaPingvino/lexington/pdf"
	"github.com/LaPingvino/lexington/rules"
)

// printedLine is a line as drawn: its text, where it starts and ends
// (in points).
type printedLine struct {
	text        string
	left, right float64
}

// printedLines are page 1's lines, top to bottom, their runs joined.
func printedLines(t *testing.T, script string) []printedLine {
	t.Helper()
	var d canvas.Drawing
	s := fountain.Parse(rules.DefaultConf().Scenes("en"), strings.NewReader(script))
	if err := (&pdf.PDFWriter{OutputFile: filepath.Join(t.TempDir(), "x.pdf"), Elements: rules.Default, Record: &d}).Write(nil, s); err != nil {
		t.Fatal(err)
	}
	byY := map[float64][]canvas.Text{}
	var ys []float64
	for _, m := range d.Pages[0].Marks {
		tx, ok := m.(canvas.Text)
		if !ok || strings.TrimSpace(tx.Text) == "" {
			continue
		}
		y := math.Round(tx.Y*1000) / 1000
		if _, ok := byY[y]; !ok {
			ys = append(ys, y)
		}
		byY[y] = append(byY[y], tx)
	}
	sort.Float64s(ys)
	var lines []printedLine
	for _, y := range ys {
		runs := byY[y]
		sort.Slice(runs, func(i, j int) bool { return runs[i].X < runs[j].X })
		l := printedLine{left: runs[0].X}
		for _, r := range runs {
			if l.text != "" && r.X > l.right+1 { // a space between (in points)
				l.text += " "
			}
			l.text += r.Text
			l.right = max(l.right, r.X+r.Width)
		}
		lines = append(lines, l)
	}
	return lines
}

func findLine(lines []printedLine, text string) (printedLine, bool) {
	for _, l := range lines {
		if strings.TrimSpace(l.text) == text {
			return l, true
		}
	}
	return printedLine{}, false
}

// A styled transition is right-aligned as one line, ending where a plain
// one ends ("FADE IN:" underlined broke after "FADE", the rest at the
// left margin); one too long for a line wraps, each line right-aligned.
// A styled centred line is centred as a plain one is.
func TestStyledTransitionsAligned(t *testing.T) {
	lines := printedLines(t, "INT. HOUSE - DAY\n\nHe sits.\n\n> FADE OUT.\n\n> _FADE IN:_\n\n> **CUT TO:**\n\n"+
		"> *SMASH CUT TO:*\n\n> _**MATCH**_ *CUT* TO:\n\n"+
		"> _A VERY LONG TRANSITION THAT GOES ON AND ON UNTIL IT CANNOT FIT ON ONE LINE TO:_\n\n"+
		"> _**AAA BBB CCC**_ *DDD EEE FFF GGG HHH III JJJ KKK LLL MMM NNN OOO PPP QQQ* TO:\n\n"+
		">THE END<\n\n>_THE END_<\n\n>_**AND THEN SOME MORE**_<\n\n>AND THEN SOME MORE<\n")
	// the mixed one breaks inside its italic run, after OOO, its parts
	// on both lines
	for _, want := range []string{"AAA BBB CCC DDD EEE FFF GGG HHH III JJJ KKK LLL MMM NNN OOO", "PPP QQQ TO:"} {
		if l, ok := findLine(lines, want); !ok {
			t.Errorf("no line %q: %+v", want, lines)
		} else if p, _ := findLine(lines, "FADE OUT."); math.Abs(l.right-p.right) > 0.001 {
			t.Errorf("%q ends at %.3f, FADE OUT. at %.3f", want, l.right, p.right)
		}
	}
	plain, ok := findLine(lines, "FADE OUT.")
	if !ok {
		t.Fatalf("no FADE OUT.: %+v", lines)
	}
	for _, want := range []string{"FADE IN:", "CUT TO:", "SMASH CUT TO:", "MATCH CUT TO:"} {
		l, ok := findLine(lines, want)
		if !ok {
			t.Errorf("%q not printed as one line: %+v", want, lines)
			continue
		}
		if math.Abs(l.right-plain.right) > 0.001 {
			t.Errorf("%q ends at %.3f, FADE OUT. at %.3f", want, l.right, plain.right)
		}
	}
	var long []printedLine
	for _, l := range lines {
		if strings.Contains(l.text, "LONG") || strings.Contains(l.text, "LINE TO:") {
			long = append(long, l)
		}
	}
	if len(long) != 2 {
		t.Fatalf("the long transition in %d lines, want 2: %+v", len(long), lines)
	}
	for _, l := range long {
		if math.Abs(l.right-plain.right) > 0.001 {
			t.Errorf("long transition line %q ends at %.3f, FADE OUT. at %.3f", l.text, l.right, plain.right)
		}
	}
	for _, pair := range [][2]string{{"THE END", "THE END"}, {"AND THEN SOME MORE", "AND THEN SOME MORE"}} {
		var got []printedLine
		for _, l := range lines {
			if strings.TrimSpace(l.text) == pair[0] {
				got = append(got, l)
			}
		}
		if len(got) != 2 {
			t.Errorf("%q printed %d times as a line, want 2: %+v", pair[0], len(got), lines)
			continue
		}
		if mid0, mid1 := (got[0].left+got[0].right)/2, (got[1].left+got[1].right)/2; math.Abs(mid0-mid1) > 0.001 {
			t.Errorf("%q centred at %.3f plain, %.3f styled", pair[0], mid0, mid1)
		}
	}
}

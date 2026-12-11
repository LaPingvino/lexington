package pdf_test

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/canvas"
	"github.com/LaPingvino/lexington/fountain"
	"github.com/LaPingvino/lexington/lex"
	"github.com/LaPingvino/lexington/pdf"
	"github.com/LaPingvino/lexington/rules"
)

// drawAV draws a script with the av preset (its pagination off if
// loose).
func drawAV(t *testing.T, src string, loose ...bool) canvas.Drawing {
	t.Helper()
	p, ok := rules.GetPreset("av")
	if !ok {
		t.Fatal("no av preset")
	}
	set := p.Elements
	if len(loose) > 0 && loose[0] {
		set = set.WithPagination(rules.Pagination{})
	}
	var d canvas.Drawing
	w := &pdf.PDFWriter{Elements: set, Record: &d}
	if _, err := w.Render(fountain.ParseLines(fountain.Scene, strings.NewReader(src))); err != nil {
		t.Fatal(err)
	}
	return d
}

// placed is a run of text and the page it is on (from 0).
type placed struct {
	canvas.Text
	page int
}

// find is the first run that starts with text.
func find(t *testing.T, d canvas.Drawing, text string) placed {
	t.Helper()
	for i, p := range d.Pages {
		for _, m := range p.Marks {
			if x, ok := m.(canvas.Text); ok && strings.HasPrefix(x.Text, text) {
				return placed{x, i}
			}
		}
	}
	t.Fatalf("%q not drawn", text)
	return placed{}
}

// An AV script prints each shot beside its sound: the shot's first line
// and its first speech's name on the same line, the name right of the
// shot's column; the next row, and a segment's heading across the page,
// below the taller of the two; VIDEO and AUDIO over the columns.
func TestAVShotBesideItsSound(t *testing.T) {
	src, err := os.ReadFile("../examples/av.fountain")
	if err != nil {
		t.Fatal(err)
	}
	d := drawAV(t, string(src))
	av, _ := rules.GetPreset("av")
	shotRight := (8.5 - av.Elements.Get("action").Right) * 72
	for _, row := range []struct{ shot, sound, last, next string }{
		{"WIDE:", "MUSIC:", "A clock. The fridge hums.", "CLOSE: A gloved"},
		{"MCU: ANNA", "ANNA:", "torch on.", "MIDDLE - THE STANDOFF"}, // the shot the taller
		{"TWO SHOT:", "VO:", "of them left and you saw it first.", "INSERT:"},
	} {
		shot, sound := find(t, d, row.shot), find(t, d, row.sound)
		if shot.page != sound.page || shot.Y != sound.Y {
			t.Errorf("%q (page %d, %.1f) and %q (page %d, %.1f) not on one line", row.shot, shot.page, shot.Y, row.sound, sound.page, sound.Y)
		}
		if sound.X < shotRight {
			t.Errorf("%q at %.1f, in the shot's column (to %.1f)", row.sound, sound.X, shotRight)
		}
		if last, next := find(t, d, row.last), find(t, d, row.next); next.Y <= last.Y {
			t.Errorf("%q (%.1f) not below the row's last line %q (%.1f)", row.next, next.Y, row.last, last.Y)
		}
	}
	if h := find(t, d, "MIDDLE - THE STANDOFF"); h.X > 80 {
		t.Errorf("the segment's heading at %.1f, not across the page", h.X)
	}
	video, audio, first := find(t, d, "VIDEO"), find(t, d, "AUDIO"), find(t, d, "OPEN - NIGHT KITCHEN")
	if video.page != first.page || audio.Y != video.Y || video.Y >= first.Y || audio.X != find(t, d, "MUSIC:").X {
		t.Errorf("headers VIDEO %+v, AUDIO %+v over the text at %.1f", video, audio, first.Y)
	}
	if strings.Contains(pageText(d.Pages[0]), "VIDEO") {
		t.Error("VIDEO on the title page")
	}
}

// Rows are kept whole on a page, each shot beside its sound, and nothing
// is drawn below the page's foot; a row taller than a page prints one
// after the other, as it could not be kept. So also with pagination off:
// a row is never split, whatever else is.
func TestAVRowsKeptOnAPage(t *testing.T) {
	for _, loose := range []bool{false, true} {
		t.Run(fmt.Sprint("loose=", loose), func(t *testing.T) { avRowsKept(t, loose) })
	}
}

func avRowsKept(t *testing.T, loose bool) {
	var b strings.Builder
	b.WriteString("Title: Rows\n\n.SEGMENT\n\n")
	for n := 1; n <= 40; n++ {
		fmt.Fprintf(&b, "SHOT %d: A long shot of the lake that takes three lines in its column, at the least.\n\n", n)
		fmt.Fprintf(&b, "VO\nLine %d of the voice over, read slowly.", n)
		if n%3 == 0 {
			b.WriteString(" It goes on a while longer here, so that this row is taller on its sound's side than on its shot's.")
		}
		b.WriteString("\n\n")
	}
	b.WriteString("SHOT 41: The end.\n\nVO\n")
	b.WriteString(strings.Repeat("A voice over without end, line after line of it. ", 140))
	b.WriteString("\n")
	d := drawAV(t, b.String(), loose)
	for n := 1; n <= 40; n++ {
		shot, line := find(t, d, fmt.Sprintf("SHOT %d:", n)), find(t, d, fmt.Sprintf("Line %d ", n))
		if shot.page != line.page || line.Y-shot.Y > 12.5 || line.Y < shot.Y {
			t.Errorf("row %d: shot page %d at %.1f, its sound page %d at %.1f", n, shot.page, shot.Y, line.page, line.Y)
		}
	}
	if len(d.Pages) < 4 {
		t.Fatalf("%d pages", len(d.Pages))
	}
	for i, p := range d.Pages {
		for _, m := range p.Marks {
			if x, ok := m.(canvas.Text); ok && x.Y > 723.5 { // (the last line's baseline is at 723.06)
				t.Errorf("page %d: %q at %.1f, below the foot", i+1, x.Text, x.Y)
			}
		}
	}
	shot, vo := find(t, d, "SHOT 41:"), find(t, d, "A voice over without end")
	if vo.page == shot.page && vo.Y <= shot.Y {
		t.Errorf("a voice over taller than a page beside its shot (%.1f, %.1f)", shot.Y, vo.Y)
	}
}

// Without a shot before it, sound prints in its own column; dual
// dialogue after a shot is its sound, both speeches stacked in the AUDIO
// column (none under VIDEO), the first beside the shot; dual dialogue
// without a shot is stacked in the AUDIO column too; the screenplay is as
// before.
func TestAVOtherRows(t *testing.T) {
	d := drawAV(t, ".SEGMENT\n\nVO\nNo picture yet.\n\nWIDE: A shot.\n\nANNA\nMe!\n\nBRAM ^\nUs!\n\n"+
		".NEXT\n\nCARL\nYou?\n\nDORA ^\nMe.\n")
	vo, shot := find(t, d, "VO:"), find(t, d, "WIDE:")
	if shot.Y <= vo.Y {
		t.Errorf("sound without a shot and the next shot on one line (%.1f, %.1f)", vo.Y, shot.Y)
	}
	av, _ := rules.GetPreset("av")
	shotRight := (8.5 - av.Elements.Get("action").Right) * 72
	anna, bram, me, us := find(t, d, "ANNA"), find(t, d, "BRAM"), find(t, d, "Me!"), find(t, d, "Us!")
	if anna.Y != shot.Y || bram.Y <= me.Y || anna.X != bram.X || anna.X < shotRight || us.X != me.X {
		t.Errorf("dual dialogue after a shot: ANNA %+v, BRAM %+v (Me! %+v, Us! %+v), the shot %+v, its column to %.1f",
			anna, bram, me, us, shot, shotRight)
	}
	carl, dora := find(t, d, "CARL"), find(t, d, "DORA")
	if carl.X != anna.X || dora.X != anna.X || dora.Y <= carl.Y {
		t.Errorf("dual dialogue without a shot: CARL %+v, DORA %+v, not stacked under AUDIO (at %.1f)", carl, dora, anna.X)
	}
	if rules.Default.SideBySide() {
		t.Error("the screenplay prints side by side")
	}
}

// The ADR layout: three columns read across, the transitions after a
// speech (its reason and take) a column of their own, from the row's
// first line; the next row below the tallest; three headings.
func TestADRThreeColumns(t *testing.T) {
	p, ok := rules.GetPreset("adr")
	if !ok {
		t.Fatal("no adr preset")
	}
	var s lex.Screenplay
	add := func(typ lex.ElementType, texts ...string) {
		for _, x := range texts {
			s = append(s, lex.Line{Type: typ, Contents: x})
		}
	}
	add(lex.TypeAction, "TOM 1-001", "IN  00:00:08:15", "OUT 00:00:11:00", "DUR 02:09")
	add(lex.TypeSpeaker, "THOMAS")
	add(lex.TypeDialog, "The harbour master closed the port at six.")
	add(lex.TypeTrans, "wrong word", "say port", "TAKE ____")
	add(lex.TypeEmpty, "")
	add(lex.TypeAction, "ANN 1-001", "IN  00:00:27:12")
	add(lex.TypeSpeaker, "ANNA")
	add(lex.TypeDialog, "Hold the rail.")
	add(lex.TypeTrans, "TAKE ____")
	var d canvas.Drawing
	w := &pdf.PDFWriter{Elements: p.Elements, Record: &d}
	if _, err := w.Render(s); err != nil {
		t.Fatal(err)
	}
	cue, name, reason, take := find(t, d, "TOM 1-001"), find(t, d, "THOMAS"), find(t, d, "wrong word"), find(t, d, "TAKE")
	if name.Y != cue.Y || reason.Y != cue.Y || !(cue.X < name.X && name.X < reason.X) {
		t.Errorf("row: cue %v,%v name %v,%v reason %v,%v", cue.X, cue.Y, name.X, name.Y, reason.X, reason.Y)
	}
	if take.X != reason.X || take.Y <= reason.Y {
		t.Errorf("take %v,%v under reason %v,%v", take.X, take.Y, reason.X, reason.Y)
	}
	next, dur := find(t, d, "ANN 1-001"), find(t, d, "DUR")
	if next.Y <= dur.Y || next.Y <= take.Y {
		t.Errorf("the next row at %v, the cue's last line at %v, the take at %v", next.Y, dur.Y, take.Y)
	}
	for _, h := range []string{"CUE", "LINE", "REASON / TAKE"} {
		find(t, d, h)
	}
	if hd := find(t, d, "REASON"); hd.X-reason.X > 1 || reason.X-hd.X > 1 {
		t.Errorf("heading at %v, column at %v", hd.X, reason.X)
	}
}

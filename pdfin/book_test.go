package pdfin

import (
	"strconv"
	"strings"
	"testing"

	"github.com/LaPingvino/lexington/lex"
)

// bookPages are pages of a screenplay printed as a book (invented lines):
// names at the margin in the case of a sentence, a parenthetical on the
// name's line, the speech at the margin too, the directions 0.8" in, the
// shots in capitals there with their numbers in the margin, transitions
// at the right, a note at a page's foot, the page's number under it; a
// scan's specks in the gutter, its odd pages a little further right.
func bookPages(scanned bool) [][]line {
	const step = 0.14
	pages := [][]line{{ln(1, 3.0, at(1.2, "THE HARBOUR")), ln(1, 3.5, at(1.4, "a screenplay"))}}
	shot := 1
	for p := 2; p <= 9; p++ {
		off := 0.0
		if p%2 == 1 {
			off = 0.08
		}
		y := 0.3
		var ls []line
		add := func(runs ...run) {
			for i := range runs {
				runs[i].X += off
				runs[i].End += off
			}
			ls = append(ls, line{Page: p, Y: y, Runs: runs, scanned: scanned, ocr: scanned})
			y += step
		}
		gap := func() { y += step }
		add(at(0.15, strconv.Itoa(shot)), at(1.0, []string{"THE LIGHTHOUSE KITCHEN—", "THE ATTIC—", "A STAIRCASE—", "THE YARD—"}[p%4]))
		shot++
		add(at(1.0, "—early. A kettle on the stove, the"))
		add(at(1.0, "window grey with rain."))
		gap()
		add(at(0.15, "Marta (pouring)"))
		add(at(0.15, "You are up before the birds again."))
		add(at(0.15, "Jonas"))
		if scanned {
			add(at(0.0, "i Somebody has to feed them."))
		} else {
			add(at(0.15, "Somebody has to feed them."))
		}
		add(at(1.0, "He takes the cup."))
		add(at(0.15, "Marta"))
		add(at(0.15, "Sit down. The boat will wait for you, it"))
		add(at(0.15, "always has."))
		add(at(1.2, "(she sits too)"))
		add(at(0.15, "Eat something first."))
		add(at(0.15, "The Neighbour (at the door)"))
		add(at(0.15, "Is the harbour open today?"))
		add(at(0.15, "Jonas (laughing)"))
		add(at(0.15, "Only for the brave."))
		add(at(2.6, "CUT TO:"))
		gap()
		add(at(0.15, strconv.Itoa(shot)), at(1.0, "THE HARBOUR WALL. MORNING"))
		shot++
		gap()
		add(at(1.0, "Waves break over the stones. Jonas"))
		add(at(1.0, "walks along the top, his collar up.*"))
		add(at(1.0, "Gulls hang in the wind over him, and"))
		add(at(1.0, "a boat rocks at the end of the wall,"))
		add(at(1.0, "its ropes creaking."))
		gap()
		add(at(1.0, "Marta watches from the kitchen door."))
		add(at(0.15, "Marta (calling after him)"))
		add(at(0.15, "Mind the wind!"))
		add(at(0.15, "Jonas"))
		add(at(0.15, "I always do."))
		add(at(2.3, "DISSOLVE TO:"))
		if p == 4 {
			gap()
			add(at(0.15, "* The wall was rebuilt in a later draft.—Ed."))
		}
		add(at(1.5, strconv.Itoa(10+p)))
		pages = append(pages, ls)
	}
	return pages
}

// A screenplay printed as a book is read as a screenplay: the names in
// capitals (their parentheticals apart), the speech, the parenthetical
// in it, the directions as action, the shots as scene headings with
// their numbers, transitions, the note at the page's foot; not the page
// numbers, nor the scan's specks.
func TestBookLayout(t *testing.T) {
	for _, scanned := range []bool{false, true} {
		s := classified(bookPages(scanned), 3.8, scenePrefix, nil)
		// (a blank line before each name, heading and paragraph, which the
		// book sets none of: as Fountain, a speech would go on into them)
		for i, l := range s {
			if i > 0 && (l.Type == lex.TypeSpeaker || l.Type == lex.TypeScene || l.Type == lex.TypeAction) &&
				s[i-1].Type != lex.TypeEmpty && s[i-1].Type != lex.TypeNewPage {
				t.Errorf("scanned %v: no blank line before %s %q", scanned, l.Type, l.Contents)
			}
		}
		got := kinds(s)
		for _, want := range []string{
			"scene: A STAIRCASE— #1#\naction: —early. A kettle on the stove, the window grey with rain.\n" +
				"speaker: MARTA\nparen: (pouring)\ndialog: You are up before the birds again.\n" +
				"speaker: JONAS\ndialog: Somebody has to feed them.\naction: He takes the cup.\n" +
				"speaker: MARTA\ndialog: Sit down. The boat will wait for you, it always has.\n" +
				"paren: (she sits too)\ndialog: Eat something first.\n" +
				"speaker: THE NEIGHBOUR\nparen: (at the door)\ndialog: Is the harbour open today?\n" +
				"speaker: JONAS\nparen: (laughing)\ndialog: Only for the brave.\ntrans: CUT TO:\n" +
				"scene: THE HARBOUR WALL. MORNING #2#\n",
			"speaker: JONAS\ndialog: I always do.\ntrans: DISSOLVE TO:\nnote: [[* The wall was rebuilt in a later draft.—Ed.]]\nscene: THE ATTIC— #7#",
		} {
			if !strings.Contains(got, want) {
				t.Errorf("scanned %v: no\n%s\nin:\n%s", scanned, want, got)
			}
		}
		if strings.Contains(got, "\naction: 1") || strings.Contains(got, "i Somebody") {
			t.Errorf("scanned %v: a page number or a speck left:\n%s", scanned, got)
		}
	}
}

// A script whose names stand where a screenplay's do is no book, nor is
// prose with a few short lines at the margin.
func TestNoBookLayout(t *testing.T) {
	var ls []line
	y := 1.0
	for i := range 60 {
		ls = append(ls, ln(1+i/20, y, at(3.5, "ANNA")), ln(1+i/20, y+1.0/6, at(2.5, "Words of the speech, said.")),
			ln(1+i/20, y+3.0/6, at(1.5, "She looks at the sea.")))
		y += 4.0 / 6
		if i%20 == 19 {
			y = 1.0
		}
	}
	if b := bookOf(ls, 1.5, 1.0/6); b.on() {
		t.Errorf("a screenplay read as a book: %+v", b)
	}
}

package pdf_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/canvas"
	"github.com/LaPingvino/lexington/fountain"
	"github.com/LaPingvino/lexington/lex"
	"github.com/LaPingvino/lexington/pdf"
	"github.com/LaPingvino/lexington/rules"
)

// dualSide is a side of a dual dialogue, n rows long, each row starting
// with its token (L07, R07), a parenthetical in the middle if mid > 0.
func dualSide(cue, tag string, n, mid int) string {
	lines := []string{cue}
	for i := 1; i <= n; i++ {
		if i == mid {
			lines = append(lines, "(beat)")
		}
		lines = append(lines, fmt.Sprintf("%s%02d the kettle sings and the window fogs over again.", tag, i))
	}
	return strings.Join(lines, "\n")
}

type dualAt struct {
	page int
	y    float64
}

// tokens are where each line's first word that starts with L or R and
// two digits stands, and how often each other text is printed.
func tokens(d canvas.Drawing) (map[string]dualAt, map[string][]int) {
	at, texts := map[string]dualAt{}, map[string][]int{}
	for p, page := range d.Pages {
		for _, m := range page.Marks {
			x, ok := m.(canvas.Text)
			if !ok {
				continue
			}
			s := strings.TrimSpace(x.Text)
			if f := strings.Fields(s); len(f) > 0 && len(f[0]) == 3 && (f[0][0] == 'L' || f[0][0] == 'R') {
				at[f[0]] = dualAt{p, x.Y}
				continue
			}
			texts[s] = append(texts[s], p)
		}
	}
	return at, texts
}

// A dual dialogue longer than a page breaks with both columns together,
// whether it prints as always, with the name once (DualNames) or with a
// parenthetical merged: each row of the right column on the page and the
// line of its row in the left, (MORE) under both, the name again over
// the rest (once with DualNames), the action after it below both.
// (The right column used to start on the next page, where the left one
// had gone on to.)
func TestDualDialogueBreaksOverPages(t *testing.T) {
	pdf.FixDate()
	const nela = "NELA"
	for _, c := range []struct {
		name        string
		left, right string // the sides' cues
		names, once bool   // DualNames; the name printed once
		merge       lex.ParenMerge
	}{
		{"two names", "IVO", "PIM ^", false, false, lex.ParenMergeNever},
		{"same name", nela, nela + " ^", false, false, lex.ParenMergeNever},
		{"name once", nela, nela + " ^", true, true, lex.ParenMergeNever},
		{"merged", nela, nela + " ^", true, true, lex.ParenMergeSpeaker},
	} {
		mid := 0
		if c.merge != lex.ParenMergeNever {
			mid = 12
		}
		src := "INT. KITCHEN - DAY\n\nSteam rises.\n\n" + dualSide(c.left, "L", 40, mid) + "\n\n" +
			dualSide(c.right, "R", 40, mid) + "\n\nThe kettle stops.\n"
		var d canvas.Drawing
		w := &pdf.PDFWriter{Elements: rules.Default, DualNames: c.names, ParenMerge: c.merge, Record: &d}
		if _, err := w.Render(fountain.ParseLines(fountain.Scene, strings.NewReader(src))); err != nil {
			t.Fatal(err)
		}
		at, texts := tokens(d)
		pages := map[int]bool{}
		for i := 1; i <= 40; i++ {
			l, r := at[fmt.Sprintf("L%02d", i)], at[fmt.Sprintf("R%02d", i)]
			if l != r {
				t.Errorf("%s: row %d on page %d at %.1f on the left, page %d at %.1f on the right",
					c.name, i, l.page, l.y, r.page, r.y)
			}
			pages[l.page] = true
		}
		if len(pages) < 2 {
			t.Fatalf("%s: the dialogue on %d page(s); want it longer than a page", c.name, len(pages))
		}
		first := at["L01"].page
		if n := len(texts["(MORE)"]); n != 2*(len(pages)-1) {
			t.Errorf("%s: %d (MORE)s, want two at each of the %d breaks", c.name, n, len(pages)-1)
		}
		left, right := c.left, strings.TrimSuffix(c.right, " ^")
		if c.once {
			if p := texts[left]; len(p) != 1 || p[0] != first {
				t.Errorf("%s: the name on pages %v; want it once, on page %d", c.name, p, first)
			}
		}
		want := map[string]int{left + " (CONT'D)": len(pages) - 1}
		if !c.once {
			want[right+" (CONT'D)"] += len(pages) - 1
		}
		for h, n := range want {
			if p := texts[h]; len(p) != n {
				t.Errorf("%s: %q on pages %v; want it over each column after each break (%d)",
					c.name, h, p, len(pages)-1)
			}
		}
		if c.merge != lex.ParenMergeNever && len(texts["(beat)"]) != 1 {
			t.Errorf("%s: (beat) printed %d times, want once across both columns", c.name, len(texts["(beat)"]))
		}
		if p := texts["The kettle stops."]; len(p) != 1 || p[0] != at["L40"].page {
			t.Errorf("%s: the action after it on pages %v, want with the dialogue's end (page %d)", c.name, p, at["L40"].page)
		}
	}
}

// A dual dialogue that fits on what is left of the page prints whole
// there, whatever line of the page it starts on: no (MORE), not pushed
// on, even with its name once and a parenthetical merged and no blank
// line under its columns.
func TestDualDialogueThatFitsStaysWhole(t *testing.T) {
	pdf.FixDate()
	for filler := 40; filler <= 56; filler++ {
		s := lex.Screenplay{{Type: lex.TypeScene, Contents: "INT. KITCHEN - DAY"}, {Type: lex.TypeEmpty}}
		for range filler {
			s = append(s, lex.Line{Type: lex.TypeAction, Contents: "Rain."})
		}
		s = append(s, lex.Line{Type: lex.TypeEmpty})
		side := func(tag string) []lex.Line {
			return []lex.Line{{Type: lex.TypeSpeaker, Contents: "NELA"}, {Type: lex.TypeDialog, Contents: tag + "01 Yes."},
				{Type: lex.TypeParen, Contents: "(beat)"}, {Type: lex.TypeDialog, Contents: tag + "02 No."}}
		}
		s = append(s, lex.Line{Type: lex.TypeDualOpen})
		s = append(s, side("L")...)
		s = append(s, lex.Line{Type: lex.TypeDualNext})
		s = append(s, side("R")...)
		s = append(s, lex.Line{Type: lex.TypeDualClose}, lex.Line{Type: lex.TypeEmpty},
			lex.Line{Type: lex.TypeAction, Contents: "After."})
		var d canvas.Drawing
		w := &pdf.PDFWriter{Elements: rules.Default, DualNames: true, ParenMerge: lex.ParenMergeSpeaker, Record: &d}
		if _, err := w.Render(s); err != nil {
			t.Fatal(err)
		}
		at, texts := tokens(d)
		if len(texts["(MORE)"]) > 0 {
			t.Errorf("%d lines before it: broken with (MORE)", filler)
		}
		if p := at["L01"].page; at["L02"].page != p || at["R01"].page != p || at["R02"].page != p || texts["NELA"][0] != p {
			t.Errorf("%d lines before it: over pages %v", filler, at)
		}
	}
}

// render prints a Fountain script with the default rules and returns
// its drawing.
func renderDual(t *testing.T, src string, w pdf.PDFWriter) canvas.Drawing {
	t.Helper()
	pdf.FixDate()
	var d canvas.Drawing
	w.Elements, w.Record = rules.Default, &d
	if _, err := w.Render(fountain.ParseLines(fountain.Scene, strings.NewReader(src))); err != nil {
		t.Fatal(err)
	}
	return d
}

// filler is n lines of action, each a paragraph of its own.
func filler(n int) string {
	return strings.Repeat("Rain on the glass.\n\n", n)
}

// A dual dialogue taller than a page starts where it stands, under the
// action before it, and breaks from there (it used to go to the next
// page first, leaving the rest of this one empty); with too little room
// left for its name and a speech's first lines in each column it goes
// over whole, the scene heading kept with it, no (MORE) and no name
// alone at the page's foot.
func TestDualDialogueTallerThanAPageStartsWhereItStands(t *testing.T) {
	for _, c := range []struct {
		name  string
		names bool
	}{{"two names", false}, {"name once", true}} {
		left, right := "IVO", "PIM ^"
		if c.names {
			left, right = "NELA", "NELA ^"
		}
		dual := dualSide(left, "L", 60, 0) + "\n\n" + dualSide(right, "R", 60, 0) + "\n\nThe kettle stops.\n"
		d := renderDual(t, "INT. KITCHEN - DAY\n\n"+filler(10)+"Steam rises.\n\n"+dual, pdf.PDFWriter{DualNames: c.names})
		at, texts := tokens(d)
		if p := texts["Steam rises."]; len(p) != 1 || at["L01"].page != p[0] || at["R01"].page != p[0] {
			t.Errorf("%s: the action before it on pages %v, the columns start on %d and %d",
				c.name, p, at["L01"].page, at["R01"].page)
		}
		// little room left: over whole, the heading with it; some room:
		// started there
		over, stays := false, false
		for lines := 20; lines <= 27; lines++ {
			script := "INT. HALL - DAY\n\n" + filler(lines) + "INT. KITCHEN - DAY\n\n" + dual
			d := renderDual(t, script, pdf.PDFWriter{DualNames: c.names})
			at, texts := tokens(d)
			if at["L01"].page == texts["INT. HALL - DAY"][0] {
				stays = true
			} else {
				over = true
			}
			heading := texts["INT. KITCHEN - DAY"]
			if len(heading) != 1 || heading[0] != at["L01"].page || heading[0] != at["R01"].page {
				t.Errorf("%s, %d lines before: the heading on %v, the columns start on %d and %d",
					c.name, lines, heading, at["L01"].page, at["R01"].page)
			}
			for _, p := range texts["(MORE)"] {
				if p < at["L01"].page {
					t.Errorf("%s, %d lines before: (MORE) on page %d, before the dialogue starts", c.name, lines, p+1)
				}
			}
			for _, n := range []string{"IVO", "PIM", "NELA"} {
				for _, p := range texts[n] {
					if p != at["L01"].page {
						t.Errorf("%s, %d lines before: %s on page %d, its speech on %d", c.name, lines, n, p+1, at["L01"].page+1)
					}
				}
			}
		}
		if !over || !stays {
			t.Errorf("%s: over to the next page %v, started on the page %v; want both as the room left changes",
				c.name, over, stays)
		}
	}
}

// After a dual dialogue's page break each column has its standing head
// again, as DualContd says: NAME (CONT'D) (printed once with DualNames,
// else over each column); with labels (the default) also the labels its
// cue's extensions gave; with parens also the opening parentheticals
// both sides had. A stage direction one side had alone never comes back.
// Both (MORE)s stand on one line, however the columns were cut.
func TestDualDialogueContinuesWithItsHead(t *testing.T) {
	type side struct{ left, right string }
	shared := side{"NELA (Esperanto)\n(voiceover)\n(TO THE WINDOW)", "NELA (English) ^\n(voiceover)"}
	two := side{"IVO\n(softly)\n(to the window)", "PIM ^\n(softly)\n(loudly)"}
	never := []string{"(TO THE WINDOW)", "(to the window)", "(loudly)"}
	for _, c := range []struct {
		name  string
		sides side
		names bool
		mode  lex.DualContd
		want  []string // over the rest on each page after a break
	}{
		{"name once, name", shared, true, lex.DualContdName, []string{"NELA (CONT'D)"}},
		{"name once, labels", shared, true, "", []string{"NELA (CONT'D)", "(Esperanto)", "(English)"}},
		{"name once, parens", shared, true, lex.DualContdParens,
			[]string{"NELA (CONT'D)", "(voiceover)", "(Esperanto)", "(English)"}},
		{"two names, labels", two, false, lex.DualContdLabels, []string{"IVO (CONT'D)", "PIM (CONT'D)"}},
		{"two names, parens", two, false, lex.DualContdParens, []string{"IVO (CONT'D)", "PIM (CONT'D)", "(softly)"}},
	} {
		var l, r []string
		for i := 1; i <= 60; i++ {
			l = append(l, fmt.Sprintf("L%02d the kettle sings again.", i))
			// a row of the right column cut only whole: its emphasis
			r = append(r, fmt.Sprintf("R%02d *the window fogs over again and again, "+
				"the steam curling up past the lamp and on.*", i))
		}
		src := "INT. KITCHEN - DAY\n\n" + c.sides.left + "\n" + strings.Join(l, "\n") + "\n\n" +
			c.sides.right + "\n" + strings.Join(r, "\n") + "\n"
		d := renderDual(t, src, pdf.PDFWriter{DualNames: c.names, DualContd: c.mode})
		at, texts := tokens(d)
		first, last := at["L01"].page, at["L60"].page
		if last == first {
			t.Fatalf("%s: on one page; want it longer", c.name)
		}
		all := map[string]bool{"(voiceover)": true, "(Esperanto)": true, "(English)": true, "(softly)": true}
		for _, h := range c.want {
			delete(all, h)
		}
		for _, h := range c.want {
			n := 1
			if h == "(softly)" { // over both columns
				n = 2
			}
			pages := map[int]int{}
			for _, p := range texts[h] {
				pages[p]++
			}
			for p := first + 1; p <= last; p++ {
				if pages[p] != n {
					t.Errorf("%s: %q %d times on page %d, want %d over the rest", c.name, h, pages[p], p+1, n)
				}
			}
		}
		for h := range all { // printed with the head only
			for _, p := range texts[h] {
				if p != first {
					t.Errorf("%s: %q again on page %d", c.name, h, p+1)
				}
			}
		}
		for _, h := range never {
			if len(texts[h]) > 1 {
				t.Errorf("%s: the direction %q printed %d times, want once", c.name, h, len(texts[h]))
			}
		}
		for p, page := range d.Pages {
			var ys []float64
			for _, m := range page.Marks {
				if x, ok := m.(canvas.Text); ok && strings.TrimSpace(x.Text) == "(MORE)" {
					ys = append(ys, x.Y)
				}
			}
			if len(ys) == 2 && ys[0] != ys[1] {
				t.Errorf("%s, page %d: the (MORE)s at %.1f and %.1f, want on one line", c.name, p+1, ys[0], ys[1])
			}
		}
	}
}

// A column that has printed nothing of itself when the page breaks (its
// name and parentheticals fill the page, at its top) gets no (MORE) and
// no NAME (CONT'D) over a rest that starts with its name: its name comes
// once, as written.
func TestDualDialogueNoContdBeforeTheName(t *testing.T) {
	var l, r []string
	for i := 1; i <= 70; i++ {
		l = append(l, fmt.Sprintf("(beat %d)", i))
		r = append(r, fmt.Sprintf("R%02d the window fogs over.", i))
	}
	src := "IVO\n" + strings.Join(l, "\n") + "\nL01 At last.\n\nPIM ^\n" + strings.Join(r, "\n") + "\n"
	d := renderDual(t, src, pdf.PDFWriter{})
	_, texts := tokens(d)
	if len(texts["IVO"]) != 1 {
		t.Errorf("IVO on pages %v, want once", texts["IVO"])
	}
	if p := texts["IVO (CONT'D)"]; len(p) > 0 && (len(texts["IVO"]) == 0 || p[0] <= texts["IVO"][0]) {
		t.Errorf("IVO (CONT'D) on pages %v, IVO on %v: the name again before it printed", p, texts["IVO"])
	}
	for p, page := range d.Pages {
		var n int
		for _, m := range page.Marks {
			if x, ok := m.(canvas.Text); ok && strings.TrimSpace(x.Text) == "(MORE)" {
				n++
			}
		}
		if n > 0 && p == 0 && len(texts["IVO"]) == 1 && texts["IVO"][0] > 0 && n != 1 {
			t.Errorf("page 1: %d (MORE)s, want one, under PIM's column alone", n)
		}
	}
}

// A right-to-left dual dialogue whose rows are each longer than a page
// is cut like any other: over pages, nothing below the page's foot.
func TestRTLDualDialogueRowCuts(t *testing.T) {
	speech := strings.Repeat("אני הולכת הביתה עכשיו כי כבר מאוחר מאוד. ", 90)
	src := "@מרים\n" + speech + "\n\n@דני ^\n" + speech + "\n"
	pdf.FixDate()
	var d canvas.Drawing
	s := fountain.Parse(rules.DefaultConf().Scenes("he"), strings.NewReader(src))
	if _, err := (&pdf.PDFWriter{Elements: rules.Default, RTL: true, Record: &d}).Render(s); err != nil {
		t.Fatal(err)
	}
	if len(d.Pages) < 2 {
		t.Fatalf("%d page(s); want the speech over pages", len(d.Pages))
	}
	for p, page := range d.Pages {
		for _, m := range page.Marks {
			// the last line's baseline is within a line of the 1" margin
			if x, ok := m.(canvas.Text); ok && x.Y > page.Height-60 {
				t.Errorf("page %d: %q at %.1f, below the foot (%.1f)", p+1, x.Text, x.Y, page.Height-60)
			}
		}
	}
	more := 0
	for _, page := range d.Pages {
		for _, m := range page.Marks {
			if x, ok := m.(canvas.Text); ok && strings.TrimSpace(x.Text) == "(MORE)" {
				more++
			}
		}
	}
	if more != 2*(len(d.Pages)-1) {
		t.Errorf("%d (MORE)s over %d pages, want two at each break", more, len(d.Pages))
	}
}

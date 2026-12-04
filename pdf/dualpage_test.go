package pdf_test

import (
	"fmt"
	"strings"
	"testing"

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
func tokens(d pdf.Drawing) (map[string]dualAt, map[string][]int) {
	at, texts := map[string]dualAt{}, map[string][]int{}
	for p, page := range d.Pages {
		for _, m := range page.Marks {
			x, ok := m.(pdf.Text)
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
		var d pdf.Drawing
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
		var d pdf.Drawing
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

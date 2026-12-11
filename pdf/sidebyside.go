package pdf

import (
	"github.com/LaPingvino/lexington/lex"
	"github.com/LaPingvino/lexington/rules"
)

// An AV script's rows (rules.Set.SideBySide): a shot, an action, and its
// sound, the speeches after it, printed side by side, each line at its
// own element's margins (the shot's in the left column, the speeches' in
// the right), as dual dialogue prints its two speeches: the row is
// marked with dual dialogue's rows, its open one's Contents sideRow, and
// so measured, kept on a page and printed whole as dual dialogue is.

// sideRow is the Contents of the TypeDualOpen that begins a row side by
// side, not dual dialogue.
const sideRow = "side by side"

// renderRows are the rows Render prints and each one's information: t.F,
// with its shots and their sound marked as rows side by side when the
// rules print them so. Each row's origin is its row in t.F; a mark's is
// that of the row after it (an open) or -1.
func (t *Tree) renderRows() (lex.Screenplay, []rowInfo) {
	if !t.Rules.SideBySide() {
		return t.F, rowInfos(t.F)
	}
	rows, origins := t.sideBySide(t.F)
	info := rowInfos(rows)
	for i := range info {
		info[i].origin = origins[i]
	}
	return rows, info
}

// sideBySide marks each shot that has sound after it as a row side by
// side: the shot (one action paragraph: its rows with no blank line
// between) in the first column, in the second the speeches that follow
// it, and the blank lines between them, up to the next element that is
// not a speech; the blank lines before the speeches are left out (the
// two columns start on the same line), those after them follow the row.
// Dual dialogue is sound, its two speeches one after the other in the
// AUDIO column: it is not printed across the page, the second speech
// under VIDEO. A shot without sound and sound without a shot print as
// they are; so does a row taller than a page, one after the other.
// origins are each row's in rows, -1 for a mark.
func (t *Tree) sideBySide(all lex.Screenplay) (lex.Screenplay, []int) {
	var rows lex.Screenplay
	var at []int // each of rows' in all
	for k, r := range all {
		switch r.Type {
		case lex.TypeDualOpen, lex.TypeDualNext, lex.TypeDualClose:
			continue
		}
		rows, at = append(rows, r), append(at, k)
	}
	var out lex.Screenplay
	var origins []int
	keep := func(from, to int) {
		for k := from; k < to; k++ {
			out, origins = append(out, rows[k]), append(origins, at[k])
		}
	}
	for i := 0; i < len(rows); {
		if rows[i].Type != lex.TypeAction {
			keep(i, i+1)
			i++
			continue
		}
		shot := i + 1 // the shot is rows[i:shot]
		for shot < len(rows) && rows[shot].Type == lex.TypeAction {
			shot++
		}
		sound, end := speechesAfter(rows, shot)
		if t.Rules.SideNotes() && end > sound { // the transitions after the sound: its third column
			for end < len(rows) && rows[end].Type == lex.TypeTrans {
				end++
			}
		}
		if sound == end || !t.fitsAPage(rows[i:shot], rows[sound:end]) {
			keep(i, shot)
			i = shot
			continue
		}
		mark := func(typ lex.ElementType, contents string, origin int) {
			out = append(out, lex.Line{Type: typ, Contents: contents, Block: rows[i].Block, Color: rows[i].Color})
			origins = append(origins, origin)
		}
		mark(lex.TypeDualOpen, sideRow, at[i])
		keep(i, shot)
		mark(lex.TypeDualNext, "", -1)
		keep(sound, end)
		mark(lex.TypeDualClose, "", -1)
		i = end
	}
	return out, origins
}

// speechesAfter are the speeches from row i on, past the blank lines
// before them: from the first speaker's row (sound) to the end of the
// last speech (end), the blank lines between them in; sound == end if
// no speech follows.
func speechesAfter(rows lex.Screenplay, i int) (sound, end int) {
	j := i
	for j < len(rows) && rows[j].Type == lex.TypeEmpty {
		j++
	}
	sound, end = j, j
	for k := j; k < len(rows); {
		if rows[k].Type != lex.TypeSpeaker {
			break
		}
		k++
		for k < len(rows) && inSpeech(rows[k].Type) {
			k++
		}
		end = k
		for k < len(rows) && rows[k].Type == lex.TypeEmpty {
			k++
		}
	}
	return sound, end
}

// inSpeech reports whether a row of a type goes on a speech after its
// speaker.
func inSpeech(t lex.ElementType) bool {
	switch t {
	case lex.TypeDialog, lex.TypeParen, lex.TypeLyrics:
		return true
	}
	return false
}

// fitsAPage reports whether a row of a shot and its sound fits on a page
// of its own: a taller one is not side by side.
func (t *Tree) fitsAPage(shot, sound lex.Screenplay) bool {
	_, h := t.PDF.GetPageSize()
	_, foot := t.PDF.GetAutoPageBreak()
	_, top, _, _ := t.PDF.GetMargins()
	lines := int((h - foot - top - 2*lineHeight + 1e-6) / lineHeight) // (room for a CONTINUED)
	return max(t.sideHeight(shot), t.sideHeight(sound)) <= lines
}

// sideHeight is how many lines a column of a row side by side takes:
// with a third column (rules.Set.SideNotes), the taller of the speeches
// and the transitions after them, which print beside them.
func (t *Tree) sideHeight(rows []lex.Line) int {
	var n [2]int
	for _, r := range rows {
		f, text, w := t.sideCell(r)
		n[t.sideColumn(r)] += t.lines(f, text, w)
	}
	return max(n[0], n[1])
}

// sideColumn is 1 for a row of the third column of a row side by side
// (a transition, with rules.Set.SideNotes), else 0.
func (t *Tree) sideColumn(r lex.Line) int {
	if r.Type == lex.TypeTrans && t.Rules.SideNotes() {
		return 1
	}
	return 0
}

// sideCell is where a line of a row side by side prints: its format
// (turned when it reads right to left), its text as printed (prefix and
// postfix), and its width, from the format's left margin to its right.
func (t *Tree) sideCell(line lex.Line) (rules.Format, string, float64) {
	f, text := t.format(line.Type, line.Contents)
	f = t.directed(f, text)
	pageWidth, _ := t.PDF.GetPageSize()
	return f, text, pageWidth - f.Left - f.Right
}

// sideBySideHeaders are the VIDEO and AUDIO over the columns of an AV
// script's pages (above the text, in the top margin): at the shots' and
// the speeches' left margins (and the cell margin their text is drawn
// with), bold and underlined; the set's own (rules.Set.SideHeadings),
// a third over the transitions'.
func (t *Tree) sideBySideHeaders(cell float64) {
	if !t.Rules.SideBySide() {
		return
	}
	_, top, _, _ := t.PDF.GetMargins()
	y := top - 1.75*lineHeight
	keys := []lex.ElementType{lex.TypeAction, lex.TypeDialog, lex.TypeTrans}
	for i, text := range t.Rules.SideHeadings() {
		if i >= len(keys) || text == "" {
			continue
		}
		h := struct {
			key  lex.ElementType
			text string
		}{keys[i], text}
		f := t.Rules.Get(h.key)
		fontName, _ := t.Fonts.font(f.Font, h.text)
		pageFont(t.PDF, fontName, f.Size)
		t.PDF.SetFont(fontName, "BU", f.Size)
		t.PDF.SetXY(f.Left+cell, y)
		t.PDF.CellFormat(t.PDF.GetStringWidth(h.text), lineHeight, h.text, "", 0, "L", false, 0, "")
	}
}

// sideRowFits starts a new page for a row of a shot and its sound that
// does not fit on what is left of this one (with the pagination off,
// which keeps it whole otherwise): a row is never split, its two columns
// printed from the same line.
func (t *Tree) sideRowFits(shot, sound []lex.Line) {
	if !t.atTop() && max(t.sideHeight(shot), t.sideHeight(sound)) > t.room() {
		t.breaking(true, 0)
		t.PDF.AddPage()
	}
}

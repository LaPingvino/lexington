package fountain

import (
	"strings"

	"github.com/LaPingvino/lexington/lex"
	"github.com/LaPingvino/lexington/rules"
)

// RowEdit is a change to a Fountain text by its lines: lines [From, To)
// (counted from 0) become the rows Rows, written as Fountain.
type RowEdit struct {
	From, To int
	Rows     lex.Screenplay
}

// Splice is text with the edits made (in order, none overlapping), every
// other line as it was, byte for byte: what a program that keeps the
// writer's own text needs from a change it made to the rows it read
// (package fix). The rows are written with the force marks that make
// them read as what they are where they now stand, and no more: each
// with its mark first, then the marks the reading lang does not need
// taken off again, as Write does (minimalMarks). The line counts of the
// edits stay as SplicedLines says.
func Splice(text string, lang rules.Language, edits []RowEdit) string {
	if len(edits) == 0 {
		return text
	}
	old := strings.Split(text, "\n")
	var out []string
	var marks []forceMark
	at := 0
	for _, e := range edits {
		out = append(out, old[at:e.From]...)
		for _, r := range e.Rows {
			lines, mark, kept := RowLines(r)
			if mark > 0 {
				marks = append(marks, forceMark{line: len(out), n: mark, kept: kept})
			}
			out = append(out, lines...)
		}
		at = e.To
	}
	out = append(out, old[at:]...)
	return minimalMarks(strings.Join(out, "\n"), marks, lang)
}

// SplicedLines are the number of lines the rows take as Splice writes
// them.
func SplicedLines(rows lex.Screenplay) int {
	n := 0
	for _, r := range rows {
		lines, _, _ := RowLines(r)
		n += len(lines)
	}
	return n
}

// RowLines is a row as Fountain lines, forced: with the mark that makes
// it read as its element anywhere (". " of a heading, "@" of a cue, "!"
// of action, "> " of a transition, "~" of lyrics), and that mark's
// length in bytes (0 for none: dialogue, a parenthetical, a centred
// line, which has its > < whatever stands around it); kept, a mark that
// stays even where the reading does without it (a cue in a script
// without capitals, as Write keeps it).
func RowLines(r lex.Line) (lines []string, mark int, kept bool) {
	c := r.Contents
	m := ""
	switch r.Type {
	case lex.TypeScene:
		m = "."
	case lex.TypeSpeaker:
		m = "@"
		name, _, _ := strings.Cut(lex.StripNotes(c), "(")
		own, _, _ := strings.Cut(name, "（")
		kept = caseless(own)
	case lex.TypeAction:
		m = "!"
	case lex.TypeTrans:
		m = "> "
	case lex.TypeLyrics:
		m = "~"
	case lex.TypeCenter:
		c = ">" + strings.TrimSpace(c) + "<"
	case lex.TypeSynopsis:
		c = "= " + strings.TrimSpace(c)
	case lex.TypeNewPage:
		c = "==="
	case lex.TypeEmpty:
		c = ""
	case lex.TypeDialog:
		if strings.TrimSpace(c) == "" {
			c = "  " // a blank line within a speech
		}
	}
	lines = strings.Split(m+c, "\n")
	return lines, len(m), kept
}

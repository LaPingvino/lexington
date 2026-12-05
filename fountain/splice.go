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
// taken off again, as Write does (minimalMarks). A cue or a heading
// that would stand right under a speech gets a blank line before it, as
// Write gives it (within a speech its @ or . is text).
func Splice(text string, lang rules.Language, edits []RowEdit) string {
	out, _ := SpliceLines(text, lang, edits)
	return out
}

// SpliceLines is Splice, with the number of lines each edit's rows take
// in the text it is (a blank line put before a cue or a heading counted
// with its rows).
func SpliceLines(text string, lang rules.Language, edits []RowEdit) (string, []int) {
	if len(edits) == 0 {
		return text, nil
	}
	old := strings.Split(text, "\n")
	var out []string
	var marks []forceMark
	counts := make([]int, len(edits))
	at := 0
	for k, e := range edits {
		out = append(out, old[at:e.From]...)
		start := len(out)
		speech := unknown // whether the rows so far leave a speech going
		for _, r := range e.Rows {
			lines, mark, kept := RowLines(r)
			if r.Type == lex.TypeSpeaker || r.Type == lex.TypeScene {
				if speech == unknown { // as the text before the edit leaves it
					speech = no
					if start > 0 && inSpeechAfter(lang, strings.Join(append(out[:len(out):len(out)], lines[0]), "\n"), start-1) {
						speech = yes
					}
				}
				if speech == yes {
					out = append(out, "")
				}
			}
			speech = speechAfter(speech, r.Type)
			if mark > 0 {
				marks = append(marks, forceMark{line: len(out), n: mark, kept: kept})
			}
			out = append(out, lines...)
		}
		counts[k] = len(out) - start
		at = e.To
	}
	out = append(out, old[at:]...)
	return minimalMarks(strings.Join(out, "\n"), marks, lang), counts
}

// whether a speech goes on: unknown, as before the rows
const (
	unknown = iota
	no
	yes
)

// speechAfter is whether a speech goes on after a row of type t, speech
// before it: a cue, dialogue and a parenthetical are a speech's; a
// lyric, a note, a boneyard and dual dialogue's marks leave it as it
// was (as the reading does: updateDialogueContext); anything else ends
// it.
func speechAfter(speech int, t string) int {
	switch t {
	case lex.TypeSpeaker, lex.TypeDialog, lex.TypeParen:
		return yes
	case lex.TypeLyrics, lex.TypeNote, TypeBoneyard, lex.TypeDualOpen, lex.TypeDualClose:
		return speech
	}
	return no
}

// known is speech as unknown, no or yes.
func known(speech bool) int {
	if speech {
		return yes
	}
	return no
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

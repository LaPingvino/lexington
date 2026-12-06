package lex

import "strings"

// A format with notes but no boneyard of its own (Final Draft, Fade In
// and OSF, Trelby, Celtx) keeps Fountain's boneyard as a note at its
// place, its text the boneyard as it is, /* … */ and all: the other
// program shows it as a note, and a note whose text is a /* … */ block
// reads back as that boneyard (NoteBlocks).

// EndBlockOpens are the first lines of Accolade's end blocks
// (fountain.EndBlockNames and its notes block, "/* Notes") and the start
// of the language line ("/* Language: eo */"): what Accolade keeps with a
// script in the boneyard at its end, which is its own data, not the
// script's boneyard. A format whose notes would show them (Final Draft,
// OSF, Trelby, Celtx) leaves them out (IsEndBlock); fountain's tests
// keep the two lists alike.
var EndBlockOpens = []string{"/* Source", "/* Adaptation", "/* Production", "/* Characters", "/* Fix-Up", "/* Notes",
	"/* Language: "}

// IsEndBlock tells whether a boneyard (its text, its lines) is one of
// Accolade's end blocks or the language line (EndBlockOpens).
func IsEndBlock(text string) bool {
	first, _, _ := strings.Cut(strings.TrimSpace(text), "\n")
	first = strings.TrimSpace(first)
	for _, o := range EndBlockOpens {
		if first == o || strings.HasSuffix(o, " ") && strings.HasPrefix(first, o) {
			return true
		}
	}
	return false
}

// IsBoneyardText tells whether a text is a boneyard block: from "/*" to
// "*/".
func IsBoneyardText(text string) bool {
	t := strings.TrimSpace(text)
	return len(t) >= 4 && strings.HasPrefix(t, "/*") && strings.HasSuffix(t, "*/")
}

// HasBoneyard tells whether a note's text holds a boneyard block: a run
// of its lines from one starting with "/*" to one ending with "*/".
func HasBoneyard(note string) bool {
	blocks := NoteBlocks(note)
	return len(blocks) > 1 || len(blocks) == 1 && blocks[0][0].Type == TypeBoneyard
}

// NoteBlocks are a note's text (without its brackets) as the rows it
// stands for, a block each: its boneyard blocks (a run of its lines from
// one starting with "/*" to one ending with "*/") boneyard rows, a line
// each, as Fountain's parser has them; the lines around them a line of
// notes. A note without a boneyard is one block, its line of notes.
func NoteBlocks(note string) []Screenplay {
	lines := strings.Split(strings.TrimSpace(note), "\n")
	var out []Screenplay
	var rest []string
	flush := func() {
		if t := strings.TrimSpace(strings.Join(rest, "\n")); t != "" {
			out = append(out, Screenplay{{Type: TypeNote, Contents: NoteText(t)}})
		}
		rest = nil
	}
	for i := 0; i < len(lines); i++ {
		if !strings.HasPrefix(strings.TrimSpace(lines[i]), "/*") {
			rest = append(rest, lines[i])
			continue
		}
		end := i
		for end < len(lines) && !strings.HasSuffix(strings.TrimSpace(lines[end]), "*/") {
			end++
		}
		if end == len(lines) || !IsBoneyardText(strings.Join(lines[i:end+1], "\n")) {
			rest = append(rest, lines[i]) // not closed: a note's text
			continue
		}
		flush()
		var bones Screenplay
		for _, l := range lines[i : end+1] {
			bones = append(bones, Line{Type: TypeBoneyard, Contents: strings.TrimRight(l, " \t")})
		}
		out = append(out, bones)
		i = end
	}
	flush()
	return out
}

// NoteLineRows are a line of notes (TypeNote) as the rows it stands for,
// the boneyard in its notes as boneyard (NoteBlocks), a blank row between
// blocks; nil when it holds no boneyard.
func NoteLineRows(l Line) Screenplay {
	notes := Notes(l.Contents)
	if !IsNoteLine(l) || !strings.Contains(l.Contents, "/*") {
		return nil
	}
	any := false
	for _, n := range notes {
		any = any || HasBoneyard(n)
	}
	if !any {
		return nil
	}
	var out Screenplay
	for _, n := range notes {
		for _, b := range NoteBlocks(n) {
			if len(out) > 0 {
				out = append(out, Line{Type: TypeEmpty})
			}
			for _, r := range b {
				r.Revision = l.Revision
				out = append(out, r)
			}
		}
	}
	return out
}

// SplitRows are a row's text split at its line breaks, those inside a
// note ([[…]]) left in it: the rows of a paragraph read with its lines.
func SplitRows(text string) []string {
	var out []string
	depth, from := 0, 0
	for i := 0; i < len(text); i++ {
		switch {
		case strings.HasPrefix(text[i:], "[[") && (i == 0 || text[i-1] != '\\'):
			depth++
			i++
		case strings.HasPrefix(text[i:], "]]") && depth > 0:
			depth--
			i++
		case text[i] == '\n' && depth == 0:
			out = append(out, text[from:i])
			from = i + 1
		}
	}
	return append(out, text[from:])
}

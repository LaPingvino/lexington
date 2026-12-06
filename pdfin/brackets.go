package pdfin

import (
	"strings"

	"github.com/LaPingvino/lexington/lex"
)

// Double brackets the page prints ("[[SFX: a door slams]]") are text, as
// printed: the reader escapes them ("\[[", lex.NoteOpen), so that they
// are no Fountain note, which no output would print. That they were
// meant as a note is a doubt (lex.DoubtBrackets), its alternative the
// note.

// escapeBrackets escapes the double brackets the pages' lines print.
func escapeBrackets(pages [][]line) {
	for _, p := range pages {
		for k := range p {
			for r := range p[k].Runs {
				p[k].Runs[r].Text = lex.EscapeNotes(p[k].Runs[r].Text)
			}
		}
	}
}

// bracketDoubts records on each row of s with printed double brackets
// closed on the row ("\[[…]]") a doubt that they are a note.
func bracketDoubts(s lex.Screenplay, ds doubts) {
	for k, r := range s {
		for _, p := range printedBrackets(r.Contents) {
			text := r.Contents[p[0]:p[1]]
			ds.add(k, lex.Doubt{Kind: lex.DoubtBrackets, Reason: "printed in double brackets, as a note is written",
				Reading: text, Alternatives: []string{text[1:]}})
		}
	}
}

// printedBrackets are where text has printed double brackets ("\[[",
// lex.NoteOpen) closed after them ("]]", before a line ends): each
// text[p[0]:p[1]] is "\[[…]]".
func printedBrackets(text string) [][2]int {
	var out [][2]int
	for i := 0; ; {
		at := strings.Index(text[i:], `\[[`)
		if at < 0 {
			return out
		}
		at += i
		end := strings.Index(text[at+3:], "]]")
		if end < 0 {
			return out
		}
		end += at + 5
		if strings.Contains(text[at:end], "\n") || strings.Contains(text[at+3:end-2], "[[") {
			i = at + 3
			continue
		}
		out = append(out, [2]int{at, end})
		i = end
	}
}

package lex

import (
	"slices"
	"strings"
	"unicode"
)

// Run is a piece of a paragraph as a program that styles its text by
// runs keeps it (Final Draft, Fade In, KIT Scenarist): its text and
// emphasis, or a note, written as Fountain has it ([[…]]).
type Run struct {
	Span
	Note bool
}

// FountainRuns is runs as Fountain text that reads back as them
// (Emphasis), with as few markers escaped as will do. Emphasis Fountain
// cannot write as it is (part of a word underlined, styles switching
// inside a word) is left out run by run, as far as it must be; the rest
// is kept. Notes stay where they are among the text; the runs' text is
// printed, so a "[[" in it is escaped ("\[[", NoteOpen), as is one
// split over two runs.
func FountainRuns(runs []Run) string {
	return fountainRuns(runs, true)
}

// fountainRuns is FountainRuns, the double brackets in the runs' text
// escaped only if printed (else they are notes, as Emphasis left them in
// its spans).
func fountainRuns(runs []Run, printed bool) string {
	runs = joinRuns(runs)
	escape := func(s string) string { return s }
	if printed {
		escape = EscapeNotes
	}
	text := fountainText(runs, escape)
	if text != "" || RunsText(runs) == "" {
		return text
	}
	kept := slices.Clone(runs)
	for i := range kept {
		if kept[i].Note || (!kept[i].Bold && !kept[i].Italic && !kept[i].Underline) {
			continue
		}
		try := slices.Clone(kept)
		for j := i + 1; j < len(try); j++ {
			if !try[j].Note {
				try[j].Bold, try[j].Italic, try[j].Underline = false, false, false
			}
		}
		if fountainText(try, escape) == "" {
			kept[i].Bold, kept[i].Italic, kept[i].Underline = false, false, false
		}
	}
	if text = fountainText(kept, escape); text == "" { // cannot be: plain text escaped reads as itself
		text = markup(kept, "*_", escape)
	}
	return text
}

// joinRuns are runs with each text run joined to the one before it when
// they look alike, so that a "[[" split over them is one (their markup
// is the same).
func joinRuns(runs []Run) []Run {
	var out []Run
	for _, r := range runs {
		if n := len(out); n > 0 && !r.Note && !out[n-1].Note && out[n-1].SameStyle(r.Span) {
			out[n-1].Text += r.Text
			continue
		}
		out = append(out, r)
	}
	return out
}

// fountainText is the runs as Fountain that reads back as them, with as
// few markers escaped as will do, the text's double brackets by
// brackets; "" if there is none.
func fountainText(runs []Run, brackets func(string) string) string {
	for _, escape := range []string{"", "*", "_", "*_"} {
		if s := markup(runs, escape, brackets); same(Emphasis(StripNotes(s)), runs) {
			return s
		}
	}
	return ""
}

// markers are Fountain's emphasis markers, in the order they open.
var markers = []struct {
	marker string
	on     func(Span) bool
}{
	{"_", func(s Span) bool { return s.Underline }},
	{"**", func(s Span) bool { return s.Bold }},
	{"*", func(s Span) bool { return s.Italic }},
}

// markup writes runs with Fountain's emphasis markers, escaping the ones
// in their text that are in escape ("*", "_", "*_"), and their double
// brackets by brackets. A marker opens and closes where the style
// changes, next to the text: the spaces around a change are outside it.
func markup(runs []Run, escape string, brackets func(string) string) string {
	var w marking
	for i, t := range runs {
		if t.Note {
			next := RunsText(runs[i+1:])
			w.note(t.Text, next == "" || unicode.IsSpace([]rune(next)[0]))
			continue
		}
		text := brackets(t.Text)
		for _, m := range escape {
			text = strings.ReplaceAll(text, string(m), `\`+string(m))
		}
		w.text(t.Span, text)
	}
	w.change(Span{})
	w.b.WriteString(w.space)
	return w.b.String()
}

// marking is markup's text so far.
type marking struct {
	b     strings.Builder
	open  []int  // markers open, in order
	space string // spaces not yet written
	bare  bool   // some of them are not underlined (an underline would show under them)
}

// change closes and opens the markers for text in style s after it.
func (w *marking) change(s Span) {
	keep := 0 // the markers open that stay open: up to the first that does not
	for keep < len(w.open) && markers[w.open[keep]].on(s) && (!w.bare || markers[w.open[keep]].marker != "_") {
		keep++
	}
	for i := len(w.open) - 1; i >= keep; i-- {
		w.b.WriteString(markers[w.open[i]].marker)
	}
	w.open = w.open[:keep]
	w.b.WriteString(w.space)
	w.space, w.bare = "", false
	for m := range markers {
		if markers[m].on(s) && !slices.Contains(w.open, m) {
			w.b.WriteString(markers[m].marker)
			w.open = append(w.open, m)
		}
	}
}

// note writes a note: with no space after it (spaced: what follows starts
// with one, or nothing does), before the spaces in front of it, so that
// the text without it keeps them ("Rain[[note]] falls.").
func (w *marking) note(text string, spaced bool) {
	if spaced {
		w.b.WriteString(w.space + text)
		w.space = ""
		return
	}
	w.b.WriteString(text)
}

// text writes a run's text, escaped, in style s: its spaces at the ends
// outside the markers.
func (w *marking) text(s Span, text string) {
	content := strings.TrimSpace(text)
	if content == "" {
		w.space += text
		w.bare = w.bare || !s.Underline
		return
	}
	lead := text[:strings.Index(text, content)]
	trail := text[len(lead)+len(content):]
	w.space += lead
	w.bare = w.bare || lead != "" && !s.Underline
	w.change(s)
	w.b.WriteString(content)
	w.space, w.bare = trail, trail != "" && !s.Underline
}

// RunsText is the text of the first of runs that is not a note.
func RunsText(runs []Run) string {
	for _, t := range runs {
		if !t.Note && t.Text != "" {
			return t.Text
		}
	}
	return ""
}

// same reports whether spans read from Fountain are the runs' text and
// styles (notes aside; spaces have no style that shows).
func same(spans []Span, runs []Run) bool {
	var want []Span
	for _, t := range runs {
		if !t.Note {
			want = append(want, t.Span)
		}
	}
	return slices.Equal(styledRunes(spans), styledRunes(want))
}

// styledRune is a character and its style, none for a space.
type styledRune struct {
	r                       rune
	bold, italic, underline bool
}

func styledRunes(spans []Span) []styledRune {
	var out []styledRune
	for _, s := range spans {
		for _, r := range s.Text {
			if unicode.IsSpace(r) {
				out = append(out, styledRune{r: r})
			} else {
				out = append(out, styledRune{r, s.Bold, s.Italic, s.Underline})
			}
		}
	}
	return out
}

// SameRuns reports whether spans read from Fountain are the runs' text
// and styles (notes aside; spaces have no style that shows).
func SameRuns(spans []Span, runs []Run) bool { return same(spans, runs) }

// SameStyled reports whether two texts' spans are the same characters in
// the same styles (spaces have no style that shows).
func SameStyled(a, b []Span) bool { return slices.Equal(styledRunes(a), styledRunes(b)) }

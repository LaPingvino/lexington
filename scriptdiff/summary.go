// SPDX-License-Identifier: MIT OR GPL-3.0-or-later

package scriptdiff

import (
	"strings"
	"unicode"
)

// A row's change in a phrase (Joop 2026-12-06: "the word diff mechanics
// enable generating useful comments for the status bar"): what Compare
// says of the row in front, a screen reader reads with it, and a step
// through the differences says at each stop. Summarize tells what kind
// of change it is and its words; the interface says it in its language.

// SummaryKind is what a row's change is.
type SummaryKind int

const (
	SumSame        SummaryKind = iota // no change
	SumCase                           // only letters' case
	SumPunctuation                    // only punctuation (quotes, dashes, …)
	SumSpacing                        // only spaces and line breaks
	SumForm                           // only form otherwise (notes, numbers, emphasis, several of these)
	SumReplaced                       // Old became New (one stretch of words)
	SumWordsAdded                     // New added (one stretch), Added words
	SumWordsCut                       // Old cut (one stretch), Removed words
	SumRewritten                      // Removed words cut and Added added, in Stretches places
	SumCut                            // the element cut, Removed words
	SumNew                            // the element new, Added words
	SumMoved                          // the element moved (cut here and added elsewhere, or the other way)
)

// Summary is a row's change, to be said in a phrase.
type Summary struct {
	Kind           SummaryKind
	Old, New       string // the words (a Replaced, WordsAdded or WordsCut's), at most maxSumWords
	Removed, Added int    // how many words
	Stretches      int    // how many places changed (Rewritten)
	Piece          Piece  // the row is a piece of an element the other has whole
}

// maxSumWords is as many words as a summary quotes: past them, the
// first ones and "…".
const maxSumWords = 8

// Summarize is a row's change, from its words.
func Summarize(r Row) Summary {
	s := Summary{Piece: r.Piece}
	switch {
	case r.Kind == Removed:
		s.Kind, s.Removed = SumCut, len(words(r.Old))
		if r.Moved {
			s.Kind = SumMoved
		}
		return s
	case r.Kind == Added:
		s.Kind, s.Added = SumNew, len(words(r.New))
		if r.Moved {
			s.Kind = SumMoved
		}
		return s
	case r.Old == r.New:
		return s
	case strings.Join(strings.Fields(r.Old), " ") == strings.Join(strings.Fields(r.New), " "):
		s.Kind = SumSpacing
		return s
	case strings.ToLower(r.Old) == strings.ToLower(r.New):
		s.Kind = SumCase
		return s
	case equal(words(r.Old), words(r.New)) && !strings.Contains(r.Old+r.New, "[["):
		s.Kind = SumPunctuation
		return s
	case r.Kind == Same:
		s.Kind = SumForm
		return s
	}
	ws := r.Words
	if ws == nil {
		ws = Words(r.Old, r.New)
	}
	// the stretches of change: a run of cut and added words between the same
	var old, new []string
	var cut, added strings.Builder
	stretch := false
	for _, w := range ws {
		switch w.Kind {
		case Same:
			if strings.TrimSpace(w.Text) == "" && stretch { // a space between two changes: one stretch
				cut.WriteString(w.Text)
				added.WriteString(w.Text)
				continue
			}
			{
				if stretch {
					s.Stretches++
					old, new = append(old, cut.String()), append(new, added.String())
					cut.Reset()
					added.Reset()
				}
				stretch = false
			}
		case Removed:
			cut.WriteString(w.Text)
			stretch = true
		case Added:
			added.WriteString(w.Text)
			stretch = true
		}
	}
	if stretch {
		s.Stretches++
		old, new = append(old, cut.String()), append(new, added.String())
	}
	for x := range old {
		s.Removed += len(words(old[x]))
		s.Added += len(words(new[x]))
	}
	if s.Stretches != 1 {
		s.Kind = SumRewritten
		return s
	}
	s.Old, s.New = quote(old[0]), quote(new[0])
	switch {
	case s.Old == "" && s.New == "":
		s.Kind = SumPunctuation
	case s.Old == "":
		s.Kind = SumWordsAdded
	case s.New == "":
		s.Kind = SumWordsCut
	default:
		s.Kind = SumReplaced
	}
	return s
}

// quote is a stretch's words as quoted: its spaces trimmed, at most
// maxSumWords words; "" if it has none (punctuation only).
func quote(t string) string {
	t = strings.Join(strings.Fields(t), " ")
	if strings.IndexFunc(t, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }) < 0 {
		return ""
	}
	if f := strings.Fields(t); len(f) > maxSumWords {
		t = strings.Join(f[:maxSumWords], " ") + "…"
	}
	return t
}

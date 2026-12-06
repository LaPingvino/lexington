package lex

import (
	"bytes"
	"errors"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// An importer's doubts: where a reader of another format (pdfin) chose
// one reading of a line among others it could not rule out, it says so
// in a note on the line, for the writer to decide (Accolade lists them;
// accepting an alternative is an ordinary edit). The note is a Fountain
// note, one line:
//
//	[[import KIND: REASON — "READING" → "ALT" | "ALT"]]
//	[[import KIND/SCOPE: REASON — rows "READING" → "ALT" | "ALT"]]
//
// KIND is a stable key (the Doubt* constants), SCOPE (optional) narrows
// it to a group of like doubts (Group), REASON is a few plain words.
// READING and each ALT are Go-quoted strings (strconv.Quote, with "]]"
// and "[[" written "]\x5d" and "[\x5b", so that no note ends or opens
// inside one). Two forms:
//
//   - text: READING is the text right before the note (a space between
//     them or not; it may reach back over line ends). Taking ALT
//     replaces it, and the note goes ("jews [[import …]]" is "Jews").
//   - rows: READING is the rows from the note's own on, in .lex form
//     ("speaker: BIZIMA\nparen: (in English)"), wherever the note stands
//     on the first; ALT the rows they become. A cue a second speaker of
//     dual dialogue has ends with " ^". Taking ALT puts its rows in
//     their place, written as Fountain (fountain.ApplyDoubt).

// The kinds of doubt pdfin records (and, the last two, fountain finds).
const (
	// DoubtProperNoun: a word in small capitals, read in lower case (small
	// caps hide the case), that may be a name: "jews" or "Jews".
	DoubtProperNoun = "proper-noun"
	// DoubtSentenceCase: a word in small capitals at a sentence's start
	// (or a speech's), read in lower case as typed: it may take a
	// capital.
	DoubtSentenceCase = "sentence-case"
	// DoubtLabels: two short parentheticals over a speech's two columns,
	// read as the names' extensions or as the speeches' openers.
	DoubtLabels = "labels"
	// DoubtHeading: a centred line in capitals with no speech under it,
	// read as a heading where it may be a name.
	DoubtHeading = "heading"
	// DoubtTwoSpeakers: one name over two columns ("ANNA AND BEN"), read
	// as one speaker twice where it may be two.
	DoubtTwoSpeakers = "two-speakers"
	// DoubtPageJoin: a paragraph a page break may have cut in two.
	DoubtPageJoin = "page-join"
	// DoubtNameVariant: a name used once or twice, a letter off a name
	// used often (a typo: "FURHMANN" for "FUHRMANN").
	DoubtNameVariant = "name-variant"
	// DoubtParenCase: a parenthetical read as typed ("(In German)"), where
	// the script shows parentheticals in capitals (small caps) and the
	// typist's case is not the standard's: lower case, names and the
	// pronoun I kept ("(in German)"), the first alternative; the capitals
	// the script shows a second, where most of its parentheticals show
	// them. Scope: "dual-columns" (in a speech's two columns) or
	// "speeches".
	DoubtParenCase = "paren-case"
	// DoubtOpenerBoth: an opening parenthetical centred over a speech's
	// two columns, given to both sides; it may be the left one's only.
	DoubtOpenerBoth = "opener-both"
	// DoubtWrapJoin: a heading's line full to the margin and the line
	// under it kept apart, where the second may be the first's wrapped
	// rest; the alternative is the two as one heading.
	DoubtWrapJoin = "wrap-join"
	// DoubtParenOpen: a parenthetical never closed: it may go on in the
	// row after it, or end where it does.
	DoubtParenOpen = "paren-open"
	// DoubtBrackets: text the page prints in double brackets ("[[SFX: a
	// door slams]]"), read as printed text ("\[[", NoteOpen); the
	// alternative is the note Fountain writes so, which is not printed.
	DoubtBrackets = "brackets"
	// DoubtNoteText: a note a writer may have meant as printed text, a
	// sound or music cue ("[[SFX: a door slams]]"); the alternative is
	// the text escaped, printed ("\[[SFX: a door slams]]").
	// fountain.NotesMeantPrinted finds them.
	DoubtNoteText = "note-text"
	// DoubtLoose: a line Lexington before 1.19 read otherwise than the
	// Fountain spec does; the alternative is the line as
	// fountain.KeepLoose writes it, so that the spec reads it as the old
	// reading did. Scope: the old reading's element and the spec's,
	// "scene>action". fountain.LoosePlaces finds them.
	DoubtLoose = "loose-reading"
)

// Doubt is one reading in doubt.
type Doubt struct {
	// Line is where the note is: in a Screenplay, the row's index; read
	// from Fountain text (fountain.Doubts), its line, counted from 1.
	Line int
	// At is the note's place in the Fountain text, in bytes (its "[["),
	// and End where it ends (after its "]]"); 0 when not read from text.
	// End == At (not 0): a doubt found in the text and not noted in it
	// (fountain.LoosePlaces, fountain.NotesMeantPrinted), its reading
	// ending at At, where fountain.NoteDoubts writes its note.
	At, End int
	// Kind is the doubt's key (DoubtProperNoun, ...), and Scope what
	// sets a group of its kind apart ("dual-columns"; "" none: see Group).
	Kind, Scope string
	// Reason is in plain words why the reading is in doubt.
	Reason string
	// Rows: the reading and the alternatives are rows (see above), not
	// text.
	Rows bool
	// Reading is what was chosen: the text right before the note, or the
	// rows from the note's on.
	Reading string
	// Alternatives are the other readings, each the exact replacement
	// for Reading it stands for.
	Alternatives []string
}

// notePrefix starts an import note's inside.
const notePrefix = "import "

// Note is the doubt as its note's inside (what goes between "[[" and
// "]]").
func (d Doubt) Note() string {
	var b strings.Builder
	b.WriteString(notePrefix + d.Kind)
	if d.Scope != "" {
		b.WriteString("/" + d.Scope)
	}
	b.WriteString(": " + cleanReason(d.Reason) + " — ")
	if d.Rows {
		b.WriteString("rows ")
	}
	b.WriteString(quoteNote(d.Reading))
	for k, a := range d.Alternatives {
		if k == 0 {
			b.WriteString(" → ")
		} else {
			b.WriteString(" | ")
		}
		b.WriteString(quoteNote(a))
	}
	return b.String()
}

// cleanReason keeps a reason on one line, out of the note's syntax.
func cleanReason(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	return strings.NewReplacer("—", "-", "[[", "[ [", "]]", "] ]").Replace(s)
}

// quoteNote is s quoted, with nothing in it that ends or opens a note.
func quoteNote(s string) string {
	return strings.NewReplacer("]]", `]\x5d`, "[[", `[\x5b`).Replace(strconv.Quote(s))
}

// ErrNoDoubt: a note that is no import note, or not one written right.
var ErrNoDoubt = errors.New("not an import note")

// ParseDoubt reads a note's inside (without "[[" and "]]") as a doubt:
// ErrNoDoubt when it is none. Line, At and End are left 0.
func ParseDoubt(note string) (Doubt, error) {
	rest, ok := strings.CutPrefix(strings.TrimSpace(note), notePrefix)
	if !ok {
		return Doubt{}, ErrNoDoubt
	}
	var d Doubt
	d.Kind, rest, ok = strings.Cut(rest, ": ")
	if !ok || d.Kind == "" || strings.ContainsAny(d.Kind, " \n") {
		return Doubt{}, ErrNoDoubt
	}
	d.Kind, d.Scope, _ = strings.Cut(d.Kind, "/")
	d.Reason, rest, ok = strings.Cut(rest, " — ")
	if !ok {
		return Doubt{}, ErrNoDoubt
	}
	rest, d.Rows = strings.CutPrefix(rest, "rows ")
	var err error
	if d.Reading, rest, err = unquoteNote(rest); err != nil {
		return Doubt{}, ErrNoDoubt
	}
	for sep := " → "; rest != ""; sep = " | " {
		if rest, ok = strings.CutPrefix(rest, sep); !ok {
			return Doubt{}, ErrNoDoubt
		}
		var a string
		if a, rest, err = unquoteNote(rest); err != nil {
			return Doubt{}, ErrNoDoubt
		}
		d.Alternatives = append(d.Alternatives, a)
	}
	if len(d.Alternatives) == 0 {
		return Doubt{}, ErrNoDoubt
	}
	return d, nil
}

// unquoteNote reads the quoted string s starts with, and what is after
// it.
func unquoteNote(s string) (string, string, error) {
	q, err := strconv.QuotedPrefix(s)
	if err != nil {
		return "", "", err
	}
	u, err := strconv.Unquote(q)
	return u, s[len(q):], err
}

// IsDoubtNote: the note's inside (without its brackets) is an import
// note's.
func IsDoubtNote(note string) bool {
	return strings.HasPrefix(strings.TrimSpace(note), notePrefix)
}

// DoubtRows are a rows doubt's reading or alternative as rows (lex.Parse
// of its .lex form).
func DoubtRows(s string) Screenplay {
	return Parse(strings.NewReader(s))
}

// RowsText is rows in .lex form, for a rows doubt's reading or
// alternative (without the last line's end).
func RowsText(rows Screenplay) string {
	var b bytes.Buffer
	_ = (&LexWriter{}).Write(&b, rows) //nolint:errcheck // a bytes.Buffer never fails a write
	return strings.TrimSuffix(b.String(), "\n")
}

// Group is the key of the doubts like this one, that a program may offer
// to take together (each one still taken or left on its own): its kind
// and its scope, or for a word's doubt the word ("proper-noun/jews",
// "name-variant/FURHMANN"); the kind alone for others.
func (d Doubt) Group() string {
	switch {
	case d.Scope != "":
		return d.Kind + "/" + d.Scope
	case d.Kind == DoubtProperNoun:
		return d.Kind + "/" + strings.ToLower(d.Reading)
	case d.Kind == DoubtNameVariant, d.Kind == DoubtTwoSpeakers:
		return d.Kind + "/" + d.Reading
	}
	return d.Kind
}

// WordAt is where word is in s from byte from on, as a word (no letter
// or digit right before or after it) and not inside a note; -1 if
// nowhere. It is where a word's doubt stands (a proper noun's, a name
// variant's), and where a correction of that word (rules.Correction's
// Word) finds it.
func WordAt(s, word string, from int) int {
	if word == "" {
		return -1
	}
	for from <= len(s) {
		i := strings.Index(s[from:], word)
		if i < 0 {
			return -1
		}
		i += from
		before, _ := utf8.DecodeLastRuneInString(s[:i])
		after, _ := utf8.DecodeRuneInString(s[i+len(word):])
		if !alnum(before) && !alnum(after) && !InNote(s, i) {
			return i
		}
		from = i + 1
	}
	return -1
}

func alnum(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }

package fountain

import (
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/LaPingvino/lexington/lex"
	"github.com/LaPingvino/lexington/rules"
)

// Doubts are the import notes in a Fountain text (lex.Doubt: an
// importer's readings in doubt, pdfin's), in order, each with its line
// (from 1) and its place in the text. A note that starts as one
// ("[[import ") but is not written as one is left out.
func Doubts(text string) []lex.Doubt {
	var out []lex.Doubt
	for i := 0; ; {
		open := strings.Index(text[i:], "[["+"import ")
		if open < 0 {
			return out
		}
		open += i
		if open > 0 && text[open-1] == '\\' { // printed text, no note
			i = open + 2
			continue
		}
		end := strings.Index(text[open+2:], "]]")
		if end < 0 {
			return out
		}
		end += open + 4
		i = end
		d, err := lex.ParseDoubt(text[open+2 : end-2])
		if err != nil {
			continue
		}
		d.Line = 1 + strings.Count(text[:open], "\n")
		d.At, d.End = open, end
		out = append(out, d)
	}
}

// ErrStale: the text where a doubt's note stands is no longer its
// reading (an edit since): the alternative cannot be put in its place.
var ErrStale = errors.New("the text is no longer the note's reading")

// ApplyDoubt is text with the alternative alt (from 0) of the doubt d
// taken in place of its reading, and its note gone; d is one Doubts read
// from this text. A text doubt's reading is replaced as it stands; a
// rows doubt's rows are written anew as Fountain (Splice), the other
// notes they had kept on the first (not other doubts': their readings go
// with the rows). ErrStale when the reading is not
// where the note says. A doubt found in the text and not noted (End ==
// At: LoosePlaces, NotesMeantPrinted) has its reading, ending at At,
// replaced so.
func ApplyDoubt(text string, lang rules.Language, d lex.Doubt, alt int) (string, error) {
	if alt < 0 || alt >= len(d.Alternatives) {
		return "", fmt.Errorf("doubt has no alternative %d", alt)
	}
	if d.At == d.End && d.End > 0 && !d.Rows {
		if !foundAt(text, d) {
			return "", ErrStale
		}
		return text[:d.At-len(d.Reading)] + d.Alternatives[alt] + text[d.At:], nil
	}
	if err := sameNote(text, d); err != nil {
		return "", err
	}
	if d.Rows {
		return applyRows(text, lang, d, d.Alternatives[alt])
	}
	before, after := withoutNote(text, d)
	if !strings.HasSuffix(before, d.Reading) {
		return "", ErrStale
	}
	return before[:len(before)-len(d.Reading)] + d.Alternatives[alt] + after, nil
}

// DropDoubt is text with the doubt's note taken out: its reading kept
// (a doubt not noted, End == At, has none: text as it is).
func DropDoubt(text string, d lex.Doubt) (string, error) {
	if d.At == d.End && d.End > 0 && !d.Rows {
		if !foundAt(text, d) {
			return "", ErrStale
		}
		return text, nil
	}
	if err := sameNote(text, d); err != nil {
		return "", err
	}
	before, after := withoutNote(text, d)
	return before + after, nil
}

// sameNote: the doubt's note is where it says in text.
func sameNote(text string, d lex.Doubt) error {
	if d.At < 0 || d.End > len(text) || d.At+4 > d.End || text[d.At:d.At+2] != "[[" || text[d.End-2:d.End] != "]]" {
		return ErrStale
	}
	got, err := lex.ParseDoubt(text[d.At+2 : d.End-2])
	if err != nil || got.Kind != d.Kind || got.Reading != d.Reading || len(got.Alternatives) != len(d.Alternatives) {
		return ErrStale
	}
	return nil
}

// withoutNote is the text before the doubt's note and after it, the
// space between it and its text gone: the one before it, else (at a
// line's start) the one after it.
func withoutNote(text string, d lex.Doubt) (before, after string) {
	before, after = text[:d.At], text[d.End:]
	if b, ok := strings.CutSuffix(before, " "); ok {
		return b, after
	}
	return before, strings.TrimPrefix(after, " ")
}

// applyRows puts the rows alt in place of the rows doubt d's reading.
func applyRows(text string, lang rules.Language, d lex.Doubt, alt string) (string, error) {
	want := lex.DoubtRows(d.Reading)
	note := text[d.At+2 : d.End-2]
	got := noteRows(ParseLinesIn(lang, strings.NewReader(text)), d.Line, note, len(want))
	if len(got) != len(want) || len(want) == 0 {
		return "", ErrStale
	}
	var kept []string // the other notes on the rows
	for k, r := range got {
		if !sameType(r.Type, want[k].Type) || !strings.EqualFold(rowText(r.Contents), rowText(want[k].Contents)) {
			return "", ErrStale
		}
		for _, n := range lex.Notes(r.Contents) {
			if n != note && !lex.IsDoubtNote(n) { // (another doubt's reading goes with the rows)
				kept = append(kept, "[["+n+"]]")
			}
		}
	}
	repl := lex.DoubtRows(alt)
	if len(kept) > 0 && len(repl) > 0 {
		c, dual := strings.CutSuffix(repl[0].Contents, " ^")
		c += " " + strings.Join(kept, " ")
		if dual {
			c += " ^"
		}
		repl[0].Contents = c
	}
	last := got[len(got)-1]
	from, to := got[0].Source-1, last.Source+strings.Count(last.Contents, "\n")
	return Splice(text, lang, []RowEdit{{From: from, To: to, Rows: repl}}), nil
}

// noteRows are n rows of rows from the one on line with the note
// [[note]] on it (dual dialogue's marks not counted): fewer where rows
// end, none without that row.
func noteRows(rows lex.Screenplay, line int, note string, n int) []lex.Line {
	var got []lex.Line
	for _, r := range rows {
		if r.IsDualDialogueMarker() {
			continue
		}
		if len(got) == 0 && (r.Source != line || !strings.Contains(r.Contents, "[["+note+"]]")) {
			continue
		}
		if got = append(got, r); len(got) == n {
			break
		}
	}
	return got
}

// rowText is a row's text as a rows doubt compares it: without its notes,
// the spaces around it or a second speaker's " ^" (and in any case: a
// centred line is read in capitals).
func rowText(s string) string {
	s = strings.TrimSpace(lex.StripNotes(s))
	return strings.TrimSpace(strings.TrimSuffix(s, "^"))
}

// ApplyDoubts is text with the doubts take names taken, and only those:
// each by its place (Doubt.At, as Doubts reads it from this text) to the
// alternative to take (from 0). A doubt left out keeps its line and its
// note as they are; a group (Doubt.Group) is offered by a program, but
// each of its doubts is taken by itself here. ErrStale names a doubt
// whose reading changed (none is taken then).
func ApplyDoubts(text string, lang rules.Language, take map[int]int) (string, error) {
	ds := Doubts(text)
	byAt := map[int]lex.Doubt{}
	for _, d := range ds {
		byAt[d.At] = d
	}
	ats := make([]int, 0, len(take))
	for at := range take {
		if _, ok := byAt[at]; !ok {
			return "", fmt.Errorf("no import note at %d", at)
		}
		ats = append(ats, at)
	}
	// the last first: what goes before stays where it was
	sort.Sort(sort.Reverse(sort.IntSlice(ats)))
	out := text
	for _, at := range ats {
		d := byAt[at]
		got, err := ApplyDoubt(out, lang, d, take[at])
		if err != nil {
			return "", fmt.Errorf("line %d (%s): %w", d.Line, d.Group(), err)
		}
		out = got
	}
	return out, nil
}

// DoubtGroups are the doubts of a text by their group (Doubt.Group), the
// groups in the order they first come.
func DoubtGroups(ds []lex.Doubt) (keys []string, groups map[string][]lex.Doubt) {
	groups = map[string][]lex.Doubt{}
	for _, d := range ds {
		g := d.Group()
		if _, ok := groups[g]; !ok {
			keys = append(keys, g)
		}
		groups[g] = append(groups[g], d)
	}
	return keys, groups
}

// sameType: a row read as type a is one of type b, as a rows doubt has
// it; a parenthetical not closed reads back as speech.
func sameType(a, b string) bool {
	speech := func(t string) bool { return t == lex.TypeDialog || t == lex.TypeParen }
	return a == b || speech(a) && speech(b)
}

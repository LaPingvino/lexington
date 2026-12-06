package fountain

import (
	"sort"
	"strings"
	"unicode"

	"github.com/LaPingvino/lexington/lex"
	"github.com/LaPingvino/lexington/rules"
)

// Doubts found in a text, not noted in it (lex.Doubt with End == At):
// readings a program may offer to change, as it offers an import note's,
// though no importer wrote a note for them. Each is a text doubt whose
// reading ends at At; ApplyDoubt takes an alternative in its place, and
// NoteDoubts writes them into the text as import notes, for Doubts,
// ApplyDoubts and DropDoubt to take or leave one by one. A doubt applied
// changes the text: the others are found again in what it is then.

// LoosePlaces are the places in text where the reading of Lexington before
// 1.19 (ParseLoose, read with the scene words lang) and the spec's
// (Parse) differ, each a doubt (lex.DoubtLoose) on its line: Reading the
// line as it is, the one alternative the line as KeepLoose writes it
// (with a blank line before it, a force mark, emptied), so that the spec
// reads it as the old reading did. A line of spaces that ended a speech
// is emptied with the line after it in its reading, as it is in the
// alternative (and its note, NoteDoubts, there: on the line of spaces it
// would make that a line of notes); Line is still its own. Its Scope is the element the old
// reading made of the line and the one the spec makes of it, "scene>action"
// (LooseTypes). Taking every alternative is KeepLoose.
func LoosePlaces(text string, scenes []string) []lex.Doubt {
	return LoosePlacesIn(text, rules.Words(scenes))
}

// LoosePlacesIn is LoosePlaces with a language's rules.
func LoosePlacesIn(text string, lang rules.Language) []lex.Doubt {
	lines, want, spec := keepLines(text, lang)
	if lines == nil {
		return nil
	}
	was := strings.Split(text, "\n")
	starts := make([]int, len(was)) // where each line starts in text
	for i := 1; i < len(was); i++ {
		starts[i] = starts[i-1] + len(was[i-1]) + 1
	}
	_, one := rules.ElementWords()
	word := func(t string) string {
		if w, ok := one[t]; ok {
			return w
		}
		if w, ok := looseWords[t]; ok {
			return w
		}
		return t
	}
	var out []lex.Doubt
	for _, p := range keptPlaces(was, lines) {
		old, now := want[p.origin], spec[p.origin]
		last := p.origin - 2 + p.n
		at := starts[last] + len(was[last])
		out = append(out, lex.Doubt{
			Line: p.origin, At: at, End: at, Kind: lex.DoubtLoose, Scope: old + ">" + now,
			Reason:       "Lexington before 1.19 read it as " + word(old) + ", the Fountain spec as " + word(now),
			Reading:      strings.Join(was[p.origin-1:p.origin-1+p.n], "\n"),
			Alternatives: []string{p.text},
		})
	}
	return out
}

// looseWords name in plain words the elements rules.ElementWords leaves
// out.
var looseWords = map[string]string{
	lex.TypeEmpty: "a blank line", lex.TypeNote: "a note", lex.TypeBoneyard: "the boneyard",
}

// LooseTypes are the elements a LoosePlaces doubt's line is read as by
// the old reading (was) and the spec (is); "" for another doubt.
func LooseTypes(d lex.Doubt) (was, is string) {
	if d.Kind != lex.DoubtLoose {
		return "", ""
	}
	was, is, _ = strings.Cut(d.Scope, ">")
	return was, is
}

// NotesMeantPrinted are the notes in text a writer may have meant as
// printed text: a sound or music cue in double brackets ("[[SFX: a door
// slams]]", "[[Music swells]]", "[[THUNDER CRASHES]]"), which Fountain
// reads as a note and prints nowhere. Each is a doubt
// (lex.DoubtNoteText): Reading the note, the alternative it escaped as
// printed text ("\[[SFX: a door slams]]", lex.NoteOpen). A note is the
// writer's choice: these are only offered. Import notes, colors
// (lex.NoteColor) and links to a source (IsSourceLink) are never among
// them.
func NotesMeantPrinted(text string) []lex.Doubt {
	var out []lex.Doubt
	for _, sp := range lex.NoteSpans(text) {
		note := text[sp[0]:sp[1]]
		inside := note[2 : len(note)-2]
		if lex.IsDoubtNote(inside) || lex.NoteColor(note) != "" || IsSourceLink(inside) || !meantPrinted(inside) {
			continue
		}
		out = append(out, lex.Doubt{
			Line: 1 + strings.Count(text[:sp[0]], "\n"), At: sp[1], End: sp[1],
			Kind: lex.DoubtNoteText, Reason: "a note that reads as a sound or music cue, which may be meant printed",
			Reading: note, Alternatives: []string{`\` + note},
		})
	}
	return out
}

// cueWords open a sound or music cue (case aside).
var cueWords = map[string]bool{
	"sfx": true, "fx": true, "sound": true, "sounds": true, "music": true,
	"song": true, "score": true, "noise": true, "noises": true,
}

// meantPrinted: a note's inside reads as a cue meant printed: it opens
// with a cue word ("SFX:", "Music swells"), or is two words or more, all in
// capitals.
func meantPrinted(inside string) bool {
	s := strings.TrimSpace(inside)
	first := strings.FieldsFunc(s, func(r rune) bool { return !unicode.IsLetter(r) })
	if len(first) == 0 {
		return false
	}
	if cueWords[strings.ToLower(first[0])] && strings.HasPrefix(strings.ToLower(s), strings.ToLower(first[0])) {
		return true
	}
	return len(strings.Fields(s)) >= 2 && strings.ToUpper(s) == s && strings.ToLower(s) != s
}

// NoteDoubts is text with the doubts ds found in it (End == At:
// LoosePlaces, NotesMeantPrinted) written into it as import notes, each
// right after its reading, for Doubts to read and ApplyDoubts or
// DropDoubt to take or leave. Other doubts in ds are passed over, and so
// is one whose reading is not where it says.
func NoteDoubts(text string, ds []lex.Doubt) string {
	var put []lex.Doubt
	for _, d := range ds {
		if d.At == d.End && d.End > 0 && !d.Rows && foundAt(text, d) {
			put = append(put, d)
		}
	}
	// the last first: what goes before stays where it was
	sort.SliceStable(put, func(a, b int) bool { return put[a].At > put[b].At })
	for _, d := range put {
		text = text[:d.At] + " [[" + d.Note() + "]]" + text[d.At:]
	}
	return text
}

// foundAt: the found doubt d's reading ends at its place in text.
func foundAt(text string, d lex.Doubt) bool {
	return d.At >= len(d.Reading) && d.At <= len(text) && text[d.At-len(d.Reading):d.At] == d.Reading
}

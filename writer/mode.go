// SPDX-License-Identifier: MIT

package writer

import "fmt"

// Mode is how a writer writes what its format has no place for.
type Mode string

const (
	// Roundtrip (the default, and the zero Mode) keeps it as Fountain's
	// markup in the text (**bold**, BOB ^, > THE END <, ## a section as a
	// note), which Lexington reads back as it was: nothing is lost, but
	// the other program shows the markers as they are.
	Roundtrip Mode = "roundtrip"
	// Roundtrip also keeps the script's boneyard (/* … */), which the
	// formats with notes and no boneyard of their own (Final Draft, Fade
	// In and OSF, Trelby, Celtx) have as a note at its place, /* … */ and
	// all, read back as the boneyard (lex.NoteBlocks); an OMITTED scene's
	// kept text among it. Accolade's end blocks (lex.IsEndBlock) it
	// leaves out: Full keeps them.

	// Clean writes only what the format shows as its own, for a file to
	// hand on: emphasis it cannot style is dropped, dual dialogue is two
	// speeches one after the other, centred text is the format's
	// centring where it has one (else action), and what is not printed
	// goes in its notes, or is left out where it has none; but for the
	// boneyard (an OMITTED scene's kept text too), which is left out:
	// what the writer cut is not handed on.
	Clean Mode = "clean"
	// Full is Roundtrip and Accolade's end blocks (/* Notes, /* Source,
	// /* Characters …, the language line: lex.IsEndBlock) as well, notes
	// at the script's end as the boneyard is, so that a whole script of
	// Accolade's goes through the other program and back.
	Full Mode = "full"
)

// Modes are the modes, the default first.
var Modes = []Mode{Roundtrip, Clean, Full}

// ParseMode is the mode a name ("" the default) is.
func ParseMode(name string) (Mode, error) {
	switch Mode(name) {
	case "", Roundtrip:
		return Roundtrip, nil
	case Clean:
		return Clean, nil
	case Full:
		return Full, nil
	}
	return "", fmt.Errorf("unknown mode %q: roundtrip, clean or full", name)
}

// Clean tells whether m is Clean.
func (m Mode) Clean() bool { return m == Clean }

// Boneyard tells whether a boneyard is written (as a note, where the
// format has no boneyard of its own): not when clean; an end block of
// Accolade's (endBlock, lex.IsEndBlock) only when Full.
func (m Mode) Boneyard(endBlock bool) bool { return !m.Clean() && (!endBlock || m == Full) }

// The features of a screenplay a format can lack: the format matrix's
// (cli/matrix_test.go), which a Drop names.
const (
	FeatEmphasis    = "emphasis"
	FeatDual        = "dual"
	FeatNotes       = "notes"
	FeatCentred     = "centred"
	FeatTitlePage   = "titlepage"
	FeatTransitions = "transitions"
	FeatOutline     = "outline"
	FeatActs        = "acts"
	FeatLyrics      = "lyrics"
	FeatBoneyard    = "boneyard"
	FeatNumbers     = "scenenumbers"
	FeatLines       = "lines"
)

// FeatureNames are the features' names, as people call them.
var FeatureNames = map[string]string{
	FeatEmphasis: "Emphasis", FeatDual: "Dual dialogue", FeatNotes: "Notes", FeatCentred: "Centred text",
	FeatTitlePage: "Title page", FeatTransitions: "Transitions", FeatOutline: "Sections and synopses",
	FeatActs: "Act breaks", FeatLyrics: "Lyrics", FeatBoneyard: "Boneyard",
	FeatNumbers: "Scene numbers", FeatLines: "Lines of a paragraph",
}

// Drop is what a format's Clean mode leaves out of a feature, or how it
// writes it instead, that Roundtrip keeps as Fountain's markup.
type Drop struct {
	Feature string // a Feat… key
	Note    string // what happens to it, as a sentence's part ("dropped: Trelby styles only whole elements")
}

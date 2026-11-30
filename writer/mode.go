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
	// Clean writes only what the format shows as its own: emphasis it
	// cannot style is dropped, dual dialogue is two speeches one after
	// the other, centred text is the format's centring where it has one
	// (else action), and what is not printed goes in its notes, or is
	// left out where it has none.
	Clean Mode = "clean"
)

// Modes are the modes, the default first.
var Modes = []Mode{Roundtrip, Clean}

// ParseMode is the mode a name ("" the default) is.
func ParseMode(name string) (Mode, error) {
	switch Mode(name) {
	case "", Roundtrip:
		return Roundtrip, nil
	case Clean:
		return Clean, nil
	}
	return "", fmt.Errorf("unknown mode %q: roundtrip or clean", name)
}

// Clean tells whether m is Clean.
func (m Mode) Clean() bool { return m == Clean }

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

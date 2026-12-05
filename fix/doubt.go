package fix

import (
	"github.com/LaPingvino/lexington/lex"
	"github.com/LaPingvino/lexington/rules"
)

// FromDoubt is the correction that does for every line like it what
// taking the alternative alt (from 0) of an import note does (lex.Doubt):
// its choice made a rule, kept with the script's own corrections to be
// applied again after a re-import. Its scope is the doubt's kind:
//
//   - a name variant: the cues of that name only, their whole name
//     (Text: "FURHMANN" is "FUHRMANN", its extensions kept; not "YOUNG
//     FURHMANN");
//   - a proper noun: the word everywhere, as written ("esperanto" is
//     "Esperanto"; not "Esperantist", not "ESPERANTO");
//   - a parenthetical's case: that parenthetical, on parentheticals and
//     the speech it opens ("(In German)" is "(in German)").
//
// Each matches the reading exactly as written, and writes the
// alternative in its place. ok false for a doubt whose choice
// holds for its own place only: a word at a sentence's start, rows (a
// heading or a name, a page's join, two speakers…).
func FromDoubt(d lex.Doubt, alt int) (rules.Correction, bool) {
	if d.Rows || alt < 0 || alt >= len(d.Alternatives) || d.Reading == "" || d.Alternatives[alt] == d.Reading {
		return rules.Correction{}, false
	}
	c := rules.Correction{Name: d.Reading + " → " + d.Alternatives[alt], Word: d.Reading, Result: d.Alternatives[alt]}
	switch d.Kind {
	case lex.DoubtNameVariant:
		c.On, c.Text, c.Word = []string{lex.TypeSpeaker}, c.Word, ""
	case lex.DoubtProperNoun:
	case lex.DoubtParenCase:
		c.On = []string{lex.TypeParen, lex.TypeDialog}
	default:
		return rules.Correction{}, false
	}
	if c.Validate() != nil {
		return rules.Correction{}, false
	}
	return c, true
}

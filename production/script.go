// SPDX-License-Identifier: MIT OR GPL-3.0-or-later

package production

import (
	"strings"

	"github.com/LaPingvino/lexington/fountain"
	"github.com/LaPingvino/lexington/lex"
	"github.com/LaPingvino/lexington/report"
	"github.com/LaPingvino/lexington/rules"
)

// Script is what a text is read with for its breakdown and schedule:
// where its body ends, its scene headings, its scene numbers' lock, its
// language, and the characters it knows. ScriptOf reads them as
// Lexington does; a program with its own reading of them (Accolade's
// outline, character list and learned names) gives its own.
type Script struct {
	// Lang is the script's language: its rows are read by its rules.
	Lang rules.Language
	// Dialect reads and writes a heading's number in its words (nil: the
	// language has no heading patterns).
	Dialect *fountain.Dialect
	// Body is where the script proper ends, in bytes: before the blocks
	// at its end (fountain.EndBlocks).
	Body int
	// Heads are the scene headings of the body, in order.
	Heads []fountain.SceneHead
	// Lock is the production block's scene numbers' lock: the numbers a
	// heading without one is given (lex.NumberLabels).
	Lock fountain.SceneLock
	// Known are the characters the script knows, by their names: who is
	// introduced in capitals in the action (Text.IntroducedCast); asked
	// once per text, when needed; nil knows nobody.
	Known func() []Known
}

// Known is a character the script knows: the name the reports give it
// (a cue's, in capitals) and the names it goes by (its cue, its name in
// the character list, its other names).
type Known struct {
	As    string
	Names []string
}

// bare is a heading without the number in its words (#12# kept): what
// it is called whatever its number.
func (s Script) bare(h fountain.SceneHead) string {
	if !h.InWords || s.Dialect == nil {
		return h.Text
	}
	_, hash := lex.SceneNumber(h.Text)
	if out, ok := s.Dialect.WithHeadingNumber(h.Text, ""); ok {
		return lex.WithSceneNumber(out, hash)
	}
	return h.Text
}

// ScriptOf is a script's text as Lexington reads it in lang: its body
// before the end blocks, its headings (fountain.SceneHeads), the lock
// of its production block, and as the characters it knows those who
// speak in it (the reports' names).
func ScriptOf(text string, lang rules.Language) Script {
	blocks, body := fountain.EndBlocks(text)
	s := Script{Lang: lang, Dialect: fountain.HeadingDialect(lang), Body: body}
	s.Heads = fountain.SceneHeads(text[:body], lang)
	for _, b := range blocks {
		if b.Name == fountain.EndProduction {
			s.Lock = fountain.SceneLockIn(b.Inside)
		}
	}
	s.Known = func() []Known { return speakers(text[:body], lang) }
	return s
}

// speakers are those who speak in a body, by their cues' names.
func speakers(body string, lang rules.Language) []Known {
	var out []Known
	seen := map[string]bool{}
	for _, row := range fountain.ParseLinesIn(lang, strings.NewReader(body)) {
		if row.Type != lex.TypeSpeaker {
			continue
		}
		name := CastName(report.CueName(row.Contents))
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true
		out = append(out, Known{As: name, Names: []string{name}})
	}
	return out
}

// OwnCategoryColours are the colours new categories of one's own get, in
// turn.
var OwnCategoryColours = []string{"#C71585", "#2F4F4F", "#FF8C00", "#4B0082", "#556B2F", "#8B008B", "#00688B"}

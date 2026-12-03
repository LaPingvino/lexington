package lex

import (
	"fmt"
	"strings"
)

// ParenMerge is when a parenthetical in the middle of dual dialogue that
// both sides have, at the same place and with the same words, is one
// parenthetical across both columns: the PDF prints it once, centred
// over both (and the two columns go on level after it), and a PDF read
// back gives such a centred parenthetical to both sides. Two speakers
// can rightly have the same parenthetical, so it is never merged unless
// asked for.
type ParenMerge string

const (
	// ParenMergeNever keeps each side's parenthetical in its column (the
	// default); a PDF's centred one goes to the first side only.
	ParenMergeNever ParenMerge = "never"
	// ParenMergeSpeaker merges only where both sides are the same
	// character's (a speech and its translation, NAME and NAME ^).
	ParenMergeSpeaker ParenMerge = "speaker"
	// ParenMergeAlways merges wherever the two sides have it.
	ParenMergeAlways ParenMerge = "always"
)

// ParenMerges are the values ParseParenMerge reads, in order.
var ParenMerges = []string{string(ParenMergeNever), string(ParenMergeSpeaker), string(ParenMergeAlways)}

// ParseParenMerge reads a ParenMerge by its name; "" is never.
func ParseParenMerge(s string) (ParenMerge, error) {
	switch m := ParenMerge(strings.ToLower(strings.TrimSpace(s))); m {
	case "":
		return ParenMergeNever, nil
	case ParenMergeNever, ParenMergeSpeaker, ParenMergeAlways:
		return m, nil
	}
	return "", fmt.Errorf("no parenthetical merge %q: %s", s, strings.Join(ParenMerges, ", "))
}

// Merges tells whether a parenthetical both sides share is merged, the
// sides being the same character's (sameName) or not.
func (m ParenMerge) Merges(sameName bool) bool {
	return m == ParenMergeAlways || m == ParenMergeSpeaker && sameName
}

// TranslationExtensions are the extensions that mark a cue as a
// translation of the speech beside it (Final Draft's SUBTITLE, and
// TRANSLATION): a side that counts as no speech of its own, and that the
// PDF's same-name layout prints without the name.
var TranslationExtensions = []string{"SUBTITLE", "TRANSLATION"}

// IsTranslationCue tells whether a cue has one of TranslationExtensions:
// "MARIE (SUBTITLE)", "MARIE ^ (translation)".
func IsTranslationCue(cue string) bool {
	for _, ext := range CueExtensions(cue) {
		for _, t := range TranslationExtensions {
			if strings.EqualFold(strings.TrimSpace(ext), t) {
				return true
			}
		}
	}
	return false
}

// CueExtensions are the texts of a cue's parentheticals, in order:
// "MARIE (V.O.) (CONT'D)" has V.O. and CONT'D.
func CueExtensions(cue string) []string {
	var out []string
	s := StripNotes(cue)
	for {
		open := strings.Index(s, "(")
		if open < 0 {
			return out
		}
		end := strings.Index(s[open:], ")")
		if end < 0 {
			return out
		}
		out = append(out, s[open+1:open+end])
		s = s[open+end+1:]
	}
}

// CueBase is a cue's name: without its extensions, the ^ of dual
// dialogue, a forcing @, notes and extra spaces, in capitals.
func CueBase(cue string) string {
	n := strings.TrimSpace(StripNotes(cue))
	n = strings.TrimSpace(strings.TrimSuffix(n, "^"))
	n = strings.TrimPrefix(n, "@")
	if i := strings.Index(n, "("); i >= 0 {
		n = n[:i]
	}
	n = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(n), "^"))
	return strings.ToUpper(strings.Join(strings.Fields(n), " "))
}

// OwnSpeech tells, for each line of s, whether a speaker's cue there is
// a speech of its own for counts and statistics: not the second side of
// dual dialogue whose two sides have the same name (a speech and its
// translation, NAME and NAME ^: one speech), nor a translation's cue
// (IsTranslationCue). Lines that are no cue are true.
func OwnSpeech(s Screenplay) []bool {
	own := make([]bool, len(s))
	side, first := 0, ""
	for i, l := range s {
		own[i] = true
		switch l.Type {
		case TypeDualOpen:
			side, first = 1, ""
		case TypeDualNext:
			side = 2
		case TypeDualClose:
			side = 0
		case TypeSpeaker:
			name := CueBase(l.Contents)
			if IsTranslationCue(l.Contents) || side == 2 && name == first {
				own[i] = false
			}
			if side == 1 && first == "" {
				first = name
			}
		}
	}
	return own
}

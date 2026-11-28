// SPDX-License-Identifier: MIT

package formattest

import (
	"regexp"
	"strings"
	"testing"

	"github.com/LaPingvino/lexington/lex"
)

// centredMarks is a line in Fountain's centring marks (> THE END <).
var centredMarks = regexp.MustCompile(`^>\s*.*\s*<$`)

// Markers are the Fountain markers in a text written in another
// program's format (an element's text, a note's): a second speaker's
// caret (BOB ^), centring marks, a lyric's ~, a section's #s or a
// synopsis's =; and, where the format has no styles of its own
// (styled false), emphasis and its escapes, which the text then shows
// as they are.
func Markers(text string, styled bool) []string {
	var out []string
	t := strings.TrimSpace(text)
	switch {
	case strings.HasSuffix(t, " ^"):
		out = append(out, "a caret")
	case centredMarks.MatchString(t):
		out = append(out, "centring marks")
	case strings.HasPrefix(t, "~"):
		out = append(out, "a lyric's ~")
	case strings.HasPrefix(t, "#"):
		out = append(out, "a section's #")
	case strings.HasPrefix(t, "= "):
		out = append(out, "a synopsis's =")
	}
	if !styled && lex.Unstyled(t) != t {
		out = append(out, "emphasis or its escapes")
	}
	return out
}

// NoMarkers fails the test for each text with Fountain markers in it
// (Markers).
func NoMarkers(t *testing.T, what string, texts []string, styled bool) {
	t.Helper()
	n := 0
	for _, text := range texts {
		if m := Markers(text, styled); len(m) > 0 {
			t.Errorf("%s: %s in %q", what, strings.Join(m, ", "), text)
			if n++; n > 10 {
				return
			}
		}
	}
}

// HasMarkers tells whether any of the texts has Fountain markers in it.
func HasMarkers(texts []string, styled bool) bool {
	for _, text := range texts {
		if len(Markers(text, styled)) > 0 {
			return true
		}
	}
	return false
}

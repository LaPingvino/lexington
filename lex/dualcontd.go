package lex

import (
	"fmt"
	"strings"
)

// DualContd is what a dual dialogue broken over pages has again over its
// columns' rest, under the name with (CONT'D): its standing head, never
// a stage direction one side had for the moment. A PDF read back drops
// what repeats the head whatever was printed.
type DualContd string

const (
	// DualContdName: the name only, as a speech broken over pages has it
	// (the strict standard).
	DualContdName DualContd = "name"
	// DualContdLabels: the name and the columns' labels, which the sides'
	// cue extensions gave ("(English)"); the default.
	DualContdLabels DualContd = "labels"
	// DualContdParens: also the opening parentheticals both sides had
	// ("(voiceover)").
	DualContdParens DualContd = "parens"
)

// DualContds are the values ParseDualContd reads, in order.
var DualContds = []string{string(DualContdName), string(DualContdLabels), string(DualContdParens)}

// ParseDualContd reads a DualContd by its name; "" is labels.
func ParseDualContd(s string) (DualContd, error) {
	switch m := DualContd(strings.ToLower(strings.TrimSpace(s))); m {
	case "":
		return DualContdLabels, nil
	case DualContdName, DualContdLabels, DualContdParens:
		return m, nil
	}
	return "", fmt.Errorf("no dual dialogue continuation %q: %s", s, strings.Join(DualContds, ", "))
}

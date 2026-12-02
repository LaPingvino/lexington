package lex

import (
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Production revisions: once a script is issued (White), each later
// issue is a revision set in a colour, and its changed lines are marked
// with an asterisk in the right margin, its changed pages with a header
// naming the set and its date. A line's set is in Line.Revision (the
// set's name); which lines changed is for the caller to say (Accolade
// diffs the issued drafts; an FDX gives each text run its RevisionID).
//
// The order of the sets is the WGA's by default; productions and programs
// use others (RevisionSequences, docs/revision-colours.md has the
// sources). A set's name is kept as the script gives it; RevisionKey and
// RevisionColor read the variants (2nd/Second/Double, Grey, Golden Rod,
// Red for Cherry) as one.

// RevisionColors are the WGA's revision colours in their order, White
// first.
var RevisionColors = []string{"White", "Blue", "Pink", "Yellow", "Green", "Goldenrod", "Buff", "Salmon", "Cherry"}

// OtherRevisionColors are colours productions use beyond the WGA's nine
// (Final Draft's defaults go on with Tan, then 2nd White; Ivory and
// others turn up in shooting scripts): RevisionColor knows them.
var OtherRevisionColors = []string{"Tan", "Ivory", "Gray", "Lavender", "Orange", "Peach", "Canary",
	"Beige", "Lilac", "Mint", "Rose"}

// revisionAliases are other words for a colour: what a production prints
// for it.
var revisionAliases = map[string]string{
	"grey": "Gray", "gold": "Goldenrod", "golden rod": "Goldenrod", "golden-rod": "Goldenrod", "red": "Cherry",
}

// RevisionColorWords are the words that name a colour, lower case: the
// colours and their aliases ("golden rod" two words).
func RevisionColorWords() []string {
	var out []string
	for _, cs := range [][]string{RevisionColors, OtherRevisionColors} {
		for _, c := range cs {
			out = append(out, strings.ToLower(c))
		}
	}
	for a := range revisionAliases {
		out = append(out, a)
	}
	sort.Strings(out)
	return out
}

// RevisionSequence is an order of the revision sets: its first round,
// White first, then the rounds after it, named with Rounds' words.
type RevisionSequence struct {
	Key, Title string
	// Colors are the first round's, White first.
	Colors []string
	// WhiteAgain: the later rounds start with White (2nd White), else
	// with the colour after it (Second Blue).
	WhiteAgain bool
	// Rounds are the words before a colour in the second, third … round;
	// a round past them is "Blue 12".
	Rounds []string
	// Source says where the order is attested.
	Source string
}

var (
	secondRounds = []string{"Second", "Third", "Fourth", "Fifth", "Sixth", "Seventh", "Eighth", "Ninth", "Tenth"}
	ordinalRound = []string{"2nd", "3rd", "4th", "5th", "6th", "7th", "8th", "9th", "10th"}
	doubleRounds = []string{"Double", "Triple", "4th", "5th", "6th", "7th", "8th", "9th", "10th"}
)

// RevisionSequences are the orders Lexington knows, the recommended one,
// the WGA's, first (docs/revision-colours.md).
var RevisionSequences = []RevisionSequence{
	{Key: "wga", Title: "WGA, recommended", Colors: RevisionColors, Rounds: secondRounds,
		Source: "WGA West's standard sets, as Final Draft's knowledge base and Quote-Unquote give them"},
	{Key: "tan", Title: "WGA with Tan", Colors: append(append([]string(nil), RevisionColors...), "Tan"), Rounds: secondRounds,
		Source: "Scriptation's help: … Cherry, Tan, Second Blue; Celtx's blog: … Cherry, Tan"},
	{Key: "finaldraft", Title: "Final Draft's defaults", Colors: append(append([]string(nil), RevisionColors...), "Tan"),
		WhiteAgain: true, Rounds: ordinalRound,
		Source: "the default sets in FDX files Final Draft writes: … Cherry, Tan, 2nd White, 2nd Blue … 2nd Tan"},
	{Key: "double", Title: "Double White", Colors: append(append([]string(nil), RevisionColors...), "Tan"),
		WhiteAgain: true, Rounds: doubleRounds,
		Source: "Filmustage: … cherry, tan, then double white and double blue"},
	{Key: "ivory", Title: "Tan and Ivory", Colors: append(append([]string(nil), RevisionColors...), "Tan", "Ivory"),
		WhiteAgain: true, Rounds: doubleRounds,
		Source: "Wikipedia's Shooting script: … cherry, tan, ivory, then double white, double blue"},
	{Key: "bbc", Title: "BBC, pink first", Colors: []string{"White", "Pink", "Blue", "Yellow", "Green", "Goldenrod", "Buff", "Salmon", "Cherry"},
		Rounds: secondRounds,
		Source: "BBC Writers' Room: pink, then blue, then yellow (after that as the WGA's)"},
}

// DefaultRevisionSequence is the key of the recommended order.
const DefaultRevisionSequence = "wga"

// RevisionSequenceOf is the order of a key ("" the default), ok false for
// none.
func RevisionSequenceOf(key string) (RevisionSequence, bool) {
	key = strings.ToLower(strings.TrimSpace(key))
	if key == "" {
		key = DefaultRevisionSequence
	}
	for _, q := range RevisionSequences {
		if q.Key == key {
			return q, true
		}
	}
	return RevisionSequences[0], false
}

// RevisionSequenceIn is the order of a key among own, a settings file's
// orders by key (one named as a built-in takes its place), else the
// built-ins (RevisionSequenceOf); ok false for none.
func RevisionSequenceIn(key string, own map[string]RevisionSequence) (RevisionSequence, bool) {
	k := strings.TrimSpace(key)
	if k == "" {
		k = DefaultRevisionSequence
	}
	if q, ok := own[k]; ok {
		return q, true
	}
	for name, q := range own {
		if strings.EqualFold(name, k) {
			return q, true
		}
	}
	return RevisionSequenceOf(key)
}

// RoundWords are the ways a round after the first is named: Second
// (Second Blue, Third Blue …), 2nd (2nd Blue, 3rd Blue …) and Double
// (Double Blue, Triple Blue, 4th Blue …), by the word of the second round.
var RoundWords = map[string][]string{"Second": secondRounds, "2nd": ordinalRound, "Double": doubleRounds}

// Check tells what is wrong with an order: no colours, or a colour twice
// in a round.
func (q RevisionSequence) Check() error {
	if len(q.Colors) == 0 {
		return fmt.Errorf("revision order %q has no colours", q.Key)
	}
	seen := map[string]bool{}
	for _, c := range q.Colors {
		k := RevisionKey(c)
		if k == "" {
			return fmt.Errorf("revision order %q has an empty colour", q.Key)
		}
		if seen[k] {
			return fmt.Errorf("revision order %q has %q twice in a round", q.Key, c)
		}
		seen[k] = true
	}
	return nil
}

// RevisionSequenceKeys are the keys of the orders, for a message.
func RevisionSequenceKeys() string {
	var keys []string
	for _, q := range RevisionSequences {
		keys = append(keys, q.Key)
	}
	return strings.Join(keys, ", ")
}

// Name is the name of the n-th set issued in the order (0: White).
func (q RevisionSequence) Name(n int) string {
	if n <= 0 || len(q.Colors) < 2 {
		return q.Colors[0]
	}
	if n < len(q.Colors) {
		return q.Colors[n]
	}
	cycle := q.Colors[1:]
	if q.WhiteAgain {
		cycle = q.Colors
	}
	m := n - len(q.Colors)
	round, c := 2+m/len(cycle), cycle[m%len(cycle)]
	if round-2 < len(q.Rounds) {
		return q.Rounds[round-2] + " " + c
	}
	return c + " " + strconv.Itoa(round)
}

// Index is the place of a set's name in the order (Name's n), its
// variants as one (2nd Blue is Second Blue), -1 for none.
func (q RevisionSequence) Index(name string) int {
	k := RevisionKey(name)
	for n := 0; n < len(q.Colors)*10; n++ {
		if RevisionKey(q.Name(n)) == k {
			return n
		}
	}
	return -1
}

// After is the name of the set after name in the order: the next
// revision's. A set of a colour the order lacks (Tan in the WGA's) ends
// its round: the next round starts (Second Blue; after 2nd Tan, Third
// Blue). One of another spelling goes by its colour ("Blue Rev." is
// Blue); "" or a name of no colour is followed by the first after White.
func (q RevisionSequence) After(name string) string {
	if n := q.Index(name); n >= 0 {
		return q.Name(n + 1)
	}
	c := RevisionColor(name)
	if c != "" && !slices.Contains(q.Colors, c) {
		round := 1
		for _, w := range strings.Fields(RevisionKey(name)) {
			if r, err := strconv.Atoi(strings.TrimRight(w, "ndrsth")); err == nil && r > 1 && w != strconv.Itoa(r) {
				round = r
			}
		}
		cycle := len(q.Colors) - 1
		if q.WhiteAgain {
			cycle = len(q.Colors)
		}
		return q.Name(len(q.Colors) + (round-1)*cycle)
	}
	return q.Name(max(q.Index(c), 0) + 1)
}

// RevisionName is the name of the n-th set issued in the WGA's order (0:
// White, the first issue; 1: Blue; 8: Cherry; 9: Second Blue … 16: Second
// Cherry; 17: Third Blue).
func RevisionName(n int) string {
	return RevisionSequences[0].Name(n)
}

// RevisionIndex is the place of a set's name in the WGA's order
// (RevisionName's n; 2nd Blue as Second Blue), or -1 for a name that is
// not one of them.
func RevisionIndex(name string) int {
	return RevisionSequences[0].Index(name)
}

// RevisionKey is what the names of one set have alike: lower case, 2nd
// for Second and Double, 3rd for Third and Triple, the colours' aliases as
// the colour (Grey Gray, Golden Rod Goldenrod, Red Cherry).
func RevisionKey(name string) string {
	s := strings.ToLower(strings.Join(strings.Fields(name), " "))
	s = strings.NewReplacer("golden rod", "goldenrod", "golden-rod", "goldenrod").Replace(s)
	words := strings.Fields(s)
	for i, w := range words {
		switch w {
		case "second", "double":
			w = "2nd"
		case "third", "triple":
			w = "3rd"
		case "fourth":
			w = "4th"
		case "fifth":
			w = "5th"
		case "sixth":
			w = "6th"
		}
		if c, ok := revisionAliases[w]; ok {
			w = strings.ToLower(c)
		}
		words[i] = w
	}
	return strings.Join(words, " ")
}

// RevisionColor is the colour a set's name is in ("Second Blue Rev." is
// Blue, "2nd White" and "Double White" White, "Tan Revisions" Tan, "Grey"
// Gray, "Red" Cherry), "" when it names none.
func RevisionColor(name string) string {
	for _, w := range strings.Fields(RevisionKey(name)) {
		w = strings.Trim(w, ".,()")
		for _, cs := range [][]string{RevisionColors, OtherRevisionColors} {
			for _, c := range cs {
				if w == strings.ToLower(c) {
					return c
				}
			}
		}
	}
	return ""
}

// revisionPaper are the colours of the paper of each set, as Final Draft
// writes them in its default sets' PageColor (a real FDX's <Revisions>,
// 16 bits a channel taken to 8).
var revisionPaper = map[string][3]uint8{
	"White": {255, 255, 255}, "Blue": {198, 237, 254}, "Pink": {253, 204, 212}, "Yellow": {253, 255, 171},
	"Green": {209, 254, 208}, "Goldenrod": {250, 205, 57}, "Buff": {252, 237, 157}, "Salmon": {248, 174, 142},
	"Cherry": {251, 164, 180},
	// the others: as close as the paper is sold
	"Tan":   {253, 241, 199}, // Final Draft's own Tan
	"Ivory": {255, 252, 228}, "Gray": {216, 216, 216},
	"Lavender": {226, 216, 250}, "Orange": {255, 204, 140}, "Peach": {255, 218, 185},
	"Canary": {255, 248, 150}, "Beige": {240, 232, 210}, "Lilac": {220, 200, 245}, "Mint": {200, 245, 215},
	"Rose": {250, 200, 210},
}

// revisionInk are the colours a set's marks are shown in on a screen:
// darker than the paper, to stand out on white and on a dark theme.
var revisionInk = map[string][3]uint8{
	"White": {160, 160, 160}, "Blue": {52, 120, 220}, "Pink": {226, 92, 160}, "Yellow": {204, 170, 0},
	"Green": {46, 160, 67}, "Goldenrod": {218, 165, 32}, "Buff": {196, 154, 92}, "Salmon": {240, 112, 90},
	"Cherry": {206, 22, 64},
	// the others
	"Tan": {170, 128, 80}, "Ivory": {176, 164, 110}, "Gray": {128, 128, 128},
	"Lavender": {140, 110, 210}, "Orange": {240, 140, 20}, "Peach": {232, 140, 100},
	"Canary": {196, 184, 0}, "Beige": {168, 150, 112}, "Lilac": {164, 112, 212}, "Mint": {40, 168, 120},
	"Rose": {220, 90, 128},
}

// RevisionPaper is the colour of a set's paper, ok false for a name with
// no colour in it.
func RevisionPaper(name string) (rgb [3]uint8, ok bool) {
	rgb, ok = revisionPaper[RevisionColor(name)]
	return
}

// RevisionInk is the colour a set's marks are shown in on a screen.
func RevisionInk(name string) (rgb [3]uint8, ok bool) {
	rgb, ok = revisionInk[RevisionColor(name)]
	return
}

// RevisionShade is a colour of one's own (a settings file's
// [RevisionColours]): its paper, and the ink its marks are shown in
// (zero: the paper, darker).
type RevisionShade struct {
	Paper, Ink [3]uint8
	HasInk     bool
}

// shade is the colour of one's own a set's name is in: the whole name or
// one of its words, by RevisionKey.
func (r *Revisions) shade(name string) (RevisionShade, bool) {
	if r == nil || len(r.Colours) == 0 {
		return RevisionShade{}, false
	}
	key := RevisionKey(name)
	words := strings.Fields(key)
	for k, sh := range r.Colours {
		k = RevisionKey(k)
		if k == key || slices.Contains(words, k) {
			return sh, true
		}
	}
	return RevisionShade{}, false
}

// Paper is the colour of a set's paper: one of r's own, else the
// colour's (RevisionPaper).
func (r *Revisions) Paper(name string) ([3]uint8, bool) {
	if sh, ok := r.shade(name); ok {
		return sh.Paper, true
	}
	return RevisionPaper(name)
}

// Ink is the colour a set's marks are shown in: one of r's own (its
// paper, darker, when it gives no ink), else the colour's (RevisionInk).
func (r *Revisions) Ink(name string) ([3]uint8, bool) {
	if sh, ok := r.shade(name); ok {
		if sh.HasInk {
			return sh.Ink, true
		}
		var ink [3]uint8
		for i, c := range sh.Paper {
			ink[i] = uint8(int(c) * 3 / 5)
		}
		return ink, true
	}
	return RevisionInk(name)
}

// RevisionSet is one issued (or open) set.
type RevisionSet struct {
	Name string    // "Blue", or a name of the file's own ("Blue Rev. (mm/dd/yy)")
	Date time.Time // when issued (zero: not known)
	Mark string    // the mark in the margin ("": *)
}

// Revisions is how a script's revisions are printed.
type Revisions struct {
	// Sets are the sets, oldest first: a line's Revision names one.
	Sets []RevisionSet
	// Header is the header of a changed page: {set} the set's name,
	// {date} its date (DefaultRevisionHeader when empty; "-" none).
	Header string
	// DateLayout is how the date is written (Go's layout; DefaultDateLayout
	// when empty).
	DateLayout string
	// PagesOnly prints only the pages with a change on them, with their
	// numbers as in the whole script.
	PagesOnly bool
	// PageColors prints a changed page on its set's paper (a tint).
	PageColors bool
	// Colours are colours of one's own by name (Puce), for sets whose
	// colour Lexington does not know or should show otherwise (Paper,
	// Ink).
	Colours map[string]RevisionShade
}

// DefaultRevisionHeader and DefaultDateLayout are a changed page's header:
// "Blue Revision – 20/11/26".
const (
	DefaultRevisionHeader = "{set} Revision – {date}"
	DefaultDateLayout     = "02/01/06"
)

// Set is the set named name, ok false if none is.
func (r *Revisions) Set(name string) (s RevisionSet, index int, ok bool) {
	if r == nil {
		return s, -1, false
	}
	for i, s := range r.Sets {
		if s.Name == name {
			return s, i, true
		}
	}
	return s, -1, false
}

// HeaderFor is the header of a page whose latest change is in set s.
func (r *Revisions) HeaderFor(s RevisionSet) string {
	h := DefaultRevisionHeader
	layout := DefaultDateLayout
	if r != nil && r.Header != "" {
		h = r.Header
	}
	if r != nil && r.DateLayout != "" {
		layout = r.DateLayout
	}
	if h == "-" {
		return ""
	}
	date := ""
	if !s.Date.IsZero() {
		date = s.Date.Format(layout)
	}
	h = strings.ReplaceAll(h, "{set}", s.Name)
	h = strings.ReplaceAll(h, "{date}", date)
	return strings.TrimRight(strings.TrimSpace(h), " –-")
}

// MarkOf is the mark a set's lines get in the margin.
func (s RevisionSet) MarkOf() string {
	if s.Mark == "" {
		return "*"
	}
	return s.Mark
}

// Revised tells whether any line of s is marked.
func Revised(s Screenplay) bool {
	for _, l := range s {
		if l.Revision != "" {
			return true
		}
	}
	return false
}

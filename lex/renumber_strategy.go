package lex

import (
	"fmt"
	"strings"
)

// Renumber's strategies, as a writer chooses them (Accolade's Renumber
// Scenes… dialog and :renumber, Lexington's -renumber): which scenes may
// get a new number, which numbers stay or only which go, A-scenes folded
// or kept lettered, OMITTED scenes dropped or kept. PlanRenumber turns a
// strategy into a RenumberPlan, which a preview shows and the text gets:
// the same plan, so what the preview says is what the script gets. The
// numbering itself is Renumber's.
//
// The plan is by index into the scenes, as the script has them; what a
// plan does to Fountain text is the fountain package's (PlanEdits), what
// it does to a page lock PageLock.Renamed's.

// RenumberScope is which scenes a strategy may give a new number.
type RenumberScope int

const (
	RenumberAll      RenumberScope = iota
	RenumberSelected               // the scenes a selection touches (RenumberAt.SelFrom … SelTo)
	RenumberRange                  // scenes From … To
	RenumberOnward                 // from the cursor's scene on (RenumberAt.Cursor)
)

// RenumberList is what a strategy's typed list of numbers means.
type RenumberList int

const (
	ListNone RenumberList = iota
	ListKeep              // these numbers stay; the rest are numbered around them
	ListOnly              // only these are renumbered
)

// OmittedPrintRuns keeps OMITTED scenes with their numbers, as
// OmittedKeep, and asks that a run of them print as one heading
// (MergeOmittedRuns): the script's setting, which the caller writes.
const OmittedPrintRuns OmittedMode = OmittedKeep + 1

// RenumberStrategy is a writer's choice of how to renumber. Its JSON is
// how Accolade keeps the last one used.
type RenumberStrategy struct {
	Scope RenumberScope `json:"scope"`
	// From and To are RenumberRange's scenes: indices, in order (To
	// before From is a problem, Backwards, never swapped).
	From        int          `json:"from"`
	To          int          `json:"to"`
	List        RenumberList `json:"list"`
	Numbers     string       `json:"numbers"` // the list: "5, 12A, 20-24" (ParseNumberSet)
	KeepLetters bool         `json:"keepLetters"`
	Omitted     OmittedMode  `json:"omitted"`
}

// Clamped is the strategy with its choices in their ranges (one read
// back from settings an older or newer program wrote).
func (s RenumberStrategy) Clamped() RenumberStrategy {
	s.Omitted = min(max(s.Omitted, OmittedDrop), OmittedPrintRuns)
	s.Scope = min(max(s.Scope, RenumberAll), RenumberOnward)
	s.List = min(max(s.List, ListNone), ListOnly)
	return s
}

// RenumberAt is where the writer is, for the scopes that depend on it:
// the cursor's scene and the selection's first and last (indices).
type RenumberAt struct {
	Cursor         int
	SelFrom, SelTo int
}

// NumberSet is the strategy's list read against the scenes' labels.
func (s RenumberStrategy) NumberSet(labels []string) NumberSet {
	return ParseNumberSet(s.Numbers, labels)
}

// Backwards tells whether a range's To comes before its From (in n
// scenes): it has no scenes, and is not applied.
func (s RenumberStrategy) Backwards(n int) bool {
	return s.Scope == RenumberRange && s.To < s.From && s.From < n
}

// ListErrors are the list's items that could not be read (with no list
// in use, none).
func (s RenumberStrategy) ListErrors(labels []string) []string {
	if s.List == ListNone {
		return nil
	}
	return s.NumberSet(labels).Errors
}

// InScope tells whether scene i is in the strategy's scope.
func (s RenumberStrategy) InScope(i int, at RenumberAt) bool {
	switch s.Scope {
	case RenumberSelected:
		return i >= at.SelFrom && i <= at.SelTo
	case RenumberRange:
		return i >= s.From && i <= s.To
	case RenumberOnward:
		return i >= at.Cursor
	}
	return true
}

// RenumberPlan is what becomes of each scene: its number ("" none), or
// for an OMITTED one Drop (its number goes, and its heading with it; the
// caller keeps its text); Free are the scenes given a new number (nil
// where nothing was renumbered: Unlock's Remove).
type RenumberPlan struct {
	Numbers []string
	Drop    []bool
	Free    []bool
}

// KeepPlan is the plan that changes nothing.
func KeepPlan(scenes []RenumberScene) RenumberPlan {
	p := RenumberPlan{Numbers: make([]string, len(scenes)), Drop: make([]bool, len(scenes))}
	for i, sc := range scenes {
		p.Numbers[i] = sc.Number
	}
	return p
}

// sceneLabels are the scenes' numbers, in order.
func sceneLabels(scenes []RenumberScene) []string {
	out := make([]string, len(scenes))
	for i, sc := range scenes {
		out[i] = sc.Number
	}
	return out
}

// PlanRenumber is the plan strategy s makes of the scenes, at being
// where the writer is and style the lettering. A fixed label (I-1-A,
// PROLOGUE) is never free.
func PlanRenumber(scenes []RenumberScene, s RenumberStrategy, at RenumberAt, style NumberStyle) RenumberPlan {
	set := s.NumberSet(sceneLabels(scenes))
	free := make([]bool, len(scenes))
	for i := range scenes {
		free[i] = s.InScope(i, at)
		switch {
		case s.List == ListKeep && !set.Empty():
			free[i] = free[i] && !set.Has(i)
		case s.List == ListOnly:
			free[i] = free[i] && set.Has(i)
		}
	}
	o := RenumberOptions{Free: free, KeepLetters: s.KeepLetters, Omitted: s.Omitted, Style: style}
	if s.List == ListKeep {
		o.Reserved = set.Unknown // a kept number no scene has now is not given either
	}
	res := Renumber(scenes, o)
	p := RenumberPlan{Numbers: make([]string, len(scenes)), Drop: make([]bool, len(scenes)), Free: free}
	for i, r := range res {
		p.Numbers[i], p.Drop[i] = r.Number, r.Drop
		p.Free[i] = p.Free[i] && (scenes[i].Number == "" || InNumberScheme(scenes[i].Number))
	}
	return p
}

// Changed tells whether the plan changes scene i.
func (p RenumberPlan) Changed(scenes []RenumberScene, i int) bool {
	return p.Drop[i] || p.Numbers[i] != scenes[i].Number
}

// UnlockPlan is Unlock's Remove: every number goes but keep's (the ones
// typed before the lock) and the labels out of the scheme (I-1-A,
// PROLOGUE), which no lock writes; an OMITTED scene whose number goes is
// dropped.
func UnlockPlan(scenes []RenumberScene, keep map[string]bool) RenumberPlan {
	p := RenumberPlan{Numbers: make([]string, len(scenes)), Drop: make([]bool, len(scenes))}
	for i, sc := range scenes {
		if sc.Number != "" && (keep[sc.Number] || !InNumberScheme(sc.Number)) {
			p.Numbers[i] = sc.Number
			continue
		}
		p.Drop[i] = sc.Omitted
	}
	return p
}

// HandNumbers is what a lock notes as numbered before it: the scenes'
// numbers but the OMITTED ones', "none" for none.
func HandNumbers(scenes []RenumberScene) string {
	var nums []string
	for _, sc := range scenes {
		if sc.Number != "" && !sc.Omitted {
			nums = append(nums, sc.Number)
		}
	}
	return handLine(nums)
}

// HandNumbersAfter is HandNumbers once p is written: of hand (the
// numbers typed before the lock), those whose scene keeps its number;
// the renumbered ones are the lock's now.
func HandNumbersAfter(scenes []RenumberScene, p RenumberPlan, hand map[string]bool) string {
	var nums []string
	for i, sc := range scenes {
		free := i < len(p.Free) && p.Free[i]
		if hand[sc.Number] && !free && p.Numbers[i] == sc.Number && !sc.Omitted {
			nums = append(nums, sc.Number)
		}
	}
	return handLine(nums)
}

func handLine(nums []string) string {
	if len(nums) == 0 {
		return "none"
	}
	return strings.Join(nums, ", ")
}

// ParseHandNumbers reads HandNumbers' line back.
func ParseHandNumbers(value string) map[string]bool {
	nums := map[string]bool{}
	for _, n := range strings.FieldsFunc(value, func(r rune) bool { return r == ',' || r == ' ' }) {
		if !strings.EqualFold(n, "none") {
			nums[n] = true
		}
	}
	return nums
}

// SentKeepList is the keep list of the numbers that went out (sent, in
// the order they first went out) for a script whose scenes are labelled
// now: the runs of scenes that all went out as ranges in the script's
// order ("1-40"), a scene written since breaking a run (a 4A after the
// issue splits 1-9 into "1-4, 5-9", so that 4A is not kept); then the
// numbers that went out and no scene has now, one by one (never given
// again).
func SentKeepList(sent []string, now []string) string {
	went := map[string]bool{}
	for _, n := range sent {
		if n != "" {
			went[n] = true
		}
	}
	has := map[string]bool{}
	for _, l := range now {
		has[l] = true
	}
	out := sentRuns(went, has, now)
	seen := map[string]bool{}
	for _, n := range sent {
		if n != "" && !has[n] && !seen[n] {
			seen[n] = true
			out = append(out, n)
		}
	}
	return strings.Join(out, ", ")
}

// sentRuns are SentKeepList's runs: the scenes labelled now that all
// went, as ranges in the script's order.
func sentRuns(went, has map[string]bool, now []string) []string {
	var out []string
	for i := 0; i < len(now); {
		if !went[now[i]] {
			i++
			continue
		}
		j := i
		for j+1 < len(now) && went[now[j+1]] {
			j++
		}
		a, b := now[i], now[j]
		switch {
		case i == j:
			out = append(out, a)
		case strings.Contains(a, "-") || strings.Contains(b, "-") || has[a+"-"+b]:
			out = append(out, a+" – "+b)
		default:
			out = append(out, a+"-"+b)
		}
		i = j + 1
	}
	return out
}

// RenumberWords are the words a strategy is typed in (ParseRenumberWords).
var RenumberWords = []string{wordKeep, wordOnly, wordFrom, wordTo, wordFold, wordLetters, wordOmitted}

// The words, as RenumberWords lists them (keep is also what omitted
// takes to keep them).
const (
	wordKeep    = "keep"
	wordOnly    = "only"
	wordFrom    = "from"
	wordTo      = "to"
	wordFold    = "fold"
	wordLetters = "letters"
	wordOmitted = "omitted"
)

// IsRenumberWord tells whether s is one of RenumberWords, any case.
func IsRenumberWord(s string) bool {
	for _, w := range RenumberWords {
		if strings.EqualFold(w, s) {
			return true
		}
	}
	return false
}

// RenumberTyped is a strategy as typed: the strategy, and the scenes its
// range names as typed (FromScene, ToScene; "" not given), for the
// caller to find and set as the range (Accolade's :renumber knows "(3)"
// and "$", the command line scene numbers).
type RenumberTyped struct {
	Strategy           RenumberStrategy
	FromScene, ToScene string
}

// RenumberWordProblem is what is wrong with a typed strategy.
type RenumberWordProblem int

const (
	// WordTwice: keep or only given twice, or both.
	WordTwice RenumberWordProblem = iota
	// WordWantsNumbers: keep or only without numbers after it.
	WordWantsNumbers
	// WordWantsValue: from, to or omitted last, with nothing after it.
	WordWantsValue
	// WordOmittedValue: omitted followed by other than drop, keep, runs.
	WordOmittedValue
	// WordUnknown: a word that is none of RenumberWords.
	WordUnknown
)

// RenumberWordError is a typed strategy's problem, and the word it is
// about (Word, as typed; for WordOmittedValue the value after omitted).
type RenumberWordError struct {
	Problem RenumberWordProblem
	Word    string
}

func (e *RenumberWordError) Error() string {
	switch e.Problem {
	case WordTwice:
		return "renumber takes keep or only, once"
	case WordWantsNumbers:
		return fmt.Sprintf("renumber %s wants numbers: %s 5, 12A, 20-24", e.Word, e.Word)
	case WordWantsValue:
		return fmt.Sprintf("renumber %s wants what follows it", e.Word)
	case WordOmittedValue:
		return fmt.Sprintf("renumber omitted takes drop, keep or runs, not %s", e.Word)
	}
	return fmt.Sprintf("renumber does not know %q", e.Word)
}

// omittedWords are what omitted takes.
var omittedWords = map[string]OmittedMode{"drop": OmittedDrop, wordKeep: OmittedKeep, "runs": OmittedPrintRuns}

// ParseRenumberWords reads a strategy typed as words: keep LIST or only
// LIST (the numbers that stay, or the only ones renumbered), from A, to
// B (a range of scenes; one without the other runs from the first or to
// the last), fold or letters (A-scenes numbered whole, or kept
// lettered), omitted drop|keep|runs. Nothing typed is the clean
// strategy: every scene 1…n, OMITTED dropped. The error is a
// *RenumberWordError.
func ParseRenumberWords(arg string) (RenumberTyped, error) {
	var c RenumberTyped
	words := strings.Fields(arg)
	for i := 0; i < len(words); i++ {
		word := strings.ToLower(words[i])
		next := func() (string, error) {
			if i+1 >= len(words) {
				return "", &RenumberWordError{WordWantsValue, word}
			}
			i++
			return words[i], nil
		}
		switch word {
		case wordKeep, wordOnly:
			if c.Strategy.List != ListNone {
				return c, &RenumberWordError{WordTwice, word}
			}
			c.Strategy.List = map[string]RenumberList{wordKeep: ListKeep, wordOnly: ListOnly}[word]
			n := 0
			for i+1+n < len(words) && !IsRenumberWord(words[i+1+n]) {
				n++
			}
			if n == 0 {
				return c, &RenumberWordError{WordWantsNumbers, word}
			}
			c.Strategy.Numbers = strings.Join(words[i+1:i+1+n], " ")
			i += n
		case wordFrom, wordTo:
			s, err := next()
			if err != nil {
				return c, err
			}
			if word == wordFrom {
				c.FromScene = s
			} else {
				c.ToScene = s
			}
		case wordFold, wordLetters:
			c.Strategy.KeepLetters = word == wordLetters
		case wordOmitted:
			s, err := next()
			if err != nil {
				return c, err
			}
			m, ok := omittedWords[strings.ToLower(s)]
			if !ok {
				return c, &RenumberWordError{WordOmittedValue, s}
			}
			c.Strategy.Omitted = m
		default:
			return c, &RenumberWordError{WordUnknown, words[i]}
		}
	}
	return c, nil
}

// Renamed is the lock with its pages' scenes renumbered: to maps a
// scene's old number to its new one ("" for a scene whose number went:
// the page's first words are then looked for anywhere after the page
// before). Changed is false when no page's scene changed.
func (l PageLock) Renamed(to map[string]string) (out PageLock, changed bool) {
	out = l
	out.Pages = append([]LockedPage(nil), l.Pages...)
	for i, pg := range out.Pages {
		if n, ok := to[pg.Scene]; ok && pg.Scene != "" && n != pg.Scene {
			out.Pages[i].Scene = n
			if n == "" {
				out.Pages[i].Nth = 0
			}
			changed = true
		}
	}
	return out, changed
}

// RenumberedScenes is what PageLock.Renamed takes for a plan: each
// numbered scene's old number to its new one.
func RenumberedScenes(scenes []RenumberScene, p RenumberPlan) map[string]string {
	to := map[string]string{}
	for i, sc := range scenes {
		if sc.Number != "" {
			to[sc.Number] = p.Numbers[i]
		}
	}
	return to
}

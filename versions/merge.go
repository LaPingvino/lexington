// SPDX-License-Identifier: MIT OR GPL-3.0-or-later

package versions

import (
	"errors"
	"regexp"
	"strings"

	"github.com/LaPingvino/lexington/scriptdiff"
)

// Merging a copy edited elsewhere (Accolade's File > Merge Changes…):
// someone edits a copy outside — a co-writer in Highland or Final
// Draft, production's FDX, the flattened .fountain — and it comes back.
// The store holds the version it was made from (FindBase), so the
// changes are told apart three ways (scriptdiff's merge): theirs are
// offered each to take or leave; ours stay; where both changed the same
// element both are there, to pick or edit (MergeState). Nothing is
// written until one takes a change and merges: then only what was taken
// goes in, the script as it was kept as a version first
// (BeforeVersion), the merged one kept as a new version
// (MergedVersion).
//
// What an outside copy cannot carry is not counted as their change: an
// FDX has no sections, synopses or boneyard and moves a note into the
// next cue; a Clean Fountain has no source links; either may lose the
// scene numbers. Those are left out of the comparison (Carried), and a
// change taken keeps ours' (links, notes, a locked number on its
// heading).

// Carried is what the outside copy carries of what Fountain (and
// Accolade) writes: what it has none of is left out of the comparison.
type Carried struct {
	Links, Notes, Numbers, Outline bool
}

var (
	mergeLinkRe   = regexp.MustCompile(`(?s)\s?\[\[from:.*?\]\]`)
	mergeNoteRe   = regexp.MustCompile(`(?s)\s?\[\[.*?\]\]`)
	mergeNumberRe = regexp.MustCompile(`\s+#[\p{L}\p{N}.\-]+#\s*$`)
)

// CarriedBy is what text carries; a lossy copy (FDX) has no outline,
// boneyard or notes of its own: what it brings is not Fountain's.
func CarriedBy(text string, lossy bool, isHeading func(string) bool) Carried {
	c := Carried{Links: strings.Contains(text, "[[from:"), Notes: !lossy && strings.Contains(text, "[[")}
	for _, e := range scriptdiff.Split(text, isHeading) {
		first, _, _ := strings.Cut(e.Text, "\n")
		if e.Heading && mergeNumberRe.MatchString(first) {
			c.Numbers = true
		}
		if !lossy && OutlineElement(e.Text) {
			c.Outline = true
		}
	}
	return c
}

// OutlineElement: a section, a synopsis or a boneyard.
func OutlineElement(s string) bool {
	return strings.HasPrefix(s, "#") || strings.HasPrefix(s, "=") || strings.HasPrefix(s, "/*")
}

// MergeOptions are how the script now, its versions and theirs are
// compared for a merge: heading tells a scene's heading (a Markdown
// document's: a # heading), body where the script proper ends (nil: all
// of it).
func MergeOptions(theirs string, lossy, markdown bool, heading func(string) bool,
	body func(string) int) scriptdiff.MergeOptions {
	c := CarriedBy(theirs, lossy, heading)
	o := scriptdiff.MergeOptions{IsHeading: heading, Key: c.Key(markdown), Carry: c.Carry()}
	if !markdown {
		o.Body = body
	}
	return o
}

// Key is an element as compared: without what the copy does not
// carry, its spaces as one; "" for what it cannot carry at all.
func (c Carried) Key(markdown bool) func(string) string {
	return func(s string) string {
		if !markdown && !c.Outline && OutlineElement(s) {
			return ""
		}
		if !c.Notes {
			s = mergeNoteRe.ReplaceAllString(s, "")
		} else if !c.Links {
			s = mergeLinkRe.ReplaceAllString(s, "")
		}
		lines := strings.Split(s, "\n")
		out := lines[:0]
		for i, l := range lines {
			if i == 0 && !c.Numbers && !markdown {
				l = mergeNumberRe.ReplaceAllString(l, "")
			}
			l = strings.Join(strings.Fields(l), " ")
			if strings.HasPrefix(l, ">") && strings.HasSuffix(l, "<") && len(l) > 1 { // centred, however spaced
				l = ">" + strings.TrimSpace(l[1:len(l)-1]) + "<"
			}
			if l != "" {
				out = append(out, l)
			}
		}
		return strings.Join(out, "\n")
	}
}

// Carry is theirs' text for ours' element: with ours' links (or notes)
// where the copy has none, and ours' heading's number where theirs'
// heading has none.
func (c Carried) Carry() func(o, t string) string {
	return func(o, t string) string {
		re := mergeLinkRe
		if !c.Notes {
			re = mergeNoteRe
		}
		if !c.Links || !c.Notes {
			var add []string
			for _, n := range re.FindAllString(o, -1) {
				if n = strings.TrimSpace(n); !strings.Contains(t, n) {
					add = append(add, n)
				}
			}
			if len(add) > 0 {
				t = strings.TrimRight(t, " ") + " " + strings.Join(add, " ")
			}
		}
		{ // a locked number stays, whether the copy has numbers or not
			of, _, _ := strings.Cut(o, "\n")
			tf, rest, more := strings.Cut(t, "\n")
			if n := mergeNumberRe.FindString(of); n != "" && !mergeNumberRe.MatchString(tf) {
				tf = strings.TrimRight(tf, " ") + " " + strings.TrimSpace(n)
				if more {
					tf += "\n" + rest
				}
				t = tf
			}
		}
		return t
	}
}

// NowID stands for the script now among the versions a merge is based
// on (FindBase's answer when none is likelier).
const NowID = ""

// FindBase is the version theirs was most likely made from: of the
// versions (newest first) and the script now (ours, NowID), the one with
// most of theirs' elements as they are, then the fewest of its own
// theirs has not, then the newest (a version before the script now).
// read reads a version's text (ok false: skipped).
func FindBase(vs []Version, read func(Version) (string, bool), theirs, ours string, o scriptdiff.MergeOptions) string {
	best, bestSame, bestOther := NowID, -1, 0
	seen := map[string]bool{}
	try := func(id, text string) {
		same, other := scriptdiff.Resemblance(text, theirs, o)
		if same > bestSame || (same == bestSame && other < bestOther) {
			best, bestSame, bestOther = id, same, other
		}
	}
	for _, d := range vs { // newest first
		if seen[d.Text] {
			continue
		}
		seen[d.Text] = true
		text, ok := read(d)
		if !ok {
			continue
		}
		try(d.ID, text)
	}
	try(NowID, ours)
	return best
}

// GuessBase is the version of ours text resembles most (as FindBase
// finds a copy's base), "" if there is none; the script now (nowText,
// "" none) counts as the version it continues from (the head). Versions
// received are not: what they sent is based on ours.
func (h *History) GuessBase(read func(Version) (string, bool), nowText, text string, o scriptdiff.MergeOptions) string {
	best, bestSame, bestOther := "", -1, 0
	try := func(id, t string) {
		same, other := scriptdiff.Resemblance(t, text, o)
		if same > bestSame || (same == bestSame && other < bestOther) {
			best, bestSame, bestOther = id, same, other
		}
	}
	seen := map[string]bool{}
	ds := h.Ordered()
	for i := len(ds) - 1; i >= 0; i-- { // newest first: one of the same likeness wins
		d := ds[i]
		if d.Received || seen[d.Text] {
			continue
		}
		seen[d.Text] = true
		t, ok := read(d)
		if !ok {
			continue
		}
		try(d.ID, t)
	}
	if h.Head != "" && nowText != "" {
		same, other := scriptdiff.Resemblance(nowText, text, o)
		if same > bestSame || (same == bestSame && other < bestOther) {
			best = h.Head // the script now: what it continues from
		}
	}
	return best
}

// Choices of a change.
const (
	ChoiceTake  = "Take"
	ChoiceLeave = "Leave"
	ChoiceEdit  = "Edit"
)

// MergeState is a merge's: what was compared, and what is taken.
type MergeState struct {
	From   string // theirs' name, as the versions say it
	BaseID string
	// TheirsID is theirs' version when it is one (Merge into Now… on a
	// received version), "" for a copy from outside
	TheirsID string
	Ours     string // the script as compared
	// Lossy: theirs is a copy without Fountain's outline and notes (FDX)
	Lossy bool
	M     *scriptdiff.Merge
	Take  map[int]bool
	Edits map[int]string // a conflict's own text, edited
	// what was compared: the versions' ids and texts
	Key          string
	Base, Theirs string
}

// NewMergeState compares base, ours and theirs: the merge, nothing
// taken yet. key names what was compared.
func NewMergeState(from, baseID, theirsID, key, base, ours, theirs string, lossy bool,
	o scriptdiff.MergeOptions) *MergeState {
	return &MergeState{From: from, BaseID: baseID, TheirsID: theirsID, Ours: ours, Lossy: lossy,
		Base: base, Theirs: theirs, Key: key, Take: map[int]bool{}, Edits: map[int]string{},
		M: scriptdiff.NewMerge(base, ours, theirs, o)}
}

// Choose sets change id's choice: Take, Leave, or Edit with its text.
func (ms *MergeState) Choose(id int, choice, edited string) {
	delete(ms.Edits, id)
	ms.Take[id] = choice == ChoiceTake
	if choice == ChoiceEdit {
		ms.Edits[id] = edited
	}
}

// Choice is change id's choice.
func (ms *MergeState) Choice(id int) string {
	switch _, edited := ms.Edits[id]; {
	case edited:
		return ChoiceEdit
	case ms.Take[id]:
		return ChoiceTake
	}
	return ChoiceLeave
}

// Editable: a conflict whose text can be edited (not a cut).
func Editable(c scriptdiff.Change) bool {
	return c.Conflict && c.Kind != scriptdiff.SceneCut && c.Row != scriptdiff.Removed
}

// TakeScene takes every change in scene si but the edited ones (Take
// All From This Scene); false if there is no such scene.
func (ms *MergeState) TakeScene(si int) bool {
	if ms.M == nil || si < 0 || si >= len(ms.M.Scenes) {
		return false
	}
	for _, id := range ms.M.Scenes[si].Changes {
		if _, edited := ms.Edits[id]; !edited {
			ms.Choose(id, ChoiceTake, "")
		}
	}
	return true
}

// TakeAll takes every change but the conflicts (where both changed the
// same element: they stay ours unless chosen) and the edited ones.
func (ms *MergeState) TakeAll() {
	if ms.M == nil {
		return
	}
	for id, c := range ms.M.Changes {
		if _, edited := ms.Edits[id]; !edited && !c.Conflict {
			ms.Choose(id, ChoiceTake, "")
		}
	}
}

// Taken is how many changes are taken.
func (ms *MergeState) Taken() int { return scriptdiff.Taken(ms.Take, ms.Edits) }

// Conflicts is how many of the changes the script now changed too.
func (ms *MergeState) Conflicts() int {
	n := 0
	if ms.M != nil {
		for _, c := range ms.M.Changes {
			if c.Conflict {
				n++
			}
		}
	}
	return n
}

// SceneTitle is scene si's title as the merge shows it.
func (ms *MergeState) SceneTitle(si int) string {
	m := ms.M
	sc := m.Scenes[si]
	title := sc.Heading
	if title == "" {
		title = T("Before the first scene")
	}
	if sc.New {
		if len(sc.Changes) > 0 && m.Changes[sc.Changes[0]].Conflict {
			title += T("  (you cut it)")
		} else {
			title += "  (new)"
		}
	}
	return title
}

// Summary says what the merge offers and how much is taken.
func (ms *MergeState) Summary() string {
	m := ms.M
	if len(m.Changes) == 0 {
		s := T("Nothing of theirs to take: the copy has no changes of its own since the base.")
		if m.Kept > 0 {
			s += T(" %s of yours since then stay as they are.", TN(m.Kept, "%d change", "%d changes"))
		}
		return s
	}
	n := ms.Taken()
	s := T("%s from %s in %s", TN(len(m.Changes), "%d change", "%d changes"), ms.From,
		TN(len(m.Scenes), "%d scene", "%d scenes"))
	if conflicts := ms.Conflicts(); conflicts > 0 {
		s += T(", %s (you changed it too)", TN(conflicts, "%d conflict", "%d conflicts"))
	}
	if m.Kept > 0 {
		verb := "stay"
		if m.Kept == 1 {
			verb = "stays"
		}
		s += T("; %s of yours %s", TN(m.Kept, "%d change", "%d changes"), verb)
	}
	return T("%s. %d taken.", s, n)
}

// ErrChanged: the script is not as it was compared.
var ErrChanged = errors.New(TL("the script changed since it was compared: compare again"))

// ErrNothingTaken: a merge with nothing taken changes nothing.
var ErrNothingTaken = errors.New(TL("nothing taken: Take the changes to merge first"))

// Apply is the script (text, as it is now) with what was taken put in,
// and the map of its lines and the positions as scriptdiff.Merge.Apply
// gives them. ErrChanged if text is not what was compared,
// ErrNothingTaken if nothing changes.
func (ms *MergeState) Apply(text string) (after string, lineMap, pos []int, err error) {
	if ms.M == nil || text != ms.Ours {
		return "", nil, nil, ErrChanged
	}
	after, lineMap, pos = ms.M.Apply(ms.Take, ms.Edits)
	if after == text {
		return "", nil, nil, ErrNothingTaken
	}
	return after, lineMap, pos, nil
}

// BeforeVersion is the version the script is kept as before a merge
// writes into it (not if one holds it already).
func (ms *MergeState) BeforeVersion() Version {
	return Version{Name: T("Before merging %s", ms.From), Kind: KindDraft}
}

// MergedVersion is the version the merged script is kept as: based on
// the merge's base, or on theirs when theirs is a version.
func (ms *MergeState) MergedVersion() Version {
	like := Version{Name: T("Merged from %s", ms.From), Kind: KindDraft, MergedFrom: ms.From, Base: ms.BaseID}
	if ms.TheirsID != "" { // a version's changes: the merge is based on it too
		like.Base, like.AlsoBasedOn = "", ms.TheirsID
	}
	return like
}

// WithoutNumber is a heading's line without its scene number (#12A#).
func WithoutNumber(line string) string { return mergeNumberRe.ReplaceAllString(line, "") }

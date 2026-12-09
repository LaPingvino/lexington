// SPDX-License-Identifier: MIT OR GPL-3.0-or-later

// Package production is a script's production as Accolade keeps it
// beside the script, never in its text: the breakdown (words tagged as
// elements of a category) and the shooting schedule (the shoot days and
// their strips), each found again in the text by its words, however the
// script was edited since, in any program; and the reports made with
// them (Reports). Accolade's window and terminal and Lexington's -report
// share it.
package production

import (
	"cmp"
	"crypto/rand"
	"crypto/sha1"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"github.com/LaPingvino/lexington/textfrag"

	"github.com/LaPingvino/lexington/lex"
	lexreport "github.com/LaPingvino/lexington/report"
)

// The breakdown (Accolade's docs/PRODUCTION.md §13, step 7): words of
// the script tagged as elements of a category (lex.TagCategories, Final
// Draft's, and one's own), each scene marked done when broken down.
//
// Kept in assets/production/breakdown.json, in a bundle (Accolade keeps
// a copy for a plain script, or Name.production/ beside it), never in
// the text: a tag is the words it is on, found again by them (a Text
// Fragment directive, as Accolade's source links are: package
// textfrag), in its scene (by its number, else its heading):
//
//	{"version": 1,
//	 "categories": [{"id": "…", "name": "Puppets", "color": "#123456"}],
//	 "elements": [{"id": "…", "category": "Props", "name": "revolver"},
//	              {"id": "…", "category": "Background Actors",
//	               "name": "crowd has sprung out of the earth", "short": "Crowd"}],
//	 "tags": [{"element": "…", "scene": "12", "heading": "int kitchen night",
//	           "at": "text=puts the-,revolver,-on the table"}],
//	 "done": [{"scene": "12", "heading": "int kitchen night"}],
//	 "notIntroduced": [{"name": "ANNA", "scene": "12", "heading": "int kitchen night"}]}
//
// So an edit elsewhere, in any program, does not move a tag, and a tag
// whose words are gone is lost (Placed.Lost: Accolade's Production pane
// lists it), never dropped by itself. The cast needs no tags: who speaks
// in a scene is its cast (the reports'), and who is introduced in it in
// capitals in the action (a character the script knows: cast.go), unless
// marked not to be (notIntroduced); a tag in Cast Members adds a silent
// one. An element's name is the words first tagged, unless it is given a
// short one ("Crowd") for the lists and reports.
// Undo does not cover the file: Untag takes a tag away.

// Dir is where a bundle keeps Accolade's production files.
const Dir = "assets/production/"

// BreakdownName is the breakdown's file in a bundle.
const BreakdownName = Dir + "breakdown.json"

// Breakdown is a breakdown.json.
type Breakdown struct {
	Version    int        `json:"version"`
	Categories []Category `json:"categories,omitempty"`
	Elements   []Element  `json:"elements"`
	Tags       []Tag      `json:"tags"`
	Done       []SceneKey `json:"done,omitempty"`
	// NotIntroduced are the names in capitals in a scene's action that
	// are not its cast (a photo of ANNA): marked so in the Production
	// pane.
	NotIntroduced []Named `json:"notIntroduced,omitempty"`
}

// Named is a name in a scene.
type Named struct {
	Name string `json:"name"`
	SceneKey
}

// Category is a category of one's own.
type Category struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Color string `json:"color"`
}

// Element is a thing tagged, once for all the places it is.
type Element struct {
	ID       string `json:"id"`
	Category string `json:"category"`        // the category's name
	Name     string `json:"name"`            // the words first tagged (a tag in another scene finds them)
	Short    string `json:"short,omitempty"` // the name in the lists and reports, if not Name
}

// Shown is the element's name in the lists and reports: its short name,
// else the words tagged.
func (e Element) Shown() string {
	if s := strings.TrimSpace(e.Short); s != "" {
		return s
	}
	return e.Name
}

// SceneKey names a scene: its number (when it has one written), its
// heading's words, and which of the scenes with that heading it is.
type SceneKey struct {
	Scene   string `json:"scene,omitempty"`
	Heading string `json:"heading"`
	Nth     int    `json:"nth,omitempty"`
}

// Tag is an element's place: its scene and words.
type Tag struct {
	Element string `json:"element"`
	SceneKey
	At string `json:"at"` // text=prefix-,words,-suffix
}

// NewID is a new element's or category's id: a random UUID, lower case,
// as Final Draft's.
func NewID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// NameID is an id made from a name (the same name, the same id): the cast
// written from the cues.
func NameID(name string) string {
	h := sha1.Sum([]byte("accolade cast " + strings.ToUpper(name)))
	h[6] = h[6]&0x0f | 0x50
	h[8] = h[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", h[0:4], h[4:6], h[6:8], h[8:10], h[10:16])
}

// CategoryOf is the category of a name: a standard one (by name or
// alias) or one's own.
func (f *Breakdown) CategoryOf(name string) (lex.TagCategory, bool) {
	if c, ok := lex.TagCategoryOf(name); ok {
		return c, true
	}
	for _, c := range f.Categories {
		if strings.EqualFold(c.Name, name) || c.ID == name {
			return lex.TagCategory{ID: c.ID, Name: c.Name, Color: c.Color}, true
		}
	}
	return lex.TagCategory{}, false
}

// AllCategories are those one tags in: the standard ones (Synopsis and
// Location aside: the scene's own) then one's own.
func (f *Breakdown) AllCategories() []lex.TagCategory {
	var out []lex.TagCategory
	for _, c := range lex.TagCategories {
		if c.Name != "Synopsis" && c.Name != "Location" {
			out = append(out, c)
		}
	}
	for _, c := range f.Categories {
		out = append(out, lex.TagCategory{ID: c.ID, Name: c.Name, Color: c.Color})
	}
	return out
}

// Element is the element with an id.
func (f *Breakdown) Element(id string) (Element, bool) {
	for _, e := range f.Elements {
		if e.ID == id {
			return e, true
		}
	}
	return Element{}, false
}

// ElementFor is the element of a category with a name, made if new: one
// element, tagged wherever it recurs.
func (f *Breakdown) ElementFor(category, name string) Element {
	for _, e := range f.Elements { // by its words, or its short name
		if strings.EqualFold(e.Category, category) &&
			(strings.EqualFold(e.Name, name) || strings.EqualFold(e.Shown(), name)) {
			return e
		}
	}
	e := Element{ID: NewID(), Category: category, Name: name}
	f.Elements = append(f.Elements, e)
	return e
}

// SetShort gives an element a short name (the words: none); it tells
// whether that changed it.
func (f *Breakdown) SetShort(id, short string) bool {
	short = strings.Join(strings.Fields(short), " ")
	for k, e := range f.Elements {
		if e.ID != id {
			continue
		}
		if c, _ := f.CategoryOf(e.Category); c.Name == lex.CastCategory {
			short = strings.ToUpper(short)
		}
		if short == e.Name {
			short = ""
		}
		if f.Elements[k].Short == short {
			return false
		}
		f.Elements[k].Short = short
		return true
	}
	return false
}

// ParseBreakdown reads a breakdown.json (none: an empty breakdown).
func ParseBreakdown(data []byte) (Breakdown, error) {
	f := Breakdown{Version: 1}
	if len(data) == 0 {
		return f, nil
	}
	if err := json.Unmarshal(data, &f); err != nil {
		return Breakdown{Version: 1}, fmt.Errorf("%s: %w", BreakdownName, err)
	}
	return f, nil
}

// Scene is a scene of the text, as the breakdown finds it.
type Scene struct {
	Index      int    // its place among the scenes (the report's Order - 1)
	Line       int    // its heading's line
	Label      string // its number as printed (a counted one if it has none written)
	Key        SceneKey
	Heading    string // as printed: without its number and notes
	Start, End int    // its words' range, in runes: from its heading to the next
	Omitted    bool
}

// Word is a word of the text: normalised (textfrag.Words), its runes.
type Word struct {
	Norm       string
	Start, End int
}

// Text is a text read for the breakdown: its scenes and words.
type Text struct {
	Content   string
	Runes     []rune
	LineStart []int // each line's first rune
	Scenes    []Scene
	Printed   []rune // runes with notes blanked (PrintedRunes)
	Words     []Word // the body's, as printed
	SceneOf   []int  // each word's scene (-1: before the first)
	script    Script // what it was read with

	introOnce sync.Once
	intro     []Introduced // IntroducedCast's
}

// WordsIn are the words of runes [from, to).
func WordsIn(rs []rune, from, to int) []Word {
	var out []Word
	var b strings.Builder
	start, last := -1, -1
	flush := func() {
		if start >= 0 {
			out = append(out, Word{Norm: b.String(), Start: start, End: last + 1})
		}
		b.Reset()
		start = -1
	}
	for i := from; i < to; i++ {
		r := rs[i]
		switch {
		case textfrag.WordRune(r):
			if start < 0 {
				start = i
			}
			b.WriteRune(unicode.ToLower(r))
			last = i
		case textfrag.InWordMark(r):
		default:
			flush()
		}
	}
	flush()
	return out
}

// HeadingKey is a heading's words, normalised, without its number and
// notes.
func HeadingKey(h string) string {
	h = lex.StripNotes(h)
	h, _ = lex.SceneNumber(strings.TrimSpace(h))
	return strings.Join(textfrag.Words(h), " ")
}

// ReadText reads a text's scenes and words (the body: not the blocks
// at its end), as the script s says they are.
func ReadText(text string, s Script) *Text {
	t := &Text{Content: text, Runes: []rune(text), script: s}
	t.LineStart = []int{0}
	for i, r := range t.Runes {
		if r == '\n' {
			t.LineStart = append(t.LineStart, i+1)
		}
	}
	bodyEnd := min(max(s.Body, 0), len(text))
	body := utf8.RuneCountInString(text[:bodyEnd])
	o := lex.NumberOptions{}
	if s.Lock.Locked {
		o = lex.NumberOptions{Locked: true, Style: s.Lock.Style}
	}
	nums := make([]string, len(s.Heads))
	for i, h := range s.Heads {
		nums[i] = h.Number
	}
	labels := lex.NumberLabels(nums, o)
	nth := map[string]int{}
	for i, h := range s.Heads {
		if h.Line >= len(t.LineStart) {
			break
		}
		k := HeadingKey(s.bare(h))
		sc := Scene{Index: i, Line: h.Line, Label: labels[i], Heading: PrintedHeading(h.Text),
			Key: SceneKey{Scene: h.Number, Heading: k, Nth: nth[k]}, Start: t.LineStart[h.Line], End: body}
		sc.Omitted = strings.HasPrefix(strings.TrimSpace(strings.ToUpper(h.Text)), ".OMITTED")
		nth[k]++
		if i > 0 {
			t.Scenes[i-1].End = sc.Start
		}
		t.Scenes = append(t.Scenes, sc)
	}
	t.Printed = PrintedRunes(t.Runes)
	t.Words = WordsIn(t.Printed, 0, min(body, len(t.Runes)))
	t.SceneOf = make([]int, len(t.Words))
	sc := -1
	for i, w := range t.Words {
		for sc+1 < len(t.Scenes) && w.Start >= t.Scenes[sc+1].Start {
			sc++
		}
		t.SceneOf[i] = sc
	}
	return t
}

// PrintedRunes is a text with its notes ([[…]]: source links too)
// blanked, the same length: a tag is on the script's words, never on a
// link's quote, and is lost when those are gone. A note not closed within
// its paragraph is left as it is (being typed). The boneyard stays: an
// omitted scene's text kept there keeps its tags.
func PrintedRunes(rs []rune) []rune {
	out := rs
	copied := false
	blank := func(from, to int) {
		if !copied {
			out, copied = slices.Clone(rs), true
		}
		for i := from; i < to; i++ {
			if out[i] != '\n' {
				out[i] = ' '
			}
		}
	}
	at := func(i int, s string) bool {
		return i+1 < len(rs) && rs[i] == rune(s[0]) && rs[i+1] == rune(s[1])
	}
	for i := 0; i+1 < len(rs); i++ {
		if !at(i, "[[") {
			continue
		}
		for j := i + 2; j+1 < len(rs); j++ {
			if at(j, "\n\n") {
				break // a note ends with its paragraph
			}
			if at(j, "]]") {
				blank(i, j+2)
				i = j + 1
				break
			}
		}
	}
	return out
}

// PrintedHeading is a heading as printed: without its number, notes and
// a forcing dot.
func PrintedHeading(h string) string {
	h = strings.TrimSpace(lex.StripNotes(h))
	h, _ = lex.SceneNumber(h)
	return strings.TrimPrefix(strings.TrimSpace(h), ".")
}

// SceneAt is the scene a rune offset is in (-1: before the first).
func (t *Text) SceneAt(off int) int {
	for i := len(t.Scenes) - 1; i >= 0; i-- {
		if off >= t.Scenes[i].Start {
			return i
		}
	}
	return -1
}

// LineCol is a rune offset's line and column.
func (t *Text) LineCol(off int) (line, col int) {
	line, _ = slices.BinarySearch(t.LineStart, off+1)
	line--
	return line, off - t.LineStart[line]
}

// SceneWords are the indexes of a scene's words [i, j).
func (t *Text) SceneWords(sc int) (int, int) {
	at := func(w Word, off int) int { return cmp.Compare(w.Start, off) }
	i, _ := slices.BinarySearchFunc(t.Words, t.Scenes[sc].Start, at)
	j, _ := slices.BinarySearchFunc(t.Words, t.Scenes[sc].End, at)
	return i, j
}

// contextWords is how many words before and after a tag's anchor keeps.
const contextWords = 3

// AnchorOf is the anchor of words [i, j) of the text: their scene, the
// words as written, and the words around them in the scene.
func (t *Text) AnchorOf(i, j int) (SceneKey, string) {
	sc := t.SceneOf[i]
	var key SceneKey
	lo, hi := 0, len(t.Words)
	if sc >= 0 {
		key = t.Scenes[sc].Key
		lo, hi = t.SceneWords(sc)
	}
	raw := func(a, b int) string { // words [a, b) as written, on one line
		if a >= b {
			return ""
		}
		return strings.Join(strings.Fields(string(t.Printed[t.Words[a].Start:t.Words[b-1].End])), " ")
	}
	d := textfrag.Directive{Start: raw(i, j)}
	if p := max(lo, i-contextWords); p < i {
		d.Prefix = raw(p, i)
	}
	if s := min(hi, j+contextWords); j < s {
		d.Suffix = raw(j, s)
	}
	return key, d.String(false)
}

// InNote reports whether runes [start, end) have a note's (a link's
// quote): no words to tag.
func (t *Text) InNote(start, end int) bool {
	for i := max(start, 0); i < min(max(end, start+1), len(t.Runes)); i++ {
		if t.Printed[i] != t.Runes[i] {
			return true
		}
	}
	return false
}

// Placed is a tag found in the text: its words' runes (lost: not found).
type Placed struct {
	Tag        Tag
	Element    Element
	Scene      int // the scene it is in (-1: lost, or before the first)
	Start, End int
	Lost       bool
	Words      string // its words, as anchored
}

// Locate finds a tag's words: in its scene (by number, else by heading
// and which of those it is, else any with that heading), else anywhere;
// of the places with the words, the one with the most words around it as
// anchored (the first of equals).
//
//nolint:gocyclo // moved from Accolade whole: one search, place by place
func (t *Text) Locate(tag Tag) (start, end, scene int, ok bool) {
	d, err := textfrag.ParseDirective(strings.TrimPrefix(tag.At, "text="))
	if err != nil {
		return 0, 0, -1, false
	}
	want, pre, suf := textfrag.Words(d.Start), textfrag.Words(d.Prefix), textfrag.Words(d.Suffix)
	if len(want) == 0 {
		return 0, 0, -1, false
	}
	// its own scene: by its number (a number given later, by Lock, is
	// none: then the heading and which of those it is)
	numbered := false
	for _, s := range t.Scenes {
		numbered = numbered || (tag.Scene != "" && s.Key.Scene == tag.Scene)
	}
	own := func(s Scene) bool {
		if numbered {
			return s.Key.Scene == tag.Scene
		}
		return s.Key.Heading == tag.Heading && s.Key.Nth == tag.Nth
	}
	type cand struct {
		i, score int
		own      bool
	}
	// best is the place with the words with the most words around them
	// as anchored, of the scenes; of equals, one in its own scene
	best := func(scenes []int) (cand, bool) {
		c := cand{i: -1, score: -1}
		for _, sc := range scenes {
			lo, hi := t.SceneWords(sc)
			isOwn := own(t.Scenes[sc])
			for i := lo; i+len(want) <= hi; i++ {
				if !t.WordsAt(i, want) {
					continue
				}
				score := 0
				for k := 1; k <= len(pre) && i-k >= lo && t.Words[i-k].Norm == pre[len(pre)-k]; k++ {
					score++
				}
				for k := 0; k < len(suf) && i+len(want)+k < hi && t.Words[i+len(want)+k].Norm == suf[k]; k++ {
					score++
				}
				if score > c.score || (score == c.score && isOwn && !c.own) {
					c = cand{i, score, isOwn}
				}
			}
		}
		return c, c.i >= 0
	}
	// told apart: in its own scene, or with two words around it as anchored,
	// or more than a word that stand once in the script (a single word
	// elsewhere is another place: the tag is lost, not moved)
	var ownScenes, sameHeading, all []int
	headings := 0
	for i, s := range t.Scenes {
		all = append(all, i)
		if own(s) {
			ownScenes = append(ownScenes, i)
		}
		if s.Key.Heading == tag.Heading {
			headings++
		}
		if s.Key.Heading == tag.Heading || own(s) {
			sameHeading = append(sameHeading, i)
		}
	}
	// its own scene is sure by its number, or by a heading no other
	// scene has: which of several it is can shift (a scene put before)
	sure := numbered || headings == 1
	accept := func(c cand) bool {
		return (c.own && sure) || c.score >= 2 || (len(want) > 1 && t.Count(want) == 1)
	}
	// its own scene when numbered (the heading may have changed); else
	// the scenes with its heading together (a scene with that heading put
	// before it shifts which it is); else anywhere (moved)
	groups := [][]int{sameHeading, all}
	if numbered {
		groups = [][]int{ownScenes, sameHeading, all}
	}
	for _, g := range groups {
		if c, ok := best(g); ok && accept(c) {
			return t.Words[c.i].Start, t.Words[c.i+len(want)-1].End, t.SceneOf[c.i], true
		}
	}
	return 0, 0, -1, false
}

// WordsAt tells whether the words from i are want.
func (t *Text) WordsAt(i int, want []string) bool {
	if i+len(want) > len(t.Words) {
		return false
	}
	for k, w := range want {
		if t.Words[i+k].Norm != w {
			return false
		}
	}
	return true
}

// Count is how often the words stand in the body.
func (t *Text) Count(want []string) int {
	n := 0
	for i := range t.Words {
		if t.WordsAt(i, want) {
			n++
		}
	}
	return n
}

// Place finds every tag of a breakdown in the text.
func (t *Text) Place(f *Breakdown) []Placed {
	out := make([]Placed, 0, len(f.Tags))
	for _, tag := range f.Tags {
		e, _ := f.Element(tag.Element)
		p := Placed{Tag: tag, Element: e, Scene: -1}
		if d, err := textfrag.ParseDirective(strings.TrimPrefix(tag.At, "text=")); err == nil {
			p.Words = d.Start
		}
		if start, end, sc, ok := t.Locate(tag); ok {
			p.Start, p.End, p.Scene = start, end, sc
		} else {
			p.Lost = true
		}
		out = append(out, p)
	}
	return out
}

// WordRange is the words a selection [start, end) of runes touches,
// [i, j) (none: i == j): with nothing selected, the word at the cursor.
func (t *Text) WordRange(start, end int) (int, int) {
	if start > end {
		start, end = end, start
	}
	i := -1
	j := -1
	for k, w := range t.Words {
		touches := w.End > start && w.Start < end
		if start == end {
			touches = w.Start <= start && start <= w.End
		}
		if touches {
			if i < 0 {
				i = k
			}
			j = k + 1
		} else if i >= 0 {
			break
		}
	}
	if i < 0 {
		return 0, 0
	}
	return i, j
}

// TagWords tags words [i, j) of the text as an element of category: the
// element named by the words (made if new) and the tag, both added to f.
// It tells which element and whether the tag is new (the same element
// on the same words is not tagged twice).
func (f *Breakdown) TagWords(t *Text, i, j int, category string) (Element, bool) {
	name := strings.Join(strings.Fields(string(t.Runes[t.Words[i].Start:t.Words[j-1].End])), " ")
	name = strings.Trim(name, `*_"“”'’‘`)
	if c, ok := lex.TagCategoryOf(category); ok {
		category = c.Name
		if c.Name == lex.CastCategory {
			name = strings.ToUpper(name)
		}
	} else if c, ok := f.CategoryOf(category); ok {
		category = c.Name
	} else { // a category of one's own, new
		f.Categories = append(f.Categories, Category{ID: NewID(), Name: category,
			Color: OwnCategoryColours[len(f.Categories)%len(OwnCategoryColours)]})
	}
	e := f.ElementFor(category, name)
	key, at := t.AnchorOf(i, j)
	for _, p := range t.Place(f) {
		if p.Tag.Element == e.ID && !p.Lost && p.Start == t.Words[i].Start && p.End == t.Words[j-1].End {
			return e, false
		}
	}
	f.Tags = append(f.Tags, Tag{Element: e.ID, SceneKey: key, At: at})
	return e, true
}

// Untag takes away the tags placed over [start, end) of runes (with
// nothing selected: at the cursor); it tells how many. An element left
// with no tag goes too.
func (f *Breakdown) Untag(t *Text, start, end int) int {
	if start > end {
		start, end = end, start
	}
	placedTags := t.Place(f)
	var keep []Tag
	n := 0
	for k, p := range placedTags {
		hit := !p.Lost && p.End > start && p.Start < end
		if start == end {
			hit = !p.Lost && p.Start <= start && start <= p.End
		}
		if hit {
			n++
			continue
		}
		keep = append(keep, f.Tags[k])
	}
	f.Tags = keep
	f.PruneElements()
	return n
}

// PruneElements drops the elements no tag is of.
func (f *Breakdown) PruneElements() {
	used := map[string]bool{}
	for _, t := range f.Tags {
		used[t.Element] = true
	}
	f.Elements = slices.DeleteFunc(f.Elements, func(e Element) bool { return !used[e.ID] })
}

// IsDone tells whether a scene is marked done.
func (f *Breakdown) IsDone(s Scene) bool {
	return slices.ContainsFunc(f.Done, func(d SceneKey) bool { return d.Is(s) })
}

// Is tells whether a key names a scene: by its number, else (one of
// them without) by its heading and which of those it is.
func (d SceneKey) Is(s Scene) bool {
	if d.Scene != "" && d.Scene == s.Key.Scene {
		return true
	}
	return (d.Scene == "" || s.Key.Scene == "") && d.Heading == s.Key.Heading && d.Nth == s.Key.Nth
}

// SetDone marks a scene done, or not.
func (f *Breakdown) SetDone(s Scene, done bool) {
	f.Done = slices.DeleteFunc(f.Done, func(d SceneKey) bool { return d.Is(s) })
	if done {
		f.Done = append(f.Done, s.Key)
	}
}

// Progress is how far the breakdown is: the scenes done of those to do
// (OMITTED ones aside), and the first not done.
type Progress struct {
	Done, Total int
	Next        int // the first scene not done (-1: none)
}

func (f *Breakdown) Progress(t *Text) Progress {
	p := Progress{Next: -1}
	for i, s := range t.Scenes {
		if s.Omitted {
			continue
		}
		p.Total++
		if f.IsDone(s) {
			p.Done++
		} else if p.Next < 0 {
			p.Next = i
		}
	}
	return p
}

// Percent is the part done, rounded down (100 only when all are).
func (p Progress) Percent() int {
	if p.Total == 0 {
		return 0
	}
	return p.Done * 100 / p.Total
}

// ReportScenes maps the text's scenes to the report's (-1: none): one
// to one when there are as many, else by their numbers, in order.
func ReportScenes(t *Text, rep *lexreport.Report) []int {
	out := make([]int, len(t.Scenes))
	if rep == nil {
		for i := range out {
			out[i] = -1
		}
		return out
	}
	if len(rep.Scenes) == len(t.Scenes) {
		for i := range out {
			out[i] = i
		}
		return out
	}
	j := 0
	for i, s := range t.Scenes {
		out[i] = -1
		for k := j; k < len(rep.Scenes); k++ {
			if rep.Scenes[k].ID() == s.Label {
				out[i], j = k, k+1
				break
			}
		}
	}
	return out
}

// ReportBreakdown is the breakdown as Lexington's report takes it: each
// scene's elements by its Order, the tags' scenes being the report's.
func ReportBreakdown(f *Breakdown, ps []Placed) lexreport.Breakdown {
	b := lexreport.Breakdown{Elements: map[int][]lexreport.Element{}}
	for _, c := range f.Categories {
		b.Categories = append(b.Categories, lex.TagCategory{ID: c.ID, Name: c.Name, Color: c.Color})
	}
	for _, p := range ps {
		if p.Lost || p.Scene < 0 {
			continue
		}
		c, ok := f.CategoryOf(p.Element.Category)
		name := p.Element.Category
		if ok {
			name = c.Name
		}
		b.Elements[p.Scene+1] = append(b.Elements[p.Scene+1], lexreport.Element{Category: name, Name: p.Element.Shown()})
	}
	return b
}

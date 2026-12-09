// SPDX-License-Identifier: MIT OR GPL-3.0-or-later

package production

import (
	"bytes"
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strings"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/LaPingvino/lexington/fdx"
	"github.com/LaPingvino/lexington/fountain"
	"github.com/LaPingvino/lexington/lex"
	lexreport "github.com/LaPingvino/lexington/report"
	"github.com/LaPingvino/lexington/rules"
)

// The breakdown in and out (Accolade's docs/PRODUCTION.md §13): Final Draft's tags
// (FDX <TagData>, Lexington's fdx.ParseTags and FDXWriter.Tags) and
// Beat's (the Tags and TagDefinitions of its data block at the script's
// end: character ranges, read once when the script is opened, while
// Beat's "Text Length" says the text is as Beat left it), and Celtx's
// (a project's tagged spans, Lexington's celtx.ParseTags, its departments
// as the standard categories: celtxDepartments). All become tags
// anchored by their words, as Accolade's own.

// TagElementWords tags words [i, j) of the text as an existing element.
func (f *Breakdown) TagElementWords(t *Text, i, j int, elementID string) bool {
	key, at := t.AnchorOf(i, j)
	tag := Tag{Element: elementID, SceneKey: key, At: at}
	for _, x := range f.Tags {
		if x == tag {
			return false
		}
	}
	f.Tags = append(f.Tags, tag)
	return true
}

// TagRunes tags runes [start, end) of the text (to whole words) as an
// element; it tells whether a tag was added.
func (f *Breakdown) TagRunes(t *Text, start, end int, elementID string) bool {
	i, j := t.WordRange(start, end)
	if i == j || t.SceneOf[i] < 0 {
		return false
	}
	return f.TagElementWords(t, i, j, elementID)
}

// AddSet adds a tag set's categories and elements (the standard
// categories by name; one's own kept).
func (f *Breakdown) AddSet(set *lex.TagSet) {
	for _, c := range set.Categories {
		if _, ok := f.CategoryOf(c.Name); !ok {
			color := c.Color
			if color == "" { // one of its own without (Celtx's): as TagWords gives
				color = OwnCategoryColours[len(f.Categories)%len(OwnCategoryColours)]
			}
			f.Categories = append(f.Categories, Category{ID: c.ID, Name: c.Name, Color: color})
		}
	}
	for _, e := range set.Elements {
		cat := e.Category
		if c, ok := set.Category(e.Category); ok {
			cat = c.Name
		}
		if _, ok := f.Element(e.ID); !ok {
			f.Elements = append(f.Elements, Element{ID: e.ID, Category: cat, Name: e.Name})
		}
	}
}

// FDXBreakdown is an FDX's tags as a breakdown of the Fountain text
// written from it.
func FDXBreakdown(data []byte, text string, s Script) (Breakdown, int) {
	sp, set, byRow, err := fdx.ParseTags(bytes.NewReader(data))
	if err != nil {
		return Breakdown{Version: 1}, 0
	}
	return rowsBreakdown(sp, set, byRow, text, s)
}

// CeltxBreakdown is a Celtx project's tags (of its screenplay s, read
// with them by celtx.ParseTags) as a breakdown of the Fountain text
// written from it: its departments as the standard categories.
func CeltxBreakdown(s lex.Screenplay, set *lex.TagSet, byRow map[int][]lex.LineTag, text string,
	sc Script) (Breakdown, int) {
	return rowsBreakdown(s, celtxCategories(set), byRow, text, sc)
}

// celtxDepartments are Celtx's departments (as its project.rdf types
// them, by lex.TagCategoryOf's key) that Lexington's names and aliases
// do not already make a standard category. Cast, Props, Sound, Location,
// Wardrobe, Makeup, Extras, Vehicles, Animals, Music, Stunts, Camera,
// SetDressing, Greenery, Security, SpecialEquipment, AdditionalLabour,
// AnimalHandler, MechanicalFX, OpticalFX and Misc are; the rest (Actor,
// the player of a part, and any other) stay a category of their own
// under Celtx's name. docs/help/coming-from.md lists them.
var celtxDepartments = map[string]string{
	"specialfx": "Special Effects",
	"livestock": "Animals",
}

// celtxCategories is a Celtx tag set with its departments as the
// standard categories where celtxDepartments maps them.
func celtxCategories(set *lex.TagSet) *lex.TagSet {
	if set == nil {
		return nil
	}
	out := &lex.TagSet{}
	to := map[string]string{} // a department's category ID → the standard's
	for _, c := range set.Categories {
		key := strings.Map(func(r rune) rune {
			if unicode.IsLetter(r) || unicode.IsDigit(r) {
				return unicode.ToLower(r)
			}
			return -1
		}, c.Name)
		if std, ok := lex.TagCategoryOf(celtxDepartments[key]); ok {
			to[c.ID] = std.ID
			continue
		}
		out.Categories = append(out.Categories, c)
	}
	for _, e := range set.Elements {
		if id, ok := to[e.Category]; ok {
			e.Category = id
		}
		out.Elements = append(out.Elements, e)
	}
	return out
}

// rowsBreakdown is a screenplay's tags by row (fdx.ParseTags's, or
// celtx.ParseTags's) as a breakdown of the Fountain text written from it
// (a row of several lines, a Celtx action with line breaks, is found by
// its first and its tags in all of them).
func rowsBreakdown(s lex.Screenplay, set *lex.TagSet, byRow map[int][]lex.LineTag, text string,
	sc Script) (Breakdown, int) {
	f := Breakdown{Version: 1}
	if set == nil || len(byRow) == 0 {
		return f, 0
	}
	f.AddSet(set)
	lines := rowLines(s, text)
	bt := ReadText(text, sc)
	n := 0
	for _, row := range slices.Sorted(maps.Keys(byRow)) {
		tags := byRow[row]
		if row >= len(lines) || lines[row] < 0 {
			continue
		}
		line := lines[row]
		last := min(line+strings.Count(strings.TrimSpace(s[row].Contents), "\n"), len(bt.LineStart)-1)
		rowText := string(bt.Runes[bt.LineStart[line]:LineEnd(bt, last)])
		for _, tag := range tags {
			b := lex.TagIndex(rowText, tag.Text, tag.At)
			if b < 0 {
				b = lex.TagIndex(rowText, tag.Text, 0)
			}
			if b < 0 {
				continue
			}
			start := bt.LineStart[line] + utf8.RuneCountInString(rowText[:b])
			end := start + utf8.RuneCountInString(tag.Text)
			for _, id := range tag.Elements {
				if f.TagRunes(bt, start, end, id) {
					n++
				}
			}
		}
	}
	f.PruneElements()
	return f, n
}

// LineEnd is where a line of the text ends (before its line break).
func LineEnd(t *Text, line int) int {
	if line+1 < len(t.LineStart) {
		return t.LineStart[line+1] - 1
	}
	return len(t.Runes)
}

// rowLines are the lines of the Fountain written from a screenplay that
// its rows are on (-1: none): each found in the next lines holding its
// text, as marksOnText finds them.
func rowLines(s lex.Screenplay, text string) []int {
	lines := strings.Split(text, "\n")
	out := make([]int, len(s))
	at := 0
	for r, row := range s {
		out[r] = -1
		key := strings.ToUpper(strings.TrimSpace(lex.StripNotes(row.Contents)))
		key, _, _ = strings.Cut(key, "\n") // a row of several lines: by its first
		key = strings.TrimSpace(key)
		if key == "" || row.Type == lex.TypeBoneyard {
			continue
		}
		for k := at; k < len(lines) && k < at+40; k++ {
			if strings.Contains(strings.ToUpper(lines[k]), key) {
				out[r], at = k, k+1
				break
			}
		}
	}
	return out
}

// BeatMarker and BeatEnd open and close Beat's data block
// (BeatDocumentSettings.m).
const (
	BeatMarker = "/* If you're seeing this, you can remove the following stuff - BEAT:"
	BeatEnd    = "END_BEAT */"
)

// ErrBeatChanged is why Beat's tags are not read: the script was changed
// since Beat saved them.
var ErrBeatChanged = errors.New( //nolint:staticcheck // Beat is a name, and Accolade shows this as it is
	"Beat's tags not read: the script was changed since Beat saved them")

// beatSettings is what Accolade reads of Beat's block.
type beatSettings struct {
	TextLength *int `json:"Text Length"`
	Tags       []struct {
		Range      []int  `json:"range"`
		Type       string `json:"type"`
		Definition string `json:"definition"`
	} `json:"Tags"`
	TagDefinitions []struct {
		Type string `json:"type"`
		Name string `json:"name"`
		ID   string `json:"id"`
	} `json:"TagDefinitions"`
}

// BeatBreakdown reads the tags of Beat's data block in text: their
// ranges (UTF-16 units of the text before the block) as tags by words.
// The error is ErrBeatChanged when there were some and none were read.
//
//nolint:gocyclo // moved from Accolade whole: Beat's block, read step by step
func BeatBreakdown(text string, sc Script) (f Breakdown, n int, err error) {
	f = Breakdown{Version: 1}
	at := strings.LastIndex(text, BeatMarker)
	if at < 0 {
		return f, 0, nil
	}
	block := text[at+len(BeatMarker):]
	end := strings.LastIndex(block, BeatEnd)
	if end < 0 {
		return f, 0, nil
	}
	var s beatSettings
	if err := json.Unmarshal([]byte(strings.TrimSpace(block[:end])), &s); err != nil || len(s.Tags) == 0 {
		return f, 0, nil
	}
	body := text[:at]
	units := utf16.Encode([]rune(body))
	// Beat counts the text without its block; the line breaks before the
	// block may or may not be counted
	if n := s.TextLength; n != nil && (*n > len(units) || *n < len(utf16.Encode([]rune(strings.TrimRight(body, "\n"))))) {
		return f, 0, ErrBeatChanged
	}
	// a UTF-16 offset → a rune offset
	runeAt := make([]int, len(units)+1)
	r := 0
	for u := 0; u < len(units); {
		runeAt[u] = r
		if utf16.IsSurrogate(rune(units[u])) && u+1 < len(units) {
			runeAt[u+1] = r
			u += 2
		} else {
			u++
		}
		r++
	}
	runeAt[len(units)] = r
	bt := ReadText(text, sc)
	ids := map[string]string{} // Beat's definition → the element
	for _, d := range s.TagDefinitions {
		cat := d.Type
		if c, ok := lex.TagCategoryOf(d.Type); ok {
			cat = c.Name
		}
		name := strings.TrimSpace(d.Name)
		if c, _ := lex.TagCategoryOf(cat); c.Name == lex.CastCategory {
			name = strings.ToUpper(name)
		}
		ids[d.ID] = f.ElementFor(cat, name).ID
	}
	for _, t := range s.Tags {
		if len(t.Range) < 2 || t.Range[0] < 0 || t.Range[1] <= 0 || t.Range[0]+t.Range[1] > len(units) {
			continue
		}
		id := ids[t.Definition]
		if id == "" {
			continue
		}
		if f.TagRunes(bt, runeAt[t.Range[0]], runeAt[t.Range[0]+t.Range[1]], id) {
			n++
		}
	}
	f.PruneElements()
	return f, n, nil
}

// Merge adds another breakdown's elements and tags to f (an
// element of the same category and name is the same; a tag already
// there is not added again). It tells how many tags were added.
func (f *Breakdown) Merge(o Breakdown) int {
	for _, c := range o.Categories {
		if _, ok := f.CategoryOf(c.Name); !ok {
			f.Categories = append(f.Categories, c)
		}
	}
	idOf := map[string]string{}
	for _, e := range o.Elements {
		idOf[e.ID] = f.ElementFor(e.Category, e.Name).ID
	}
	n := 0
	for _, t := range o.Tags {
		t.Element = idOf[t.Element]
		if t.Element == "" {
			continue
		}
		dup := false
		for _, x := range f.Tags {
			dup = dup || x == t
		}
		if !dup {
			f.Tags = append(f.Tags, t)
			n++
		}
	}
	f.PruneElements()
	return n
}

// ExportTags are the breakdown as Lexington writes it: the set, and the
// tags by line (from 1), with cues the cast from the cues added.
//
//nolint:gocyclo // moved from Accolade whole: the tags, then the cast from the cues
func ExportTags(f *Breakdown, bt *Text, ps []Placed, lang rules.Language, aliases map[string]string,
	cues bool) (*lex.TagSet, map[int][]lex.LineTag) {
	set := &lex.TagSet{}
	for _, c := range f.Categories {
		set.Categories = append(set.Categories, lex.TagCategory{ID: c.ID, Name: c.Name, Color: c.Color})
	}
	for _, e := range f.Elements {
		c, _ := f.CategoryOf(e.Category)
		// Final Draft's element name: the shown one
		set.Elements = append(set.Elements, lex.TagElement{ID: e.ID, Category: c.ID, Name: e.Shown()})
	}
	lineTags := map[int][]lex.LineTag{}
	add := func(line int, text string, at int, id string) {
		for k, t := range lineTags[line] {
			if t.Text == text && t.At == at {
				if !slices.Contains(t.Elements, id) {
					lineTags[line][k].Elements = append(lineTags[line][k].Elements, id)
				}
				return
			}
		}
		lineTags[line] = append(lineTags[line], lex.LineTag{Text: text, At: at, Elements: []string{id}})
	}
	for _, p := range ps {
		if p.Lost {
			continue
		}
		line, col := bt.LineCol(p.Start)
		lineRunes := bt.Runes[bt.LineStart[line]:LineEnd(bt, line)]
		words := lex.TagPlain(string(bt.Runes[p.Start:p.End]), false)
		at := strings.Count(lex.TagPlain(string(lineRunes[:col]), false), words)
		add(line+1, words, at, p.Element.ID)
	}
	if !cues {
		return set, lineTags
	}
	// the cast from the cues: who speaks is tagged where they speak
	cast, _ := lex.TagCategoryOf(lex.CastCategory)
	castIDs := map[string]string{}
	for _, e := range f.Elements {
		if c, _ := f.CategoryOf(e.Category); c.Name == lex.CastCategory {
			castIDs[strings.ToUpper(e.Name)] = e.ID
			castIDs[CastName(e.Shown())] = e.ID
		}
	}
	body := bt.Content[:bt.script.Body]
	for _, row := range fountain.ParseLinesIn(lang, strings.NewReader(body)) {
		if row.Type != lex.TypeSpeaker || row.Source <= 0 {
			continue
		}
		cue := lexreport.CueName(row.Contents)
		name := cue
		if a, ok := aliases[strings.ToUpper(cue)]; ok {
			name = a
		}
		if name == "" {
			continue
		}
		id := castIDs[strings.ToUpper(name)]
		if id == "" {
			id = NameID(name)
			castIDs[strings.ToUpper(name)] = id
			set.Elements = append(set.Elements, lex.TagElement{ID: id, Category: cast.ID, Name: name})
		}
		add(row.Source, cue, 0, id)
	}
	return set, lineTags
}

// SPDX-License-Identifier: MIT OR GPL-3.0-or-later

package production

import (
	"slices"
	"strings"
	"unicode"

	"github.com/LaPingvino/lexington/textfrag"

	"github.com/LaPingvino/lexington/fountain"
	"github.com/LaPingvino/lexington/lex"
	lexreport "github.com/LaPingvino/lexington/report"
)

// The cast a scene is introduced to: by the screenplay's convention a
// character's name stands in capitals in the action where they come in
// ("The police superintendent OTCHUMYELOV crosses the square"), so a
// scene's cast is who speaks in it, who is introduced in it so, and who
// is tagged as a cast member. Introduced is a character the script knows
// already (the Characters pane's model: who speaks somewhere, who is in
// the character list, their other names, the learned not characters
// aside), named in capitals in the action: not any word in capitals, so
// sounds (BANG), props, CUT TO and the language's own words stay out, and
// a script whose letters have no capitals introduces nobody so. A name
// can be marked as not the scene's cast (notIntroduced in breakdown.json:
// Accolade's Production pane, its Break down stage).

// Introduced is a character introduced in a scene.
type Introduced struct {
	Name       string // as the reports have it: a cue's, in capitals
	Scene      int    // the text's scene
	Start, End int    // the runes of its first place in the scene
}

// IntroducedCast are the characters introduced in capitals in the
// action, once per scene, in the order they are: read once per text.
func (t *Text) IntroducedCast() []Introduced {
	t.introOnce.Do(func() { t.intro = findIntroduced(t) })
	return t.intro
}

// capsWord tells whether a word is written in capitals: a letter in
// capitals and none in small letters.
func capsWord(rs []rune) bool {
	upper := false
	for _, r := range rs {
		if unicode.IsLower(r) {
			return false
		}
		upper = upper || unicode.IsUpper(r)
	}
	return upper
}

//nolint:gocyclo,funlen // moved from Accolade whole: one walk down the action
func findIntroduced(t *Text) []Introduced {
	if len(t.Scenes) == 0 {
		return nil
	}
	// the characters the script knows, by their names' words
	known := map[string]string{}
	most := 0
	know := func(name, as string) {
		ws := textfrag.Words(name)
		if len(ws) == 0 || as == "" {
			return
		}
		known[strings.Join(ws, " ")] = as
		most = max(most, len(ws))
	}
	var chars []Known
	if t.script.Known != nil {
		chars = t.script.Known()
	}
	for _, c := range chars {
		for _, n := range c.Names {
			know(n, c.As)
		}
	}
	if len(known) == 0 {
		return nil
	}
	body := t.Content[:min(max(t.script.Body, 0), len(t.Content))]
	var out []Introduced
	seen := map[[2]any]bool{}
	inTitle := false
	for _, row := range fountain.ParseLinesIn(t.script.Lang, strings.NewReader(body)) {
		switch row.Type {
		case lex.TypeTitlePage:
			inTitle = true
		case lex.TypeNewPage:
			inTitle = false
		}
		if inTitle || row.Type != lex.TypeAction || row.Source <= 0 || row.Source > len(t.LineStart) {
			continue
		}
		from := t.LineStart[row.Source-1]
		to := len(t.Runes)
		if row.Source < len(t.LineStart) {
			to = t.LineStart[row.Source] - 1
		}
		sc := t.SceneAt(from)
		if sc < 0 || t.Scenes[sc].Omitted {
			continue
		}
		words := WordsIn(t.Printed, from, to) // notes blanked
		// runs of words in capitals, only spaces between them
		for i := 0; i < len(words); {
			if !capsWord(t.Printed[words[i].Start:words[i].End]) {
				i++
				continue
			}
			j := i + 1
			for j < len(words) && capsWord(t.Printed[words[j].Start:words[j].End]) &&
				strings.TrimSpace(string(t.Printed[words[j-1].End:words[j].Start])) == "" {
				j++
			}
			// the longest names the run has, from its start on
			for k := i; k < j; {
				n := min(most, j-k)
				for ; n > 0; n-- {
					if name, ok := knownAt(known, t, words[k:k+n]); ok {
						if key := [2]any{sc, name}; !seen[key] {
							seen[key] = true
							out = append(out, Introduced{Name: name, Scene: sc, Start: words[k].Start, End: words[k+n-1].End})
						}
						break
					}
				}
				k += max(n, 1)
			}
			i = j
		}
	}
	return out
}

// knownAt is the character words name, if one: as written, or with a
// possessive's 's off the last (OTCHUMYELOV'S).
func knownAt(known map[string]string, t *Text, ws []Word) (string, bool) {
	norms := make([]string, len(ws))
	for i, w := range ws {
		norms[i] = w.Norm
	}
	if name, ok := known[strings.Join(norms, " ")]; ok {
		return name, true
	}
	last := ws[len(ws)-1]
	raw := string(t.Printed[last.Start:last.End])
	for _, s := range []string{"'S", "’S"} {
		if strings.HasSuffix(raw, s) {
			norms[len(norms)-1] = strings.TrimSuffix(last.Norm, "s")
			name, ok := known[strings.Join(norms, " ")]
			return name, ok
		}
	}
	return "", false
}

// CastName is a name as the reports name the cast: a cue's, in capitals.
func CastName(s string) string {
	return strings.ToUpper(lexreport.CueName(strings.TrimSpace(s)))
}

// IsNotIntroduced tells whether a name is marked as not a scene's cast.
func (f *Breakdown) IsNotIntroduced(name string, s Scene) bool {
	return slices.ContainsFunc(f.NotIntroduced, func(n Named) bool { return n.Name == name && n.Is(s) })
}

// SetIntroduced counts a name introduced in a scene as its cast, or not.
func (f *Breakdown) SetIntroduced(name string, s Scene, cast bool) {
	f.NotIntroduced = slices.DeleteFunc(f.NotIntroduced, func(n Named) bool { return n.Name == name && n.Is(s) })
	if !cast {
		f.NotIntroduced = append(f.NotIntroduced, Named{Name: name, SceneKey: s.Key})
	}
}

// IntroducedIn are the characters introduced in a scene, and whether
// each counts (not marked otherwise).
func (f *Breakdown) IntroducedIn(t *Text, sc int) (out []Introduced, counts []bool) {
	for _, in := range t.IntroducedCast() {
		if in.Scene == sc {
			out = append(out, in)
			counts = append(counts, !f.IsNotIntroduced(in.Name, t.Scenes[sc]))
		}
	}
	return out, counts
}

// ReportWith is the reports and the breakdown as the production's
// reports take them (the breakdown sheets, the stripboard, the Day Out of
// Days, the one-liner, the panes' cast numbers): each scene's elements
// by the report's Order (the text's scenes mapped to the report's by
// ReportScenes), the characters introduced in it first as its cast
// members, and the report's characters in the scenes they are introduced
// in as well as those they speak in.
func ReportWith(f *Breakdown, ps []Placed, t *Text, rep lexreport.Report) (lexreport.Report, lexreport.Breakdown) {
	m := ReportScenes(t, &rep)
	moved := make([]Placed, 0, len(ps))
	for _, p := range ps {
		if p.Scene >= 0 && p.Scene < len(m) {
			p.Scene = m[p.Scene]
		}
		if p.Scene >= 0 {
			moved = append(moved, p)
		}
	}
	b := ReportBreakdown(f, moved)
	in := map[string][]int{} // the report's scenes each is introduced in
	byScene := map[int][]lexreport.Element{}
	for _, x := range t.IntroducedCast() {
		if x.Scene >= len(m) || m[x.Scene] < 0 || f.IsNotIntroduced(x.Name, t.Scenes[x.Scene]) {
			continue
		}
		k := m[x.Scene]
		byScene[k+1] = append(byScene[k+1], lexreport.Element{Category: lex.CastCategory, Name: x.Name})
		in[x.Name] = append(in[x.Name], k)
	}
	for order, es := range byScene {
		b.Elements[order] = append(es, b.Elements[order]...)
	}
	return withIntroduced(rep, in), b
}

// withIntroduced is the report with its characters in the scenes they
// are introduced in (by index) too: their scenes, first and last, length.
func withIntroduced(rep lexreport.Report, in map[string][]int) lexreport.Report {
	if len(in) == 0 {
		return rep
	}
	order := map[string]int{}
	for i, sc := range rep.Scenes {
		order[sc.ID()] = i
	}
	rep.Characters = slices.Clone(rep.Characters)
	for i, c := range rep.Characters {
		ks := in[c.Name]
		if len(ks) == 0 {
			continue
		}
		c.Scenes = slices.Clone(c.Scenes)
		for _, k := range ks {
			sc := rep.Scenes[k]
			if !slices.Contains(c.Scenes, sc.ID()) {
				c.Scenes = append(c.Scenes, sc.ID())
				c.Eighths += sc.Eighths
			}
		}
		slices.SortStableFunc(c.Scenes, func(a, b string) int { return order[a] - order[b] })
		first, last := rep.Scenes[order[c.Scenes[0]]], rep.Scenes[order[c.Scenes[len(c.Scenes)-1]]]
		c.First, c.FirstPage, c.Last, c.LastPage = first.ID(), first.Page, last.ID(), last.Page
		rep.Characters[i] = c
	}
	return rep
}

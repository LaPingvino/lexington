package pdfin

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/LaPingvino/lexington/lex"
)

// Coloured text. Text printed in a colour without a revision's mark in
// the margin is a colour the writer gave it, imported as that colour and
// nothing more. A scene whose coloured text is all (or nearly all) in
// one colour, which is most of its text, gets it as its colour: one
// note on its heading, which is both its colour and a tag: the nearest
// plain name when a colour note knows it ([[Blue]], lex.ColorName and
// lex.ColorRGB), else the colour itself ([[#943634]]). The writer can
// rename the tag to what the colour means. A line, or words in it, in another colour than its
// scene's gives its element that tag. Black (and what is as dark, or
// gray) gives nothing, nor does a colour most of the script is in (the
// document's default), nor the many shades of an OCR layer. Coloured
// text with a revision's mark is a revision (revisionByInk), not a
// colour.

// sceneShare is how much of a scene's coloured letters must be in one
// colour for it to be the scene's (and that colour at least half of all
// its letters).
const sceneShare = 0.85

// maxInks is how many colours (of 20 letters or more) a script may have
// for them to be the writer's.
const maxInks = 12

// tagOf is the tag a colour (#rrggbb) is known by.
func tagOf(ink string) string {
	var c [3]uint8
	if _, err := fmt.Sscanf(ink, "#%02x%02x%02x", &c[0], &c[1], &c[2]); err != nil {
		return ink
	}
	name, _ := lex.ColorName(c)
	if _, ok := lex.ColorRGB(name); !ok {
		return ink // a name no colour note knows ("Dark Red"): the colour itself
	}
	return name
}

// colourScenes gives the scenes of out and their elements the colours
// of their text: owner is, for each line of body, the element of out it
// went into.
func colourScenes(out lex.Screenplay, body []line, owner []int) lex.Screenplay {
	// the lines of each element, in order
	lines := map[int][]int{}
	coloured := false
	for i, o := range owner {
		if o >= 0 && o < len(out) && !body[i].revised {
			lines[o] = append(lines[o], i)
			for ink := range body[i].inks() {
				coloured = coloured || ink != ""
			}
		}
	}
	if !coloured {
		return out
	}
	// the document's own inks: many shades (an OCR layer's text, each
	// word in the colour of the scan under it) are no writer's colours;
	// one ink for most of the text is the document's default, as black
	// is
	doc, all := map[string]int{}, 0
	for i := range body {
		for ink, n := range body[i].inks() {
			doc[ink] += n
			all += n
		}
	}
	shades := 0
	for ink, n := range doc {
		if ink != "" && n >= 20 {
			shades++
		}
		if ink != "" && float64(n) >= 0.6*float64(all) {
			return out
		}
	}
	if shades > maxInks {
		return out
	}
	tagged := map[int]map[string]bool{} // the tags given to each element
	tag := func(k int, ink string) {
		k = tagTarget(out, k)
		if k < 0 {
			return
		}
		if tagged[k] == nil {
			tagged[k] = map[string]bool{}
		}
		if t := tagOf(ink); !tagged[k][t] {
			tagged[k][t] = true
			out[k].Contents += " [[" + t + "]]"
		}
	}
	for start := 0; start < len(out); {
		end := start + 1
		for end < len(out) && out[end].Type != lex.TypeScene {
			end++
		}
		heading := out[start].Type == lex.TypeScene
		// the scene's letters by colour, its heading's aside (often black)
		total, by := 0, map[string]int{}
		for k := start; k < end; k++ {
			if heading && k == start {
				continue
			}
			for _, i := range lines[k] {
				for ink, n := range body[i].inks() {
					by[ink] += n
					total += n
				}
			}
		}
		// (black is no colour: a black line in a coloured scene, a
		// credit over the picture, takes nothing from it, as long as the
		// colour is most of the scene)
		scene := ""
		for ink, n := range by {
			if ink != "" && float64(n) >= sceneShare*float64(total-by[""]) && 2*n >= total {
				scene = ink
			}
		}
		if heading && scene != "" {
			out[start].Contents += " [[" + tagOf(scene) + "]]"
		}
		// the lines and words in another colour
		for k := start; k < end; k++ {
			for _, i := range lines[k] {
				// (in one order, so that a line in two colours reads the same
				// every time)
				inks := body[i].inks()
				for _, ink := range slices.Sorted(maps.Keys(inks)) {
					if ink != "" && ink != scene && inks[ink] >= 3 {
						tag(k, ink)
					}
				}
			}
		}
		start = end
	}
	return out
}

// tagTarget is the element a tag for element k goes on: a line of action
// or speech, where a note reads as one (on a name or a parenthetical it
// would change what the line is): the speech's first line for its name
// or a parenthetical; -1 for none.
func tagTarget(out lex.Screenplay, k int) int {
	switch out[k].Type {
	case lex.TypeAction, lex.TypeDialog, lex.TypeCenter, lex.TypeLyrics:
		return k
	case lex.TypeSpeaker, lex.TypeParen:
		for j := k + 1; j < len(out); j++ {
			switch out[j].Type {
			case lex.TypeDialog:
				return j
			case lex.TypeParen, lex.TypeSpeaker, lex.TypeDualNext:
			default:
				return -1
			}
		}
	}
	return -1
}

// revisionByInk is the revision set a line with a revision's mark is in
// by its colour, where its page's header names none: the set of one of
// names (the revision order's colours) that the colour's plain name is
// ("Blue" text marked in the margin is the Blue set); "" for none.
func revisionByInk(l line, names []string) string {
	best, most := "", 0
	for ink, n := range l.inks() {
		if ink != "" && n > most {
			best, most = ink, n
		}
	}
	if best == "" {
		return ""
	}
	t := tagOf(best)
	for _, n := range names {
		if strings.EqualFold(n, t) {
			return n
		}
	}
	return ""
}

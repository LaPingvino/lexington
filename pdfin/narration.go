package pdfin

import (
	"math"
	"regexp"
	"strings"

	"github.com/LaPingvino/lexington/lex"
)

// A narrated script's layout (Amélie's English typescript): the names in
// capitals (bold) at the speech's indent, 1" in, a parenthetical on the
// name's line ("MARTA (from the stairs)", where a French continuité
// dialoguée sets it: Franck Haro, Écrire un scénario pour le cinéma,
// Eyrolles, p. 31, though Haro centres the name and the speech); the action at the margin, the shots described in
// brackets there; and the narrator's paragraphs at the speech's indent
// without a name over them, in quotes (and italics), a description of
// what we see between two of them. Such a paragraph is the narrator's
// speech: the last voice-over's (VOICE OVER, VOICE OVER - MARTA), and a
// paragraph after it, a blank line between, goes on with it (a list of
// what someone likes, a quotation's next paragraph).

// narration is a narrated layout; the zero value is none.
type narration struct {
	speech float64        // the speech's indent from the margin
	first  string         // the script's first narrator, for a paragraph before any
	names  map[string]int // the names over a speech at its indent, and how often
}

func (n narration) on() bool { return n.speech > 0 }

// atSpeech: a line stands at the speech's indent.
func (n narration) atSpeech(l line, margin float64) bool {
	return math.Abs(l.x()-margin-n.speech) < 0.2
}

// narrator is a voice-over's name: VOICE OVER, VOICE OVER - MARTA,
// NARRATOR, MARTA (V.O.).
var narrator = regexp.MustCompile(`(?i)\b(voice[ -]?over|voice[ -]?off|narrat(or|ion|rice)|v\.\s?o\.?)`)

// quoted: a paragraph that opens with a quotation mark, as OCR reads one
// too (two apostrophes for a double quote).
func quoted(text string) bool {
	return strings.HasPrefix(text, `"`) || strings.HasPrefix(text, "“") || strings.HasPrefix(text, "''") ||
		strings.HasPrefix(text, "„") || strings.HasPrefix(text, "«")
}

// paraStart: line i starts a paragraph: the first on its page, or a
// blank line (or more) over it, or under a line at another indent.
func paraStart(ls []line, i int, step float64) bool {
	if i == 0 || ls[i-1].Page != ls[i].Page {
		return true
	}
	return ls[i].Y-ls[i-1].Y > 1.5*step || math.Abs(ls[i].x()-ls[i-1].x()) > 0.35
}

// narrationOf finds a narrated layout: many names at one indent under 1.3"
// with their speech at it too, few where a screenplay's names stand, and
// paragraphs in quotes at that indent with no name over them.
func narrationOf(ls []line, margin, step float64) narration {
	if len(ls) < 100 {
		return narration{}
	}
	at := map[int]int{} // the names' speech indents, in twentieths of an inch
	names, usual := 0, 0
	var first string
	seen := map[string]int{}
	for i := 0; i+1 < len(ls); i++ {
		l, nx := ls[i], ls[i+1]
		if nx.Page != l.Page || nx.Y-l.Y > 1.5*step || !cueCaps(l.text()) || !nameLike(l.text()) || nx.upper() ||
			strings.HasPrefix(nx.text(), "(") {
			continue
		}
		d := l.x() - margin
		switch {
		case d >= nameFrom && d < nameTo:
			usual++
		case d >= dialogueFrom-0.2 && d < parenFrom && math.Abs(nx.x()-l.x()) < 0.15:
			at[int(math.Round(d*20))]++
			names++
			seen[nameKey(cueBase(l.text()))]++
			if first == "" && narrator.MatchString(cueBase(l.text())) {
				first = strings.TrimSpace(cueBase(l.text()))
			}
		}
	}
	if names < 20 || usual*3 > names {
		return narration{}
	}
	best, c := 0, 0
	for k, v := range at {
		if s := v + at[k-1] + at[k+1]; s > c || s == c && k < best {
			best, c = k, s
		}
	}
	n := narration{speech: float64(best) / 20, first: first, names: seen}
	// the narrator's paragraphs: in quotes at the speech's indent, with no
	// name over them
	paras := 0
	for i, l := range ls {
		if n.atSpeech(l, margin) && quoted(l.text()) && paraStart(ls, i, step) &&
			(i == 0 || ls[i-1].Page != l.Page || !n.atSpeech(ls[i-1], margin) || ls[i].Y-ls[i-1].Y > 1.5*step) {
			paras++
		}
	}
	if paras < 5 || first == "" {
		return narration{}
	}
	return n
}

// lastNarrator is the name of the last voice-over that spoke in the
// scene out ends in, else the script's first (a character's voice-over,
// VOICE OVER - MARTA, is hers in her scene only).
func (n narration) lastNarrator(out lex.Screenplay) string {
	for k := len(out) - 1; k >= 0 && out[k].Type != lex.TypeScene; k-- {
		if out[k].Type == lex.TypeSpeaker && narrator.MatchString(out[k].Contents) {
			return strings.TrimSpace(cueBase(out[k].Contents))
		}
	}
	return n.first
}

// speechBefore is the speaker of the speech out ends with, a blank line
// after it or not ("" if it ends with none).
func speechBefore(out lex.Screenplay) (name string, blank bool) {
	k := len(out) - 1
	if k >= 0 && out[k].Type == lex.TypeEmpty {
		k, blank = k-1, true
	}
	if k < 0 || out[k].Type != lex.TypeDialog {
		return "", blank
	}
	return speakerBefore(out[:k+1]), blank
}

// paragraph reads line i, a paragraph's first line at the speech's
// indent with no name over it, as the narrator's: a speech of its own
// (the name to put over it), or the speech before it going on (more:
// the blank line between them goes). ok is false for a line that is not
// such a paragraph.
func (n narration) paragraph(ls []line, i int, out lex.Screenplay, prev lex.ElementType, margin, step float64) (name string, more, ok bool) {
	l := ls[i]
	// (a speech going on from the page before is the speech's still)
	if !n.atSpeech(l, margin) || !paraStart(ls, i, step) || prev == lex.TypeSpeaker || prev == lex.TypeParen ||
		prev == lex.TypeDialog {
		return "", false, false
	}
	// (not a name itself, over its speech)
	if cueCaps(l.text()) && nameLike(l.text()) {
		return "", false, false
	}
	// (in quotes: the narrator's; a song's lyric in italics, unquoted, is
	// none of his)
	text := l.text()
	open := quoted(text)
	if who, blank := speechBefore(out); who != "" && blank && i > 0 && n.atSpeech(ls[i-1], margin) &&
		(ls[i-1].Page != l.Page || l.Y-ls[i-1].Y <= 2.6*step) {
		// after a speech, a blank line between (or the page's foot): the
		// narrator goes on; a character's speech goes on too, unless a
		// quotation opens
		if narrator.MatchString(who) || !quoted(text) {
			return "", true, true
		}
	}
	if !open {
		return "", false, false
	}
	if name = n.lastNarrator(out); name == "" {
		return "", false, false
	}
	return name, false, true
}

// name: line l, at the speech's indent, is a name over its speech (next):
// one the script names more than once, in capitals, its speech close
// under it at the same indent. A name at a page's top, after a speech
// at the foot of the page before, is no line of that speech.
func (n narration) name(l line, next *line, margin float64) bool {
	t := l.text()
	return n.atSpeech(l, margin) && next != nil && math.Abs(next.x()-l.x()) < 0.15 && !next.upper() &&
		cueCaps(t) && nameLike(t) && n.names[nameKey(cueBase(t))] >= 2
}

// openName: line l, at the speech's indent, is a name with a
// parenthetical on its line that goes on on the next ("KEEPER (looking
// out to sea, his hand" / "over his eyes)"): the name and the
// parenthetical's start.
func (n narration) openName(ls []line, i int, margin, step float64) (name, paren string, ok bool) {
	l := ls[i]
	t := l.text()
	k := strings.Index(t, " (")
	if k <= 0 || !n.atSpeech(l, margin) || !paraStart(ls, i, step) || !openParen(t) {
		return "", "", false
	}
	name = strings.TrimSpace(t[:k])
	if !cueCaps(name) || !nameLike(name) {
		return "", "", false
	}
	return name, strings.TrimSpace(t[k:]), true
}

// footName: line i, at the speech's indent, is a name at its page's foot
// (with its parenthetical on its line or not), its speech at the top of
// the next page at the same indent.
func (n narration) footName(ls []line, i int, margin float64) bool {
	l := ls[i]
	if i+1 >= len(ls) || ls[i+1].Page == l.Page || !n.atSpeech(l, margin) || !n.atSpeech(ls[i+1], margin) ||
		ls[i+1].upper() {
		return false
	}
	t := l.text()
	return cueCaps(t) && nameLike(t)
}

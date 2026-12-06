package fountain

import (
	"strings"

	"github.com/LaPingvino/lexington/lex"
	"github.com/LaPingvino/lexington/rules"
)

// Lexington before 1.19 read Fountain more loosely than the spec
// (ParseLoose): a scene word started a heading anywhere, a line in
// capitals right after action was a character cue, any line ending in
// " TO:" a transition, and a line of spaces ended a speech. KeepLoose
// writes a script that relied on that so that Parse reads it as
// ParseLoose did, the lines otherwise as written:
//
//   - a heading or a cue without a blank line before it gets one (or,
//     where a blank line would change the line before, its force mark,
//     "." or "@");
//   - a transition the spec does not see gets ">";
//   - a line of spaces that ended a speech is emptied;
//   - another line that reads otherwise is forced where Fountain has a
//     mark for it ("!" action, "." heading, "@" character).
//
// So too a heading by a scene word that needs its dot from 1.67.3 (ENE.,
// INNEN.; rules.Undotted) written without it: "ENE KUIREJO" is forced,
// ".ENE KUIREJO", as is a line the old reading took for one ("Ene de la
// domo…" after a blank line, which the old reading made a heading).
//
// It decides by parsing both ways, line by line, as Force does.

// KeepLoose is text, read with the scene words lang, written so that
// Parse reads each of its lines as ParseLoose reads them; places is how
// many of its lines it changed, a blank line added before one counted
// with it (0: the text is as it was, both read it alike): the places
// LoosePlaces lists, each of their edits made.
func KeepLoose(text string, scenes []string) (kept string, places int) {
	return KeepLooseIn(text, rules.Words(scenes))
}

// KeepLooseIn is KeepLoose with a language's rules.
func KeepLooseIn(text string, lang rules.Language) (kept string, places int) {
	lines, _, _ := keepLines(text, lang)
	if lines == nil {
		return text, 0
	}
	return joinKept(lines), len(keptPlaces(strings.Split(text, "\n"), lines))
}

// keepLines are the lines of KeepLoose's text, and the elements text is
// read as loosely (want) and by the spec (spec), by line; lines nil when
// both read it alike.
func keepLines(text string, lang rules.Language) (lines []keptLine, want, spec map[int]string) {
	want, spec = elementsOf(text, lang, true), elementsOf(text, lang, false)
	if sameElements(want, spec) {
		return nil, want, spec
	}
	was := strings.Split(text, "\n")
	lines = make([]keptLine, len(was))
	for i, l := range was {
		lines[i] = keptLine{text: l, origin: i + 1}
	}
	// each change can change what the lines after it are: only the first
	// line of each run that reads otherwise is changed, then all is read
	// again, until nothing changes
	for range len(lines) + 1 {
		var changed bool
		if lines, changed = keepPass(lines, want, elementsOf(joinKept(lines), lang, false)); !changed {
			break
		}
	}
	return lines, want, spec
}

// keepPass changes the first line of each run of lines that the spec
// reads (got, by line of the lines as they are) otherwise than want (by
// line of the text): changed, whether it changed any.
func keepPass(lines []keptLine, want, got map[int]string) (next []keptLine, changed bool) {
	inRun := false
	next = make([]keptLine, 0, len(lines)+1)
	for k := 0; k < len(lines); k++ {
		l := lines[k]
		if l.origin == 0 || want[l.origin] == got[k+1] {
			inRun = inRun && l.origin == 0
			next = append(next, l)
			continue
		}
		if inRun {
			next = append(next, l)
			continue
		}
		inRun = true
		w := want[l.origin]
		switch {
		case k+2 < len(lines) && lines[k+1].origin == 0:
			// the blank line added before the next line changed this
			// one ("BOB" before a heading is a name only without
			// it): that line gets its force mark instead
			after := lines[k+2]
			after.mark(want[after.origin])
			next = append(next, l, after)
			k += 2
			changed = true
		case w == lex.TypeEmpty && strings.TrimSpace(l.text) == "":
			next = append(next, keptLine{origin: l.origin}) // spaces that ended a speech
			changed = true
		case wantsBlank(w, l, next):
			next = append(next, keptLine{}, l) // the blank line the spec wants
			changed = true
		default:
			if l.mark(w) {
				changed = true
			}
			next = append(next, l)
		}
	}
	return next, changed
}

// wantsBlank: the line l, to be read as w, needs a blank line before it
// (a heading's or a cue's), after the lines before it.
func wantsBlank(w string, l keptLine, before []keptLine) bool {
	return (w == lex.TypeScene || w == lex.TypeSpeaker) && !l.marked &&
		len(before) > 0 && strings.TrimSpace(before[len(before)-1].text) != ""
}

// keptPlace is a line of the text KeepLoose was given that it changed:
// its line (from 1), n lines from there, and what they are in the kept
// text, the blank lines added before them included ("\nBOB"). A line of
// spaces emptied takes the line after it along (n 2): its note
// (LoosePlaces) goes there, as one on the line itself would make it a
// line of notes.
type keptPlace struct {
	origin, n int
	text      string
}

// keptPlaces are the lines KeepLoose changed, from the text's lines was
// to its own lines, in order.
func keptPlaces(was []string, lines []keptLine) []keptPlace {
	now := make([]string, len(was)) // each line as kept, by origin
	added := ""
	for _, l := range lines {
		if l.origin == 0 {
			added += l.text + "\n"
			continue
		}
		now[l.origin-1], added = added+l.text, ""
	}
	var out []keptPlace
	for i := 0; i < len(was); i++ {
		if now[i] == was[i] {
			continue
		}
		p := keptPlace{i + 1, 1, now[i]}
		if now[i] == "" && i+1 < len(was) {
			p.n, p.text = 2, now[i]+"\n"+now[i+1]
			i++
		}
		out = append(out, p)
	}
	return out
}

// keptLine is a line of KeepLoose's text: its line in the text it was
// given (from 1; 0 for a blank line added), and whether a force mark was
// tried on it.
type keptLine struct {
	text   string
	origin int
	marked bool
}

// mark puts the force mark for t before the line, if Fountain has one
// and it has none yet.
func (l *keptLine) mark(t string) bool {
	m, ok := keepMarks[t]
	if !ok || l.marked || forced(strings.TrimSpace(l.text)) {
		return false
	}
	l.text, l.marked = string(m)+strings.TrimLeft(l.text, " \t"), true
	return true
}

func joinKept(lines []keptLine) string {
	out := make([]string, len(lines))
	for i, l := range lines {
		out[i] = l.text
	}
	return strings.Join(out, "\n")
}

// keepMarks are the marks KeepLoose adds, by the element they force.
var keepMarks = map[string]byte{lex.TypeScene: '.', lex.TypeAction: '!', lex.TypeSpeaker: '@', lex.TypeTrans: '>'}

// elementsOf are the elements text is read as with the scene words
// lang, by line (from 1): each line's first row; the rows the parser
// adds (dual dialogue's, the title page's) left out. loose: as ParseLoose
// reads it.
func elementsOf(text string, lang rules.Language, loose bool) map[int]string {
	out := map[int]string{}
	for _, row := range parse(lang, strings.NewReader(text), true, loose) {
		switch row.Type {
		case lex.TypeDualOpen, lex.TypeDualNext, lex.TypeDualClose, lex.TypeTitlePage, lex.TypeNewPage, lex.TypeMetaSection:
			continue
		}
		if _, ok := out[row.Source]; !ok && row.Source > 0 {
			out[row.Source] = row.Type
		}
	}
	return out
}

func sameElements(a, b map[int]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if b[k] != v {
			return false
		}
	}
	return true
}

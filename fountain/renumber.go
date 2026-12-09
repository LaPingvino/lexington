package fountain

import (
	"regexp"
	"slices"
	"strings"

	"github.com/LaPingvino/lexington/lex"
	"github.com/LaPingvino/lexington/rules"
)

// Scene numbers in a Fountain text: locking them, renumbering them,
// taking them out (Accolade's Production menu, Lexington's -renumber).
// The numbering is lex's (PlanRenumber, UnlockPlan); this is where its
// plan meets the text: the headings read with their numbers (#12#, or in
// a heading pattern's words, 场景12), a heading written with its new
// number, an OMITTED heading whose number goes dropped with its old
// scene kept as boneyard, and the production block's lines that say how
// the script is numbered:
//
//	/* Production
//	scene numbers: locked, 10A
//	numbered before the lock: 3, 7A
//	omitted runs: print as one
//	numbers in headings: on
//	*/
//
// "scene numbers" is the lock, with the lettering it was locked with
// (lex.NumberStyle). "numbered before the lock" names the numbers the
// writer typed before it ("none" for none), so that unlocking can take
// out exactly what the lock wrote. "omitted runs" prints a run of
// OMITTED headings as one (12-14 OMITTED). "numbers in headings" is
// whether the numbers are written in the headings' words, for a language
// whose heading patterns have a number.

// The production block's keys.
const (
	SceneLockKey         = "scene numbers"
	HandNumbersKey       = "numbered before the lock"
	OmittedRunsKey       = "omitted runs"
	OmittedRunsOne       = "print as one"
	NumbersInHeadingsKey = "numbers in headings"
)

// BlockLine is the value of a block's line of key (the first; any case),
// and whether it has one.
func BlockLine(inside, key string) (string, bool) {
	for line := range strings.SplitSeq(inside, "\n") {
		k, value, ok := strings.Cut(line, ":")
		if ok && strings.EqualFold(strings.TrimSpace(k), key) {
			return value, true
		}
	}
	return "", false
}

// WithBlockLine is the block's inside with the line of key set to value
// (where it was, else last), the other lines kept.
func WithBlockLine(inside, key, value string) string {
	var lines []string
	set := false
	line := key + ": " + value
	if inside != "" {
		for _, l := range strings.Split(inside, "\n") {
			if k, _, ok := strings.Cut(l, ":"); ok && strings.EqualFold(strings.TrimSpace(k), key) {
				if !set {
					lines = append(lines, line)
					set = true
				}
				continue
			}
			lines = append(lines, l)
		}
	}
	if !set {
		lines = append(lines, line)
	}
	return strings.Trim(strings.Join(lines, "\n"), "\n")
}

// WithoutBlockLine is the block's inside without the line of key.
func WithoutBlockLine(inside, key string) string {
	var lines []string
	for _, line := range strings.Split(inside, "\n") {
		if k, _, ok := strings.Cut(line, ":"); ok && strings.EqualFold(strings.TrimSpace(k), key) {
			continue
		}
		lines = append(lines, line)
	}
	return strings.Trim(strings.Join(lines, "\n"), "\n")
}

// SceneLock is the production block's "scene numbers:" line.
type SceneLock struct {
	Locked bool
	Style  lex.NumberStyle
}

// SceneLockIn reads the lock from the production block's inside:
// "scene numbers: locked", with the style after a comma or in brackets,
// any case.
func SceneLockIn(inside string) SceneLock {
	value, ok := BlockLine(inside, SceneLockKey)
	v := strings.ToLower(value)
	if !ok || !strings.Contains(v, "locked") || strings.Contains(v, "unlocked") {
		return SceneLock{}
	}
	l := SceneLock{Locked: true}
	if strings.Contains(v, "a11") || strings.Contains(v, "a1 ") || strings.Contains(v, "before") {
		l.Style = lex.NumberBefore
	}
	return l
}

// String is the lock's line.
func (l SceneLock) String() string {
	return SceneLockKey + ": locked, " + l.Style.String()
}

// WithSceneLock is the block's inside with the lock's line set (nil:
// taken out), the other lines kept; a new one goes first.
func WithSceneLock(inside string, l *SceneLock) string {
	if l == nil {
		return WithoutBlockLine(inside, SceneLockKey)
	}
	if _, ok := BlockLine(inside, SceneLockKey); ok {
		return WithBlockLine(inside, SceneLockKey, strings.TrimPrefix(l.String(), SceneLockKey+": "))
	}
	return strings.Trim(l.String()+"\n"+inside, "\n")
}

// HandNumbersIn are the numbers the script had before its lock; known is
// false for a lock without the line (made before it existed).
func HandNumbersIn(inside string) (nums map[string]bool, known bool) {
	value, ok := BlockLine(inside, HandNumbersKey)
	if !ok {
		return nil, false
	}
	return lex.ParseHandNumbers(value), true
}

// OmittedRunsIn tells whether the script prints a run of OMITTED
// headings as one.
func OmittedRunsIn(inside string) bool {
	value, ok := BlockLine(inside, OmittedRunsKey)
	return ok && strings.Contains(strings.ToLower(value), "one")
}

// WithOmittedRuns is the block's inside with the setting on or off (its
// line taken out), the other lines kept.
func WithOmittedRuns(inside string, one bool) string {
	if one {
		return WithBlockLine(inside, OmittedRunsKey, OmittedRunsOne)
	}
	return WithoutBlockLine(inside, OmittedRunsKey)
}

// NumbersLineIn is the block's "numbers in headings:" value: "on",
// "off", or "" (no line: the language's default).
func NumbersLineIn(inside string) string {
	for line := range strings.SplitSeq(inside, "\n") {
		key, value, ok := strings.Cut(line, ":")
		if !ok || !strings.EqualFold(strings.TrimSpace(key), NumbersInHeadingsKey) {
			continue
		}
		switch v := strings.ToLower(strings.TrimSpace(value)); {
		case strings.HasPrefix(v, "off"), strings.HasPrefix(v, "no"):
			return "off"
		case v != "":
			return "on"
		}
	}
	return ""
}

// LanguageNumbersHeadings tells whether a language writes its headings
// by a pattern with the scene number in it: its numbers in the headings
// by default.
func LanguageNumbersHeadings(l rules.Language) bool {
	if l.HeadingForm() == rules.SceneForm {
		return false
	}
	for _, p := range append([]string{l.HeadingForm()}, l.Headings...) {
		if slices.Contains(rules.PatternSlots(p), rules.SlotNumber) {
			return true
		}
	}
	return false
}

// WithPageLockRenamed is the block's inside with its page lock's pages
// following the scenes' new numbers (lex.PageLock.Renamed; to as
// lex.RenumberedScenes gives it), the lock's own line as it was.
func WithPageLockRenamed(inside string, to map[string]string) string {
	from, end, ok := lex.PageLockLines(inside)
	l := lex.ParsePageLock(inside)
	if !ok || l == nil {
		return inside
	}
	renamed, changed := l.Renamed(to)
	if !changed {
		return inside
	}
	lines := strings.Split(inside, "\n")
	pages := strings.Split(renamed.Text(), "\n")[1:]
	out := append(append(append([]string(nil), lines[:from+1]...), pages...), lines[end:]...)
	return strings.Join(out, "\n")
}

// SceneHead is a scene heading of a text: its line (from 0), the line as
// written, and its number ("" none). Stray: a number left inside the
// heading by text typed after it ("INT. HOUSE #1A# - DAY"), which
// Fountain does not read as its number (Text has it taken out), or a
// number in its words other than its #n#; either is written anew.
// InWords: its number is in its words (a heading pattern's {n}).
type SceneHead struct {
	Line    int
	Text    string
	Number  string
	Stray   bool
	InWords bool
}

// strayNumber is a scene number inside a heading, not at its end.
var strayNumber = regexp.MustCompile(`\s#([^#\s]+)#\s`)

// ReadSceneHead reads a heading's number: Fountain's #12# first, then
// one in its words (d: the language's dialect, nil for none), then a
// stray #12# inside it.
func ReadSceneHead(line int, text string, d *Dialect) SceneHead {
	h := SceneHead{Line: line, Text: text}
	_, h.Number = lex.SceneNumber(strings.TrimSpace(text))
	if d != nil {
		if n, ok := d.HeadingNumber(text); ok {
			h.InWords = true
			switch {
			case h.Number == "":
				h.Number = n
			case n != h.Number: // Fountain's is the one: the lock's, the breakdown's
				h.Stray = true
			}
		}
	}
	if m := strayNumber.FindStringSubmatchIndex(text); h.Number == "" && m != nil {
		// moved to the end: a locked number is not given twice
		h.Number, h.Stray = text[m[2]:m[3]], true
		h.Text = text[:m[0]] + " " + text[m[1]:]
	}
	return h
}

// Omitted tells whether the heading is an OMITTED one.
func (h SceneHead) Omitted() bool {
	_, omitted := lex.OmittedNumber(h.Text)
	return omitted
}

// RenumberScenes are the headings as lex's renumbering sees them.
func RenumberScenes(heads []SceneHead) []lex.RenumberScene {
	out := make([]lex.RenumberScene, len(heads))
	for i, h := range heads {
		out[i] = lex.RenumberScene{Number: h.Number, Omitted: h.Omitted()}
	}
	return out
}

// HeadingDialect is the dialect a language's headings' numbers in their
// words are read and written by; nil for one without heading patterns.
func HeadingDialect(lang rules.Language) *Dialect {
	d := NewDialect(lang)
	if !d.HasPatterns() {
		return nil
	}
	return d
}

// SceneHeads are the scene headings of a script's text (its body, before
// the end blocks), read in lang: not those in a boneyard (an omitted
// scene's old heading).
func SceneHeads(body string, lang rules.Language) []SceneHead {
	lines := strings.Split(body, "\n")
	d := HeadingDialect(lang)
	var out []SceneHead
	for _, r := range ParseLinesIn(lang, strings.NewReader(body)) {
		if r.Type == lex.TypeScene && r.Source > 0 && r.Source <= len(lines) {
			if n := len(out); n > 0 && out[n-1].Line == r.Source-1 {
				continue
			}
			out = append(out, ReadSceneHead(r.Source-1, lines[r.Source-1], d))
		}
	}
	return out
}

// NumberWriter writes a number into a heading: in its words where it
// has one there or the script has them there (InWords) and its words
// can take one, else as Fountain's #12#. Move: the number moves to where
// it goes, out of the other place (Accolade's Number Scenes in Headings
// turned on or off); else a heading with both keeps both, equal.
type NumberWriter struct {
	Dialect *Dialect
	InWords bool
	Move    bool
}

// Write is heading h with number n ("" none).
func (nw NumberWriter) Write(h SceneHead, n string) string {
	d := nw.Dialect
	if d != nil && (nw.InWords || h.InWords && !nw.Move) {
		text := h.Text
		if nw.Move && n != "" {
			text = lex.WithSceneNumber(text, "")
		}
		if out, ok := d.WithHeadingNumber(text, n); ok {
			return out
		}
	}
	text := h.Text
	if nw.Move && h.InWords && d != nil { // out of the words, to #n#
		if out, ok := d.WithHeadingNumber(text, ""); ok {
			text = out
		}
	}
	return lex.WithSceneNumber(text, n)
}

// LineEdit is a change to a text by its lines: lines [From, To) become
// Lines; no Lines takes them out, their line ends with them.
type LineEdit struct {
	From, To int
	Lines    []string
}

// omittedSceneOpen is how an OMITTED scene's text is kept once its
// number is gone: no number, nothing for RestoreScene to bring it back as.
const omittedSceneOpen = omittedOpen + " scene"

// boneyardClose is the line that closes a boneyard block.
const boneyardClose = "*/"

// DropOmitted is the edit that takes OMITTED heading h out of lines, its
// "/* Omitted 12" block (OmitScene's) kept as "/* Omitted scene", the
// old heading in it without its number. Without a block under it the
// heading goes, its line with it.
func DropOmitted(lines []string, h SceneHead) LineEdit {
	at := h.Line + 1
	for at < len(lines) && strings.TrimSpace(lines[at]) == "" {
		at++
	}
	closing := -1
	if at < len(lines) {
		if first := strings.TrimSpace(lines[at]); strings.HasPrefix(first, omittedOpen) && first != omittedSceneOpen {
			for k := at + 1; k < len(lines); k++ {
				if strings.TrimSpace(lines[k]) == boneyardClose {
					closing = k
					break
				}
			}
		}
	}
	if closing < 0 {
		return LineEdit{From: h.Line, To: h.Line + 1}
	}
	kept := append([]string(nil), lines[at+1:closing]...)
	if len(kept) > 0 { // the old heading, without its number
		if _, n := lex.SceneNumber(strings.TrimSpace(kept[0])); n != "" {
			kept[0] = lex.WithSceneNumber(kept[0], "")
		}
	}
	out := append(append([]string{omittedSceneOpen}, kept...), boneyardClose)
	return LineEdit{From: h.Line, To: closing + 1, Lines: out}
}

// PlanEdits are the edits that write plan p into the headings, in order
// through the text: a heading with another number (or a stray one, or
// with nw.Move any) written anew by nw; a dropped OMITTED heading taken
// out (DropOmitted).
func PlanEdits(lines []string, heads []SceneHead, p lex.RenumberPlan, nw NumberWriter) []LineEdit {
	var out []LineEdit
	for i, h := range heads {
		if p.Drop[i] {
			out = append(out, DropOmitted(lines, h))
			continue
		}
		if p.Numbers[i] == h.Number && !h.Stray && !nw.Move {
			continue
		}
		if t := nw.Write(h, p.Numbers[i]); t != lines[h.Line] {
			out = append(out, LineEdit{From: h.Line, To: h.Line + 1, Lines: []string{t}})
		}
	}
	return out
}

// ApplyLineEdits is lines with the edits made (in order, none
// overlapping).
func ApplyLineEdits(lines []string, edits []LineEdit) []string {
	var out []string
	at := 0
	for _, e := range edits {
		out = append(out, lines[at:e.From]...)
		out = append(out, e.Lines...)
		at = e.To
	}
	return append(out, lines[at:]...)
}

// WithEndBlock is text with its end block of that name holding inside
// ("" takes it out): a new one goes after the script, before the other
// end blocks, as Accolade writes it.
func WithEndBlock(text, name, inside string) string {
	blocks, body := EndBlocks(text)
	start, end := -1, -1
	for _, b := range blocks {
		if b.Name == name {
			start, end = b.Start, b.End
		}
	}
	if start < 0 {
		if strings.TrimSpace(inside) == "" {
			return text
		}
		end = body
		start = len(strings.TrimRight(text[:body], "\n"))
	}
	block := ""
	if strings.TrimSpace(inside) != "" {
		m := EndBlockMarks(name)
		escaped := strings.ReplaceAll(strings.TrimRight(inside, "\n"), m.Close, m.Escaped)
		block = "\n\n" + m.Open + "\n" + escaped + "\n" + m.Close
	}
	if end == len(text) { // nothing after it: the script ends with a new line
		block += "\n"
	}
	return text[:start] + block + text[end:]
}

// Renumbered is what RenumberText did: the text, and the headings it
// found, as lex saw them, and the plan written.
type Renumbered struct {
	Text   string
	Heads  []SceneHead
	Scenes []lex.RenumberScene
	Plan   lex.RenumberPlan
}

// RenumberText renumbers a script's text (read in lang) as s says, as
// Accolade's Renumber Scenes does: the headings written with their new
// numbers (in their words where they have them there), dropped OMITTED
// scenes kept as boneyard, and in the production block the lock's
// "numbered before" line, the OMITTED runs setting and the page lock's
// scenes following. A locked script is numbered in its lock's style.
// The problems (a range backwards, a list's items not read) are
// returned, and nothing is done.
func RenumberText(text string, lang rules.Language, s lex.RenumberStrategy) (Renumbered, []string) {
	blocks, body := EndBlocks(text)
	inside := ""
	for _, b := range blocks {
		if b.Name == EndProduction {
			inside = b.Inside
		}
	}
	heads := SceneHeads(text[:body], lang)
	scenes := RenumberScenes(heads)
	res := Renumbered{Text: text, Heads: heads, Scenes: scenes}
	labels := make([]string, len(scenes))
	for i, sc := range scenes {
		labels[i] = sc.Number
	}
	var bad []string
	if s.Backwards(len(heads)) {
		bad = append(bad, "the range's end comes before its start in the script")
	}
	if bad = append(bad, s.ListErrors(labels)...); len(bad) > 0 {
		return res, bad
	}
	lock := SceneLockIn(inside)
	res.Plan = lex.PlanRenumber(scenes, s, lex.RenumberAt{}, lock.Style)
	was := inside
	if lock.Locked {
		hand, _ := HandNumbersIn(inside)
		inside = WithBlockLine(inside, HandNumbersKey, lex.HandNumbersAfter(scenes, res.Plan, hand))
	}
	if s.Omitted != lex.OmittedDrop { // drop leaves the setting as it is
		inside = WithOmittedRuns(inside, s.Omitted == lex.OmittedPrintRuns)
	}
	inside = WithPageLockRenamed(inside, lex.RenumberedScenes(scenes, res.Plan))
	if inside != was {
		text = WithEndBlock(text, EndProduction, inside) // after the script: the headings' lines hold
	}
	inWords := false
	switch NumbersLineIn(inside) {
	case "on":
		inWords = true
	case "":
		inWords = LanguageNumbersHeadings(lang) &&
			(len(heads) == 0 || slices.ContainsFunc(heads, func(h SceneHead) bool { return h.InWords }))
	}
	nw := NumberWriter{Dialect: HeadingDialect(lang), InWords: inWords}
	lines := strings.Split(text, "\n")
	res.Text = strings.Join(ApplyLineEdits(lines, PlanEdits(lines, heads, res.Plan, nw)), "\n")
	return res, nil
}

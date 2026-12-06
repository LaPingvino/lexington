package rules

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/LaPingvino/lexington/lex"
)

// The ways an element goes on the line of the element before it
// (Format.Join).
const (
	// JoinAfter: right after the other's text, after the Separator
	// (NAME (softly), NAME: text); its next lines at its own margins.
	JoinAfter = "after"
	// JoinIndent: at its own left margin on the other's last line, when
	// that line ends before it (NAME:<tab>text); else after the
	// Separator. Its next lines at its own margins.
	JoinIndent = "indent"
	// JoinRight: at the right of the other's last line, against its own
	// right margin (a transition at the end of the action); on a line
	// of its own, at the right, when it does not fit.
	JoinRight = "right"
)

// JoinModes are the values of Format.Join ("" for a line of its own).
var JoinModes = []string{"", JoinAfter, JoinIndent, JoinRight}

// KeyTime is the format of a scene heading's time of day (the words
// after its last dash), when a set has it: a heading slot (HeadingSlot)
// printed on the heading's line as its Join says (right: at the right of
// the line), in its style; without it the time is the heading's text.
const KeyTime ConfigKey = SlotTime

// headingSlotKeys are the keys of a heading's parts a set may print
// apart from it (HeadingSlot), each a slot of the heading (Slots).
var headingSlotKeys = []string{SlotNumber, SlotIO, SlotPlace, SlotTime}

// HeadingSlot tells whether an element's key is a part of a scene
// heading (one of its slots: KeyTime its time) that a format with that
// key prints apart from the heading's text: a Continued row of the
// heading (Arrange), never a row of its own, which continues nothing
// after the heading's own text does.
func HeadingSlot(key string) bool { return slices.Contains(headingSlotKeys, key) }

// joinsTo are the elements an element continues when its format does
// not say (Format.To): a parenthetical and dialogue the cue, a
// transition the action (a heading's part its heading: HeadingSlot).
var joinsTo = map[string]string{
	KeyParen.String(): KeySpeaker.String(), KeyDialog.String(): KeySpeaker.String(),
	KeyTrans.String(): KeyAction.String(),
}

// JoinsTo is the element a format's element continues the line of: its
// To, else the one it follows in a script (a parenthetical and dialogue
// the cue, a transition the action, a heading's part the heading), else
// any.
func (s Set) JoinsTo(key string) string {
	if to := s[key].To; to != "" {
		return to
	}
	if HeadingSlot(key) {
		return KeyScene.String()
	}
	return joinsTo[key]
}

// JoinFormat is the format of a row printed on another's line (Join):
// its key's, with the margins of the element it joins (JoinsTo) when it
// has none of its own (a time format that says only Join = "right").
func (s Set) JoinFormat(key string) Format {
	f := s.Get(key)
	if f.Left == 0 && f.Right == 0 {
		if to := s.JoinsTo(key); to != "" {
			o := s.Get(to)
			f.Left, f.Right = o.Left, o.Right
		}
	}
	return f
}

// Arrange is a screenplay as the set prints it, for the writers that lay
// a script out (PDF, DOCX, ODT, HTML, LaTeX): what the set's formats say
// of the text rather than of where it stands. A format with Caps puts
// its lines in capitals (notes left as they are); a scene format with a
// Number pattern puts each heading's number before it (the headings
// without one numbered in order), not in the margins. A row whose format
// Joins the element before it (a parenthetical the cue, dialogue the
// cue, a transition the action, with the blank lines between them) goes
// in that row's Continued, to be printed on its line (JoinRows); a
// heading's part with a format of its own that Joins (KeyTime: its time
// of day) is a Continued row of the heading, of the part's Type
// (HeadingSlot). Rows in dual dialogue are left apart here: a writer joins them
// in their columns once it knows how the columns print (the name once,
// a parenthetical across both), with JoinColumn. The script itself is
// not changed; a set that says none of this gives it back as it is.
func (s Set) Arrange(sp lex.Screenplay) lex.Screenplay {
	if !s.arranges() {
		return sp
	}
	out := make(lex.Screenplay, 0, len(sp))
	dual, scenes := false, 0
	for _, l := range sp {
		l.Continued = ""
		switch l.Type {
		case lex.TypeDualOpen:
			dual = true
		case lex.TypeDualClose:
			dual = false
		case lex.TypeScene:
			l.Contents, scenes = s.numbered(l.Contents, scenes)
		}
		key := s.keyOf(l.Type, dual)
		if f, ok := s[key]; ok && f.Caps {
			l.Contents = Upper(l.Contents)
		}
		if l.Type == lex.TypeScene {
			l = s.slotsAside(l)
		}
		out = append(out, l)
	}
	out, _ = s.join(out, false)
	return out
}

// JoinRows are rows with each row whose format Joins the element before
// it on that row's line (in its Continued), as Arrange joins a script's
// rows outside dual dialogue: for rows printed together that Arrange
// did not see together (dual dialogue's name printed once, with the
// parentheticals under it).
func (s Set) JoinRows(rows lex.Screenplay) lex.Screenplay {
	out, _ := s.join(rows, false)
	return out
}

// JoinColumn is a column of dual dialogue's rows joined as JoinRows
// joins rows, by the dual format's Join (dualparen) when it has one,
// else by the element's own (paren): a name with the parenthetical after
// it, or with its speech, on one line in the column as outside it. With
// each row, how many of the rows given it holds (the blank lines between
// joined rows among them).
func (s Set) JoinColumn(rows lex.Screenplay) (lex.Screenplay, []int) {
	return s.join(rows, true)
}

// ColumnJoinFormat is the format of a row printed on another's line in a
// column of dual dialogue: the dual format (dualparen) with its own Join,
// Separator and To, else the element's (paren).
func (s Set) ColumnJoinFormat(key string) Format {
	f := s.Get(s.keyOf(key, true))
	if f.Join == "" {
		base := s.JoinFormat(key)
		f.Join, f.Separator, f.To = base.Join, base.Separator, base.To
	}
	return f
}

// join folds the rows that Join the one before them into its Continued
// (in a column of dual dialogue: by ColumnJoinFormat), and counts the
// rows each row out holds. The rows' own Continued are kept: rows joined
// already join no further but by what they end with.
func (s Set) join(rows lex.Screenplay, column bool) (lex.Screenplay, []int) {
	if !s.joining() {
		return rows, slices.Repeat([]int{1}, len(rows))
	}
	out := make(lex.Screenplay, 0, len(rows))
	counts := make([]int, 0, len(rows))
	dual := false
	anchor := -1 // the row of out the next may join: its last printed one
	for _, l := range rows {
		switch l.Type {
		case lex.TypeDualOpen:
			dual = true
		case lex.TypeDualClose:
			dual = false
		}
		f, ok := s[string(l.Type)]
		if column {
			f, ok = s.ColumnJoinFormat(string(l.Type)), true
		}
		if ok && f.Join != "" && !f.Hide && (column || !dual) && anchor >= 0 && s.joins(out, anchor, string(l.Type), f.To) {
			out, counts = continueOn(out, counts, anchor, l)
			continue
		}
		out = append(out, l)
		counts = append(counts, 1)
		switch l.Type {
		case lex.TypeEmpty:
		case lex.TypeNewPage, lex.TypeDualOpen, lex.TypeDualNext, lex.TypeDualClose, lex.TypeTitlePage:
			anchor = -1
		default:
			anchor = len(out) - 1
		}
	}
	return out, counts
}

// joining reports whether any element of the set Joins the one before
// it (a heading's parts aside: Arrange puts them on its line).
func (s Set) joining() bool {
	for k, f := range s {
		if f.Join != "" && !f.Hide && !HeadingSlot(k) {
			return true
		}
	}
	return false
}

// continueOn folds the row l into out[anchor], the row it joins: the
// blank lines between them go (their counts to the anchor's), and l with
// the rows joined on it already continue the anchor's line.
func continueOn(out lex.Screenplay, counts []int, anchor int, l lex.Line) (lex.Screenplay, []int) {
	for len(out) > anchor+1 {
		out, counts[anchor] = out[:len(out)-1], counts[anchor]+counts[len(counts)-1]
		counts = counts[:len(counts)-1]
	}
	for _, c := range append(lex.Screenplay{{Type: l.Type, Contents: l.Contents}}, l.Joined()...) {
		out[anchor].Continue(c.Type, c.Contents)
	}
	if out[anchor].Revision == "" {
		out[anchor].Revision = l.Revision
	}
	counts[anchor]++
	return out, counts
}

// joins reports whether a row of key continues out[anchor]: the element
// it Joins (to, else as JoinsTo says) is the anchor's (or the last row
// continued on its line), with only blank lines between them, and only a
// transition across them.
func (s Set) joins(out lex.Screenplay, anchor int, key, to string) bool {
	if anchor != len(out)-1 && key != KeyTrans.String() {
		return false
	}
	a := out[anchor]
	last := string(a.Type)
	if j := a.Joined(); len(j) > 0 && !HeadingSlot(j[len(j)-1].Type) {
		last = string(j[len(j)-1].Type)
	}
	if to == "" {
		to = s.JoinsTo(key)
	}
	switch {
	case to == "":
		return true
	case to == last, to == KeyAction.String() && last == KeyAllCaps.String():
		return true
	}
	return false
}

// slotsAside is a heading row with its parts that have a format of
// their own that Joins (HeadingSlot, not Hide) put aside: each a
// Continued row of its slot's key, in capitals where its format has
// Caps, in the order they stand in the heading; the rest is its text.
func (s Set) slotsAside(l lex.Line) lex.Line {
	var keys []string
	for _, k := range headingSlotKeys {
		if f, ok := s[k]; ok && !f.Hide && f.Join != "" {
			keys = append(keys, k)
		}
	}
	if len(keys) == 0 {
		return l
	}
	rest, aside, ok := headingAside(l.Contents, keys)
	if !ok {
		return l
	}
	l.Contents = rest
	for _, a := range aside {
		if s[a.Type].Caps {
			a.Contents = Upper(a.Contents)
		}
		l.Continue(a.Type, a.Contents)
	}
	return l
}

// headingAside is a heading's text read as Fountain reads a heading
// (HeadingSlots; a heading in the script whatever its first word, as a
// forced one), with the slots keys left out with the text that joins
// each (FillParts), its scene number and notes kept; and those slots,
// each a row of its slot's Type, in the order they stand in it. Not ok,
// the heading as it is, when it has none of them, or nothing but them.
func headingAside(heading string, keys []string) (string, lex.Screenplay, bool) {
	h := english().readHeading(heading, true)
	var aside lex.Screenplay
	var gone []string
	for _, pt := range h.words {
		if pt.Slot != "" && slices.Contains(keys, pt.Slot) {
			aside = append(aside, lex.Line{Type: pt.Slot, Contents: h.values[pt.Slot]})
			gone = append(gone, pt.Slot)
		}
	}
	rest := h.without(gone...)
	if len(aside) == 0 || rest == h.tail {
		return heading, nil, false
	}
	return rest, aside, true
}

// SplitTime is a heading's place and its time of day: the words after
// its last dash (INT. HOUSE - NIGHT), as headingAside puts the time
// aside; not ok when it has none. The heading's scene number and the
// notes at its end stay with the place (INT. HOUSE #12# and NIGHT): the
// number is the heading's, printed in its margins, not words of its
// time.
func SplitTime(heading string) (string, string, bool) {
	rest, aside, ok := headingAside(heading, []string{SlotTime})
	if !ok {
		return heading, "", false
	}
	return rest, aside[0].Contents, true
}

// endNotes are the notes at a heading's end; endNumber its scene number
// there (#12#).
var (
	endNotes  = regexp.MustCompile(`(?s)(\s*\[\[.*?\]\])+\s*$`)
	endNumber = regexp.MustCompile(`\s*#[^#\s]+#\s*$`)
)

// Flat is a screenplay Arrange made with its Continued rows written into
// the rows they continue, for a writer that cannot place them (HTML,
// LaTeX): each after the Separator (a space if none) in its format's
// style as Fountain's emphasis.
func (s Set) Flat(sp lex.Screenplay) lex.Screenplay {
	out := make(lex.Screenplay, len(sp))
	for i, l := range sp {
		for _, c := range l.Joined() {
			f := s.JoinFormat(string(c.Type))
			sep := f.Separator
			if sep == "" {
				sep = " "
			}
			l.Contents = strings.TrimRightFunc(l.Contents, unicode.IsSpace) + sep + Styled(strings.TrimSpace(f.Prefix+c.Contents+f.Postfix), f.Style)
		}
		l.Continued = ""
		out[i] = l
	}
	return out
}

// arranges reports whether Arrange changes anything with the set.
func (s Set) arranges() bool {
	for k, f := range s {
		if f.Caps || (f.Join != "" && !f.Hide) || (f.Number != "" && k == KeyScene.String()) {
			return true
		}
	}
	return false
}

// keyOf is the format of a row's type: a cue, parenthetical or dialogue
// in dual dialogue the dual one's when the set has it.
func (s Set) keyOf(t lex.ElementType, dual bool) string {
	key := string(t)
	if dual && (t == lex.TypeSpeaker || t == lex.TypeDialog || t == lex.TypeParen) {
		if _, ok := s["dual"+key]; ok {
			return "dual" + key
		}
	}
	return key
}

// numbered is a heading with its number before it, as the scene
// format's Number pattern makes it, and the count of headings so far.
func (s Set) numbered(heading string, count int) (string, int) {
	pattern := s[KeyScene.String()].Number
	if pattern == "" || strings.Count(pattern, "%s") != 1 {
		return heading, count
	}
	count++
	before, after, _ := strings.Cut(pattern, "%s")
	written := regexp.MustCompile(`^\s*` + regexp.QuoteMeta(before) + `([0-9]+[A-Z]?)` + regexp.QuoteMeta(after))
	if m := written.FindStringSubmatch(heading); m != nil { // numbered so in the script already
		if n, err := strconv.Atoi(strings.TrimRight(m[1], "ABCDEFGHIJKLMNOPQRSTUVWXYZ")); err == nil {
			count = n
		}
		return heading, count
	}
	_, number := lex.SceneNumber(heading)
	if number != "" {
		if i := strings.LastIndex(heading, "#"+number+"#"); i >= 0 {
			heading = strings.TrimSpace(heading[:i] + heading[i+len(number)+2:])
		}
		if n, err := strconv.Atoi(number); err == nil {
			count = n
		}
	} else {
		number = strconv.Itoa(count)
	}
	heading = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(heading), "."))
	return fmt.Sprintf(pattern, number) + heading, count
}

// Upper is text in capitals, its [[notes]] as they are.
func Upper(text string) string {
	var b strings.Builder
	for {
		open := strings.Index(text, "[[")
		if open < 0 {
			break
		}
		end := strings.Index(text[open:], "]]")
		if end < 0 {
			break
		}
		end += open + 2
		b.WriteString(strings.ToUpper(text[:open]))
		b.WriteString(text[open:end])
		text = text[end:]
	}
	b.WriteString(strings.ToUpper(text))
	return b.String()
}

// Styled is text in Fountain's emphasis for a format's Style (b bold,
// i italic, u underlined): *text* for "i".
func Styled(text, style string) string {
	style = strings.ToLower(style)
	b, i, u := strings.Contains(style, "b"), strings.Contains(style, "i"), strings.Contains(style, "u")
	open := ""
	switch {
	case b && i:
		open = "***"
	case b:
		open = "**"
	case i:
		open = "*"
	}
	if u {
		open = "_" + open
	}
	closing := []rune(open)
	for l, r := 0, len(closing)-1; l < r; l, r = l+1, r-1 {
		closing[l], closing[r] = closing[r], closing[l]
	}
	return open + text + string(closing)
}

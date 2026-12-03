package rules

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"github.com/LaPingvino/lexington/lex"
)

// Arrange is a screenplay as the set prints it, for the writers that lay
// a script out (PDF, DOCX, ODT, HTML, LaTeX): what the set's formats say
// of the text rather than of where it stands. A format with Caps puts
// its lines in capitals (notes left as they are); a scene format with a
// Number pattern puts each heading's number before it (the headings
// without one numbered in order), not in the margins; a paren format
// with Beside joins a parenthetical that comes right after a cue to the
// cue's line, in the parenthetical's style (Line.Cue keeps the name).
// The script itself is not changed; a set that says none of this gives
// it back as it is.
func (s Set) Arrange(sp lex.Screenplay) lex.Screenplay {
	if !s.arranges() {
		return sp
	}
	out := make(lex.Screenplay, 0, len(sp))
	dual, scenes := false, 0
	for i := 0; i < len(sp); i++ {
		l := sp[i]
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
		if l.Type == lex.TypeSpeaker && i+1 < len(sp) && sp[i+1].Type == lex.TypeParen {
			pk := s.keyOf(lex.TypeParen, dual)
			if pf, ok := s[pk]; ok && pf.Beside {
				paren := sp[i+1].Contents
				if pf.Caps {
					paren = Upper(paren)
				}
				l.Cue = l.Contents
				l.Contents = strings.TrimRightFunc(l.Contents, unicode.IsSpace) + " " + Styled(strings.TrimSpace(paren), pf.Style)
				if l.Revision == "" {
					l.Revision = sp[i+1].Revision
				}
				out = append(out, l)
				i++
				continue
			}
		}
		out = append(out, l)
	}
	return out
}

// arranges reports whether Arrange changes anything with the set.
func (s Set) arranges() bool {
	for k, f := range s {
		if f.Caps || (f.Beside && (k == KeyParen.String() || k == KeyDualParen.String())) ||
			(f.Number != "" && k == KeyScene.String()) {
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

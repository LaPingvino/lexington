package lex

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Span is styled text: a piece of a line with Fountain's emphasis.
type Span struct {
	Text      string
	Bold      bool
	Italic    bool
	Underline bool
}

// SameStyle reports whether two spans have the same style.
func (s Span) SameStyle(o Span) bool {
	return s.Bold == o.Bold && s.Italic == o.Italic && s.Underline == o.Underline
}

// Emphasis reads Fountain's emphasis (fountain.io/syntax#emphasis) in a
// text and returns it as spans, without the markers: *italics*, **bold**,
// ***bold italics*** and _underline_, which mix and nest
// ("_**THE END**_"). As in Markdown the spaces count: a marker opens only
// before text and closes only after it ("He dialed *69 and then *23" has
// none). A backslash makes a marker plain text ("**\*9765\***" is bold
// *9765*), and double brackets printed ones ("\[[", NoteOpen); other
// backslashes are text. Emphasis does not go over a line
// break; the line breaks are in the spans' text. An underscore within a
// word (snake_case) is no marker, an asterisk is (un*frigging*believable).
// Markers that are not closed are text.
func Emphasis(text string) []Span {
	var out []Span
	for i, line := range strings.Split(text, "\n") {
		if i > 0 {
			out = appendSpan(out, Span{Text: "\n"})
		}
		for _, s := range emphasisLine(line) {
			out = appendSpan(out, s)
		}
	}
	if len(out) == 0 {
		out = []Span{{}}
	}
	return out
}

// Unstyled is the text without its emphasis markers and escapes.
func Unstyled(text string) string {
	if !strings.ContainsAny(text, `*_\`) {
		return text
	}
	var b strings.Builder
	for _, s := range Emphasis(text) {
		b.WriteString(s.Text)
	}
	return b.String()
}

// EscapeEmphasis escapes every emphasis marker in plain text, so that
// Emphasis reads it as it is.
func EscapeEmphasis(text string) string {
	if !strings.ContainsAny(text, "*_") {
		return text
	}
	r := strings.NewReplacer("*", `\*`, "_", `\_`)
	return r.Replace(text)
}

// EscapeText is plain text as Fountain text that reads as it is: its
// emphasis markers escaped (EscapeEmphasis) and its double brackets
// ("\[[", NoteOpen), which Fountain alone reads as a note. A reader of
// a format without Fountain's notes puts its text in with it, so that a
// "[[" its writer typed stays printed.
func EscapeText(text string) string {
	return EscapeNotes(EscapeEmphasis(text))
}

// appendSpan adds a span, joining it to the last one if they look alike.
func appendSpan(out []Span, s Span) []Span {
	if s.Text == "" {
		return out
	}
	if n := len(out); n > 0 && out[n-1].SameStyle(s) {
		out[n-1].Text += s.Text
		return out
	}
	return append(out, s)
}

const (
	styleBold = 1 << iota
	styleItalic
	styleUnderline
)

// node is a piece of a line: text, or a run of one marker (delim != 0)
// with rem of its characters not yet used as emphasis.
type node struct {
	text              string
	delim             byte
	rem, size         int // size: the run's length as written
	canOpen, canClose bool
	style             int
}

func emphasisLine(line string) []Span {
	if !strings.ContainsAny(line, `*_\`) {
		return []Span{{Text: line}}
	}
	nodes := tokenize(line)
	match(nodes)
	var out []Span
	for _, n := range nodes {
		text := n.text
		if n.delim != 0 {
			text = strings.Repeat(string(n.delim), n.rem)
		}
		out = appendSpan(out, Span{Text: text, Bold: n.style&styleBold != 0,
			Italic: n.style&styleItalic != 0, Underline: n.style&styleUnderline != 0})
	}
	return out
}

// tokenize splits a line into text and marker runs, with escapes undone
// and whether each run can open or close emphasis.
func tokenize(line string) []node {
	var nodes []node
	var text strings.Builder
	flush := func() {
		if text.Len() > 0 {
			nodes = append(nodes, node{text: text.String()})
			text.Reset()
		}
	}
	for i := 0; i < len(line); {
		c := line[i]
		switch {
		case c == '\\' && i+1 < len(line) && (line[i+1] == '*' || line[i+1] == '_'):
			text.WriteByte(line[i+1])
			i += 2
		case c == '\\' && strings.HasPrefix(line[i+1:], "[["): // printed brackets (NoteOpen)
			text.WriteString("[[")
			i += 3
		case c == '*' || c == '_':
			j := i
			for j < len(line) && line[j] == c {
				j++
			}
			before, _ := utf8.DecodeLastRuneInString(line[:i])
			after, _ := utf8.DecodeRuneInString(line[j:])
			if i == 0 {
				before = ' '
			}
			if j == len(line) {
				after = ' '
			}
			n := node{delim: c, rem: j - i, size: j - i, canOpen: !unicode.IsSpace(after), canClose: !unicode.IsSpace(before)}
			if c == '_' { // not within a word
				n.canOpen = n.canOpen && !isWordRune(before)
				n.canClose = n.canClose && !isWordRune(after)
			}
			flush()
			nodes = append(nodes, n)
			i = j
		default:
			text.WriteByte(c)
			i++
		}
	}
	flush()
	return nodes
}

func isWordRune(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }

// ofThree is Markdown's rule of three: a run of asterisks that can both
// open and close pairs with another only if their lengths together are no
// multiple of three (or both are), so that in "**,*’s***" the single one
// opens italics inside the bold rather than closing on half of the "**".
func ofThree(opener, closer node) bool {
	both := opener.canOpen && opener.canClose || closer.canOpen && closer.canClose
	return opener.delim == '*' && both && (opener.size+closer.size)%3 == 0 &&
		(opener.size%3 != 0 || closer.size%3 != 0)
}

// match pairs the marker runs as Markdown does: each closing run with the
// nearest open run of its marker before it, two asterisks (bold) at a
// time when both have them, else one (italics); the text between gets
// the style, and runs between them can no longer pair.
func match(nodes []node) {
	active := make([]bool, len(nodes))
	for i := range nodes {
		active[i] = nodes[i].delim != 0
	}
	for c := range nodes {
		closer := &nodes[c]
		if !active[c] || !closer.canClose {
			continue
		}
		for closer.rem > 0 {
			o := -1
			for k := c - 1; k >= 0; k-- {
				if active[k] && nodes[k].delim == closer.delim && nodes[k].canOpen && nodes[k].rem > 0 &&
					!ofThree(nodes[k], *closer) {
					o = k
					break
				}
			}
			if o < 0 {
				break
			}
			opener := &nodes[o]
			n, style := 1, styleItalic
			switch {
			case closer.delim == '_':
				style = styleUnderline
			case opener.rem >= 2 && closer.rem >= 2:
				n, style = 2, styleBold
			}
			opener.rem -= n
			closer.rem -= n
			for k := o + 1; k < c; k++ {
				nodes[k].style |= style
				active[k] = false
			}
			if opener.rem == 0 {
				active[o] = false
			}
		}
		if closer.rem == 0 || !closer.canOpen {
			active[c] = closer.rem > 0 && closer.canOpen
		}
	}
}

// WordOffset is the byte where the n-th word of s starts (counted as
// strings.Fields counts them, from 0); len(s) if it has none.
func WordOffset(s string, n int) int {
	k, in := 0, false
	for i, r := range s {
		space := unicode.IsSpace(r)
		if !space && !in {
			if k == n {
				return i
			}
			k++
		}
		in = !space
	}
	return len(s)
}

// CutWords cuts a text with Fountain's emphasis before its n-th word
// (WordOffset): CutStyled.
func CutWords(text string, n int) (string, string) {
	return CutStyled(text, WordOffset(text, n))
}

// CutStyled cuts a text with Fountain's emphasis at byte at, each part
// read as it was within the whole: emphasis open over the cut is closed
// before it and opened again after it ("*a b*" is "*a*" and "*b*"). The
// spaces at the cut go.
func CutStyled(text string, at int) (string, string) {
	head, tail := strings.TrimSpace(text[:at]), strings.TrimSpace(text[at:])
	if !strings.ContainsAny(text, "*_") {
		return head, tail
	}
	whole := Emphasis(text)
	parts := Emphasis(head)
	if tail != "" {
		gap := strings.TrimRight(text[:at], " \t")
		gap = text[len(gap):at] + text[at:len(text)-len(strings.TrimLeft(text[at:], " \t"))]
		parts = appendSpan(parts, Span{Text: gap})
		for _, s := range Emphasis(tail) {
			parts = appendSpan(parts, s)
		}
	}
	if slices.Equal(parts, whole) {
		return head, tail
	}
	// by the spans: cut before the same word of their text (the markers
	// are on the words)
	var plain strings.Builder
	for _, s := range whole {
		plain.WriteString(s.Text)
	}
	cut := WordOffset(plain.String(), len(strings.Fields(text[:at])))
	var runs [2][]Run
	pos := 0
	for _, s := range whole {
		switch end := pos + len(s.Text); {
		case end <= cut:
			runs[0] = append(runs[0], Run{Span: s})
		case pos >= cut:
			runs[1] = append(runs[1], Run{Span: s})
		default:
			first, second := s, s
			first.Text, second.Text = s.Text[:cut-pos], s.Text[cut-pos:]
			runs[0], runs[1] = append(runs[0], Run{Span: first}), append(runs[1], Run{Span: second})
		}
		pos += len(s.Text)
	}
	// the spans' double brackets: printed ones if the text has no notes
	// (else they are its notes, and a printed one among them reads as one)
	printed := len(NoteSpans(text)) == 0
	return strings.TrimSpace(fountainRuns(runs[0], printed)), strings.TrimSpace(fountainRuns(runs[1], printed))
}

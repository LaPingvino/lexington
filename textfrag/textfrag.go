// SPDX-License-Identifier: MIT OR GPL-3.0-or-later

// Package textfrag reads and writes text in the browsers' Text Fragments
// syntax (the WICG's URL Fragment Text Directives,
// https://wicg.github.io/scroll-to-text-fragment/), as Accolade's source
// links and breakdown tags name words of a text:
//
//	[[from: #:~:text=She opened the door,stepped out]]
//	[[from: story.md#:~:text=said Anna.-,Yes.]]
//
// After an optional file, the fragment directive: one or more text=
// directives joined by &, each
//
//	text=[prefix-,]textStart[,textEnd][,-suffix]
//
// textStart (and textEnd) is the range the directive stands for; prefix-
// and -suffix are the words just before and after, there only to tell
// places that read alike apart.
//
// Written readable: only what the grammar needs is percent-encoded (the
// comma, a dash at a term's start or end, the ampersand, the percent
// sign; and the brackets, so a note's ]] stays the note's), spaces stay
// spaces, a dash inside a term too ("timber-yard"). Read leniently:
// encoded or plain (an old link's %2D inside a word as well), spaces
// around the parts aside, a dash inside a term taken as text (the spec
// rejects it; a term may still not begin or end with one, that is the
// syntax's).
//
// Words are compared as Words reads them: in lower case, letters, digits
// and marks only, quotes and emphasis marks inside a word part of it.
package textfrag

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Directive is one text= directive, its parts decoded ("" for none;
// Start is always there).
type Directive struct {
	Prefix, Start, End, Suffix string
}

// String is the directive, text=…; for an address (href) fully
// percent-encoded, else readable.
func (d Directive) String(href bool) string {
	enc := EncodeTerm
	if href {
		enc = EncodeTermHref
	}
	var b strings.Builder
	b.WriteString("text=")
	if d.Prefix != "" {
		b.WriteString(enc(d.Prefix) + "-,")
	}
	b.WriteString(enc(d.Start))
	if d.End != "" {
		b.WriteString("," + enc(d.End))
	}
	if d.Suffix != "" {
		b.WriteString(",-" + enc(d.Suffix))
	}
	return b.String()
}

// FragmentString is directives joined into one fragment directive, after
// the file: file#:~:text=…&text=….
func FragmentString(file string, dirs []Directive, href bool) string {
	parts := make([]string, len(dirs))
	for i, d := range dirs {
		parts[i] = d.String(href)
	}
	return file + "#:~:" + strings.Join(parts, "&")
}

// EncodeTerm is a term as a script shows it: only what the grammar needs
// encoded (, & and %; a dash only at the term's edges, where it would
// read as the prefix's or suffix's mark: "timber-yard" stays as it is),
// and [ ] so a note's brackets stay its own; a line break is a space.
func EncodeTerm(s string) string {
	first, last := -1, -1 // the term's first and last letters, spaces aside
	for i, r := range s {
		if r != ' ' && r != '\n' && r != '\r' && r != '\t' {
			if first < 0 {
				first = i
			}
			last = i
		}
	}
	var b strings.Builder
	for i, r := range s {
		switch {
		case r == '-' && i != first && i != last:
			b.WriteRune(r)
		case strings.ContainsRune("%,-&[]", r):
			b.WriteString("%" + strings.ToUpper(strconv.FormatInt(int64(r), 16)))
		case r == '\n' || r == '\r' || r == '\t':
			b.WriteByte(' ')
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// EncodeTermHref is a term for an address: all but the grammar's
// explicit characters percent-encoded, as UTF-8.
func EncodeTermHref(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case 'a' <= c && c <= 'z', 'A' <= c && c <= 'Z', '0' <= c && c <= '9',
			strings.IndexByte("!$'()*+./:;=?@_~", c) >= 0:
			b.WriteByte(c)
		case c == '\n' || c == '\r' || c == '\t':
			b.WriteString("%20")
		default:
			b.WriteString("%" + strings.ToUpper(strconv.FormatInt(int64(c)|0x100, 16)[1:]))
		}
	}
	return b.String()
}

// DecodeTerm percent-decodes a term (as UTF-8); a % not followed by two
// hex digits stays as it is, and so does all of it if the bytes are no
// UTF-8.
func DecodeTerm(s string) string {
	if !strings.Contains(s, "%") {
		return s
	}
	hex := func(c byte) (byte, bool) {
		switch {
		case '0' <= c && c <= '9':
			return c - '0', true
		case 'a' <= c && c <= 'f':
			return c - 'a' + 10, true
		case 'A' <= c && c <= 'F':
			return c - 'A' + 10, true
		}
		return 0, false
	}
	var out []byte
	for i := 0; i < len(s); i++ {
		if s[i] == '%' && i+2 < len(s) {
			if h, ok := hex(s[i+1]); ok {
				if l, ok := hex(s[i+2]); ok {
					out = append(out, h<<4|l)
					i += 2
					continue
				}
			}
		}
		out = append(out, s[i])
	}
	if !utf8.Valid(out) {
		return s
	}
	return string(out)
}

// A Problem is what is wrong with a fragment that could not be read.
type Problem int

// The problems.
const (
	NoFragment    Problem = iota + 1 // no #:~: in it
	NoText                           // no text= in it
	TooManyParts                     // more than four parts in text=
	PrefixOnly                       // a prefix and no text
	SuffixOnly                       // a suffix and no text
	StartAndEnd                      // more than a start and an end
	NothingToFind                    // no text to find
	EmptyEnd                         // an empty end
)

// SyntaxError is a fragment or text directive the grammar does not
// allow: the problem, and the directive's value (after text=) where it
// is one's.
type SyntaxError struct {
	Problem Problem
	Value   string
}

func (e *SyntaxError) Error() string {
	switch e.Problem {
	case NoFragment:
		return "no #:~: in it"
	case NoText:
		return "no text= in it"
	case TooManyParts:
		return fmt.Sprintf("more than four parts in text=%s", e.Value)
	case PrefixOnly:
		return fmt.Sprintf("a prefix and no text in text=%s", e.Value)
	case SuffixOnly:
		return fmt.Sprintf("a suffix and no text in text=%s", e.Value)
	case StartAndEnd:
		return fmt.Sprintf("more than a start and an end in text=%s", e.Value)
	case EmptyEnd:
		return fmt.Sprintf("an empty end in text=%s", e.Value)
	}
	return fmt.Sprintf("no text to find in text=%s", e.Value)
}

// ParseFragment reads what follows "from:" in a link: the file before
// "#:~:", then the text= directives after it. A directive the grammar
// does not allow gives the error (and is left out: the others are still
// read); other directives than text= are glued to the text= before them,
// as an & in its text written plain (a browser ignores them).
func ParseFragment(s string) (file string, dirs []Directive, err error) {
	i := strings.Index(s, "#:~:")
	if i < 0 {
		return "", nil, &SyntaxError{Problem: NoFragment}
	}
	file = strings.TrimSpace(s[:i])
	var values []string
	for _, piece := range strings.Split(s[i+4:], "&") {
		t := strings.TrimLeft(piece, " ")
		switch {
		case strings.HasPrefix(t, "text="):
			values = append(values, t[5:])
		case len(values) > 0 && !otherDirective.MatchString(t):
			values[len(values)-1] += "&" + piece
		}
	}
	for _, v := range values {
		d, why := ParseDirective(v)
		if why != nil {
			err = why
			continue
		}
		dirs = append(dirs, d)
	}
	if len(dirs) == 0 && err == nil {
		err = &SyntaxError{Problem: NoText}
	}
	return file, dirs, err
}

// otherDirective is a directive other than text= (a browser ignores
// it): name=…; anything else after an & is the text's.
var otherDirective = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_-]*=`)

// ParseDirective is the spec's "parse a text directive" of what follows
// text=, leniently (a dash inside a term is text; spaces around a part
// do not count); the error is a *SyntaxError.
func ParseDirective(v string) (Directive, error) {
	var d Directive
	bad := func(p Problem) (Directive, error) { return Directive{}, &SyntaxError{Problem: p, Value: v} }
	tokens := strings.Split(v, ",")
	for i := range tokens {
		tokens[i] = strings.TrimSpace(tokens[i])
	}
	if len(tokens) > 4 {
		return bad(TooManyParts)
	}
	term := func(t string) bool { return t != "" && !strings.HasPrefix(t, "-") && !strings.HasSuffix(t, "-") }
	if strings.HasSuffix(tokens[0], "-") {
		d.Prefix = strings.TrimSpace(strings.TrimSuffix(tokens[0], "-"))
		tokens = tokens[1:]
		if !term(d.Prefix) || len(tokens) == 0 {
			return bad(PrefixOnly)
		}
	}
	if last := tokens[len(tokens)-1]; strings.HasPrefix(last, "-") {
		d.Suffix = strings.TrimSpace(strings.TrimPrefix(last, "-"))
		tokens = tokens[:len(tokens)-1]
		if !term(d.Suffix) || len(tokens) == 0 {
			return bad(SuffixOnly)
		}
	}
	if len(tokens) > 2 {
		return bad(StartAndEnd)
	}
	if !term(tokens[0]) {
		return bad(NothingToFind)
	}
	d.Start = tokens[0]
	if len(tokens) == 2 {
		if !term(tokens[1]) {
			return bad(EmptyEnd)
		}
		d.End = tokens[1]
	}
	d.Prefix, d.Start, d.End, d.Suffix = DecodeTerm(d.Prefix), DecodeTerm(d.Start), DecodeTerm(d.End), DecodeTerm(d.Suffix)
	return d, nil
}

// Words is text's words as directives compare them: in lower case, with
// only letters, digits and marks ("Don’t" is "dont", the quotes and the
// punctuation go; a dash or an ellipsis parts words).
func Words(text string) []string {
	var words []string
	ScanWords(text, func(w string, _, _ int) { words = append(words, w) })
	return words
}

// ScanWords tells each of text's words (Words) to f, with its first rune
// and the rune after its last.
func ScanWords(text string, f func(word string, start, end int)) {
	var w strings.Builder
	start, at, last := -1, 0, 0
	flush := func() {
		if w.Len() > 0 {
			f(w.String(), start, last+1)
			w.Reset()
		}
		start = -1
	}
	for _, r := range text {
		switch {
		case WordRune(r):
			if start < 0 {
				start = at
			}
			w.WriteRune(unicode.ToLower(r))
			last = at
		case InWordMark(r):
			// inside a word: part of it (don't); quotes and emphasis marks
		default:
			flush()
		}
		at++
	}
	flush()
}

// WordRune tells whether a rune makes words: a letter, a digit or a mark.
func WordRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.Is(unicode.Mn, r)
}

// InWordMark tells whether a rune inside a word is part of it, left out
// of the word compared: a quote (don't) or an emphasis mark.
func InWordMark(r rune) bool {
	return strings.ContainsRune(`'’‘‛ʼ"“”„«»‹›*_`+"`", r)
}

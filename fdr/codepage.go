package fdr

import (
	"strings"
	"unicode"

	"golang.org/x/text/encoding/charmap"
)

// codepage is the text's codepage: the Mac's or Windows'.
type codepage bool

const (
	windows codepage = false
	mac     codepage = true
)

// The second number of a document's first settings record (0000) says
// which computer saved it: in every file seen, the Mac's or Windows' as
// the curly quotes of its text tell.
const (
	savedOnMac     = 0x10000001
	savedOnWindows = 0x101
)

// codepageOf is the file's codepage: as its script's settings say, else as
// its texts suggest (guessed).
func codepageOf(script *rawDoc, texts [][]byte) (cp codepage, guessed bool) {
	if vs := values(script.first("0000")); len(vs) > 1 {
		switch vs[1].num {
		case savedOnMac:
			return mac, false
		case savedOnWindows:
			return windows, false
		}
	}
	return guessCodepage(texts), true
}

// String is the codepage's name: Mac Roman or Windows-1252.
func (cp codepage) String() string {
	if cp == mac {
		return "Mac Roman"
	}
	return "Windows-1252"
}

// decode is text in the codepage as UTF-8, without the control
// characters XML cannot hold (and a line break as LF).
func (cp codepage) decode(b []byte) string {
	cm := charmap.Windows1252
	if cp == mac {
		cm = charmap.Macintosh
	}
	s, err := cm.NewDecoder().Bytes(b)
	if err != nil {
		s = b
	}
	return strings.Map(func(r rune) rune {
		switch {
		case r == '\t' || r == '\n':
			return r
		case r == '\r':
			return '\n'
		case r < 0x20 || r == 0x7F || r == unicode.ReplacementChar:
			return -1
		}
		return r
	}, string(s))
}

// guessCodepage tells the texts' codepage by what each byte above 7F
// would be in each codepage where it stands (fits): a letter of the case
// of the word it is in (a capital at a word's start), an apostrophe
// before a contraction's end (which counts twice), a quote opening or
// closing a word, a dash or bullet between spaces. Windows when they tie.
func guessCodepage(texts [][]byte) codepage {
	win, mc := 0, 0
	for _, t := range texts {
		for i, c := range t {
			if c < 0x80 {
				continue
			}
			var prev byte = ' '
			if i > 0 {
				prev = t[i-1]
			}
			win += fits(windows.char(c), prev, t[i+1:])
			mc += fits(mac.char(c), prev, t[i+1:])
		}
	}
	return codepage(mc > win)
}

// char is a byte as a character of the codepage.
func (cp codepage) char(c byte) rune {
	if r := []rune(cp.decode([]byte{c})); len(r) == 1 {
		return r[0]
	}
	return unicode.ReplacementChar
}

// fits is how well a character makes sense between prev and the rest of
// the text (as guessCodepage says): 0 not.
func fits(r rune, prev byte, rest []byte) int {
	var next byte = ' '
	if len(rest) > 0 {
		next = rest[0]
	}
	before, after := isASCIILetter(prev), isASCIILetter(next)
	switch {
	case unicode.IsLetter(r) && before && after:
		return yes(unicode.IsUpper(r) == isUpper(prev) && unicode.IsUpper(r) == isUpper(next))
	case unicode.IsLetter(r) && before:
		return yes(unicode.IsUpper(r) == isUpper(prev))
	case unicode.IsLetter(r) && after:
		return yes(unicode.IsUpper(r)) // a word's capital
	case r == '’' && (before || isDigit(prev)) && contraction(rest):
		return 2 // English's commonest: "it’s", "CONT’D", "the 20’s"
	case r == '“' || r == '‘':
		return yes(!before && (after || next == '.'))
	case r == '”' || r == '’' || r == '…':
		return yes(!after)
	case r == '–' || r == '—' || r == '•':
		return yes(!before || !after)
	}
	return 0
}

// contraction tells whether text starts with the end of an English
// contraction: n't, 's, 're, 'll, 've, 'd, 'm.
func contraction(rest []byte) bool {
	for _, end := range []string{"t", "s", "re", "ll", "ve", "d", "m"} {
		if strings.HasPrefix(strings.ToLower(string(rest[:min(len(rest), len(end))])), end) &&
			(len(rest) == len(end) || !isASCIILetter(rest[len(end)])) {
			return true
		}
	}
	return false
}

func yes(b bool) int {
	if b {
		return 1
	}
	return 0
}

func isUpper(c byte) bool { return 'A' <= c && c <= 'Z' }

func isDigit(c byte) bool { return '0' <= c && c <= '9' }

func isASCIILetter(c byte) bool {
	return 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z'
}

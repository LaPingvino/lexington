package rules

import (
	"strings"
	"unicode"
)

// Translating a script's headings into another language (Accolade's
// Script Language > Translate): each scene word the script uses becomes
// a word chosen for it, proposed by the matchups (Translate: INT. to
// BIN.); the writer may change a proposal, or clear it to keep the word.
// The text is rewritten: a format prints what the text says, so the
// words are the script's, never the format's (docs/heading-parts.md).
// ProposedWords are the proposals, TranslatedLines the rewrite with the
// words chosen.

// directionMarks are the marks a line may start with to say which way
// it runs (left to right, right to left): not part of its heading.
const directionMarks = "\u200E\u200F"

// headingLanguage is lang as a script's headings read in it: English
// for a language with no scene words.
func (c TOMLConf) headingLanguage(lang string) Language {
	if c.Scenes(lang) == nil {
		return english()
	}
	return c.Language(lang)
}

// headingLine is a line that may be a scene heading in language lang
// taken apart: its direction marks, whether it is forced (a dot before
// a letter or digit: .EN. KUIRO, not ...and so) and the rest; not ok
// for a line that is no heading there, forced or not.
func (c TOMLConf) headingLine(line, lang string) (marks string, forced bool, bare string, ok bool) {
	bare = strings.TrimLeft(line, directionMarks)
	marks = line[:len(line)-len(bare)]
	if r := []rune(bare); len(r) > 1 && r[0] == '.' && (unicode.IsLetter(r[1]) || unicode.IsDigit(r[1])) {
		return marks, true, bare[1:], true
	}
	return marks, false, bare, c.headingLanguage(lang).IsHeading(bare)
}

// HeadingWord is the scene word a heading in language lang starts with,
// as the key of a word map: in capitals, without its last dot (INT,
// I/E, INT./EXT for INT./EXT.), the longest of the language's that it
// starts with; "" for a heading that starts with none (a forced
// .KITCHEN, a heading read by a pattern).
func (c TOMLConf) HeadingWord(heading, lang string) string {
	h := strings.ToUpper(strings.TrimSpace(heading))
	best := ""
	for _, s := range c.headingLanguage(lang).Scenes {
		t := strings.TrimRight(strings.ToUpper(s), ".")
		ends := len(h) == len(t) || len(h) > len(t) && strings.ContainsRune(". -", rune(h[len(t)]))
		if len(t) > len(best) && strings.HasPrefix(h, t) && ends {
			best = t
		}
	}
	return best
}

// A WordProposal is a scene word a script uses (HeadingWord), how many
// of its headings start with it, and the word the matchups propose for
// it in the other language ("" for none: it stays).
type WordProposal struct {
	Word     string
	Count    int
	Proposed string
}

// ProposedWords are the scene words a script's text in language from
// uses, in the order they first come, each with the matchups' word for
// it in language to (Translate): what a translation of its headings
// offers, to change or clear, before TranslatedLines.
func (c TOMLConf) ProposedWords(text, from, to string) []WordProposal {
	var out []WordProposal
	at := map[string]int{}
	for line := range strings.SplitSeq(text, "\n") {
		_, _, bare, ok := c.headingLine(line, from)
		if !ok {
			continue
		}
		w := c.HeadingWord(bare, from)
		if w == "" {
			continue
		}
		if i, seen := at[w]; seen {
			out[i].Count++
			continue
		}
		p, _ := c.Translate(w, from, to)
		at[w] = len(out)
		out = append(out, WordProposal{Word: w, Count: 1, Proposed: p})
	}
	return out
}

// TranslatedHeading is a line of a script in language from as
// translating its headings to language to makes it, and whether it
// changed. words are what each scene word (a HeadingWord: INT, I/E; a
// key with its dot, INT., is read so too) becomes: a word that is "" or
// not there stays as typed (kept: a heading left with the words it
// has, a forced one without a scene word among them). A heading that is no heading in to
// by itself gets a dot, as a forced one keeps its own. A line that is
// no heading in from is as it is.
func (c TOMLConf) TranslatedHeading(line, from, to string, words map[string]string) (out string, changed, kept bool) {
	marks, forced, bare, ok := c.headingLine(line, from)
	if !ok {
		return line, false, false
	}
	t, w := bare, c.HeadingWord(bare, from)
	if word, typed := lookupWord(words, w), strings.TrimSpace(bare); w != "" && word != "" && len(w) <= len(typed) {
		t = strings.TrimRightFunc(word+" "+strings.TrimLeft(typed[len(w):], ". "), unicode.IsSpace)
	} else {
		kept = true
	}
	if forced || !c.headingLanguage(to).IsHeading(t) {
		t = "." + t
	}
	return marks + t, marks+t != line, kept
}

// lookupWord is the word words has for a scene word (HeadingWord), by
// its key as HeadingWord writes it or with any case and dots (INT.).
func lookupWord(words map[string]string, w string) string {
	if w == "" {
		return ""
	}
	if v, ok := words[w]; ok {
		return strings.TrimSpace(v)
	}
	for k, v := range words {
		if strings.TrimRight(strings.ToUpper(strings.TrimSpace(k)), ".") == w {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

// ActionLine is an action line after a blank one as it stays action in
// language to: with a ! where to would read it as a scene heading
// ("Ene de..." in Esperanto), without the one it had only because from
// would have.
func (c TOMLConf) ActionLine(line, from, to string) string {
	bare := strings.TrimLeft(line, directionMarks)
	marks := line[:len(line)-len(bare)]
	if rest, bang := strings.CutPrefix(bare, "!"); bang {
		if c.headingLanguage(from).IsHeading(rest) && !c.headingLanguage(to).IsHeading(rest) {
			return marks + rest
		}
		return line
	}
	if strings.TrimSpace(bare) != "" && c.headingLanguage(to).IsHeading(bare) {
		return marks + "!" + bare
	}
	return line
}

// TranslatedLines are a script's lines in language from with its
// headings translated to language to by words (TranslatedHeading) and
// its action lines after a blank one kept action there (ActionLine);
// with how many headings changed, how many kept their word, and how many
// action lines got or lost a !.
func (c TOMLConf) TranslatedLines(lines []string, from, to string,
	words map[string]string) (out []string, headings, kept, actions int) {
	out = make([]string, len(lines))
	for i, line := range lines {
		t, changed, k := c.TranslatedHeading(line, from, to, words)
		if k {
			kept++
		}
		if changed {
			headings++
		}
		_, _, _, heading := c.headingLine(line, from)
		if !heading && (i == 0 || strings.TrimSpace(lines[i-1]) == "") {
			t = c.ActionLine(line, from, to)
			if t != line {
				actions++
			}
		}
		out[i] = t
	}
	return out, headings, kept, actions
}

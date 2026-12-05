package rules

import (
	"embed"
	"fmt"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/BurntSushi/toml"

	"github.com/LaPingvino/lexington/lex"
)

// Corrections set an imported script right: a script read from a PDF, a
// scan or another program comes with its own conventions ("Scene 6 -
// int. day -" headings, names glued to their parentheticals, paragraphs
// broken by blank lines, a template's underlines), and a correction says
// in so many words what to do about one of them. It is a rule, not a
// guess: what lines it matches (the elements, a pattern or a regular
// expression, an emphasis) and what it does to them (a fixed set of
// actions that combine). Package fix applies them; the command line's
// -fix, and Accolade's Fix Lines, are built on them.
//
// Corrections are named, as element sets are: the presets
// (corrections/*.toml), one's own in the settings file ([Corrections.name]
// in lexington.toml, one of a preset's name taking its place), and a
// script's own, kept in its /* Fix-Up */ block at its end
// (fountain.EndFixUp) to apply again after a re-import.

// Correction is one rule. A line matches when it is one of the elements
// On names (any element of the script's body if none), its text (as
// read: without its emphasis marks or force marks) fits Pattern, or
// Regexp written by hand instead, or is Text exactly, or has Word (any
// text if none of them), and it has the Emphasis named. What it does is
// done in this order: Result rewrites the text, RemoveEmphasis, Spaces,
// Split, Case, Element, Cue, Join; or only Drop. With Word, Result and
// Case rewrite the word wherever the line has it, not the line.
type Correction struct {
	// Name is how it is shown ("Split glued cues"); its key if none.
	Name string `toml:",omitempty"`
	// Description says what it is for, in a sentence or two.
	Description string `toml:",omitempty"`

	// On are the elements it looks at (lex types: scene, action,
	// speaker, dialog, paren, trans, center, lyrics, section, synopse;
	// or heading, cue, dialogue, parenthetical, transition, centered).
	On []string `toml:",omitempty"`
	// Pattern is what the line's text is like, in plain words with parts
	// in angle brackets (CorrectionParts): "Scene <number> - <text>".
	// The rest is matched as written, in any case, any dash for a dash.
	Pattern string `toml:",omitempty"`
	// Regexp is a regular expression matched against the line's text,
	// used instead of Pattern; its groups are parts by their names, or
	// <1>, <2>….
	Regexp string `toml:",omitempty"`
	// Text is the line's whole text, exactly as written (its case, its
	// dashes; its notes aside; a cue's, its name, its extensions aside):
	// "FURHMANN". Instead of Pattern. Result is then the new text, as
	// written, put in its place, the line's notes and a cue's extensions
	// kept (its import notes brought along, as with Word).
	Text string `toml:",omitempty"`
	// Word is a word (or words) the line has, exactly as written, as a
	// word: no letter or digit right before or after it, not inside a
	// note ("esperanto", not "esperantist"). Instead of Pattern. Result
	// is then the word's new text, as written, and Case writes the word
	// so: each place the line has it, the rest of the line kept. The
	// line's import notes (lex.Doubt) come along: a reading with the word
	// rewritten as the text is (rows corrected as the script's), one
	// this settles (its reading now an alternative) taken out.
	Word string `toml:",omitempty"`
	// Emphasis is the emphasis the line must have, somewhere in it:
	// underline, bold, italic or any.
	Emphasis string `toml:",omitempty"`

	// Result is the line's new text, the pattern's parts put in:
	// "<text> #<number>#"; <line> is the whole text.
	Result string `toml:",omitempty"`
	// RemoveEmphasis takes the line's emphasis off: underline, bold,
	// italic or all.
	RemoveEmphasis string `toml:",omitempty"`
	// Spaces = "collapse" makes runs of spaces inside the line one.
	Spaces string `toml:",omitempty"`
	// Split puts a part of the line on a line of its own: paren, a
	// parenthetical at its end (NAME(quietly): not an extension such as
	// (V.O.)); colon, the text after its first colon (NAME: Hello.).
	Split string `toml:",omitempty"`
	// Case writes the line upper, lower or title (Each Word Capitalised).
	Case string `toml:",omitempty"`
	// Element makes the line that element (On's names). A cue takes the
	// lines under it as its speech (across a blank line if there are
	// none right under it); a cue made something else gives its speech
	// up as action.
	Element string `toml:",omitempty"`
	// Cue puts a cue above the line, its text made from the parts as
	// Result's ("NARRATOR (V.O.)"): the line and its paragraph its speech.
	Cue string `toml:",omitempty"`
	// Join joins the line with others: lines, the lines of its paragraph
	// into one; blank, the next paragraph of the same element across the
	// blank line when it goes on in small letters (a sentence a page
	// break cut), again while the line still matches; hyphens, a word
	// broken by a hyphen at its end (or "sol- diers" inside it) joined,
	// the script's own words saying whether the hyphen stays.
	Join string `toml:",omitempty"`
	// Drop takes the line out (a page number, a page's header).
	Drop bool `toml:",omitempty"`

	// Inverts is the element whose same-line format (Format.Join: a
	// parenthetical on the cue's line, a speech after the name) this
	// correction takes apart again, for a script printed in such a
	// format and read back: CorrectionsInverting finds it.
	Inverts string `toml:",omitempty"`
}

func (c Correction) clone() Correction {
	c.On = slices.Clone(c.On)
	return c
}

// The values of a correction's fields, one by one: Emphasis and
// RemoveEmphasis (the emphases, any or all), Spaces, Split, Case, Join.
const (
	EmphasisUnderline = "underline"
	EmphasisBold      = "bold"
	EmphasisItalic    = "italic"
	EmphasisAny       = "any"
	RemoveAll         = "all"
	SpacesCollapse    = "collapse"
	SplitParen        = "paren"
	SplitColon        = "colon"
	CaseUpper         = "upper"
	CaseLower         = "lower"
	CaseTitle         = "title"
	JoinLines         = "lines"
	JoinBlank         = "blank"
	JoinHyphens       = "hyphens"
)

// DoesDrop is what Does names Drop alone.
const DoesDrop = "drop"

// The values of a correction's fields.
var (
	CorrectionEmphases = []string{EmphasisUnderline, EmphasisBold, EmphasisItalic, EmphasisAny}
	CorrectionRemoves  = []string{EmphasisUnderline, EmphasisBold, EmphasisItalic, RemoveAll}
	CorrectionSpaces   = []string{SpacesCollapse}
	CorrectionSplits   = []string{SplitParen, SplitColon}
	CorrectionCases    = []string{CaseUpper, CaseLower, CaseTitle}
	CorrectionJoins    = []string{JoinLines, JoinBlank, JoinHyphens}
)

// The names of a correction's fields, as its TOML and its errors have
// them.
const (
	fieldOn             = "On"
	fieldPattern        = "Pattern"
	fieldRegexp         = "Regexp"
	fieldText           = "Text"
	fieldWord           = "Word"
	fieldEmphasis       = "Emphasis"
	fieldResult         = "Result"
	fieldRemoveEmphasis = "RemoveEmphasis"
	fieldSpaces         = "Spaces"
	fieldSplit          = "Split"
	fieldCase           = "Case"
	fieldElement        = "Element"
	fieldCue            = "Cue"
	fieldJoin           = "Join"
	fieldDrop           = "Drop"
	fieldInverts        = "Inverts"
)

// CorrectionElements are the elements a correction looks at and makes,
// as lex names them.
var CorrectionElements = []string{lex.TypeScene, lex.TypeAction, lex.TypeSpeaker, lex.TypeDialog, lex.TypeParen,
	lex.TypeTrans, lex.TypeCenter, lex.TypeLyrics, lex.TypeSection, lex.TypeSynopsis}

// dialogue is the word for dialogue: an element's other name, and its
// plain words.
const dialogue = "dialogue"

// elementAliases are the other names an element goes by in a correction.
var elementAliases = map[string]string{
	"heading": lex.TypeScene, "sceneheading": lex.TypeScene, "cue": lex.TypeSpeaker, "character": lex.TypeSpeaker,
	dialogue: lex.TypeDialog, "parenthetical": lex.TypeParen, "transition": lex.TypeTrans,
	"centered": lex.TypeCenter, "centred": lex.TypeCenter, "lyric": lex.TypeLyrics, "synopsis": lex.TypeSynopsis,
}

// CorrectionElement is the element a name in a correction stands for
// (lex's: "cue" is "speaker"), and whether it is one.
func CorrectionElement(name string) (string, bool) {
	n := strings.ToLower(strings.TrimSpace(name))
	if a, ok := elementAliases[strings.ReplaceAll(n, " ", "")]; ok {
		n = a
	}
	return n, slices.Contains(CorrectionElements, n)
}

// Validate says what is wrong with a correction, nil if nothing.
func (c Correction) Validate() error {
	for _, e := range c.On {
		if err := noElement(fieldOn, e); err != nil {
			return err
		}
	}
	if c.Element != "" {
		if err := noElement(fieldElement, c.Element); err != nil {
			return err
		}
	}
	if c.Inverts != "" {
		if err := noElement(fieldInverts, c.Inverts); err != nil {
			return err
		}
	}
	for _, f := range []struct {
		name, v string
		of      []string
	}{
		{fieldEmphasis, c.Emphasis, CorrectionEmphases}, {fieldRemoveEmphasis, c.RemoveEmphasis, CorrectionRemoves},
		{fieldSpaces, c.Spaces, CorrectionSpaces}, {fieldSplit, c.Split, CorrectionSplits},
		{fieldCase, c.Case, CorrectionCases}, {fieldJoin, c.Join, CorrectionJoins},
	} {
		if f.v != "" && !slices.Contains(f.of, strings.ToLower(f.v)) {
			return fmt.Errorf("%s: %q is none of %s", f.name, f.v, strings.Join(f.of, ", "))
		}
	}
	if _, _, err := c.Compiled(); err != nil {
		return err
	}
	if err := c.validExact(); err != nil {
		return err
	}
	if c.Drop && c.Does() != DoesDrop {
		return fmt.Errorf("%s takes the line out: it goes with no other action", fieldDrop)
	}
	if c.Does() == "" {
		return fmt.Errorf("it does nothing: give Result, RemoveEmphasis, Spaces, Split, Case, Element, Cue, Join or Drop")
	}
	return nil
}

// validExact says what is wrong with Text and Word: one of them, or a
// Pattern or a Regexp, with no space around it.
func (c Correction) validExact() error {
	n := 0
	for _, f := range []struct{ name, v string }{
		{fieldPattern, c.Pattern}, {fieldRegexp, c.Regexp}, {fieldText, c.Text}, {fieldWord, c.Word},
	} {
		if f.v == "" {
			continue
		}
		n++
		if (f.name == fieldText || f.name == fieldWord) && strings.TrimSpace(f.v) != f.v {
			return fmt.Errorf("%s: %q has spaces around it", f.name, f.v)
		}
	}
	if n > 1 && (c.Text != "" || c.Word != "") {
		return fmt.Errorf("give one of %s, %s, %s or %s", fieldPattern, fieldRegexp, fieldText, fieldWord)
	}
	return nil
}

// noElement says that v, the value of the field named, is no element;
// nil if it is one.
func noElement(field, v string) error {
	if _, ok := CorrectionElement(v); ok {
		return nil
	}
	return fmt.Errorf("%s: %q is no element (%s)", field, v, strings.Join(CorrectionElements, ", "))
}

// Does names what the correction does, its actions' fields joined with
// "+" ("Split+Case+Element"); "drop" for Drop alone; "" for nothing.
func (c Correction) Does() string {
	var a []string
	for _, f := range []struct{ name, v string }{
		{fieldResult, c.Result}, {fieldRemoveEmphasis, c.RemoveEmphasis}, {fieldSpaces, c.Spaces}, {fieldSplit, c.Split},
		{fieldCase, c.Case}, {fieldElement, c.Element}, {fieldCue, c.Cue}, {fieldJoin, c.Join},
	} {
		if f.v != "" {
			a = append(a, f.name)
		}
	}
	if c.Drop {
		if len(a) > 0 {
			return fieldDrop + "+" + strings.Join(a, "+")
		}
		return DoesDrop
	}
	return strings.Join(a, "+")
}

// Elements are the elements the correction looks at, as lex names them;
// nil for any.
func (c Correction) Elements() []string {
	var out []string
	for _, e := range c.On {
		if n, ok := CorrectionElement(e); ok && !slices.Contains(out, n) {
			out = append(out, n)
		}
	}
	return out
}

// Title is the correction's name, its key if it has none.
func (c Correction) Title(key string) string {
	if c.Name != "" {
		return c.Name
	}
	return key
}

// --- patterns ---

// CorrectionPart is a part a pattern can have: <number>, <text>….
type CorrectionPart struct {
	Name  string // as written: "<number>"
	About string // what it matches, in plain words
	re    string
}

// CorrectionParts are the parts a pattern can have, in the order they
// are tried (the longer names before the shorter).
var CorrectionParts = []CorrectionPart{
	{"<number>", "a number (12, 12A)", `(\d+[A-Za-z]?)`},
	{"<int/ext>", "INT, EXT, INT./EXT., I/E (with or without the point)",
		`((?i:int\.?\s*/\s*ext|ext\.?\s*/\s*int|i/e|int|ext|est))\b\.?`},
	{"<CAPITALS>", "words in capitals", `([^\p{Ll}]*?\p{Lu}[^\p{Ll}]*?)`},
	{"<NAME>", "a name in capitals, one to four words (DR. BECKER)",
		`(\p{Lu}[\p{Lu}\p{N}'’.&-]*(?:\s+\p{Lu}[\p{Lu}\p{N}'’.&-]*){0,3})`},
	{"<Name>", "one to four capitalised words (Mrs. Schultz)", `(\p{Lu}[\p{L}'’.-]*(?:\s+\p{Lu}[\p{L}'’.-]*){0,3})`},
	{"<unfinished>", "text that does not end a sentence", `(.*?[^.!?:;"”’)\]…\s])`},
	{"<spaces>", "two spaces or more", `([ \t]{2,})`},
	{"<text>", "any text", `(.+?)`},
}

// PatternRegexp is a plain-words pattern's regular expression, matched
// against a line's whole text, and the names of its parts in order
// ("text", "text 2", …).
func PatternRegexp(pattern string) (string, []string) {
	var b strings.Builder
	var names []string
	seen := map[string]int{}
	b.WriteString(`^\s*`)
	rest := strings.TrimSpace(pattern)
	lit := ""
	flush := func() {
		b.WriteString(literalRegexp(lit))
		lit = ""
	}
	for rest != "" {
		tok := -1
		for i, t := range CorrectionParts {
			if strings.HasPrefix(rest, t.Name) {
				tok = i
				break
			}
		}
		if tok < 0 {
			r, n := utf8.DecodeRuneInString(rest)
			lit += string(r)
			rest = rest[n:]
			continue
		}
		flush()
		t := CorrectionParts[tok]
		rest = rest[len(t.Name):]
		re := t.re
		if strings.TrimSpace(rest) == "" { // the last: as much as there is
			re = strings.ReplaceAll(re, "*?", "*")
			re = strings.ReplaceAll(re, "+?", "+")
		}
		b.WriteString(re)
		name := strings.Trim(t.Name, "<>")
		seen[name]++
		if seen[name] > 1 {
			name = fmt.Sprintf("%s %d", name, seen[name])
		}
		names = append(names, name)
	}
	flush()
	b.WriteString(`\s*$`)
	return b.String(), names
}

// literalRegexp is a pattern's literal text as a regular expression:
// letters in any case, any dash for a dash, spaces as any spaces (none
// needed next to punctuation).
func literalRegexp(lit string) string {
	var b strings.Builder
	rs := []rune(lit)
	for i := 0; i < len(rs); i++ {
		r := rs[i]
		switch {
		case unicode.IsSpace(r):
			j := i
			for j < len(rs) && unicode.IsSpace(rs[j]) {
				j++
			}
			before, after := i > 0 && wordRune(rs[i-1]), j < len(rs) && wordRune(rs[j])
			if before && after {
				b.WriteString(`\s+`)
			} else {
				b.WriteString(`\s*`)
			}
			i = j - 1
		case r == '-' || r == '–' || r == '—':
			b.WriteString(`[-–—]`)
		case unicode.IsLetter(r) && unicode.ToLower(r) != unicode.ToUpper(r):
			lower, upper := regexp.QuoteMeta(string(unicode.ToLower(r))), regexp.QuoteMeta(string(unicode.ToUpper(r)))
			b.WriteString("[" + lower + upper + "]")
		default:
			b.WriteString(regexp.QuoteMeta(string(r)))
		}
	}
	return b.String()
}

func wordRune(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }

// Compiled is the regular expression a line's text is matched with (nil
// for any text) and the names of its parts.
func (c Correction) Compiled() (*regexp.Regexp, []string, error) {
	if c.Regexp != "" {
		re, err := regexp.Compile(c.Regexp)
		if err != nil {
			return nil, nil, fmt.Errorf("%s: %w", fieldRegexp, err)
		}
		var names []string
		for i, n := range re.SubexpNames()[1:] {
			if n == "" {
				n = fmt.Sprint(i + 1)
			}
			names = append(names, n)
		}
		return re, names, nil
	}
	if strings.TrimSpace(c.Pattern) == "" {
		return nil, nil, nil
	}
	src, names := PatternRegexp(c.Pattern)
	re, err := regexp.Compile(src)
	if err != nil {
		return nil, nil, fmt.Errorf("%s: %w", fieldPattern, err)
	}
	return re, names, nil
}

// --- in plain words ---

// Phrase is a piece of a correction in plain words: a format with %s
// for each of its arguments (a part of the text, a name, a value as
// written), for a program to translate before filling in.
type Phrase struct {
	Format string
	Args   []string
}

// String is the phrase filled in.
func (p Phrase) String() string { return fill(p.Format, p.Args) }

func fill(format string, args []string) string {
	a := make([]any, len(args))
	for i, s := range args {
		a[i] = s
	}
	return fmt.Sprintf(format, a...)
}

// emphasisWords are Emphasis in plain words, removeWords RemoveEmphasis.
var (
	emphasisWords = map[string]string{EmphasisUnderline: "underlined", EmphasisBold: "in bold",
		EmphasisItalic: "in italics", EmphasisAny: "with emphasis"}
	removeWords = map[string]string{EmphasisUnderline: "take its underlining off", EmphasisBold: "take its bold off",
		EmphasisItalic: "take its italics off", RemoveAll: "take its emphasis off"}
)

// splitWords are Split in plain words, caseWords Case, joinWords Join.
var (
	splitWords = map[string]string{
		SplitParen: "put a parenthetical at its end on a line of its own",
		SplitColon: "put what follows its first colon on a line of its own",
	}
	caseWords = map[string]string{
		CaseUpper: "write it in capitals", CaseLower: "write it in small letters", CaseTitle: "capitalise each word",
	}
	joinWords = map[string]string{
		JoinLines: "join the lines of its paragraph into one",
		JoinBlank: "join the next paragraph to it across the blank line where it goes on in small letters, " +
			"while it still matches",
		JoinHyphens: "join words broken by a hyphen",
	}
)

// The phrases of Text and Word, and of Result and Case on a word.
const (
	textWords       = "reading exactly “%s”"
	wordWords       = "with the word “%s”"
	wordResultWords = "write the word as “%s”"
)

// wordCaseWords are Case in plain words on a Word.
var wordCaseWords = map[string]string{
	CaseUpper: "write the word in capitals", CaseLower: "write the word in small letters",
	CaseTitle: "capitalise the word",
}

// cueWords is Element in plain words when it makes a character cue.
const cueWords = "make it a character cue, the lines under it its speech"

// elementWords are the elements in plain words, many (action and lyrics
// their own names).
var elementWords = map[string]string{
	lex.TypeScene: "scene headings", lex.TypeAction: lex.TypeAction, lex.TypeSpeaker: "character cues",
	lex.TypeDialog: dialogue, lex.TypeParen: "parentheticals", lex.TypeTrans: "transitions",
	lex.TypeCenter: "centred lines", lex.TypeLyrics: lex.TypeLyrics, lex.TypeSection: "sections",
	lex.TypeSynopsis: "synopses",
}

// elementWord is an element in plain words, one (action and lyrics their
// own names).
var elementWord = map[string]string{
	lex.TypeScene: "a scene heading", lex.TypeAction: lex.TypeAction, lex.TypeSpeaker: "a character cue",
	lex.TypeDialog: dialogue, lex.TypeParen: "a parenthetical", lex.TypeTrans: "a transition",
	lex.TypeCenter: "a centred line", lex.TypeLyrics: lex.TypeLyrics, lex.TypeSection: "a section",
	lex.TypeSynopsis: "a synopsis",
}

// ElementWords are the phrases the elements are named by in Phrases:
// many ("scene headings") and one ("a scene heading"), by lex name.
func ElementWords() (many, one map[string]string) {
	return maps.Clone(elementWords), maps.Clone(elementWord)
}

// Phrases are the correction in plain words, piece by piece: what it
// matches, then what it does, in the order it does it. Their formats are
// the ones PhraseFormats lists.
func (c Correction) Phrases() []Phrase {
	out := c.matchPhrases()
	if c.Drop && c.Does() == DoesDrop {
		return append(out, Phrase{Format: "take the line out"})
	}
	return append(out, c.actionPhrases()...)
}

// matchPhrases are the phrases of what the correction matches.
func (c Correction) matchPhrases() []Phrase {
	var out []Phrase
	add := func(format string, args ...string) { out = append(out, Phrase{format, args}) }
	if es := c.Elements(); len(es) > 0 {
		var ws []string
		for _, e := range es {
			ws = append(ws, elementWords[e])
		}
		add("On %s", strings.Join(ws, ", "))
	} else {
		add("On every line")
	}
	switch {
	case c.Text != "":
		add(textWords, c.Text)
	case c.Word != "":
		add(wordWords, c.Word)
	case c.Regexp != "":
		add("matching /%s/", c.Regexp)
	case strings.TrimSpace(c.Pattern) != "":
		add("like “%s”", c.Pattern)
	}
	if w, ok := emphasisWords[c.Emphasis]; ok {
		add(w)
	}
	return out
}

// actionPhrases are the phrases of what the correction does (Drop
// aside), in the order it does it.
func (c Correction) actionPhrases() []Phrase {
	var out []Phrase
	add := func(format string, args ...string) { out = append(out, Phrase{format, args}) }
	switch {
	case c.Word != "" && c.Result != "":
		add(wordResultWords, c.Result)
	case c.Result != "":
		add("rewrite it as “%s”", c.Result)
	}
	if w, ok := removeWords[c.RemoveEmphasis]; ok {
		add(w)
	}
	if c.Spaces != "" {
		add("make runs of spaces one space")
	}
	if w, ok := splitWords[c.Split]; ok {
		add(w)
	}
	if w, ok := caseWords[c.Case]; ok && c.Word == "" {
		add(w)
	} else if w, ok := wordCaseWords[c.Case]; ok {
		add(w)
	}
	if c.Element != "" {
		if e, _ := CorrectionElement(c.Element); e == lex.TypeSpeaker {
			add(cueWords)
		} else {
			add("make it " + elementWord[e])
		}
	}
	if c.Cue != "" {
		add("put the cue “%s” above it, the line its speech", c.Cue)
	}
	if w, ok := joinWords[c.Join]; ok {
		add(w)
	}
	return out
}

// PhraseFormats are every format Phrases uses, for a program that
// translates them.
func PhraseFormats() []string {
	out := []string{"On %s", "On every line", "matching /%s/", "like “%s”", textWords, wordWords,
		"take the line out", "rewrite it as “%s”", wordResultWords, "make runs of spaces one space",
		splitWords[SplitParen], splitWords[SplitColon],
		caseWords[CaseUpper], caseWords[CaseLower], caseWords[CaseTitle],
		wordCaseWords[CaseUpper], wordCaseWords[CaseLower], wordCaseWords[CaseTitle],
		cueWords, "put the cue “%s” above it, the line its speech",
		joinWords[JoinLines], joinWords[JoinBlank], joinWords[JoinHyphens]}
	for _, e := range CorrectionEmphases {
		out = append(out, emphasisWords[e])
	}
	for _, e := range CorrectionRemoves {
		out = append(out, removeWords[e])
	}
	for _, e := range CorrectionElements {
		if e != lex.TypeSpeaker {
			out = append(out, "make it "+elementWord[e])
		}
	}
	return out
}

// Words is the correction in plain English: "On character cues, like
// “<NAME>(<text>)”: put a parenthetical at its end on a line of its
// own; make it a character cue, the lines under it its speech."
func (c Correction) Words() string { return JoinPhrases(c.Phrases(), nil) }

// JoinPhrases is phrases as one sentence, each translated by tr first
// (nil: as they are): what it matches, a colon, what it does.
func JoinPhrases(ps []Phrase, tr func(string) string) string {
	if tr == nil {
		tr = func(s string) string { return s }
	}
	var match, do []string
	for _, p := range ps {
		s := fill(tr(p.Format), p.Args)
		if isMatchPhrase(p.Format) {
			match = append(match, s)
		} else {
			do = append(do, s)
		}
	}
	return strings.Join(match, ", ") + ": " + strings.Join(do, "; ") + "."
}

func isMatchPhrase(format string) bool {
	for _, p := range []string{"On ", "matching ", "like "} {
		if strings.HasPrefix(format, p) {
			return true
		}
	}
	if format == textWords || format == wordWords {
		return true
	}
	return slices.Contains(slices.Collect(maps.Values(emphasisWords)), format)
}

// --- the same-line formats ---

// CorrectionsInverting are the keys of the corrections among cs that
// take apart a same-line element the set has (Inverts names an element
// whose format Joins the line before it), sorted: what to offer for a
// script printed in that set and read back from its pages.
func CorrectionsInverting(set Set, cs map[string]Correction) []string {
	var out []string
	for k, c := range cs {
		e, ok := CorrectionElement(c.Inverts)
		if !ok {
			continue
		}
		if f, ok := set[e]; ok && f.Join != "" && !f.Hide {
			out = append(out, k)
		}
	}
	slices.Sort(out)
	return out
}

// --- the presets ---

//go:embed corrections/*.toml
var correctionFiles embed.FS

var correctionPresets = loadCorrections()

func loadCorrections() map[string]Correction {
	out := map[string]Correction{}
	files, err := correctionFiles.ReadDir("corrections")
	if err != nil {
		panic(err)
	}
	for _, f := range files {
		var c Correction
		if _, err := toml.DecodeFS(correctionFiles, path.Join("corrections", f.Name()), &c); err != nil {
			panic(fmt.Sprintf("correction %s: %v", f.Name(), err))
		}
		key := strings.TrimSuffix(f.Name(), ".toml")
		if err := c.Validate(); err != nil {
			panic(fmt.Sprintf("correction %s: %v", key, err))
		}
		out[key] = c
	}
	return out
}

// CorrectionPresets are the ready-made corrections, by key.
func CorrectionPresets() map[string]Correction { return maps.Clone(correctionPresets) }

// CorrectionPresetKeys are the presets' keys in the order they are
// shown: by name.
func CorrectionPresetKeys() []string { return correctionKeys(correctionPresets) }

func correctionKeys(cs map[string]Correction) []string {
	keys := slices.Collect(maps.Keys(cs))
	slices.SortFunc(keys, func(a, b string) int {
		return strings.Compare(strings.ToLower(cs[a].Title(a)), strings.ToLower(cs[b].Title(b)))
	})
	return keys
}

// Correction is the correction of that key: the settings file's own,
// else a preset's.
func (c TOMLConf) Correction(key string) (Correction, bool) {
	if own, ok := c.Corrections[key]; ok {
		return own, true
	}
	p, ok := correctionPresets[key]
	return p, ok
}

// CorrectionKeys are the keys of every correction c knows, its own and
// the presets', by name.
func (c TOMLConf) CorrectionKeys() []string {
	all := CorrectionPresets()
	maps.Copy(all, c.Corrections)
	return correctionKeys(all)
}

// --- a script's own ---

// ScriptCorrections reads the corrections a script keeps in its Fix-Up
// block (what is inside it): TOML ([Corrections.key] tables in order,
// as ScriptCorrectionsBlock writes them, or [[Correction]]s), or the
// one-line rules Accolade kept before
// (ParseLegacyCorrection). They come in the order they are written, to
// be applied so; keys "1", "2"… for those without one.
func ScriptCorrections(block string) ([]string, []Correction, error) {
	if strings.TrimSpace(block) == "" {
		return nil, nil, nil
	}
	if isTOMLBlock(block) {
		keys, out, err := DecodeCorrections(block)
		if err != nil {
			return nil, nil, fmt.Errorf("the script's corrections: %w", err)
		}
		return keys, out, nil
	}
	var keys []string
	var out []Correction
	for _, l := range strings.Split(block, "\n") {
		if c, ok := ParseLegacyCorrection(l); ok {
			keys = append(keys, fmt.Sprint(len(out)+1))
			out = append(out, c)
		}
	}
	return keys, out, nil
}

// isTOMLBlock: the block is TOML, not the one-line rules.
func isTOMLBlock(block string) bool {
	for _, l := range strings.Split(block, "\n") {
		if t := strings.TrimSpace(l); t != "" && !strings.HasPrefix(t, "#") {
			return strings.HasPrefix(t, "[")
		}
	}
	return false
}

// ScriptCorrectionsBlock is what a script's Fix-Up block holds for cs,
// in their order: TOML, a [Corrections.1], [Corrections.2]… table each
// (no [[…]], which a Fountain reader takes for a note).
func ScriptCorrectionsBlock(cs []Correction) (string, error) {
	var b strings.Builder
	for i, c := range cs {
		if i > 0 {
			b.WriteString("\n")
		}
		fmt.Fprintf(&b, "[Corrections.%d]\n", i+1)
		var one strings.Builder
		if err := toml.NewEncoder(&one).Encode(c); err != nil {
			return "", err
		}
		b.WriteString(one.String())
	}
	return strings.TrimRight(b.String(), "\n"), nil
}

// ParseLegacyCorrection reads a rule as Accolade's Fix Lines kept it
// before corrections, one a line ("heading: Scene <number> - <text> →
// <text> #<number>#", a regular expression between slashes), as the
// correction that does the same; ok false if the line is none.
func ParseLegacyCorrection(line string) (Correction, bool) {
	a, rest, ok := strings.Cut(strings.TrimSpace(line), ": ")
	if !ok {
		return Correction{}, false
	}
	kind, ok := legacyKinds[a]
	if !ok {
		return Correction{}, false
	}
	c := kind.c
	template := ""
	if kind.templated {
		if p, t, ok := strings.Cut(rest, " → "); ok {
			rest, template = p, strings.TrimSpace(t)
		}
	}
	c.legacyMatch(strings.TrimSpace(rest))
	switch a {
	case "narration":
		c.Cue = template
		if c.Cue == "" {
			c.Cue = "NARRATOR (V.O.)"
		}
	case "rewrite":
		c.Result = template
		if c.Result == "" {
			c.Result = "<line>"
		}
	default:
		if template != "<line>" {
			c.Result = template
		}
	}
	return c, true
}

// legacyKinds are the kinds of Accolade's one-line rules, by the word
// they start with: the correction each is (without what it matches and
// its template), and whether it takes a template (→ …).
var legacyKinds = map[string]struct {
	c         Correction
	templated bool
}{
	"heading":    {Correction{Element: lex.TypeScene, Case: CaseUpper}, true},
	"cue":        {Correction{Element: lex.TypeSpeaker, Case: CaseUpper, Split: SplitParen}, true},
	"split cue":  {Correction{Element: lex.TypeSpeaker, Case: CaseUpper, Split: SplitParen}, true},
	"transition": {Correction{Element: lex.TypeTrans, Case: CaseUpper}, true},
	"narration":  {Correction{}, true},
	"rewrite":    {Correction{}, true},
	"emphasis":   {Correction{RemoveEmphasis: RemoveAll}, false},
	"drop":       {Correction{Drop: true}, false},
	"join":       {Correction{Join: JoinBlank}, false},
	"hyphens":    {Correction{Join: JoinHyphens}, false},
	"spaces":     {Correction{Spaces: SpacesCollapse}, false},
}

// legacyMatch sets what c matches from a one-line rule's (trimmed): a
// regular expression between slashes, or a pattern, a centred line's
// > < and emphasis marks around it taken for its element and Emphasis.
func (c *Correction) legacyMatch(rest string) {
	if len(rest) >= 2 && strings.HasPrefix(rest, "/") && strings.HasSuffix(rest, "/") {
		c.Regexp = rest[1 : len(rest)-1]
		return
	}
	// a centred line's pattern kept its > <: now its element
	if t := strings.TrimSpace(rest); len(t) >= 2 && strings.HasPrefix(t, ">") && strings.HasSuffix(t, "<") {
		rest = strings.TrimSpace(t[1 : len(t)-1])
		c.On = []string{lex.TypeCenter}
	}
	// a pattern with emphasis marks around it: now its Emphasis
	if m, kind := emphasisAround(rest); m != "" {
		rest = rest[len(m) : len(rest)-len(m)]
		c.Emphasis = kind
	}
	c.Pattern = rest
}

// emphasisAround is the emphasis mark around the whole of a pattern and
// the emphasis it is, "" for none.
func emphasisAround(text string) (mark, kind string) {
	for _, e := range []struct{ mark, kind string }{
		{"***", EmphasisBold}, {"**", EmphasisBold}, {"*", EmphasisItalic}, {"_", EmphasisUnderline},
	} {
		m := e.mark
		inner, ok := strings.CutPrefix(text, m)
		if !ok {
			continue
		}
		if inner, ok = strings.CutSuffix(inner, m); ok && inner != "" && strings.TrimSpace(inner) == inner &&
			!strings.HasPrefix(inner, m[:1]) && !strings.HasSuffix(inner, m[:1]) {
			return m, e.kind
		}
	}
	return "", ""
}

// DecodeCorrections reads a file of corrections (-fixes): tables of them
// by key, as the settings file has them ([Corrections.key]), or a list
// of them ([[Correction]], keyed by their Name, else "1", "2"…), in the
// order the file has them. A field that is none of a correction's is
// said, as is a correction that cannot do what it says.
func DecodeCorrections(data string) ([]string, []Correction, error) {
	var f struct {
		Corrections map[string]Correction
		Correction  []Correction
	}
	md, err := toml.Decode(data, &f)
	if err != nil {
		return nil, nil, err
	}
	if u := md.Undecoded(); len(u) > 0 {
		return nil, nil, fmt.Errorf("%s is not a correction's field", u[0])
	}
	var keys []string
	var out []Correction
	seen := map[string]bool{}
	for _, k := range md.Keys() {
		if len(k) == 2 && k[0] == "Corrections" && !seen[k[1]] {
			seen[k[1]] = true
			keys = append(keys, k[1])
			out = append(out, f.Corrections[k[1]])
		}
	}
	for i, c := range f.Correction {
		key := fmt.Sprint(i + 1)
		if c.Name != "" {
			key = c.Name
		}
		keys = append(keys, key)
		out = append(out, c)
	}
	for i, c := range out {
		if err := c.Validate(); err != nil {
			return nil, nil, fmt.Errorf("%s: %w", keys[i], err)
		}
	}
	return keys, out, nil
}

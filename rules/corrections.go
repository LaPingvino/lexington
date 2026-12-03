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
// Regexp written by hand instead (any text if neither), and it has the
// Emphasis named. What it does is done in this order: Result rewrites
// the text, RemoveEmphasis, Spaces, Split, Case, Element, Cue, Join; or
// only Drop.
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

// The values of a correction's fields.
var (
	CorrectionEmphases = []string{"underline", "bold", "italic", "any"}
	CorrectionRemoves  = []string{"underline", "bold", "italic", "all"}
	CorrectionSpaces   = []string{"collapse"}
	CorrectionSplits   = []string{"paren", "colon"}
	CorrectionCases    = []string{"upper", "lower", "title"}
	CorrectionJoins    = []string{"lines", "blank", "hyphens"}
)

// CorrectionElements are the elements a correction looks at and makes,
// as lex names them.
var CorrectionElements = []string{"scene", "action", "speaker", "dialog", "paren", "trans", "center", "lyrics", "section", "synopse"}

// elementAliases are the other names an element goes by in a correction.
var elementAliases = map[string]string{
	"heading": "scene", "sceneheading": "scene", "cue": "speaker", "character": "speaker",
	"dialogue": "dialog", "parenthetical": "paren", "transition": "trans",
	"centered": "center", "centred": "center", "lyric": "lyrics", "synopsis": "synopse",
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
		if _, ok := CorrectionElement(e); !ok {
			return fmt.Errorf("On: %q is no element (%s)", e, strings.Join(CorrectionElements, ", "))
		}
	}
	if c.Element != "" {
		if _, ok := CorrectionElement(c.Element); !ok {
			return fmt.Errorf("Element: %q is no element (%s)", c.Element, strings.Join(CorrectionElements, ", "))
		}
	}
	if c.Inverts != "" {
		if _, ok := CorrectionElement(c.Inverts); !ok {
			return fmt.Errorf("Inverts: %q is no element (%s)", c.Inverts, strings.Join(CorrectionElements, ", "))
		}
	}
	for _, f := range []struct {
		name, v string
		of      []string
	}{
		{"Emphasis", c.Emphasis, CorrectionEmphases}, {"RemoveEmphasis", c.RemoveEmphasis, CorrectionRemoves},
		{"Spaces", c.Spaces, CorrectionSpaces}, {"Split", c.Split, CorrectionSplits},
		{"Case", c.Case, CorrectionCases}, {"Join", c.Join, CorrectionJoins},
	} {
		if f.v != "" && !slices.Contains(f.of, strings.ToLower(f.v)) {
			return fmt.Errorf("%s: %q is none of %s", f.name, f.v, strings.Join(f.of, ", "))
		}
	}
	if _, _, err := c.Compiled(); err != nil {
		return err
	}
	if c.Drop && c.Does() != "drop" {
		return fmt.Errorf("Drop takes the line out: it goes with no other action")
	}
	if c.Does() == "" {
		return fmt.Errorf("it does nothing: give Result, RemoveEmphasis, Spaces, Split, Case, Element, Cue, Join or Drop")
	}
	return nil
}

// Does names what the correction does, its actions' fields joined with
// "+" ("Split+Case+Element"); "drop" for Drop alone; "" for nothing.
func (c Correction) Does() string {
	var a []string
	for _, f := range []struct{ name, v string }{
		{"Result", c.Result}, {"RemoveEmphasis", c.RemoveEmphasis}, {"Spaces", c.Spaces}, {"Split", c.Split},
		{"Case", c.Case}, {"Element", c.Element}, {"Cue", c.Cue}, {"Join", c.Join},
	} {
		if f.v != "" {
			a = append(a, f.name)
		}
	}
	if c.Drop {
		if len(a) > 0 {
			return "Drop+" + strings.Join(a, "+")
		}
		return "drop"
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
	{"<int/ext>", "INT, EXT, INT./EXT., I/E (with or without the point)", `((?i:int\.?\s*/\s*ext|ext\.?\s*/\s*int|i/e|int|ext|est))\b\.?`},
	{"<CAPITALS>", "words in capitals", `([^\p{Ll}]*?\p{Lu}[^\p{Ll}]*?)`},
	{"<NAME>", "a name in capitals, one to four words (DR. BECKER)", `(\p{Lu}[\p{Lu}\p{N}'’.&-]*(?:\s+\p{Lu}[\p{Lu}\p{N}'’.&-]*){0,3})`},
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
			b.WriteString("[" + regexp.QuoteMeta(string(unicode.ToLower(r))) + regexp.QuoteMeta(string(unicode.ToUpper(r))) + "]")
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
			return nil, nil, fmt.Errorf("Regexp: %w", err)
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
		return nil, nil, fmt.Errorf("Pattern: %w", err)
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
	emphasisWords = map[string]string{"underline": "underlined", "bold": "in bold", "italic": "in italics", "any": "with emphasis"}
	removeWords   = map[string]string{"underline": "take its underlining off", "bold": "take its bold off",
		"italic": "take its italics off", "all": "take its emphasis off"}
)

// elementWords are the elements in plain words, many.
var elementWords = map[string]string{
	"scene": "scene headings", "action": "action", "speaker": "character cues", "dialog": "dialogue",
	"paren": "parentheticals", "trans": "transitions", "center": "centred lines", "lyrics": "lyrics",
	"section": "sections", "synopse": "synopses",
}

// elementWord is an element in plain words, one.
var elementWord = map[string]string{
	"scene": "a scene heading", "action": "action", "speaker": "a character cue", "dialog": "dialogue",
	"paren": "a parenthetical", "trans": "a transition", "center": "a centred line", "lyrics": "lyrics",
	"section": "a section", "synopse": "a synopsis",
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
	case c.Regexp != "":
		add("matching /%s/", c.Regexp)
	case strings.TrimSpace(c.Pattern) != "":
		add("like “%s”", c.Pattern)
	}
	if w, ok := emphasisWords[c.Emphasis]; ok {
		add(w)
	}
	if c.Drop && c.Does() == "drop" {
		add("take the line out")
		return out
	}
	if c.Result != "" {
		add("rewrite it as “%s”", c.Result)
	}
	if w, ok := removeWords[c.RemoveEmphasis]; ok {
		add(w)
	}
	if c.Spaces != "" {
		add("make runs of spaces one space")
	}
	switch c.Split {
	case "paren":
		add("put a parenthetical at its end on a line of its own")
	case "colon":
		add("put what follows its first colon on a line of its own")
	}
	switch c.Case {
	case "upper":
		add("write it in capitals")
	case "lower":
		add("write it in small letters")
	case "title":
		add("capitalise each word")
	}
	if c.Element != "" {
		e, _ := CorrectionElement(c.Element)
		switch e {
		case "speaker":
			add("make it a character cue, the lines under it its speech")
		default:
			add("make it " + elementWord[e])
		}
	}
	if c.Cue != "" {
		add("put the cue “%s” above it, the line its speech", c.Cue)
	}
	switch c.Join {
	case "lines":
		add("join the lines of its paragraph into one")
	case "blank":
		add("join the next paragraph to it across the blank line where it goes on in small letters, while it still matches")
	case "hyphens":
		add("join words broken by a hyphen")
	}
	return out
}

// PhraseFormats are every format Phrases uses, for a program that
// translates them.
func PhraseFormats() []string {
	out := []string{"On %s", "On every line", "matching /%s/", "like “%s”", "take the line out",
		"rewrite it as “%s”", "make runs of spaces one space",
		"put a parenthetical at its end on a line of its own", "put what follows its first colon on a line of its own",
		"write it in capitals", "write it in small letters", "capitalise each word",
		"make it a character cue, the lines under it its speech", "put the cue “%s” above it, the line its speech",
		"join the lines of its paragraph into one", "join the next paragraph to it across the blank line where it goes on in small letters, while it still matches",
		"join words broken by a hyphen"}
	for _, e := range CorrectionEmphases {
		out = append(out, emphasisWords[e])
	}
	for _, e := range CorrectionRemoves {
		out = append(out, removeWords[e])
	}
	for _, e := range CorrectionElements {
		if e != "speaker" {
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
	return strings.HasPrefix(format, "On ") || strings.HasPrefix(format, "matching ") ||
		strings.HasPrefix(format, "like ") || slices.Contains(slices.Collect(maps.Values(emphasisWords)), format)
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
	var keys []string
	var out []Correction
	if isTOMLBlock(block) {
		keys, out, err := DecodeCorrections(block)
		if err != nil {
			return nil, nil, fmt.Errorf("the script's corrections: %w", err)
		}
		return keys, out, nil
	}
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
	var c Correction
	templated := true
	switch a {
	case "heading":
		c.Element, c.Case = "scene", "upper"
	case "cue", "split cue":
		c.Element, c.Case, c.Split = "speaker", "upper", "paren"
	case "transition":
		c.Element, c.Case = "trans", "upper"
	case "narration":
	case "rewrite":
	case "emphasis":
		c.RemoveEmphasis, templated = "all", false
	case "drop":
		c.Drop, templated = true, false
	case "join":
		c.Join, templated = "blank", false
	case "hyphens":
		c.Join, templated = "hyphens", false
	case "spaces":
		c.Spaces, templated = "collapse", false
	default:
		return Correction{}, false
	}
	template := ""
	if templated {
		if p, t, ok := strings.Cut(rest, " → "); ok {
			rest, template = p, strings.TrimSpace(t)
		}
	}
	rest = strings.TrimSpace(rest)
	if len(rest) >= 2 && strings.HasPrefix(rest, "/") && strings.HasSuffix(rest, "/") {
		c.Regexp = rest[1 : len(rest)-1]
	} else {
		// a centred line's pattern kept its > <: now its element
		if t := strings.TrimSpace(rest); len(t) >= 2 && strings.HasPrefix(t, ">") && strings.HasSuffix(t, "<") {
			rest = strings.TrimSpace(t[1 : len(t)-1])
			c.On = []string{"center"}
		}
		// a pattern with emphasis marks around it: now its Emphasis
		if m := emphasisAround(rest); m != "" {
			rest = rest[len(m) : len(rest)-len(m)]
			c.Emphasis = map[string]string{"_": "underline", "*": "italic", "**": "bold", "***": "bold"}[m]
		}
		c.Pattern = rest
	}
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

// emphasisAround is the emphasis mark around the whole of a pattern, ""
// for none.
func emphasisAround(text string) string {
	for _, m := range []string{"***", "**", "*", "_"} {
		inner, ok := strings.CutPrefix(text, m)
		if !ok {
			continue
		}
		if inner, ok = strings.CutSuffix(inner, m); ok && inner != "" && strings.TrimSpace(inner) == inner &&
			!strings.HasPrefix(inner, m[:1]) && !strings.HasSuffix(inner, m[:1]) {
			return m
		}
	}
	return ""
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

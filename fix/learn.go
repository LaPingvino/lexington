package fix

import (
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/LaPingvino/lexington/lex"
	"github.com/LaPingvino/lexington/rules"
)

// Two ways to a correction without writing one: Propose, the one a line
// suggests by what it is like (a page number, a heading with a scene
// number, a name glued to its parenthetical); Learn, the one that does
// what was done by hand to one line. Either is a plain correction, shown
// and edited as any other: nothing is guessed when it is applied.

var (
	onlyNumber   = regexp.MustCompile(`^\(?\d+[A-Za-z]?\.?\)?$`)
	keywordNum   = regexp.MustCompile(`^(\p{L}+\.?)\s*(\d+[A-Za-z]?)\s*([-–—:.,]*)\s*(.*)$`)
	numberFirst  = regexp.MustCompile(`^(\d+[A-Za-z]?)(\s*[.):-]*\s*)(.*)$`)
	intExtFirst  = regexp.MustCompile(`^(?i)(int\.?\s*/\s*ext|ext\.?\s*/\s*int|i/e|int|ext|est)\b\.?(\s*[-–—:]?\s*)(.*)$`)
	trailingNum  = regexp.MustCompile(`\s*#[^#\s]+#\s*$`)
	parenAtEnd   = regexp.MustCompile(`^(.*?)(\s*)\(([^()]*)\)$`)
	nameLike     = regexp.MustCompile(`^\p{Lu}[\p{L}'’.-]*(?:\s+\p{Lu}[\p{L}'’.-]*){0,3}$`)
	quotedStart  = regexp.MustCompile(`^["“„«]`)
	endPunct     = regexp.MustCompile(`([-–—:.,;]+)$`)
	transitionTo = regexp.MustCompile(`(?i)\bTO:$`)
	pageWord     = regexp.MustCompile(`^(?i)(page|p\.|pg\.?|seite|página|pagina|paĝo)\s*\d+\.?$`)
	voiceOver    = regexp.MustCompile(`^(?i)(voice[ -]?over|v\.?o\.?|narrat(or|ion)|narrador|rakontanto)$`)
)

// The parts of a pattern Propose and Learn write themselves.
const (
	partNumber     = "<number>"
	partUnfinished = "<unfinished>"
	partText       = "<text>"
	numberTail     = " #<number>#"
	narrator       = "NARRATOR (V.O.)"
)

// Propose is the correction a row of s suggests for every row like it:
// the pattern its text fits, in plain words, on its element, and what is
// likely to be made of such rows. It is a suggestion to look at and
// change, not a rule of its own.
//
//nolint:gocyclo // one case a kind of line
func Propose(row lex.Line, s lex.Screenplay) rules.Correction {
	text := Text(row)
	c := rules.Correction{}
	if bodyType(row.Type) {
		c.On = []string{row.Type}
	}
	upper := text == strings.ToUpper(text) && hasUpper(text)
	repeats := repeatsOf(row.Type, text, s)
	tail := ""
	if m := trailingNum.FindString(text); m != "" && !onlyNumber.MatchString(text) {
		tail = numberTail
		text = strings.TrimSpace(strings.TrimSuffix(text, m))
	}
	switch {
	case hasEmphasis(row.Contents, rules.EmphasisAny):
		// a line with emphasis (an import's underlined transitions, its
		// bold headings): every line so, the emphasis taken off
		c.Emphasis, c.RemoveEmphasis = emphasisKind(row.Contents), rules.RemoveAll
	case text == "":
		c.Pattern, c.Join = partUnfinished, rules.JoinBlank
	case onlyNumber.MatchString(text):
		c.Pattern, c.Drop = numberPattern(text), true
	case spaceRun.MatchString(text):
		c.Pattern, c.Spaces = "<text><spaces><text>", rules.SpacesCollapse
	case upper && transitionTo.MatchString(text):
		c.Pattern, c.Element = "<CAPITALS> TO:", lex.TypeTrans
	case pageWord.MatchString(text):
		c.Pattern, c.Drop = strings.Fields(text)[0]+" "+partNumber, true
	case keywordNum.MatchString(text) && !intExtFirst.MatchString(text):
		p, result := keywordHeading(text, tail)
		asHeading(&c, p, result)
	case numberFirst.MatchString(text) && hasLetter(text):
		p, result := numberedHeading(text, tail)
		asHeading(&c, p, result)
	case intExtFirst.MatchString(text):
		asHeading(&c, intExtPattern(text)+" "+partText+tail, "")
	case quotedStart.MatchString(text) && !upper:
		// a quoted speech without a cue: narration
		c.Pattern, c.Cue = string([]rune(text)[:1])+partText, narrator
	case parenAtEnd.MatchString(text) && len([]rune(text)) <= 60:
		proposeParen(&c, text)
	case upper && repeats >= 3:
		proposeRepeated(&c, text)
	case upper && len([]rune(text)) <= 30 && !strings.ContainsAny(text, ".!?,:") && endPunct.FindString(text) == "":
		c.Pattern, c.Element = "<NAME>", lex.TypeSpeaker // a name in capitals, alone
	case upper:
		// a line in capitals: a shot ("A FRENCH GUN—"), or a heading of another kind
		asHeading(&c, "<CAPITALS>"+endPunct.FindString(text)+tail, "")
	case nameLike.MatchString(text) && len(strings.Fields(text)) <= 4:
		c.Pattern, c.Element, c.Case = "<Name>", lex.TypeSpeaker, rules.CaseUpper
	case unfinished(text):
		c.Pattern, c.Join = partUnfinished, rules.JoinBlank
	default:
		c.Join = rules.JoinHyphens
	}
	if e, _ := rules.CorrectionElement(c.Element); e == row.Type {
		c.Element = "" // what it is already
	}
	return c
}

// repeatsOf is how many rows of s are of that type with that text.
func repeatsOf(typ, text string, s lex.Screenplay) int {
	n := 0
	for _, r := range s {
		if r.Type == typ && Text(r) == text {
			n++
		}
	}
	return n
}

// intExtPattern is the pattern of the scene word a heading starts with
// and what follows it ("INT. –"), the rest of the text left out.
func intExtPattern(text string) string {
	im := intExtFirst.FindStringSubmatch(text)
	p := "<int/ext>"
	if d := strings.TrimSpace(im[2]); d != "" {
		p += " " + d
	}
	return p
}

// asHeading makes c one that makes a heading in capitals of the lines
// like the pattern p, rewritten as result.
func asHeading(c *rules.Correction, p, result string) {
	c.Pattern, c.Result, c.Element, c.Case = p, result, lex.TypeScene, rules.CaseUpper
}

// numberPattern is the pattern of a line that is a number alone: "12.",
// "(12)".
func numberPattern(text string) string {
	p := partNumber
	if strings.HasSuffix(text, ".") {
		p += "."
	}
	if strings.HasPrefix(text, "(") {
		p = "(" + p + ")"
	}
	return p
}

// keywordHeading is the pattern of a heading that starts with a word and
// a number, "Scene 6 - int. day -" (the word and the number, then
// anything), and its result; tail is the scene number at its end.
func keywordHeading(text, tail string) (pattern, result string) {
	m := keywordNum.FindStringSubmatch(text)
	p := m[1] + " " + partNumber
	if m[3] != "" {
		p += " " + m[3]
	}
	if m[4] != "" {
		return p + " " + partText + tail, partText + numberTail
	}
	return p + tail, ""
}

// numberedHeading is the pattern of a heading that starts with a number,
// and its result; tail is the scene number at its end.
func numberedHeading(text, tail string) (pattern, result string) {
	m := numberFirst.FindStringSubmatch(text)
	rest, sep := m[3], strings.TrimSpace(m[2])
	p := partNumber + sep + " "
	if intExtFirst.MatchString(rest) {
		// "3. EXT – STREET – DAY": the number, the scene word, the rest
		p += intExtPattern(rest)
		return strings.TrimSpace(p+" "+partText) + tail, "<int/ext> " + partText + numberTail
	}
	if rest == strings.ToUpper(rest) && hasUpper(rest) {
		// "39 A GLASS OF BEER—": a numbered shot
		return strings.TrimSpace(p+"<CAPITALS>"+endPunct.FindString(rest)) + tail, "<CAPITALS>" + numberTail
	}
	return strings.TrimSpace(p+partText) + tail, partText + numberTail
}

// proposeParen is what Propose makes of a line with a parenthetical at
// its end: a name glued to it a cue, page furniture dropped, the rest
// joined.
func proposeParen(c *rules.Correction, text string) {
	m := parenAtEnd.FindStringSubmatch(text)
	name, gap, inside := strings.TrimSpace(m[1]), m[2], m[3]
	switch {
	case name == "" && inside == strings.ToUpper(inside) && hasUpper(inside):
		c.Pattern, c.Drop = text, true // "(MORE)", "(CONT'D)": page furniture
	case name == "":
		c.Pattern, c.Join = partUnfinished, rules.JoinBlank
	case name == strings.ToUpper(name) && hasUpper(name):
		c.Pattern, c.Split, c.Element = "<NAME>"+gap+"("+partText+")", rules.SplitParen, lex.TypeSpeaker
	case nameLike.MatchString(name):
		c.Pattern, c.Split, c.Element, c.Case = "<Name>"+gap+"("+partText+")", rules.SplitParen, lex.TypeSpeaker,
			rules.CaseUpper
	default:
		c.Pattern, c.Join = partUnfinished, rules.JoinBlank
	}
}

// proposeRepeated is what Propose makes of a line in capitals the script
// has over and over ("VOICE OVER", "CONTINUED"): a cue if it can be one,
// else dropped.
func proposeRepeated(c *rules.Correction, text string) {
	c.Pattern, c.Drop = text, true
	if len([]rune(text)) <= 30 && !strings.ContainsAny(text, ".:") {
		c.Drop, c.Element = false, lex.TypeSpeaker
		if voiceOver.MatchString(text) {
			c.Result = narrator
		}
	}
}

// emphasisKind is the emphasis s has: underline if it has underlining,
// else bold, italic; any for a mix.
func emphasisKind(s string) string {
	var kinds []string
	for _, k := range []string{rules.EmphasisUnderline, rules.EmphasisBold, rules.EmphasisItalic} {
		if hasEmphasis(s, k) {
			kinds = append(kinds, k)
		}
	}
	if len(kinds) == 1 {
		return kinds[0]
	}
	return rules.EmphasisAny
}

func hasUpper(s string) bool  { return strings.IndexFunc(s, unicode.IsUpper) >= 0 }
func hasLetter(s string) bool { return strings.IndexFunc(s, unicode.IsLetter) >= 0 }

// unfinished: text that does not end a sentence.
func unfinished(s string) bool {
	t := strings.TrimRight(s, " \t")
	if t == "" {
		return false
	}
	r := []rune(t)
	return !strings.ContainsRune(`.!?:;"”’)]…`, r[len(r)-1])
}

// Learn is the correction that makes of the row before what a writer
// made of it by hand, the rows after (none: the row taken out), for every
// row like it (the pattern Propose finds, or the row's own text): ok if
// it does just that to the row itself. The pattern's parts are found
// again in the new text, so that "Scene 3 - int. hall" made "INT. HALL
// #3#" is the Result "<text> #<number>#" in capitals.
func Learn(before lex.Line, after lex.Screenplay, env Env) (rules.Correction, bool) {
	kept := withText(after)
	p := Propose(before, nil)
	c := rules.Correction{On: p.On, Pattern: p.Pattern, Emphasis: p.Emphasis}
	if len(kept) == 0 || c.Emphasis != "" && hasEmphasis(kept[0].Contents, c.Emphasis) {
		c.Emphasis = "" // kept: not what the lines have in common
	}
	if c.Emphasis == "" && (c.Pattern == "" || c.Pattern == partUnfinished || c.Pattern == partText) {
		c.Pattern = literalPattern(Text(before))
	}
	if len(kept) == 0 {
		c.Drop = true
		return c, true
	}
	if t := kept[0].Type; t != before.Type {
		c.Element = t
	}
	if try, ok := learnTextActions(c, before, kept, env); ok {
		return try, true
	}
	// a Result made of the pattern's parts, in their case
	g, ok := newMatcherOK(c, before)
	if !ok {
		return c, false
	}
	if best, ok := learnResult(c, g, before, kept, env); ok {
		return best, true
	}
	// one text for all: only the lines that read as this one
	c.Pattern, c.Emphasis = literalPattern(Text(before)), ""
	c.Result = Text(kept[0])
	return c, reproduces(c, before, kept, env)
}

// withText are the rows of rs with text.
func withText(rs lex.Screenplay) lex.Screenplay {
	var out lex.Screenplay
	for _, r := range rs {
		if bodyType(r.Type) && strings.TrimSpace(r.Contents) != "" {
			out = append(out, r)
		}
	}
	return out
}

// learnTextActions is c with the actions that change the text without a
// Result (textActions) that make of before the rows kept, the fewest;
// ok false if none do.
func learnTextActions(c rules.Correction, before lex.Line, kept lex.Screenplay, env Env) (rules.Correction, bool) {
	for _, cand := range textActions(len(kept) > 1) {
		try := c
		try.RemoveEmphasis, try.Spaces, try.Split, try.Case = cand[0], cand[1], cand[2], cand[3]
		if try.Does() == "" {
			continue
		}
		if reproduces(try, before, kept, env) {
			return try, true
		}
	}
	return c, false
}

// learnResult is c with a Result made of its pattern's parts (what they
// hold in before: g), in their case, that makes of before the rows kept:
// the one that puts in the most parts; ok false if none puts in any.
func learnResult(c rules.Correction, g map[string]string, before lex.Line, kept lex.Screenplay,
	env Env) (rules.Correction, bool) {
	best, parts := rules.Correction{}, -1
	for _, cs := range append([]string{""}, rules.CorrectionCases...) {
		try := c
		try.Case = cs
		try.Result = resultFrom(kept[0], g, cs)
		n := strings.Count(try.Result, "<")
		for _, sp := range splitsFor(len(kept) > 1) {
			try.Split = sp
			if n > parts && reproduces(try, before, kept, env) {
				best, parts = try, n
			}
		}
	}
	return best, parts > 0
}

// splitsFor are the Splits to try: none, or with more than one row
// made of the line, each.
func splitsFor(more bool) []string {
	if more {
		return rules.CorrectionSplits
	}
	return []string{""}
}

// literalPattern is text as a pattern of itself, its numbers parts.
func literalPattern(text string) string { return digits.ReplaceAllString(text, partNumber) }

var digits = regexp.MustCompile(`\d+[A-Za-z]?\b`)

// textActions are the combinations of RemoveEmphasis, Spaces, Split
// and Case to try, the fewest first.
func textActions(split bool) [][4]string {
	var out [][4]string
	for _, rm := range append([]string{""}, rules.CorrectionRemoves...) {
		for _, sp := range []string{"", rules.SpacesCollapse} {
			for _, sl := range splitsFor(split) {
				for _, cs := range append([]string{""}, rules.CorrectionCases...) {
					out = append(out, [4]string{rm, sp, sl, cs})
				}
			}
		}
	}
	slices.SortStableFunc(out, func(a, b [4]string) int { return actions(a) - actions(b) })
	return out
}

func actions(a [4]string) int {
	n := 0
	for _, v := range a {
		if v != "" {
			n++
		}
	}
	return n
}

// newMatcherOK is what the parts of c's pattern hold in row.
func newMatcherOK(c rules.Correction, row lex.Line) (map[string]string, bool) {
	c.Result = "<line>" // a correction that does something, to read
	m, err := newMatcher(c)
	if err != nil {
		return nil, false
	}
	return m.match(row)
}

// resultFrom is a Result that writes the row's text from the parts g,
// each found in it written in that case.
func resultFrom(row lex.Line, g map[string]string, cs string) string {
	t := Text(row)
	names := make([]string, 0, len(g))
	for n, v := range g {
		if n != wholeLine && strings.TrimSpace(v) != "" {
			names = append(names, n)
		}
	}
	slices.SortFunc(names, func(a, b string) int { return len(g[b]) - len(g[a]) })
	for _, n := range names {
		v := WithCase(strings.Trim(g[n], " -–—:,;"), cs)
		if v != "" && strings.Contains(t, v) {
			t = strings.Replace(t, v, "<"+n+">", 1)
		}
	}
	return t
}

// reproduces: c makes of before (alone) the rows kept.
func reproduces(c rules.Correction, before lex.Line, kept lex.Screenplay, env Env) bool {
	_, chs, err := Changes(lex.Screenplay{before}, c, env)
	if err != nil || len(chs) != 1 {
		return false
	}
	var got lex.Screenplay
	for _, r := range chs[0].After {
		if bodyType(r.Type) && strings.TrimSpace(r.Contents) != "" {
			got = append(got, lex.Line{Type: r.Type, Contents: strings.TrimSpace(r.Contents)})
		}
	}
	if len(got) != len(kept) {
		return false
	}
	for i := range got {
		if got[i].Type != kept[i].Type || got[i].Contents != strings.TrimSpace(kept[i].Contents) {
			return false
		}
	}
	return true
}

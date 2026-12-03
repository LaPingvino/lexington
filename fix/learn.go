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
	repeats := 0
	for _, r := range s {
		if r.Type == row.Type && Text(r) == text {
			repeats++
		}
	}
	tail := ""
	if m := trailingNum.FindString(text); m != "" && !onlyNumber.MatchString(text) {
		tail = " #<number>#"
		text = strings.TrimSpace(strings.TrimSuffix(text, m))
	}
	heading := func(p, result string) {
		c.Pattern, c.Result, c.Element, c.Case = p, result, "scene", "upper"
	}
	switch {
	case hasEmphasis(row.Contents, "any"):
		// a line with emphasis (an import's underlined transitions, its
		// bold headings): every line so, the emphasis taken off
		c.Emphasis, c.RemoveEmphasis = emphasisKind(row.Contents), "all"
	case text == "":
		c.Pattern, c.Join = "<unfinished>", "blank"
	case onlyNumber.MatchString(text):
		p := "<number>"
		if strings.HasSuffix(text, ".") {
			p += "."
		}
		if strings.HasPrefix(text, "(") {
			p = "(" + p + ")"
		}
		c.Pattern, c.Drop = p, true
	case spaceRun.MatchString(text):
		c.Pattern, c.Spaces = "<text><spaces><text>", "collapse"
	case upper && transitionTo.MatchString(text):
		c.Pattern, c.Element = "<CAPITALS> TO:", "trans"
	case pageWord.MatchString(text):
		c.Pattern, c.Drop = strings.Fields(text)[0]+" <number>", true
	case keywordNum.MatchString(text) && !intExtFirst.MatchString(text):
		// "Scene 6 - int. day -": the word and the number, then anything
		m := keywordNum.FindStringSubmatch(text)
		p := m[1] + " <number>"
		if m[3] != "" {
			p += " " + m[3]
		}
		if m[4] != "" {
			heading(p+" <text>"+tail, "<text> #<number>#")
		} else {
			heading(p+tail, "")
		}
	case numberFirst.MatchString(text) && hasLetter(text):
		m := numberFirst.FindStringSubmatch(text)
		rest, sep := m[3], strings.TrimSpace(m[2])
		p := "<number>" + sep + " "
		if im := intExtFirst.FindStringSubmatch(rest); im != nil {
			// "3. EXT – STREET – DAY": the number, the scene word, the rest
			p += "<int/ext>"
			if d := strings.TrimSpace(im[2]); d != "" {
				p += " " + d
			}
			heading(strings.TrimSpace(p+" <text>")+tail, "<int/ext> <text> #<number>#")
		} else if rest == strings.ToUpper(rest) && hasUpper(rest) {
			// "39 A GLASS OF BEER—": a numbered shot
			heading(strings.TrimSpace(p+"<CAPITALS>"+endPunct.FindString(rest))+tail, "<CAPITALS> #<number>#")
		} else {
			heading(strings.TrimSpace(p+"<text>")+tail, "<text> #<number>#")
		}
	case intExtFirst.MatchString(text):
		im := intExtFirst.FindStringSubmatch(text)
		p := "<int/ext>"
		if d := strings.TrimSpace(im[2]); d != "" {
			p += " " + d
		}
		heading(p+" <text>"+tail, "")
	case quotedStart.MatchString(text) && !upper:
		// a quoted speech without a cue: narration
		c.Pattern, c.Cue = string([]rune(text)[:1])+"<text>", "NARRATOR (V.O.)"
	case parenAtEnd.MatchString(text) && len([]rune(text)) <= 60:
		m := parenAtEnd.FindStringSubmatch(text)
		name, gap, inside := strings.TrimSpace(m[1]), m[2], m[3]
		switch {
		case name == "" && inside == strings.ToUpper(inside) && hasUpper(inside):
			c.Pattern, c.Drop = text, true // "(MORE)", "(CONT'D)": page furniture
		case name == "":
			c.Pattern, c.Join = "<unfinished>", "blank"
		case name == strings.ToUpper(name) && hasUpper(name):
			c.Pattern, c.Split, c.Element = "<NAME>"+gap+"(<text>)", "paren", "speaker"
		case nameLike.MatchString(name):
			c.Pattern, c.Split, c.Element, c.Case = "<Name>"+gap+"(<text>)", "paren", "speaker", "upper"
		default:
			c.Pattern, c.Join = "<unfinished>", "blank"
		}
	case upper && repeats >= 3:
		// the same line over and over: "VOICE OVER", "CONTINUED"
		c.Pattern, c.Drop = text, true
		if len([]rune(text)) <= 30 && !strings.ContainsAny(text, ".:") {
			c.Drop, c.Element = false, "speaker"
			if voiceOver.MatchString(text) {
				c.Result = "NARRATOR (V.O.)"
			}
		}
	case upper && len([]rune(text)) <= 30 && !strings.ContainsAny(text, ".!?,:") && endPunct.FindString(text) == "":
		c.Pattern, c.Element = "<NAME>", "speaker" // a name in capitals, alone
	case upper:
		// a line in capitals: a shot ("A FRENCH GUN—"), or a heading of another kind
		heading("<CAPITALS>"+endPunct.FindString(text)+tail, "")
	case nameLike.MatchString(text) && len(strings.Fields(text)) <= 4:
		c.Pattern, c.Element, c.Case = "<Name>", "speaker", "upper"
	case unfinished(text):
		c.Pattern, c.Join = "<unfinished>", "blank"
	default:
		c.Join = "hyphens"
	}
	if e, _ := rules.CorrectionElement(c.Element); e == row.Type {
		c.Element = "" // what it is already
	}
	return c
}

// emphasisKind is the emphasis s has: underline if it has underlining,
// else bold, italic; any for a mix.
func emphasisKind(s string) string {
	var kinds []string
	for _, k := range []string{"underline", "bold", "italic"} {
		if hasEmphasis(s, k) {
			kinds = append(kinds, k)
		}
	}
	if len(kinds) == 1 {
		return kinds[0]
	}
	return "any"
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
	var kept lex.Screenplay // the rows with text
	for _, r := range after {
		if bodyType(r.Type) && strings.TrimSpace(r.Contents) != "" {
			kept = append(kept, r)
		}
	}
	p := Propose(before, nil)
	c := rules.Correction{On: p.On, Pattern: p.Pattern, Emphasis: p.Emphasis}
	if len(kept) == 0 || c.Emphasis != "" && hasEmphasis(kept[0].Contents, c.Emphasis) {
		c.Emphasis = "" // kept: not what the lines have in common
	}
	if c.Emphasis == "" && (c.Pattern == "" || c.Pattern == "<unfinished>" || c.Pattern == "<text>") {
		c.Pattern = literalPattern(Text(before))
	}
	if len(kept) == 0 {
		c.Drop = true
		return c, true
	}
	if t := kept[0].Type; t != before.Type {
		c.Element = t
	}
	// what of the actions that change the text without a Result does it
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
	// a Result made of the pattern's parts, in their case
	g, ok := newMatcherOK(c, before)
	if !ok {
		return c, false
	}
	// the one that puts in the most parts
	best, parts := rules.Correction{}, -1
	for _, cs := range []string{"", "upper", "lower", "title"} {
		try := c
		try.Case = cs
		try.Result = resultFrom(kept[0], g, cs)
		n := strings.Count(try.Result, "<")
		splits := []string{""}
		if len(kept) > 1 {
			splits = []string{"paren", "colon"}
		}
		for _, sp := range splits {
			try.Split = sp
			if n > parts && reproduces(try, before, kept, env) {
				best, parts = try, n
			}
		}
	}
	if parts > 0 {
		return best, true
	}
	// one text for all: only the lines that read as this one
	c.Pattern, c.Emphasis = literalPattern(Text(before)), ""
	c.Result = Text(kept[0])
	return c, reproduces(c, before, kept, env)
}

// literalPattern is text as a pattern of itself, its numbers parts.
func literalPattern(text string) string { return digits.ReplaceAllString(text, "<number>") }

var digits = regexp.MustCompile(`\d+[A-Za-z]?\b`)

// textActions are the combinations of RemoveEmphasis, Spaces, Split
// and Case to try, the fewest first.
func textActions(split bool) [][4]string {
	var out [][4]string
	splits := []string{""}
	if split {
		splits = []string{"paren", "colon"}
	}
	for _, rm := range append([]string{""}, rules.CorrectionRemoves...) {
		for _, sp := range []string{"", "collapse"} {
			for _, sl := range splits {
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
		if n != "line" && strings.TrimSpace(v) != "" {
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

package cli

import (
	"fmt"
	"io"
	"log"
	"strings"

	"github.com/LaPingvino/lexington/internal"
	"github.com/LaPingvino/lexington/rules"
)

// -translate: a Fountain script's scene headings in another language's
// words (Accolade's Script Language > Translate), as rules has it: the
// matchups propose a word for each scene word the script uses
// (ProposedWords), -words changes or clears them, and TranslatedLines
// rewrites the text. The rest of the run reads the text in the new
// language.

// translateInput is the Fountain input with its headings in o.Translate's
// words, and o read in that language from here on; done when -dryrun
// listed what it would do instead.
func translateInput(o *Options, conf rules.TOMLConf, in io.Reader) (text string, done bool, err error) {
	if o.From != internal.FormatFountain {
		return "", false, fmt.Errorf("-translate reads Fountain, not %s", o.From)
	}
	to, ok := conf.Lookup(o.Translate)
	if !ok {
		return "", false, fmt.Errorf("-translate %s: no such language (-languages lists them)", o.Translate)
	}
	data, err := io.ReadAll(in)
	if err != nil {
		return "", false, err
	}
	text = string(data)
	crlf := strings.Contains(text, "\r\n")
	text = strings.ReplaceAll(text, "\r\n", "\n")
	from := o.SceneIn
	props := conf.ProposedWords(text, from, to)
	words := map[string]string{}
	for _, p := range props {
		words[p.Word] = p.Proposed
	}
	if err := parseWords(o.Words, words); err != nil {
		return "", false, err
	}
	lines, headings, kept, actions := conf.TranslatedLines(strings.Split(text, "\n"), from, to, words)
	if o.DryRun {
		w := fixOut(*o)
		fmt.Fprintf(w, "%s: its scene words from %s to %s (-words WORD=NEW,... to change one, WORD= to keep it):\n",
			o.Input, from, to)
		for _, p := range props {
			fmt.Fprintf(w, "  %-12s %3d×  → %s\n", p.Word, p.Count, cmpOr(words[p.Word], "(kept)"))
		}
		fmt.Fprintf(w, "%s\n", translateSummary(headings, kept, actions))
		return "", true, nil
	}
	log.Print(translateSummary(headings, kept, actions))
	text = strings.Join(lines, "\n")
	if crlf {
		text = strings.ReplaceAll(text, "\n", "\r\n")
	}
	if o.SceneOut == o.SceneIn { // the output's language follows, unless it was named
		o.SceneOut = to
	}
	o.SceneIn = to
	return text, false, nil
}

// translateSummary says what translating changed.
func translateSummary(headings, kept, actions int) string {
	return fmt.Sprintf("Changed %d scene headings (%d kept their scene word); %d action lines got or lost a !",
		headings, kept, actions)
}

// parseWords reads -words (INT=BIN,EXT=EKST, EST= to keep EST) into
// words, by the scene words' keys as rules.HeadingWord writes them (INT,
// I/E: in capitals, without the last dot).
func parseWords(list string, words map[string]string) error {
	for item := range strings.SplitSeq(list, ",") {
		if strings.TrimSpace(item) == "" {
			continue
		}
		k, v, ok := strings.Cut(item, "=")
		if !ok {
			return fmt.Errorf("-words %q: give WORD=NEW, or WORD= to keep a word", item)
		}
		words[strings.TrimRight(strings.ToUpper(strings.TrimSpace(k)), ".")] = strings.TrimSpace(v)
	}
	return nil
}

// listLanguages lists the languages for -scenein, -sceneout and
// -translate: each with its scene words, its heading patterns, and its
// direction when it runs right to left.
func listLanguages(w io.Writer, conf rules.TOMLConf) {
	for _, k := range conf.LanguageNames() {
		l := conf.Language(k)
		fmt.Fprintf(w, "%-10s %s\n", k, strings.Join(l.Scenes, " "))
		if len(l.Headings) > 0 {
			fmt.Fprintf(w, "%-10s headings: %s\n", "", strings.Join(l.Headings, " | "))
		}
		if l.RTL() {
			fmt.Fprintf(w, "%-10s right to left\n", "")
		}
	}
}

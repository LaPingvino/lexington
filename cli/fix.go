package cli

import (
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"strings"

	"github.com/LaPingvino/lexington/fix"
	"github.com/LaPingvino/lexington/fountain"
	"github.com/LaPingvino/lexington/internal"
	"github.com/LaPingvino/lexington/lex"
	"github.com/LaPingvino/lexington/rules"
)

// Corrections on the command line (-fix, -fixes, -dryrun): structure-
// aware batch editing, sed for scripts. The corrections named are applied
// one after the other to the script as read, before it is written in the
// format asked (package fix). A Fountain script written as Fountain keeps
// every line no correction changes as it was, byte for byte; any other
// is corrected as rows. -dryrun writes nothing: it says what each would
// change, as a diff.

// ScriptFixes is the name -fix takes for the corrections the script
// keeps in its own Fix-Up block.
const ScriptFixes = "script"

// fixing: o asks for corrections.
func fixing(o Options) bool { return o.Fix != "" || o.Fixes != "" }

// fixList is what -fix and -fixes ask for: the corrections in the order
// to apply them, and their keys. -fixes alone is all of its file's;
// with -fix, the names are looked for in that file, then the settings
// file's own, then the presets; "script" is the script's own (its
// Fix-Up block: text, the Fountain input).
func fixList(o Options, conf rules.TOMLConf, text string, fountainIn bool) ([]string, []rules.Correction, error) {
	fileKeys, fileCs, err := fixesFile(o.Fixes)
	if err != nil {
		return nil, nil, err
	}
	if o.Fixes != "" && o.Fix == "" {
		return fileKeys, fileCs, nil
	}
	var keys []string
	var cs []rules.Correction
	for _, name := range strings.Split(o.Fix, ",") {
		name = strings.TrimSpace(name)
		var k []string
		var c []rules.Correction
		switch name {
		case "":
			continue
		case ScriptFixes:
			k, c, err = scriptFixList(text, fountainIn)
		default:
			k, c, err = namedFix(name, conf, fileKeys, fileCs)
		}
		if err != nil {
			return nil, nil, err
		}
		keys, cs = append(keys, k...), append(cs, c...)
	}
	return keys, cs, nil
}

// fixesFile are the corrections of -fixes' file (none if path is ""),
// and their keys.
func fixesFile(path string) ([]string, []rules.Correction, error) {
	if path == "" {
		return nil, nil, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, fmt.Errorf("-fixes: %w", err)
	}
	keys, cs, err := rules.DecodeCorrections(string(data))
	if err != nil {
		return nil, nil, fmt.Errorf("-fixes %s: %w", path, err)
	}
	return keys, cs, nil
}

// scriptFixList is what -fix script asks for: the corrections the
// Fountain input (text) keeps, their keys "script:1"….
func scriptFixList(text string, fountainIn bool) ([]string, []rules.Correction, error) {
	if !fountainIn {
		return nil, nil, fmt.Errorf("-fix %s: only a Fountain script keeps corrections of its own", ScriptFixes)
	}
	keys, own, err := scriptFixes(text)
	if err != nil {
		return nil, nil, err
	}
	if len(own) == 0 {
		log.Printf("-fix %s: the script keeps no corrections of its own (a /* %s */ block)", ScriptFixes, fountain.EndFixUp)
	}
	for i := range keys {
		keys[i] = ScriptFixes + ":" + keys[i]
	}
	return keys, own, nil
}

// namedFix is the correction -fix names: -fixes' file's (fileKeys,
// fileCs), else the settings file's own, else a preset.
func namedFix(name string, conf rules.TOMLConf, fileKeys []string,
	fileCs []rules.Correction) ([]string, []rules.Correction, error) {
	for i, k := range fileKeys {
		if k == name {
			return []string{k}, []rules.Correction{fileCs[i]}, nil
		}
	}
	c, ok := conf.Correction(name)
	if !ok {
		return nil, nil, fmt.Errorf("-fix: no correction %q (-corrections lists them)", name)
	}
	if err := c.Validate(); err != nil {
		return nil, nil, fmt.Errorf("-fix %s: %w", name, err)
	}
	return []string{name}, []rules.Correction{c}, nil
}

// scriptFixes are the corrections a Fountain text keeps in its Fix-Up
// block.
func scriptFixes(text string) ([]string, []rules.Correction, error) {
	blocks, _ := fountain.EndBlocks(text)
	for _, b := range blocks {
		if b.Name == fountain.EndFixUp {
			return rules.ScriptCorrections(fountain.EndBlockMarks(b.Name).Unescape(b.Inside))
		}
	}
	return nil, nil, nil
}

// fixAsText: o's corrections are made to the Fountain input as text,
// keeping the lines they do not change: when it is written as Fountain,
// or for -dryrun's report by its lines (the reading before 1.19,
// -loose, is corrected as rows).
func fixAsText(o Options) bool {
	return o.From == internal.FormatFountain && !o.Loose && (o.To == internal.FormatFountain || o.DryRun)
}

// writeFixed writes the corrected Fountain text to the output: over the
// input itself too, as it is read whole first.
func writeFixed(o Options, text string) error {
	out, closeOut, err := openOutput(o)
	if err != nil {
		return err
	}
	if _, err := io.WriteString(out, text); err != nil {
		return errors.Join(err, closeOut())
	}
	return closeOut()
}

// fixFountain applies o's corrections to a Fountain text, keeping the
// lines they do not change; with -dryrun it reports instead, and done is
// true.
func fixFountain(o Options, conf rules.TOMLConf, text string) (out string, done bool, err error) {
	keys, cs, err := fixList(o, conf, text, true)
	if err != nil {
		return text, false, err
	}
	noteFormatEmphasis(o, conf, cs)
	out, res, err := fix.CorrectTextAll(text, conf.Language(o.SceneIn), keys, cs)
	if err != nil {
		return text, false, err
	}
	if o.DryRun {
		return text, true, reportText(fixOut(o), o.Input, res)
	}
	logFixes(textCounts(res))
	return out, false, nil
}

// fixFountainInput reads the Fountain input (in) for o's corrections:
// its text, corrected as text when fixAsText says so; done when that is
// all there is to do (a -dryrun's report, or Fountain written out).
func fixFountainInput(o Options, conf rules.TOMLConf, in io.Reader) (text string, done bool, err error) {
	data, err := io.ReadAll(in)
	if err != nil {
		return "", true, err
	}
	text = string(data)
	if !fixAsText(o) {
		return text, false, nil
	}
	fixed, done, err := fixFountain(o, conf, text)
	if err != nil || done {
		return "", true, err
	}
	if o.To == internal.FormatFountain {
		return "", true, writeFixed(o, fixed)
	}
	return fixed, false, nil
}

// fixRows applies o's corrections to a script's rows; with -dryrun it
// reports instead, and done is true.
func fixRows(o Options, conf rules.TOMLConf, s lex.Screenplay, text string) (lex.Screenplay, bool, error) {
	keys, cs, err := fixList(o, conf, text, o.From == internal.FormatFountain)
	if err != nil {
		return s, false, err
	}
	noteFormatEmphasis(o, conf, cs)
	out, res, err := fix.Apply(s, keys, cs, fix.EnvOf(conf.Language(o.SceneIn)))
	if err != nil {
		return s, false, err
	}
	if o.DryRun {
		return s, true, reportRows(fixOut(o), o.Input, res)
	}
	var counts []fixCount
	for _, r := range res {
		counts = append(counts, fixCount{r.Key, len(r.Matched), len(r.Changes)})
	}
	logFixes(counts)
	return out, false, nil
}

// noteFormatEmphasis says where a correction that takes emphasis off
// cannot: where the format prints it (fix.FormatEmphasis).
func noteFormatEmphasis(o Options, conf rules.TOMLConf, cs []rules.Correction) {
	set, ok := conf.Elements[o.Elements]
	if !ok {
		return
	}
	for _, c := range cs {
		if es := fix.FormatEmphasis(set, c); len(es) > 0 {
			log.Printf("The format %s prints %s with emphasis of its own, which no correction takes off: "+
				"give another with -e, or change its Style", o.Elements, strings.Join(es, ", "))
			return
		}
	}
}

// fixOut is where -dryrun reports.
func fixOut(o Options) io.Writer {
	if o.fixOut != nil {
		return o.fixOut
	}
	return os.Stdout
}

type fixCount struct {
	key              string
	matched, changed int
}

func textCounts(res []fix.TextResult) []fixCount {
	var out []fixCount
	for _, r := range res {
		out = append(out, fixCount{r.Key, len(r.Matched), len(r.Changes)})
	}
	return out
}

func logFixes(counts []fixCount) {
	var parts []string
	for _, c := range counts {
		parts = append(parts, fmt.Sprintf("%s %d", c.key, c.changed))
	}
	if len(parts) > 0 {
		log.Printf("Corrections: %s", strings.Join(parts, ", "))
	}
}

// counts writes how many lines each correction matches and changes.
func counts(w io.Writer, name string, cs []fixCount) {
	fmt.Fprintf(w, "== %s\n", name)
	width := 0
	for _, c := range cs {
		width = max(width, len(c.key))
	}
	for _, c := range cs {
		fmt.Fprintf(w, "%-*s  %s, %s\n", width, c.key,
			plural(c.matched, "line matches", "lines match"), plural(c.changed, "change", "changes"))
	}
}

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

// reportText is -dryrun's report of corrections to Fountain text: the
// counts, then a unified diff by line, each hunk naming its correction.
func reportText(w io.Writer, name string, res []fix.TextResult) error {
	counts(w, name, textCounts(res))
	if total(textCounts(res)) == 0 {
		return nil
	}
	fmt.Fprintf(w, "--- %s\n+++ %s (corrected)\n", name, name)
	for _, r := range res {
		for _, c := range r.Changes {
			fmt.Fprintf(w, "@@ -%d,%d +%d,%d @@ %s\n", c.Line+1, len(c.Before), c.Line+1, len(c.After), r.Key)
			for _, l := range c.Before {
				fmt.Fprintf(w, "-%s\n", l)
			}
			for _, l := range c.After {
				fmt.Fprintf(w, "+%s\n", l)
			}
		}
	}
	return nil
}

// reportRows is -dryrun's report of corrections to rows: the counts, then
// each change as the rows before and after it, "element: text" as
// Lexington's .lex has them.
func reportRows(w io.Writer, name string, res []fix.Result) error {
	var cs []fixCount
	for _, r := range res {
		cs = append(cs, fixCount{r.Key, len(r.Matched), len(r.Changes)})
	}
	counts(w, name, cs)
	if total(cs) == 0 {
		return nil
	}
	fmt.Fprintf(w, "--- %s\n+++ %s (corrected)\n", name, name)
	for _, r := range res {
		for _, c := range r.Changes {
			fmt.Fprintf(w, "@@ element %d @@ %s\n", c.From+1, r.Key)
			for _, l := range c.Before {
				fmt.Fprintf(w, "-%s\n", rowText(l))
			}
			for _, l := range c.After {
				fmt.Fprintf(w, "+%s\n", rowText(l))
			}
		}
	}
	return nil
}

func rowText(l lex.Line) string {
	if l.Type == lex.TypeEmpty {
		return "empty:"
	}
	return l.Type + ": " + l.Contents
}

func total(cs []fixCount) int {
	n := 0
	for _, c := range cs {
		n += c.changed
	}
	return n
}

// listCorrections is -corrections: every correction -fix knows, the
// settings file's own and the presets, each in plain words.
func listCorrections(conf rules.TOMLConf) {
	for _, k := range conf.CorrectionKeys() {
		c, _ := conf.Correction(k)
		own := ""
		if _, ok := conf.Corrections[k]; ok {
			own = " (your own)"
		}
		fmt.Printf("%-20s %s%s\n", k, c.Title(k), own)
		if c.Description != "" {
			fmt.Printf("%-20s %s\n", "", c.Description)
		}
		fmt.Printf("%-20s %s\n\n", "", c.Words())
	}
}

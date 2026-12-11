package cli

import (
	"flag"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	"github.com/LaPingvino/lexington/internal"
	"github.com/LaPingvino/lexington/rules"
)

// The help: -h is a short page, the common uses and the topics;
// help TOPIC (or -h TOPIC) is a topic's flags, help FLAG one flag, help
// all every flag. Every flag is in exactly one topic (a test checks it),
// and each flag's text is its own usage in newFlagSet, so the help is
// the flags' and cannot go stale.

// helpCommand is the command for the help: lexington help TOPIC.
const helpCommand = "help"

// A helpTopic is a group of flags, with what they are for.
type helpTopic struct {
	Key, Title string
	// Aliases are other names people look for it by (help pdf).
	Aliases []string
	// Intro says what the topic is about, before its flags.
	Intro string
	Flags []string
	// More is what the topic lists after its flags (the formats, the
	// settings file's keys); nil for nothing.
	More func(w io.Writer)
}

// helpTopics are the topics, in the order -h lists them.
var helpTopics = []helpTopic{
	{Key: "files", Aliases: []string{"output", "input", "bundles"}, Title: "Files, bundles and the run",
		Intro: "The files can be given as IN [OUT], or as -i IN -o OUT; - is standard input or output. " +
			"A file's format is what its name says (script.pdf), else its content. " +
			"A bundle (.accolade, .highland, .textbundle, .textpack) is read for its script and written with it.",
		Flags: []string{"i", "o", "form", "status-file", "version", helpCommand, "h"}},
	{Key: "formats", Title: "Formats in and out",
		Intro: "-from and -to name the formats where the files' names do not.",
		Flags: []string{"from", "to", "template", "mode", "osfversion", "script", "scripts", "saveformat"},
		More:  listFormats},
	{Key: "batch", Title: "Many files at once",
		Intro: "Give several inputs (IN... OUT, -i more than once, a folder or a 'glob' in quotes) " +
			"and a folder or a pattern as the output: each file Lexington reads is converted, and a summary printed.",
		Flags: []string{"r", "force", "f"}},
	{Key: "settings", Title: "Settings, presets and formats of your own",
		Intro: "The settings file (lexington.toml, found beside the script or in your settings folder) " +
			"holds the element sets, languages, title pages, revision orders and corrections. " +
			"help settings KEY says what one of its keys is.",
		Flags: []string{"config", "dumpconfig", "formats", "e", "presets"},
		More:  listSettings},
	{Key: pageColumn, Aliases: []string{"pdf", "paper"}, Title: "The page: paper, breaks, numbers, title page",
		Intro: "How pdf (and docx, doc, odt, epub, rtf, printed html where they can) lays the script out.",
		Flags: []string{"page", "pagination", "scenenumbers", "number", "more", "contd", "continueds",
			"header", "footer", "titlepage", "titlepages", "notitlepage", "mergeomitted", "lock", "lockpages", "renumber"}},
	{Key: "revisions", Title: "Revisions and their colours",
		Flags: []string{"revisions", "revisionorder", "revisionorders", "nextrevision"}},
	{Key: "colors", Aliases: []string{"colours"}, Title: "Colors of scenes and sections",
		Intro: "A note's color ([[red]], [[COLOR BLUE]], [[#3366ff]]) on a heading or a section, printed.",
		Flags: []string{"colors", "colorstyle", "colorscope", "colortint", "colorpatterns"}},
	{Key: "sides", Title: "Sides and tags: part of the script",
		Flags: []string{"tag", "character", "sides", "cuewords"}},
	{Key: "dual", Title: "Dual dialogue",
		Flags: []string{"dualnames", "parenmerge", "sideparen", "dualcontd"}},
	{Key: internal.FormatFountain, Title: "Fountain: reading, cleaning, linting",
		Flags: []string{"loose", "keeploose", "strip", "lint"}},
	{Key: "language", Aliases: []string{"languages", "translate"}, Title: "Languages of the scene headings",
		Intro: "A script's language is its file name's (script.eo.fountain), else -scenein's, else English: " +
			"it says which lines are scene headings, cues and transitions.",
		Flags: []string{"scenein", "sceneout", "languages", "translate", "words"}},
	{Key: "fix", Aliases: []string{"corrections"}, Title: "Corrections: fixing a script's lines",
		Intro: "See docs/corrections.md.",
		Flags: []string{"fix", "fixes", "dryrun", "corrections"}},
	{Key: "import", Aliases: []string{"ocr", "notes", "scans"}, Title: "Reading PDFs and scans: OCR, import notes, pages",
		Flags: []string{"ocr", "ocrlanguages", "importnotes", "doubts", "pages"}},
	{Key: "documents", Aliases: []string{formatPandocMarkdown, "md", "prose", "citations"},
		Title: "Markdown documents: notes, citations, page",
		Intro: "A Markdown document (notes.md, or a bundle holding Markdown) is written as " +
			"html, docx, odt, pdf, txt, epub, rtf, fb2 or latex (and with pandoc as org, rst, asciidoc…); " +
			"docx, doc, odt, rtf, epub, fb2, html and pdf are read back into Markdown " +
			"(notes.docx notes.md, pictures kept beside it). " +
			"-page sets its paper; its front matter's bibliography: and csl: its citations.",
		Flags: []string{"doctitlepage", "docnotes", "notesperchapter", "altcaptions", "library"}},
	{Key: "versions", Aliases: []string{"merge", "drafts"},
		Title: "Versions of an .accolade: list, export, compare, keep, merge",
		Intro: "An .accolade keeps versions of its script (and of its documents), " +
			"as Accolade's Versions view has them.",
		Flags: []string{"versions", "atversion", "document", "compare", "perline", "summary", "saveversion",
			"importversion", "versionfrom", "merge", "conflicts"}},
	{Key: "reports", Aliases: []string{"report", "production", "breakdown", "schedule"},
		Title: "Reports instead of the script",
		Intro: "The script's reports (scenes, locations, characters, cast), and an .accolade's production as Accolade's " +
			"Reports… makes it: its breakdown (breakdown sheets, elements) and shooting schedule (oneliner, dood, " +
			"ics); a plain Fountain script's Beat tags are its breakdown.",
		Flags: []string{"report", "lengths"}},
	{Key: "timing", Aliases: []string{"adr", "spotting", "subtitles", "srt", "vtt"},
		Title: "Timing: ADR cue sheets, spotting lists and subtitles",
		Intro: "The timing of a cut (SRT, WebVTT, Audacity labels, CSV) matched to the script's lines, in order, " +
			"tolerant of lines changed on the set: an ADR cue sheet or a spotting list (csv, html, pdf), " +
			"subtitles of the script's text at the cut's times, or the match as a layer for Accolade. " +
			"The script is never changed. To mark lines for ADR: -to spotting.csv, fill in the reason column " +
			"in a spreadsheet, then -timing spotting.csv -to adr.pdf.",
		Flags: []string{"timing", "fps", "cue", "reel", "sublength", "subspeed", "sdh", "changed"}},
}

// helpCommon are -h's examples: what most runs are.
var helpCommon = [][2]string{
	{"script.fountain script.pdf", "a PDF of a Fountain script"},
	{"-e stageplay play.fountain play.pdf", "in a preset's format (-presets lists them)"},
	{"film.fdx film.fountain", "Final Draft to Fountain; any format to any other"},
	{"scan.pdf script.fountain", "a PDF read back, scans with OCR"},
	{"-o fountain/ 'old/*.fdr'", "many files at once"},
	{"-report scenes script.fountain scenes.csv", "a report in place of the script"},
	{"-fix drop-page-numbers -dryrun script.fountain", "what a correction would change"},
	{"-renumber 'keep 1-40 letters' -dryrun script.fountain", "what renumbering the scenes would change"},
	{"notes.md notes.pdf", "a Markdown document as a PDF (docx, odt, html, txt; and back: notes.docx notes.md)"},
}

// helpTopic is the topic with key.
func topicFor(key string) (helpTopic, bool) {
	for _, t := range helpTopics {
		if t.Key == key || slices.Contains(t.Aliases, key) {
			return t, true
		}
	}
	return helpTopic{}, false
}

// flagTopic is the topic a flag is in.
func flagTopic(name string) (helpTopic, bool) {
	for _, t := range helpTopics {
		if slices.Contains(t.Flags, name) {
			return t, true
		}
	}
	return helpTopic{}, false
}

// printHelp writes the help args ask for (none: the short page; a
// topic, a flag, all, settings KEY) to w; an error for what is none.
func printHelp(w io.Writer, fs *flag.FlagSet, args []string) error {
	if len(args) == 0 {
		shortHelp(w)
		return nil
	}
	key := strings.ToLower(strings.TrimLeft(args[0], "-"))
	if f := fs.Lookup(key); f != nil && strings.HasPrefix(args[0], "-") { // -page: the flag, not the topic
		return oneFlagHelp(w, f)
	}
	if key == "settings" && len(args) > 1 {
		return describeSetting(w, args[1])
	}
	switch key {
	case "check":
		checkUsage(w)
		return nil
	case "serve":
		serveUsage(w)
		return nil
	}
	if key == "all" {
		usageLines(w)
		for _, t := range helpTopics {
			fmt.Fprintln(w)
			topicHelp(w, fs, t)
		}
		return nil
	}
	if t, ok := topicFor(key); ok {
		topicHelp(w, fs, t)
		return nil
	}
	if f := fs.Lookup(key); f != nil {
		return oneFlagHelp(w, f)
	}
	return fmt.Errorf("no help topic or flag %q: %s -h lists the topics", args[0], progName())
}

// oneFlagHelp writes a flag, and the topic to see the flags with it.
func oneFlagHelp(w io.Writer, f *flag.Flag) error {
	flagHelp(w, f)
	if t, ok := flagTopic(f.Name); ok {
		fmt.Fprintf(w, "\n%s help %s: the flags that go with it\n", progName(), t.Key)
	}
	return nil
}

// usageLines are the ways to run the command.
func usageLines(w io.Writer) {
	name := progName()
	lines := [][2]string{
		{"[flags] IN [OUT]", "convert: each format as the file's name, else IN's content, says"},
		{"[flags] IN... FOLDER|PATTERN", "many files at once (help batch)"},
		{"help [TOPIC|FLAG]", "help on a topic, or on one flag; help all: every flag"},
		{"check FILE...", "check a bundle, or a script's {{INCLUDE}}s"},
		{"serve --celtx-render [ADDR]", "print Celtx 2.9's scripts, as render.celtx.com did"},
	}
	for i, l := range lines {
		lead := "usage:"
		if i > 0 {
			lead = "      "
		}
		fmt.Fprintf(w, "%s %s %-30s %s\n", lead, name, l[0], l[1])
	}
}

// shortHelp is -h: the ways to run it, the common uses and the topics.
func shortHelp(w io.Writer) {
	name := progName()
	usageLines(w)
	fmt.Fprintln(w, "\nCommon uses:")
	for _, c := range helpCommon {
		fmt.Fprintf(w, "  %s %s\n      %s\n", name, c[0], c[1])
	}
	fmt.Fprintf(w, "\nTopics (%s help TOPIC, or -h TOPIC):\n", name)
	for _, t := range helpTopics {
		fmt.Fprintf(w, "  %-10s %s\n", t.Key, t.Title)
	}
	fmt.Fprintf(w, "  %-10s %s\n", "all", "every flag, by topic")
}

// topicHelp writes a topic: its title, what it is about, its flags.
func topicHelp(w io.Writer, fs *flag.FlagSet, t helpTopic) {
	fmt.Fprintf(w, "%s (%s)\n", t.Title, t.Key)
	if t.Intro != "" {
		fmt.Fprint(w, wrapText(t.Intro, helpWidth, "  "))
	}
	for _, name := range t.Flags {
		if f := fs.Lookup(name); f != nil {
			flagHelp(w, f)
		}
	}
	if t.More != nil {
		t.More(w)
	}
}

// helpWidth is the width the help's text is wrapped to.
const helpWidth = 100

// flagHelp writes a flag as flag.PrintDefaults does, its text wrapped.
func flagHelp(w io.Writer, f *flag.Flag) {
	kind, usage := flag.UnquoteUsage(f)
	head := "  -" + f.Name
	if kind != "" {
		head += " " + kind
	}
	if def := flagDefault(f); def != "" {
		usage += fmt.Sprintf(" (default %q)", def)
	}
	fmt.Fprintln(w, head)
	fmt.Fprint(w, wrapText(usage, helpWidth, "      "))
}

// flagDefault is a flag's default as the help gives it: "" for none
// (empty, false, 0).
func flagDefault(f *flag.Flag) string {
	if def := f.DefValue; def != "false" && def != "0" && def != "[]" {
		return def
	}
	return ""
}

// HelpFlag is one of the command line's flags, as its help has it.
type HelpFlag struct {
	Name    string // without the dash: config
	Kind    string // what it takes (string, int, value), "" for a switch
	Usage   string // what it does
	Default string // "" for none
}

// HelpTopic is a topic of the command line's help (help TOPIC): its
// flags, in order.
type HelpTopic struct {
	Key, Title, Intro string
	Flags             []HelpFlag
}

// Help is the command line's flags by topic, in the help's order: every
// flag once. For a program that documents them (Accolade's help pages):
// the text -h prints is for people.
func Help() []HelpTopic {
	fs := newFlagSet(&flagState{})
	out := make([]HelpTopic, len(helpTopics))
	for i, t := range helpTopics {
		out[i] = HelpTopic{Key: t.Key, Title: t.Title, Intro: t.Intro}
		for _, name := range t.Flags {
			if f := fs.Lookup(name); f != nil {
				kind, usage := flag.UnquoteUsage(f)
				out[i].Flags = append(out[i].Flags, HelpFlag{Name: f.Name, Kind: kind, Usage: usage, Default: flagDefault(f)})
			}
		}
	}
	return out
}

// wrapText is text in lines of at most width (but for a word longer),
// each line starting with indent.
func wrapText(text string, width int, indent string) string {
	var b strings.Builder
	line := indent
	for _, word := range strings.Fields(text) {
		if len(line) > len(indent) && len(line)+1+len(word) > width {
			b.WriteString(line + "\n")
			line = indent
		}
		if len(line) > len(indent) {
			line += " "
		}
		line += word
	}
	if len(line) > len(indent) {
		b.WriteString(line + "\n")
	}
	return b.String()
}

// listFormats lists the output formats, and the inputs, for help formats.
func listFormats(w io.Writer) {
	fmt.Fprintln(w, "\n  Formats out (-to):")
	for _, f := range Formats {
		needs := ""
		switch {
		case f.Needs != "":
			needs = "  (needs " + f.Needs + ")"
		case f.InQuire:
			needs = "  (by InQuire)"
		}
		fmt.Fprintf(w, "    %-10s %s%s\n", f.Key, f.Name, needs)
	}
	fmt.Fprintf(w, "\n  Formats in (-from): %s\n", inputKeys())
}

// settingsFieldSets are the settings' fields by where they are, for
// help settings KEY: the file's own keys, then a language's, a format's
// (an element set's), the rest.
func settingsFieldSets() [][]rules.Field {
	return [][]rules.Field{rules.ConfFields(), rules.LanguageFields(), rules.FormatFields(),
		rules.ElementKeys(), rules.ShapeFields(), rules.CueRuleFields(), rules.TitlePageFields(),
		rules.TitleKeyFields(), rules.RevisionOrderFields(), rules.RevisionColourFields(),
		rules.FormatFileFields(), rules.CorrectionFields()}
}

// listSettings lists the settings file's own keys, for help settings.
func listSettings(w io.Writer) {
	fmt.Fprintln(w, "\n  The settings file's keys (help settings KEY says more, of these and of the keys under them):")
	for _, f := range rules.ConfFields() {
		fmt.Fprintf(w, "    %-16s %s\n", f.Key, f.Kind)
	}
}

// describeSetting writes what a setting is: every field named key, in
// every part of the settings.
func describeSetting(w io.Writer, key string) error {
	found := false
	for _, set := range settingsFieldSets() {
		for _, f := range set {
			if !strings.EqualFold(f.Key, key) {
				continue
			}
			if found {
				fmt.Fprintln(w)
			}
			found = true
			fmt.Fprintf(w, "%s (%s)\n", f.Key, f.Kind)
			if len(f.Choices) > 0 {
				fmt.Fprintf(w, "  one of: %s\n", strings.Join(f.Choices, ", "))
			}
			fmt.Fprint(w, wrapText(f.Doc, helpWidth, "  "))
		}
	}
	if !found {
		return fmt.Errorf("no setting %q: %s help settings lists the settings file's keys", key, progName())
	}
	return nil
}

// helpMain runs help [TOPIC|FLAG].
func helpMain(args []string) int {
	fs := newFlagSet(&flagState{})
	if err := printHelp(os.Stdout, fs, args); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	return 0
}

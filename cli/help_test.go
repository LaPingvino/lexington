package cli

import (
	"bytes"
	"flag"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// Every flag is in exactly one help topic, and every topic's flags are
// flags: the help cannot leave one out, or name one that went.
func TestEveryFlagHasATopic(t *testing.T) {
	fs := newFlagSet(&flagState{})
	topics := map[string][]string{}
	for _, tp := range helpTopics {
		for _, name := range tp.Flags {
			topics[name] = append(topics[name], tp.Key)
			if fs.Lookup(name) == nil {
				t.Errorf("help topic %s names -%s, which is no flag", tp.Key, name)
			}
		}
	}
	fs.VisitAll(func(f *flag.Flag) {
		switch n := len(topics[f.Name]); {
		case n == 0:
			t.Errorf("-%s is in no help topic (helpTopics)", f.Name)
		case n > 1:
			t.Errorf("-%s is in %d help topics: %v", f.Name, n, topics[f.Name])
		}
	})
	seen := map[string]bool{"all": true, "check": true, "serve": true}
	for _, tp := range helpTopics {
		for _, k := range append([]string{tp.Key}, tp.Aliases...) {
			if seen[k] {
				t.Errorf("help topic name %q twice, or a command's", k)
			}
			seen[k] = true
		}
	}
}

// A flag a flag's help mentions (-sides, --config) is a flag.
func TestHelpMentionsFlags(t *testing.T) {
	fs := newFlagSet(&flagState{})
	mention := regexp.MustCompile(`(?:^|[\s(,:])-{1,2}([a-z][a-z-]*[a-z])\b`)
	found := 0
	check := func(where, text string) {
		for _, m := range mention.FindAllStringSubmatch(text, -1) {
			found++
			if fs.Lookup(m[1]) == nil {
				t.Errorf("%s mentions -%s, which is no flag", where, m[1])
			}
		}
	}
	fs.VisitAll(func(f *flag.Flag) { check("-"+f.Name, f.Usage) })
	for _, tp := range helpTopics {
		check("help "+tp.Key, tp.Intro)
	}
	for _, c := range helpCommon {
		check("-h's example", c[0])
	}
	if found < 20 {
		t.Errorf("only %d mentions of flags found: the pattern misses them", found)
	}
}

// -h is short: the common uses and the topics, not every flag.
func TestShortHelp(t *testing.T) {
	var b bytes.Buffer
	shortHelp(&b)
	lines := strings.Count(b.String(), "\n")
	if lines > 45 { // (a line per topic: 45 with timing's)
		t.Errorf("-h is %d lines", lines)
	}
	for _, tp := range helpTopics {
		if !strings.Contains(b.String(), "  "+tp.Key+" ") {
			t.Errorf("-h does not list the topic %s", tp.Key)
		}
	}
}

func TestPrintHelp(t *testing.T) {
	fs := newFlagSet(&flagState{})
	for _, c := range []struct {
		args []string
		want []string
		err  bool
	}{
		{args: []string{"colors"}, want: []string{"-colorstyle string", "-colortint"}},
		{args: []string{"page"}, want: []string{"-pagination", "-lockpages"}},
		{args: []string{"-page"}, want: []string{"Paper size", "help page"}},
		{args: []string{"colorstyle"}, want: []string{"-colorstyle", "help colors"}},
		{args: []string{"formats"}, want: []string{"fdx ", "Final Draft (FDX)", "(needs pandoc)"}},
		{args: []string{"settings", "dualnames"}, want: []string{"DualNames (bool)"}},
		{args: []string{"settings"}, want: []string{"-dumpconfig", "RevisionOrders"}},
		{args: []string{"all"}, want: []string{"-dualcontd", "-status-file", "-revisionorders"}},
		{args: []string{"pdf"}, want: []string{"(page)", "-pagination"}},
		{args: []string{"output"}, want: []string{"(files)", "-form"}},
		{args: []string{"ocr"}, want: []string{"(import)", "-ocrlanguages"}},
		{args: []string{"check"}, want: []string{"check file..."}},
		{args: []string{"serve"}, want: []string{"--celtx-render"}},
		{args: []string{"nonesuch"}, err: true},
		{args: []string{"settings", "nonesuch"}, err: true},
	} {
		var b bytes.Buffer
		err := printHelp(&b, fs, c.args)
		if (err != nil) != c.err {
			t.Errorf("help %v: %v", c.args, err)
		}
		for _, w := range c.want {
			if !strings.Contains(b.String(), w) {
				t.Errorf("help %v has no %q:\n%s", c.args, w, b.String())
			}
		}
	}
}

// help all is every flag.
func TestHelpAllHasEveryFlag(t *testing.T) {
	fs := newFlagSet(&flagState{})
	var b bytes.Buffer
	if err := printHelp(&b, fs, []string{"all"}); err != nil {
		t.Fatal(err)
	}
	var names []string
	fs.VisitAll(func(f *flag.Flag) { names = append(names, f.Name) })
	for _, n := range names {
		if !strings.Contains(b.String(), "  -"+n+"\n") && !strings.Contains(b.String(), "  -"+n+" ") {
			t.Errorf("help all has no -%s", n)
		}
	}
	if !slices.Contains(names, "h") {
		t.Error("no -h")
	}
}

// -h TOPIC and help TOPIC are the topic, -h alone the short page: none
// of them an error.
func TestHelpFromMain(t *testing.T) {
	for _, args := range [][]string{{"-h"}, {"-help"}, {"--help"}, {"-h", "dual"},
		{"help"}, {"help", "fix"}, {"help", "-strip"}} {
		if code := Main(t.Context(), args); code != 0 {
			t.Errorf("%v: exit %d", args, code)
		}
	}
	if code := Main(t.Context(), []string{"help", "nonesuch"}); code != 2 {
		t.Errorf("help nonesuch: exit %d", code)
	}
}

func TestWrapText(t *testing.T) {
	got := wrapText("one two three four", 12, "  ")
	if got != "  one two\n  three four\n" {
		t.Errorf("%q", got)
	}
	if wrapText("", 10, "  ") != "" {
		t.Error("empty text wrapped to a line")
	}
}

// Help is every flag once, by topic, with what the help says of it.
func TestHelpExported(t *testing.T) {
	seen := map[string]bool{}
	for _, tp := range Help() {
		for _, f := range tp.Flags {
			if seen[f.Name] || f.Usage == "" {
				t.Errorf("-%s twice, or without its text", f.Name)
			}
			seen[f.Name] = true
		}
	}
	n := 0
	newFlagSet(&flagState{}).VisitAll(func(*flag.Flag) { n++ })
	if len(seen) != n {
		t.Errorf("Help has %d flags of %d", len(seen), n)
	}
	for _, tp := range Help() {
		for _, f := range tp.Flags {
			if f.Name == "config" && (f.Default != "lexington.toml" || f.Kind != "string") {
				t.Errorf("-config: %+v", f)
			}
		}
	}
}

package rules

import (
	"fmt"
	"os"
	"strings"
	"testing"
)

// correctionsDoc is docs/corrections.md: the fields of a correction and
// the presets, as Lexington has them.
func correctionsDoc() string {
	var b strings.Builder
	b.WriteString(`# Corrections

A correction sets an imported script right: an explicit rule that says what lines it
matches and what it does to them (README, "Corrections: sed for scripts, -fix"). They
are applied with ` + "`-fix name[,name]`" + ` and ` + "`-fixes file.toml`" + `, one after the
other; ` + "`-dryrun`" + ` says what each would change and writes nothing. One's own go in
the settings file as ` + "`[Corrections.name]`" + ` tables, a script's own in its
` + "`/* Fix-Up */`" + ` block as ` + "`[Corrections.1]`" + `, ` + "`[Corrections.2]`" + `… in their order.

This page is made from Lexington itself (UPDATE_DOCS=1 go test ./rules -run TestCorrectionsDoc).

## Fields

What it matches first, then what it does, in the order it does it.

| field | kind | what it is |
|---|---|---|
`)
	for _, f := range CorrectionFields() {
		kind := f.Kind
		if len(f.Choices) > 0 {
			kind += ": " + strings.Join(f.Choices, ", ")
		}
		fmt.Fprintf(&b, "| `%s` | %s | %s |\n", f.Key, kind, strings.ReplaceAll(f.Doc, "|", "\\|"))
	}
	b.WriteString("\n## Parts of a pattern\n\n| part | matches |\n|---|---|\n")
	for _, p := range CorrectionParts {
		fmt.Fprintf(&b, "| `%s` | %s |\n", p.Name, p.About)
	}
	b.WriteString("\nThe rest of a pattern is matched as written, in any case, any dash for a dash; a second part of " +
		"the same name is `<text 2>` in a Result.\n\n## Presets\n")
	for _, k := range CorrectionPresetKeys() {
		c := correctionPresets[k]
		fmt.Fprintf(&b, "\n### %s (`%s`)\n\n%s\n\n%s\n", c.Title(k), k, c.Description, c.Words())
	}
	return b.String()
}

func TestCorrectionsDoc(t *testing.T) {
	const path = "../docs/corrections.md"
	want := correctionsDoc()
	if os.Getenv("UPDATE_DOCS") != "" {
		if err := os.WriteFile(path, []byte(want), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got, err := os.ReadFile(path)
	if err != nil || string(got) != want {
		t.Errorf("%s is not as Lexington has it (UPDATE_DOCS=1): %v", path, err)
	}
}

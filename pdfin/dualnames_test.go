package pdfin

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/pdfread"

	"github.com/LaPingvino/lexington/fountain"
	"github.com/LaPingvino/lexington/lex"
	"github.com/LaPingvino/lexington/pdf"
	"github.com/LaPingvino/lexington/rules"
)

// A speech and its translation printed with the name once (DualNames)
// read back as they were: the name doubled onto both sides, the opening
// parenthetical on the side (or both) it was on, with SideParen; without,
// one over one side prints in the middle and reads back on both.
func TestTranslationRoundTrip(t *testing.T) {
	const tmpl = `INT. AIRPORT - DAY

Bizima steals the phone.

BIZIMA
(IN ESPERANTO)
Saluton, kara avo de Dominik! Jes! Jes, mi venis kun li, ne preokupiĝu. Mi zorgos pri li, jes. Ni vidos vin baldaŭ, kaj ni rakontos ĉion.

BIZIMA ^%s
Hello, Dominik’s grandpa! Yes! Yes, I came along, don’t worry. I’ll take care of him, yes. We will see you soon, and we will tell you everything.

Dominik takes the phone back.

DOMINIK
(laughing)
Grandpa!
`
	// the opener over the left column only, and over both (printed once);
	// over both in a script with no other parenthetical to show where its
	// parentheticals stand
	alone := strings.Replace(tmpl, "\nDOMINIK\n(laughing)\n", "\nDOMINIK\n", 1)
	for _, c := range []struct{ tmpl, right string }{{tmpl, ""}, {tmpl, "\n(IN ESPERANTO)"}, {alone, "\n(IN ESPERANTO)"}} {
		src := fmt.Sprintf(c.tmpl, c.right)
		orig := fountain.Parse(scenes, strings.NewReader(src))
		file := filepath.Join(t.TempDir(), "translation.pdf")
		w := &pdf.PDFWriter{OutputFile: file, Elements: rules.Default, DualNames: true, SideParen: true}
		if err := w.Write(nil, orig); err != nil {
			t.Fatal(err)
		}
		got, err := ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if a, b := fountainOf(t, got), fountainOf(t, orig); a != b {
			t.Errorf("read back:\n%s\n\nwant:\n%s", a, b)
		}
	}
	// without SideParen the opener over one column prints in the middle,
	// under the name, and reads back on both sides
	orig := fountain.Parse(scenes, strings.NewReader(fmt.Sprintf(tmpl, "")))
	file := filepath.Join(t.TempDir(), "middle.pdf")
	if err := (&pdf.PDFWriter{OutputFile: file, Elements: rules.Default, DualNames: true}).Write(nil, orig); err != nil {
		t.Fatal(err)
	}
	got, err := ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	want := fountain.Parse(scenes, strings.NewReader(fmt.Sprintf(tmpl, "\n(IN ESPERANTO)")))
	if a, b := fountainOf(t, got), fountainOf(t, want); a != b {
		t.Errorf("opener in the middle: read back:\n%s\n\nwant:\n%s", a, b)
	}
	// two openers over one side (Hope Talks' voice-overs): both in the
	// middle, both read back on both sides
	two := strings.Replace(tmpl, "(IN ESPERANTO)\n", "(IN ESPERANTO)\n(TO IMAGES OF THE AIRPORT)\n", 1)
	orig = fountain.Parse(scenes, strings.NewReader(fmt.Sprintf(two, "")))
	file = filepath.Join(t.TempDir(), "two.pdf")
	if err = (&pdf.PDFWriter{OutputFile: file, Elements: rules.Default, DualNames: true}).Write(nil, orig); err != nil {
		t.Fatal(err)
	}
	if got, err = ReadFile(file); err != nil {
		t.Fatal(err)
	}
	want = fountain.Parse(scenes, strings.NewReader(fmt.Sprintf(two, "\n(IN ESPERANTO)\n(TO IMAGES OF THE AIRPORT)")))
	if a, b := fountainOf(t, got), fountainOf(t, want); a != b {
		t.Errorf("two openers in the middle: read back:\n%s\n\nwant:\n%s", a, b)
	}
}

// A parenthetical both sides have in the middle, printed once across both
// columns (ParenMerge), reads back into both sides with the same setting.
func TestMergedParenRoundTrip(t *testing.T) {
	src := `INT. AIRPORT - DAY

Bizima steals the phone.

BIZIMA
Saluton, kara avo de Dominik! Jes! Jes, mi venis kun li, ne preokupiĝu. Mi zorgos pri li, jes.
(beat)
Ni vidos vin baldaŭ, kaj ni rakontos ĉion, avo. Ĝis revido, kaj zorgu pri vi.

BIZIMA ^
Hello, Dominik’s grandpa! Yes! Yes, I came along, don’t worry. I’ll take care of him, yes.
(beat)
We will see you soon, and we will tell you everything, grandpa. Bye, and take care.

Dominik takes the phone back.

DOMINIK
(laughing)
Grandpa!
`
	orig := fountain.Parse(scenes, strings.NewReader(src))
	file := filepath.Join(t.TempDir(), "merged.pdf")
	w := &pdf.PDFWriter{OutputFile: file, Elements: rules.Default, DualNames: true, ParenMerge: lex.ParenMergeSpeaker}
	if err := w.Write(nil, orig); err != nil {
		t.Fatal(err)
	}
	pages, err := pdfread.Pages(file)
	if err != nil {
		t.Fatal(err)
	}
	printed := 0
	for _, p := range pages {
		for _, l := range p {
			printed += strings.Count(l.Text, "(beat)")
		}
	}
	if printed != 1 {
		t.Errorf("(beat) printed %d times, want once", printed)
	}
	got, err := ReadFileWith(file, Options{ParenMerge: lex.ParenMergeSpeaker})
	if err != nil {
		t.Fatal(err)
	}
	if a, b := fountainOf(t, got), fountainOf(t, orig); a != b {
		t.Errorf("read back:\n%s\n\nwant:\n%s", a, b)
	}
}

// A speech and its translation too short for the script's columns to be
// learnt (a line or two each, the only pair in the script), printed with
// the name once (and SideParen), read back as they were: the opener on
// the side it was on, one both sides have on both though the script has no other
// parenthetical to show where its parentheticals stand.
func TestShortTranslationRoundTrip(t *testing.T) {
	const tmpl = `INT. AIRPORT - DAY

Bizima steals the phone.

BIZIMA%[6]s%[1]s
%[2]s

BIZIMA%[6]s ^%[3]s
%[4]s

Dominik takes the phone back.
%[5]s`
	const (
		eo1  = "Saluton, avo!"
		en1  = "Hello, grandpa!"
		eo2  = "Saluton, kara avo de Dominik! Jes! Jes, mi venis kun li."
		en2  = "Hello, Dominik’s grandpa! Yes! Yes, I came along."
		more = "\nDOMINIK\n(laughing)\nGrandpa!\n"
	)
	for _, c := range []struct {
		name                string
		left, eo, right, en string
		tail, ext           string
	}{
		{"one line, opener on both, no other parenthetical", "\n(IN ESPERANTO)", eo1, "\n(IN ESPERANTO)", en1, "", ""},
		{"one line, opener on both", "\n(IN ESPERANTO)", eo1, "\n(IN ESPERANTO)", en1, more, ""},
		// (a script of lines a blank line apart but this pair's would have
		// the blank line's step for its lines')
		{"one line, no opener", "", eo1, "", en1, "\nHe looks at the phone for a long while, then gives it back to her, and she goes on talking to the old man.\n", ""},
		{"one line, opener on the left", "\n(IN ESPERANTO)", eo1, "", en1, "", ""},
		{"one line, opener on the right", "", eo1, "\n(IN ENGLISH)", en1, "", ""},
		{"two lines, opener on the left", "\n(IN ESPERANTO)", eo2, "", en2, "", ""},
		{"two lines, opener on the right", "", eo2, "\n(IN ENGLISH)", en2, more, ""},
		{"two lines, opener on both, no other parenthetical", "\n(IN ESPERANTO)", eo2, "\n(IN ESPERANTO)", en2, "", ""},
		// (the name printed once with the extension both have)
		{"one line, an extension", "", eo1, "", en1, more, " (V.O.)"},
		{"one line, an extension, opener on both", "\n(IN ESPERANTO)", eo1, "\n(IN ESPERANTO)", en1, "", " (V.O.)"},
	} {
		src := fmt.Sprintf(tmpl, c.left, c.eo, c.right, c.en, c.tail, c.ext)
		orig := fountain.Parse(scenes, strings.NewReader(src))
		file := filepath.Join(t.TempDir(), "short.pdf")
		w := &pdf.PDFWriter{OutputFile: file, Elements: rules.Default, DualNames: true, SideParen: true}
		if err := w.Write(nil, orig); err != nil {
			t.Fatal(err)
		}
		got, err := ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if a, b := fountainOf(t, got), fountainOf(t, orig); a != b {
			t.Errorf("%s: read back:\n%s\n\nwant:\n%s", c.name, a, b)
		}
	}
}

// A row of two columns the script's columns are not learnt from reads so
// only as a short speech's: right under a name standing over the gap,
// its left column in from the margin, its right one words. Not a shot
// and its scene number, two short lines of action, a name and a page
// number, a row with no name over it, nor a speech's line with a wide
// gap (at the speech's indent, a stray mark before it or not: Tintin's
// "You don't understand.   I've run out," and Rocky IV's).
func TestShortColumnsGuards(t *testing.T) {
	pg := page{margin: 1.5, width: 8.5, step: 1.0 / 6, speech: 3.14, dialog: 2.54, cols: map[int]bool{}}
	name := ln(1, 2.0, at(3.74, "BIZIMA"))
	row := func(runs ...run) []line { return []line{name, ln(1, 2.0+pg.step, runs...)} }
	if _, ok := columnStart(row(at(2.04, "Saluton, avo!"), at(5.04, "Hello, grandpa!")), 1, pg); !ok {
		t.Errorf("a one-line speech and its translation under its name not read as two columns")
	}
	opened := []line{name, ln(1, 2.0+pg.step, at(3.14, "(IN ESPERANTO)")), ln(1, 2.0+2*pg.step, at(2.04, "Saluton, avo!"), at(5.04, "Hello, grandpa!"))}
	if _, ok := columnStart(opened, 2, pg); !ok {
		t.Errorf("a one-line speech and its translation under its name and opener not read as two columns")
	}
	spaced := []line{name, ln(1, 2.0+pg.step, at(1.5, "(out of breath)")),
		ln(1, 2.0+3*pg.step, at(2.04, "Saluton, avo!"), at(5.04, "Hello, grandpa!"))}
	if _, ok := columnStart(spaced, 2, pg); !ok {
		t.Errorf("a one-line speech and its translation a blank line under its opener not read as two columns")
	}
	for what, ls := range map[string][]line{
		"a shot and its scene number": row(at(2.04, "ANGLE ON THE DOOR"), at(6.9, "A23A")),
		"two short lines of action":   row(at(1.5, "He runs."), at(5.04, "She waits there.")),
		"a name and a page number":    row(at(2.04, "Saluton, avo!"), at(6.9, "12.")),
		"no name over it": {ln(1, 2.0, at(1.5, "Bizima steals the phone.")),
			ln(1, 2.0+pg.step, at(2.04, "Saluton, avo!"), at(5.04, "Hello, grandpa!"))},
		"a name over one column": {ln(1, 2.0, at(2.04, "BIZIMA")),
			ln(1, 2.0+pg.step, at(2.04, "Saluton, avo!"), at(5.04, "Hello, grandpa!"))},
		"a speech's line with a wide gap":   row(at(2.54, "You don't understand."), at(5.04, "I've run out,")),
		"a speech's line with a stray mark": row(at(2.2, "•"), at(2.54, "What permission?"), at(5.04, "I just want to")),
		"a blank line under the name":       {name, ln(1, 2.0+2*pg.step, at(2.04, "Saluton, avo!"), at(5.04, "Hello, grandpa!"))},
	} {
		if _, ok := columnStart(ls, len(ls)-1, pg); ok {
			t.Errorf("%s read as two columns", what)
		}
	}
}

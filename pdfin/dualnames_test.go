package pdfin

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LaPingvino/lexington/fountain"
	"github.com/LaPingvino/lexington/lex"
	"github.com/LaPingvino/lexington/pdf"
	"github.com/LaPingvino/lexington/rules"
)

// A speech and its translation printed with the name once (DualNames)
// read back as they were: the name doubled onto both sides, the opening
// parenthetical on the side (or both) it was on.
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
		if err := (&pdf.PDFWriter{OutputFile: file, Elements: rules.Default, DualNames: true}).Write(nil, orig); err != nil {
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
	pages, err := Pages(file)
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

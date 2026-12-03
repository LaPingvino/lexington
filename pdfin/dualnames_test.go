package pdfin

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/LaPingvino/lexington/fountain"
	"github.com/LaPingvino/lexington/pdf"
	"github.com/LaPingvino/lexington/rules"
)

// A speech and its translation printed with the name once (DualNames)
// read back as they were: the name doubled onto both sides, the opening
// parenthetical with the first.
func TestTranslationRoundTrip(t *testing.T) {
	src := `INT. AIRPORT - DAY

Bizima steals the phone.

BIZIMA
(IN ESPERANTO)
Saluton, kara avo de Dominik! Jes! Jes, mi venis kun li, ne preokupiĝu. Mi zorgos pri li, jes. Ni vidos vin baldaŭ, kaj ni rakontos ĉion.

BIZIMA ^
Hello, Dominik’s grandpa! Yes! Yes, I came along, don’t worry. I’ll take care of him, yes. We will see you soon, and we will tell you everything.

Dominik takes the phone back.
`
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

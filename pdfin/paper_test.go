package pdfin

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/LaPingvino/lexington/fountain"
	"github.com/LaPingvino/lexington/pdf"
	"github.com/LaPingvino/lexington/rules"
)

// paperScript is an invented script with what a narrow page breaks
// apart: a speech and its translation in two columns (printed with the
// name once), a heading and a name too long for an A5 line, a column's
// parenthetical on a line of its own beside the other column's speech.
const paperScript = `INT. OLD LIGHTHOUSE ON THE NORTHERN CLIFFS - NIGHT

Wind howls around the tower. Mira climbs the last steps with a lantern.

MIRA
Is anyone up here? The door below was open and the lamp is dark.

TOMAS
(from the shadows)
Only me. The lamp went out an hour ago and I cannot find the oil.

MIRA
Then we light it by hand, as my grandmother did.

TOMAS
With what? The matches are wet.

MIRA
With these. I keep them in a tin, against the rain.

THE OLD HARBOUR MASTER OF VELLA
(calling up the stairs)
Who is in my tower at this hour?

TOMAS
(in Esperanto)
Ni nur volas helpi. La lampo estingiĝis kaj la ŝipoj ne vidas la rokojn en la mallumo.

TOMAS ^
(in English)
We only want to help. The lamp went out and the ships cannot see the rocks in the dark.

MIRA
He does not speak English. Let me try.

MIRA
(In Esperanto) Bonvolu, sinjoro, lasu nin labori. Post unu horo la lumo revenos al la maro.

MIRA ^
Please, sir, let us work. In one hour the light will come back to the sea.

TOMAS
The wick is dry. Hand me the tin.

MIRA
Here. Careful with the glass.

TOMAS
There. It burns.

MIRA
Look, a ship out there, turning away from the rocks.

TOMAS
Just in time.

MIRA
We should stay until morning.

TOMAS
I will make some tea.
`

// A script printed on A5 (its positions scaled to the narrow page, the
// paper given once for all pages, as Lexington writes it), on A4 and on
// Letter reads back as it was printed.
func TestPaperRoundTrip(t *testing.T) {
	orig := fountain.Parse(scenes, strings.NewReader(paperScript))
	want := fountainOf(t, orig)
	for _, paper := range []string{"letter", "a4", "a5"} {
		file := filepath.Join(t.TempDir(), paper+".pdf")
		w := &pdf.PDFWriter{OutputFile: file, Elements: rules.Default, DualNames: true, Page: paper}
		if err := w.Write(nil, orig); err != nil {
			t.Fatal(err)
		}
		got, err := ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if a := fountainOf(t, got); a != want {
			t.Errorf("%s: read back:\n%s\n\nwant:\n%s", paper, a, want)
		}
	}
}

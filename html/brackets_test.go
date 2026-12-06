package html

import (
	"bytes"
	"strings"
	"testing"

	"github.com/LaPingvino/lexington/fountain"
	"github.com/LaPingvino/lexington/rules"
)

// Printed double brackets ("\[[", lex.NoteOpen) are printed, without the
// backslash; a note is not.
func TestHTMLPrintedBrackets(t *testing.T) {
	script := "INT. HOUSE - DAY\n\nDark. \\[[SFX: a door slams]] [[todo]]\n\nBOB\n\\[[a knock]]\nWho is there?\n"
	var buf bytes.Buffer
	s := fountain.Parse(rules.DefaultConf().Scenes("en"), strings.NewReader(script))
	if err := (&HTMLWriter{}).Write(&buf, s); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	for _, want := range []string{"Dark. [[SFX: a door slams]]", "[[a knock]]"} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q in\n%s", want, out)
		}
	}
	if strings.Contains(out, `\[[`) || strings.Contains(out, "todo") {
		t.Errorf("a backslash or the note printed:\n%s", out)
	}
}

package pdfin

import (
	"bytes"
	"strings"
	"testing"

	"github.com/LaPingvino/lexington/fountain"
	"github.com/LaPingvino/lexington/lex"
	"github.com/LaPingvino/lexington/rules"
)

// Double brackets the page prints are printed text, escaped, never a
// note that would vanish; -importnotes offers the note as a doubt.
func TestPrintedBrackets(t *testing.T) {
	const step = 1.0 / 6
	page := func() [][]line {
		return [][]line{{
			ln(1, 1.0, at(1.5, "INT. HOUSE - DAY")),
			ln(1, 1.0+2*step, at(1.5, "Dark. [[SFX: a door slams]]")),
			ln(1, 1.0+4*step, at(1.5, "Anna wakes.")),
		}}
	}
	plain, _, err := classifyWith(Options{Scenes: scenes}, document{pages: page(), width: 8.5})
	if err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	if err = (&fountain.FountainWriter{}).Write(&b, plain); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(b.String(), `Dark. \[[SFX: a door slams]]`) {
		t.Fatalf("not printed text:\n%s", b.String())
	}
	printed := lex.Printable(fountain.Parse(scenes, strings.NewReader(b.String())), nil)
	found := false
	for _, l := range printed {
		found = found || strings.HasPrefix(lex.Unstyled(l.Contents), "Dark. [[SFX: a door slams]] ")
	}
	if !found {
		t.Errorf("the brackets are not printed: %v", printed)
	}

	s, _, err := classifyWith(Options{Scenes: scenes, ImportNotes: true}, document{pages: page(), width: 8.5})
	if err != nil {
		t.Fatal(err)
	}
	ds, text := doubtsOf(t, s)
	if count(ds, lex.DoubtBrackets) != 1 {
		t.Fatalf("doubts %+v in\n%s", ds, text)
	}
	got, err := fountain.ApplyDoubt(text, rules.Words(scenes), ds[0], 0)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "Dark. [[SFX: a door slams]] Anna") || strings.Contains(got, `\[[`) {
		t.Errorf("the note not taken:\n%s", got)
	}
}

// TestPrintedBracketsAsText: a typescript's text and a web page's script
// have no Fountain notes either: their double brackets are printed.
func TestPrintedBracketsAsText(t *testing.T) {
	for name, read := range map[string]func() (lex.Screenplay, []lex.RevisionSet, error){
		"text": func() (lex.Screenplay, []lex.RevisionSet, error) {
			return ReadText([]byte(strings.Replace(spacedText, "Bram strolls in", "[[SFX]] Bram strolls in", 1)), Options{})
		},
		"html": func() (lex.Screenplay, []lex.RevisionSet, error) {
			return ReadHTML([]byte(strings.Replace(boldPage, "A biscuit tin", "[[SFX]] A biscuit tin", 1)), Options{})
		},
	} {
		s, _, err := read()
		if err != nil {
			t.Fatal(err)
		}
		if got := fountainOf(t, s); !strings.Contains(got, `\[[SFX]] `) {
			t.Errorf("%s: read as\n%s", name, got)
		}
	}
}

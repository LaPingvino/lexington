package office

import (
	"strings"
	"testing"

	"github.com/LaPingvino/lexington/fountain"
	"github.com/LaPingvino/lexington/lex"
	"github.com/LaPingvino/lexington/rules"
	"github.com/LaPingvino/lexington/writer"
)

// With DualNames, DOCX and ODT print the name of dual dialogue whose
// sides have the same name once, as the PDF does (layout.ParagraphsWith);
// without it each side has its own.
func TestOfficeDualNames(t *testing.T) {
	const script = "INT. ROOM - DAY\n\nBIZIMA\nSaluton.\n\nBIZIMA ^\nHello.\n"
	s := fountain.Parse(rules.DefaultConf().Scenes("en"), strings.NewReader(script))
	for _, c := range []struct {
		name string
		w    func(lex.DualOptions) writer.Writer
		part string
	}{
		{"DOCX", func(o lex.DualOptions) writer.Writer { return &DOCXWriter{Dual: o} }, "word/document.xml"},
		{"ODT", func(o lex.DualOptions) writer.Writer { return &ODTWriter{Dual: o} }, "content.xml"},
	} {
		for _, want := range []struct {
			o lex.DualOptions
			n int
		}{{lex.DualOptions{Names: true}, 1}, {lex.DualOptions{}, 2}} {
			p, _ := partsOf(t, c.w(want.o), s)
			if n := strings.Count(p[c.part], "BIZIMA"); n != want.n {
				t.Errorf("%s, DualNames %v: the name %d times, want %d", c.name, want.o.Names, n, want.n)
			}
		}
	}
}

// With ParenMerge, a parenthetical both sides have in the middle prints
// once between the columns, as in the PDF.
func TestOfficeParenMerge(t *testing.T) {
	const script = "INT. ROOM - DAY\n\nANNA\nHi.\n(beat)\nBye.\n\nTOM ^\nHello.\n(beat)\nCiao.\n\nThey part.\n"
	s := fountain.Parse(rules.DefaultConf().Scenes("en"), strings.NewReader(script))
	for _, c := range []struct {
		merge lex.ParenMerge
		n     int
	}{{lex.ParenMergeNever, 2}, {lex.ParenMergeAlways, 1}} {
		p, _ := partsOf(t, &DOCXWriter{Dual: lex.DualOptions{ParenMerge: c.merge}}, s)
		if n := strings.Count(p["word/document.xml"], "(beat)"); n != c.n {
			t.Errorf("%s: (beat) %d times, want %d", c.merge, n, c.n)
		}
	}
}

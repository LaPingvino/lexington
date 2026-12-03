package office

import (
	"strings"
	"testing"

	"github.com/LaPingvino/lexington/lex"
	"github.com/LaPingvino/lexington/rules"
)

// Rows on another's line (rules.Format.Join): in one paragraph, at a
// tab stop at their indent or the right margin, their next lines at
// their own margin (a hanging indent); spacing doubled lines.
func TestOfficeJoined(t *testing.T) {
	set := rules.Set{}
	for k, f := range rules.Default {
		set[k] = f
	}
	set["speaker"] = rules.Format{Left: 1.5, Right: 1}
	set["dialog"] = rules.Format{Left: 3, Right: 1, Join: rules.JoinIndent}
	set["trans"] = rules.Format{Left: 1.5, Right: 1, Join: rules.JoinRight}
	set["action"] = rules.Format{Left: 1.5, Right: 1, Spacing: 2}
	s := lex.Screenplay{
		{Type: lex.TypeAction, Contents: "She waits."}, {Type: lex.TypeEmpty},
		{Type: lex.TypeTrans, Contents: "CUT TO:"}, {Type: lex.TypeEmpty},
		{Type: lex.TypeSpeaker, Contents: "ANNA"}, {Type: lex.TypeDialog, Contents: "Hello."},
	}
	p, _ := partsOf(t, &DOCXWriter{Elements: set}, s)
	doc := p["word/document.xml"]
	for _, want := range []string{`<w:tab w:val="right"`, `<w:tab w:val="left" w:pos="2160"/>`, `w:hanging="2160"`,
		`<w:r><w:tab/></w:r>`, `w:line="480"`} {
		if !strings.Contains(doc, want) {
			t.Errorf("docx: no %s", want)
		}
	}
	if strings.Count(doc, "CUT TO:") != 1 || strings.Index(doc, "CUT TO:") < strings.Index(doc, "She waits.") {
		t.Error("docx: the transition")
	}
	o, _ := partsOf(t, &ODTWriter{Elements: set}, s)
	content := o["content.xml"]
	for _, want := range []string{`style:type="right"`, `<text:tab/>`, `fo:text-indent="-`, `fo:line-height="200%"`} {
		if !strings.Contains(content, want) {
			t.Errorf("odt: no %s", want)
		}
	}
}

package office

import (
	"bytes"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/formats"
	inqstyle "github.com/LaPingvino/inquire/style"
	"github.com/LaPingvino/lexington/fountain"
	"github.com/LaPingvino/lexington/rules"
)

const bundleScript = `Title: The Barn
Author: Anna

INT. BARN - DAY

Rain on the roof.

ANNA
(quietly)
We stay.

ANNA
Or not.

BOB ^
Or so.

CUT TO:
`

// TestBundle: the screenplay as an InQuire bundle, an element a style
// with the format's indents, the title page on a page of its own and the
// page numbered after it, dual dialogue side by side.
func TestBundle(t *testing.T) {
	s := fountain.Parse(rules.DefaultConf().Scenes("en"), strings.NewReader(bundleScript))
	b, err := Bundle(s, BundleOptions{PageNumbers: true})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"# The Barn {.TitlePage",
		"## INT. BARN - DAY {.SceneHeading page-break-before=true}",
		"{.Parenthetical}\n(quietly)",
		"::: {table=grid",
		"{.DualCharacter space-before=12pt}\nANNA\n\n{.DualDialogue}\nOr not.",
		"{.DualCharacter space-before=12pt}\nBOB",
		"{.Transition space-before=12pt}\nCUT TO:",
		"{align=right}\n{{page}}.",
	} {
		if !strings.Contains(b.Content, want) {
			t.Errorf("no %q in\n%s", want, b.Content)
		}
	}
	st := b.Styles
	if st.Page["paper"] != "letter" || st.Page["first-number"] != int64(0) {
		t.Errorf("page %v", st.Page)
	}
	n := st.Resolve(inqstyle.Paragraph, "Normal")
	if n.Font == nil || *n.Font != "Courier Prime" || n.Size.Pt() != 12 {
		t.Errorf("Normal %+v", n)
	}
	d := st.Resolve(inqstyle.Paragraph, "Dialogue")
	c := st.Resolve(inqstyle.Paragraph, "Character")
	if d.IndentLeft == nil || c.IndentLeft == nil || d.IndentLeft.Pt() <= 0 || c.IndentLeft.Pt() <= d.IndentLeft.Pt() {
		t.Errorf("Dialogue %v, Character %v", d.IndentLeft, c.IndentLeft)
	}
	if tr := st.Resolve(inqstyle.Paragraph, "Transition"); tr.Align == nil || *tr.Align != "right" {
		t.Errorf("Transition %+v", tr)
	}
	if b.Layout == nil || len(b.Layout.AnchoredFrames) != 1 || b.Layout.AnchoredFrames[0].Pages != "after" {
		t.Errorf("header %+v", b.Layout)
	}
	// an e-book has no pages to number
	if b, err := Bundle(s, BundleOptions{}); err != nil || b.Layout != nil && len(b.Layout.AnchoredFrames) > 0 ||
		strings.Contains(b.Content, "{{page}}") {
		t.Errorf("page numbers without pages (%v):\n%s", err, b.Content)
	}
}

// TestBundleDoc: the bundle written as .doc and read back keeps the
// elements' styles and the page.
func TestBundleDoc(t *testing.T) {
	s := fountain.Parse(rules.DefaultConf().Scenes("en"), strings.NewReader(bundleScript))
	b, err := Bundle(s, BundleOptions{PageNumbers: true})
	if err != nil {
		t.Fatal(err)
	}
	f, _ := formats.Lookup("doc")
	var out bytes.Buffer
	if err = f.Write(b, &out, formats.Options{}); err != nil {
		t.Fatal(err)
	}
	back, err := f.Read(bytes.NewReader(out.Bytes()), int64(out.Len()), formats.Options{})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"{.Character}\nANNA", "{.Dialogue}\nWe stay.", "{.Transition}\nCUT TO:",
		"INT. BARN - DAY"} {
		if !strings.Contains(back.Content, want) {
			t.Errorf("no %q in\n%s", want, back.Content)
		}
	}
	if back.Styles.Page["paper"] != "letter" {
		t.Errorf("page %v", back.Styles.Page)
	}
	d := back.Styles.Resolve(inqstyle.Paragraph, "Dialogue")
	want := b.Styles.Resolve(inqstyle.Paragraph, "Dialogue")
	if d.IndentLeft == nil || d.IndentLeft.Pt() != want.IndentLeft.Pt() {
		t.Errorf("Dialogue's indent %v, want %v", d.IndentLeft, want.IndentLeft)
	}
}

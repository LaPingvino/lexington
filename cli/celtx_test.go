package cli

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LaPingvino/lexington/pdf"
)

const flagFrom = "-from"

// celtxSent is a script's HTML as Celtx 2.9 sends it to be printed.
const celtxSent = `<!DOCTYPE HTML PUBLIC "-//W3C//DTD HTML 4.01//EN" "http://www.w3.org/TR/html4/strict.dtd">
<html>
<head>
  <title>THE TIN</title>
  <meta http-equiv="Content-Type" content="text/html; charset=UTF-8">
  <meta name="CX.script.format" content="screenplay">
  <meta name="CX.page.size" content="A4">
  <meta name="CX.sceneNumbering" content="left">
  <meta name="CX.dialog.breaks.enabled" content="true">
  <meta name="CX.dialog.breakbottom.text" content="(MEER)">
  <meta name="CX.dialog.breaktop.text" content="(VERVOLG)">
  <meta name="CX.byline" content="Written by">
  <meta name="Author" content="Anna Bakker">
</head>
<body>
<p id="s1" class="sceneheading">INT. KITCHEN - DAY</p>
<p class="action">A biscuit tin on the <span id="cursor"></span>counter.</p>
<p class="character">ANNA</p>
<p class="dialog">Just one left.</p>
<p id="s2" class="sceneheading">INT. OFFICE - LATER</p>
<p class="action">The tin is full again.</p>
</body>
</html>
`

// A Celtx script's HTML is read alone: by its content, with -from celtx,
// on standard input; a zip of it with no project.rdf too.
func TestCeltxScriptInput(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "export.html")
	if err := os.WriteFile(in, []byte(celtxSent), 0o644); err != nil {
		t.Fatal(err)
	}
	var zbuf bytes.Buffer
	z := zip.NewWriter(&zbuf)
	w, zerr := z.Create("script-1.html")
	if zerr == nil {
		_, zerr = w.Write([]byte(celtxSent))
	}
	if zerr = errors.Join(zerr, z.Close()); zerr != nil {
		t.Fatal(zerr)
	}
	zipped := filepath.Join(dir, "alone.celtx")
	if err := os.WriteFile(zipped, zbuf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	check := func(name, out string) {
		t.Helper()
		data, err := os.ReadFile(out)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		for _, want := range []string{"Author: Anna Bakker", "INT. KITCHEN - DAY", "ANNA\nJust one left."} {
			if !strings.Contains(string(data), want) {
				t.Errorf("%s: no %q in\n%s", name, want, data)
			}
		}
	}
	for name, args := range map[string][]string{
		"by content": {in, filepath.Join(dir, "a.fountain")},
		flagFrom:     {flagFrom, formatCeltx, in, filepath.Join(dir, "b.fountain")},
		"a zip":      {zipped, filepath.Join(dir, "c.fountain")},
	} {
		if code := Main(context.Background(), args); code != 0 {
			t.Fatalf("%s: exit %d", name, code)
		}
		check(name, args[len(args)-1])
	}
	f, err := os.Open(in)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	stdin := os.Stdin
	os.Stdin = f
	defer func() { os.Stdin = stdin }()
	out := filepath.Join(dir, "d.fountain")
	if code := Main(context.Background(), []string{flagFrom, formatCeltx, flagIn, "-", flagOut, out}); code != 0 {
		t.Fatalf("stdin: exit %d", code)
	}
	check("stdin", out)
}

// The head's CX.* metas are the defaults of the options they stand for;
// the options given win.
func TestCeltxMetas(t *testing.T) {
	meta := map[string]string{
		"CX.page.size": "A4", "CX.sceneNumbering": "right", "CX.dialog.breaks.enabled": "false",
		"CX.dialog.breakbottom.text": "(MEER)", "CX.dialog.breaktop.text": "(VERVOLG)",
		"CX.scene.breaks.enabled": "true", "CX.omitTitlePage": "true",
	}
	var o Options
	celtxMeta(&o, meta)
	if o.Page != paperA4 || o.SceneNumbers != "right" || o.Pagination != "keep+widows" || o.More != "(MEER)" ||
		o.Contd != "(VERVOLG)" || !o.Continueds || !o.NoTitlePage {
		t.Errorf("the metas set %+v", o)
	}
	given := Options{Page: "a5", SceneNumbers: "both", Pagination: "keep", More: "(M)", Contd: "(C)"}
	o = given
	if celtxMeta(&o, meta); o.Page != given.Page || o.SceneNumbers != given.SceneNumbers ||
		o.Pagination != given.Pagination || o.More != given.More || o.Contd != given.Contd {
		t.Errorf("the options given were changed: %+v", o)
	}
	o = Options{}
	celtxMeta(&o, map[string]string{"CX.page.size": "USLetter", "CX.sceneNumbering": "none"})
	if o.Page != "letter" || o.SceneNumbers != "" {
		t.Errorf("USLetter, none: %+v", o)
	}
}

// A PDF of a script Celtx sent is printed as its head says: on A4, its
// scenes numbered in the left margin; -page wins.
func TestCeltxMetasPrinted(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "export.html")
	if err := os.WriteFile(in, []byte(celtxSent), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		page  string
		width float64
	}{{"", 595.28}, {"letter", 612}} {
		var d pdf.Drawing
		o := Options{Input: in, Output: filepath.Join(dir, "x.pdf"), Page: c.page, Record: &d}
		if err := Convert(context.Background(), o); err != nil {
			t.Fatal(err)
		}
		if len(d.Pages) != 2 || d.Pages[1].Width < c.width-1 || d.Pages[1].Width > c.width+1 {
			t.Fatalf("-page %q: %d pages, %v wide", c.page, len(d.Pages), d.Pages[len(d.Pages)-1].Width)
		}
		left, right := 0, 0
		for _, m := range d.Pages[1].Marks {
			if tx, ok := m.(pdf.Text); ok && (strings.TrimSpace(tx.Text) == "1" || strings.TrimSpace(tx.Text) == "2") {
				if tx.X < 100 {
					left++
				} else {
					right++
				}
			}
		}
		if left != 2 || right != 0 {
			t.Errorf("-page %q: scene numbers %d left, %d right", c.page, left, right)
		}
	}
}

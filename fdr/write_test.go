package fdr

import (
	"bytes"
	"encoding/xml"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LaPingvino/lexington/fdx"
	"github.com/LaPingvino/lexington/fountain"
	"github.com/LaPingvino/lexington/lex"
	"github.com/LaPingvino/lexington/rules"
)

var demoDir = flag.String("demo", "", "write demo.fdr (testdata/demo.fountain as fdr.Demo makes it) into this folder")

// fountainOf is a screenplay as Fountain.
func fountainOf(t *testing.T, s lex.Screenplay) string {
	t.Helper()
	var b bytes.Buffer
	if err := (&fountain.FountainWriter{}).Write(&b, s); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

// viaFDX is a screenplay written as FDX and read back: what the .fdr can
// keep at most, as the writer writes what package fdx does.
func viaFDX(t *testing.T, s lex.Screenplay) lex.Screenplay {
	t.Helper()
	var b bytes.Buffer
	if err := (&fdx.FDXWriter{}).Write(&b, s); err != nil {
		t.Fatal(err)
	}
	out, err := fdx.ParseWithError(&b)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// TestWriteRoundTrip: a script written as .fdr reads back as it does
// through FDX, but for page breaks, which the .fdr has no place for.
func TestWriteRoundTrip(t *testing.T) {
	src, err := os.ReadFile("testdata/demo.fountain")
	if err != nil {
		t.Fatal(err)
	}
	s := fountain.Parse(rules.DefaultConf().Scenes("en"), bytes.NewReader(src))
	var out bytes.Buffer
	if err := (&FDRWriter{}).Write(&out, s); err != nil {
		t.Fatal(err)
	}
	back, err := Parse(bytes.NewReader(out.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	got, exp := lines(back), lines(viaFDX(t, s))
	if strings.Join(got, "\n") != strings.Join(exp, "\n") {
		t.Errorf("read back:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(exp, "\n"))
	}
	text := fountainOf(t, back)
	for _, w := range []string{"#1#", "#3#", "_***all three***_", "“Über den Wolken” — or is it “Mañana”?", "5 € …",
		"MARGOT (V.O.)", "ARTHUR (O.S.)", "[[Margot never answers straight; keep it dry.]]", "~Little kettle",
		"Title: **THE KETTLE**", "Contact:"} {
		if !strings.Contains(text, w) {
			t.Errorf("no %q in\n%s", w, text)
		}
	}
}

// lines are a screenplay's rows but its empty ones and page breaks.
func lines(s lex.Screenplay) []string {
	var out []string
	for _, l := range s {
		if l.Type != lex.TypeEmpty && l.Type != lex.TypeNewPage {
			out = append(out, l.Type+": "+l.Contents)
		}
	}
	return out
}

// TestWriteLayout: the file written is laid out as Final Draft 7 lays
// one out: blocks that add up, the tagged tables chained from the offset
// after the magic, every record's length right, the scene list where
// Final Draft has it.
func TestWriteLayout(t *testing.T) {
	f := &File{Elements: map[int]string{}, Script: &Doc{Paragraphs: []Paragraph{
		{Element: 2, Number: "7A", Runs: []Run{{Text: "INT. HALL - DAY"}}},
		{Element: 3, Runs: []Run{{Text: "Dust.", Bold: true, Italic: true}, {Text: " More.", Revision: 1}}},
		{Element: 9, Runs: []Run{{Text: "LA LA LA"}}},
	}}}
	for k, v := range builtin {
		f.Elements[k] = v
	}
	f.Elements[9] = "Lyrics"
	data := f.Encode()
	end := 8
	for _, b := range splitBlocks(data) {
		end = b[1]
	}
	if end != len(data) {
		t.Errorf("blocks end at %d of %d", end, len(data))
	}
	for _, tag := range []string{"eLEM", "sTCH", "sTCE", "sTTR", "sTSI", "sTST", "mCRO", "rVIS", "sNTE", "aCTR"} {
		if tagged(data, tag) < 0 || !bytes.Equal(data[tagged(data, tag):tagged(data, tag)+4], []byte(tag)) {
			t.Errorf("no %s in the chain", tag)
		}
	}
	g, err := Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	ps := g.Script.Paragraphs
	if len(ps) != 3 || ps[0].Number != "7A" || g.Elements[9] != "Lyrics" || ps[2].Element != 9 {
		t.Fatalf("read back %+v, elements %v", ps, g.Elements)
	}
	if r := ps[1].Runs; len(r) != 2 || !r[0].Bold || !r[0].Italic || r[1].Revision != 1 || r[1].Bold {
		t.Errorf("runs %+v", r)
	}
	if len(g.Revisions) != 4 || g.Revisions[0].Name != "First Revision" {
		t.Errorf("revision sets %+v", g.Revisions)
	}
}

// TestWriteDualDialogue: dual dialogue is written as Final Draft 7 saves
// it, the two speeches one after the other and where the first starts in
// the list at the end of the sNTE table, and so reads back; the speech
// after them is no part of it.
func TestWriteDualDialogue(t *testing.T) {
	src := "INT. A - DAY\n\nANNA\n(quietly)\nNow!\n\nBEN ^\nLater!\n(beat)\nMuch later.\n\nANNA\nFine.\n"
	s := fountain.Parse(rules.DefaultConf().Scenes("en"), strings.NewReader(src))
	var out bytes.Buffer
	if err := (&FDRWriter{}).Write(&out, s); err != nil {
		t.Fatal(err)
	}
	f, err := Decode(out.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if len(f.Script.Duals) != 1 || f.Script.Duals[0] != 1 {
		t.Errorf("dual dialogue at %v, want [1] (ANNA's first speech)", f.Script.Duals)
	}
	if got := dualList(out.Bytes()); len(got) != 1 || got[0] != len("INT. A - DAY\r") {
		t.Errorf("the sNTE list has %v, want ANNA's offset", got)
	}
	back, err := Parse(bytes.NewReader(out.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	got := fountainOf(t, back)
	if !strings.Contains(got, "ANNA\n(quietly)\nNow!\n\nBEN ^\nLater!\n(beat)\nMuch later.\n\nANNA\nFine.") {
		t.Errorf("got\n%s", got)
	}
}

// Demo is testdata/demo.fountain as an .fdr: a paragraph whose note is
// "fdr: <element>" made that element type, its note left out.
func Demo(t *testing.T) []byte {
	t.Helper()
	src, err := os.ReadFile("testdata/demo.fountain")
	if err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	s := fountain.Parse(rules.DefaultConf().Scenes("en"), bytes.NewReader(src))
	if err := (&fdx.FDXWriter{}).Write(&b, s); err != nil {
		t.Fatal(err)
	}
	var doc fdx.FdxFile
	if err := xml.Unmarshal(b.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	f := FromFDX(&doc)
	for i, p := range f.Script.Paragraphs {
		var runs []Run
		for _, r := range p.Runs {
			if name, ok := strings.CutPrefix(r.Object.textOr(), "fdr: "); ok {
				f.Script.Paragraphs[i].Element = f.elementNumber(name)
				continue
			}
			runs = append(runs, r)
		}
		f.Script.Paragraphs[i].Runs = runs
	}
	return f.Encode()
}

func (o *Object) textOr() string {
	if o == nil {
		return ""
	}
	return o.Text
}

// elementNumber is the number of the element type of a name, a new one
// for a new name.
func (f *File) elementNumber(name string) int {
	for k, v := range f.Elements {
		if v == name {
			return k
		}
	}
	n := f.elementCount() + 1
	f.Elements[n] = name
	return n
}

// TestDemo: the demo reads back with its element types (go test ./fdr
// -run TestDemo -demo DIR writes it to DIR/demo.fdr).
func TestDemo(t *testing.T) {
	data := Demo(t)
	if *demoDir != "" {
		if err := os.WriteFile(filepath.Join(*demoDir, "demo.fdr"), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	f, err := Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, p := range f.Script.Paragraphs {
		seen[f.Elements[p.Element]] = true
	}
	for _, e := range []string{"General", "Scene Heading", "Action", "Character", "Parenthetical", "Dialogue",
		"Transition", "Shot", "Lyrics", "New Act", "End of Act"} {
		if !seen[e] {
			t.Errorf("no %s in the demo", e)
		}
	}
	if f.TitlePage == nil || len(f.TitlePage.Paragraphs) < 5 {
		t.Errorf("title page %+v", f.TitlePage)
	}
}

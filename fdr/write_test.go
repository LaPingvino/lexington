package fdr

import (
	"bytes"
	"encoding/binary"
	"encoding/xml"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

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

// consistency checks a file's script as Final Draft 7's own saves are:
// its runs start at 0, go up, end in the sentinel two past the text; no
// paragraph's end is in an anchor's run; every anchor is "[]" and its
// object is there; each scene number and dual dialogue starts a
// paragraph; the blocks add up to the file. It is "" for a file so, else
// what is not.
func consistency(data []byte) string {
	var bad []string
	end := 8
	for _, b := range splitBlocks(data) {
		end = b[1]
	}
	if end != len(data) {
		bad = append(bad, fmt.Sprintf("blocks end at %d of %d", end, len(data)))
	}
	blocks := splitBlocks(data)
	if len(blocks) < 3 {
		return "no script"
	}
	d := readDoc(data[blocks[1][0]:blocks[1][1]], 0)
	text := d.text()
	chars := styles(d.first("0006"), d.recordX("0006"), charStride, 1)
	paraStyles := styles(d.first("0007"), d.recordX("0007"), paraStride, 0)
	objects := map[int64]bool{}
	for _, o := range d.rawObjects() {
		objects[o.id] = true
	}
	for _, rec := range []string{"0004", "0005"} {
		ss := spans(d.first(rec))
		n := len(chars)
		if rec == "0005" {
			n = len(paraStyles)
		}
		if len(ss) == 0 || ss[0].at != 0 || ss[len(ss)-1].at != len(text)+2 {
			bad = append(bad, rec+": not from 0 to the sentinel")
		}
		for i, s := range ss {
			if s.style < 0 || s.style >= n {
				bad = append(bad, fmt.Sprintf("%s: style %d of %d", rec, s.style, n))
			}
			if i > 0 && s.at <= ss[i-1].at {
				bad = append(bad, fmt.Sprintf("%s: %d after %d", rec, s.at, ss[i-1].at))
			}
			if rec == "0005" && s.at > 0 && s.at < len(text) && text[s.at-1] != '\r' {
				bad = append(bad, fmt.Sprintf("a paragraph run at %d, not a paragraph's start", s.at))
			}
		}
		if rec != "0004" {
			continue
		}
		for i := 0; i+1 < len(ss); i++ {
			s, next := ss[i], min(ss[i+1].at, len(text))
			if s.style >= len(chars) || chars[s.style][charObject] == 0 {
				continue
			}
			if string(text[s.at:next]) != "[]" {
				bad = append(bad, fmt.Sprintf("an anchor's run at %d is %q", s.at, text[s.at:next]))
			}
			if !objects[chars[s.style][charObject]] {
				bad = append(bad, fmt.Sprintf("the anchor at %d has no object", s.at))
			}
		}
	}
	starts := map[int]bool{0: true}
	for i, c := range text {
		if c == '\r' {
			starts[i+1] = true
		}
	}
	for at := range sceneList(data, blocks[1][0]+d.end, blocks[1][1]) {
		if !starts[at] {
			bad = append(bad, fmt.Sprintf("a scene number at %d, not a paragraph's start", at))
		}
	}
	for _, at := range dualList(data) {
		if !starts[at] {
			bad = append(bad, fmt.Sprintf("dual dialogue at %d, not a paragraph's start", at))
		}
	}
	return strings.Join(bad, "; ")
}

// TestWriteConsistent: what the writer writes is consistent as Final
// Draft 7's own saves are (and the check finds what is not).
func TestWriteConsistent(t *testing.T) {
	if bad := consistency(Demo(t)); bad != "" {
		t.Errorf("the demo: %s", bad)
	}
	if bad := consistency(lighthouse()); bad == "" {
		t.Error("the test builder's file (no sentinel two past the text's end) passed")
	}
	if dir := os.Getenv("FDR_SAVED"); dir != "" { // files saved in Final Draft 7, and Lexington's of them
		files, _ := filepath.Glob(filepath.Join(dir, "*.fdr"))
		for _, name := range files {
			data, err := os.ReadFile(name)
			if err != nil {
				t.Fatal(err)
			}
			if bad := consistency(data); bad != "" {
				t.Errorf("%s: %s", filepath.Base(name), bad)
			}
		}
	}
}

// TestTwoDualDialogues: the list counts a dual dialogue before as three
// characters, as Final Draft 7 does (Joop's save of the demo: 467 and 496,
// the second pair at 580 in the text, the first 87 characters long), and
// both read back.
func TestTwoDualDialogues(t *testing.T) {
	src := "INT. A - DAY\n\nANNA\nNow!\n\nBEN ^\nLater!\n\nANNA\nAgain.\n\nBEN ^\nAnd again.\n"
	s := fountain.Parse(rules.DefaultConf().Scenes("en"), strings.NewReader(src))
	var out bytes.Buffer
	if err := (&FDRWriter{}).Write(&out, s); err != nil {
		t.Fatal(err)
	}
	// the second pair starts a pair after the first, which counts as 3
	first := len("INT. A - DAY\r")
	if got := dualList(out.Bytes()); len(got) != 2 || got[0] != first || got[1] != first+3 {
		t.Errorf("the list has %v, want [%d %d]", got, first, first+3)
	}
	back, err := Parse(bytes.NewReader(out.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	if got := fountainOf(t, back); strings.Count(got, "BEN ^") != 2 {
		t.Errorf("got\n%s", got)
	}
}

// TestWriteKeepsElements: a script read from an .fdr and written again
// keeps the element types Final Draft gave it that Fountain has none for
// (Shot, New Act, End of Act: lex.Line.Element).
func TestWriteKeepsElements(t *testing.T) {
	s, err := Parse(bytes.NewReader(Demo(t)))
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := (&FDRWriter{}).Write(&out, s); err != nil {
		t.Fatal(err)
	}
	f, err := Decode(out.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]string{}
	for _, p := range f.Script.Paragraphs {
		seen[f.Elements[p.Element]] = p.text()
	}
	for e, text := range map[string]string{"Shot": "CLOSE ON THE KETTLE", "New Act": "ACT ONE", "End of Act": "END OF ACT ONE"} {
		if seen[e] != text {
			t.Errorf("%s is %q, want %q", e, seen[e], text)
		}
	}
}

// TestWriteRevisionSets: the script's own revision sets are written in
// the rVIS table (their names, marks and colours, the blank screenplay's
// after them to four), the tables after it still chained, and read back
// (-demo DIR writes the file to DIR/demo-revisions.fdr).
func TestWriteRevisionSets(t *testing.T) {
	when := time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC)
	revs := &lex.Revisions{Sets: []lex.RevisionSet{{Name: "Blue", Date: when}, {Name: "Pink", Mark: "#"}}}
	s := lex.Screenplay{
		{Type: lex.TypeScene, Contents: "INT. HALL - DAY"},
		{Type: lex.TypeAction, Contents: "Dust.", Revision: "Blue"},
		{Type: lex.TypeEmpty},
		{Type: lex.TypeAction, Contents: "More dust.", Revision: "Pink"},
	}
	var out bytes.Buffer
	if err := (&FDRWriter{Revisions: revs}).Write(&out, s); err != nil {
		t.Fatal(err)
	}
	data := out.Bytes()
	if *demoDir != "" { // for Final Draft 7 to show: two named sets
		if err := os.WriteFile(filepath.Join(*demoDir, "demo-revisions.fdr"), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if bad := consistency(data); bad != "" {
		t.Error(bad)
	}
	if at := tagged(data, "rVIS"); at < 0 || shownSet(data[at:]) != 2 {
		t.Errorf("the set shown is not Pink's, the latest: %d", shownSet(data[at:]))
	}
	for _, tag := range []string{"rVIS", "sNTE", "aCTR"} {
		if at := tagged(data, tag); at < 0 || string(data[at:at+4]) != tag {
			t.Errorf("no %s in the chain", tag)
		}
	}
	f, err := Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, r := range f.Revisions {
		names = append(names, fmt.Sprintf("%d %s %s %04X", r.Number, r.Name, r.Mark, r.Color))
	}
	want := []string{
		// the strong colour of the sets' paper (FDX's PageColor, C6C6EDEDFEFE
		// and FDFDCCCCD4D4)
		"1 Blue Rev. " + when.Format(lex.DefaultDateLayout) + " * [0000 B248 FFFF]",
		"2 Pink # [FFFF 0000 29CB]", "3 Third Revision * [0000 FFFF 0000]", "4 Fourth Revision * [FFFF FFFF 0000]",
	}
	if strings.Join(names, "\n") != strings.Join(want, "\n") {
		t.Errorf("sets\n%s\nwant\n%s", strings.Join(names, "\n"), strings.Join(want, "\n"))
	}
	back, err := Parse(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, l := range back {
		got[l.Contents] = l.Revision
	}
	if got["Dust."] != "Blue" || got["More dust."] != "Pink" {
		t.Errorf("the lines' revisions read back as %v", got)
	}
}

// shownSet is the set an rVIS table (from its tag) says Final Draft shows.
func shownSet(rvis []byte) int {
	n := int(binary.BigEndian.Uint32(rvis[4:8]))
	return int(binary.BigEndian.Uint16(rvis[8+n-rvisTrailer+8:]))
}

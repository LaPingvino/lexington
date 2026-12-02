package fdr

import (
	"bytes"
	"encoding/binary"
	"flag"
	"os"
	"strings"
	"testing"

	"github.com/LaPingvino/lexington/lex"
)

func parse(t *testing.T, data []byte) lex.Screenplay {
	t.Helper()
	s, err := Parse(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// rows are the screenplay's rows of the body, as "type: contents".
func rows(s lex.Screenplay) []string {
	var out []string
	body := false
	for _, l := range s {
		if l.Type == lex.TypeNewPage || !body && l.Type != lex.TypeTitlePage && lex.IsBodyType(l.Type) {
			body = true
			if l.Type == lex.TypeNewPage {
				continue
			}
		}
		if body && l.Type != lex.TypeEmpty {
			out = append(out, l.Type+": "+l.Contents)
		}
	}
	return out
}

func p(element int, text string) para { return para{element: element, runs: []run{{text: text}}} }

// TestElements: each paragraph is read as its element type, the built-in
// ones and those of the eLEM table (found by the tables' chain, not by
// its tag in the text), the text over several text records read whole, a
// paragraph's line break kept.
func TestElements(t *testing.T) {
	script := []para{
		p(2, "INT. LIGHTHOUSE - NIGHT"),
		p(3, "Waves hit the rocks. The lamp turns\nand turns."),
		p(4, "KEEPER"),
		p(5, "(to the gulls)"),
		p(6, "Not tonight."),
		p(8, "CLOSE ON THE LAMP"),
		p(9, "THE BALLAD OF THE LAMP"),
		p(7, "CUT TO:"),
		p(1, "A plain paragraph: eLEM\x00\x00\x00\x02."),
	}
	got := rows(parse(t, file(script, nil, map[int]string{8: "Shot", 9: "Lyrics"})))
	want := []string{
		"scene: INT. LIGHTHOUSE - NIGHT",
		"action: Waves hit the rocks. The lamp turns", "action: and turns.", // a line of a paragraph a row
		"speaker: KEEPER", "paren: (to the gulls)", "dialog: Not tonight.",
		"action: CLOSE ON THE LAMP",
		"lyrics: THE BALLAD OF THE LAMP",
		"trans: CUT TO:",
		"action: A plain paragraph: eLEM.",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// TestStyles: bold, italics, underlining and capitals of a run are
// Fountain's emphasis and capitals.
func TestStyles(t *testing.T) {
	script := []para{
		p(2, "EXT. PIER - DAY"),
		{element: 3, runs: []run{
			{text: "She sees "}, {text: "the boat", bold: true}, {text: " and "},
			{text: "waves", italic: true}, {text: ", "}, {text: "twice", under: true},
			{text: ", "}, {text: "loudly", cap: true}, {text: "."},
		}},
	}
	got := rows(parse(t, file(script, nil, nil)))
	if want := "action: She sees **the boat** and *waves*, _twice_, LOUDLY."; len(got) < 2 || got[1] != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// TestNote: a script note is read where its anchor is, its CR a line
// break; an anchor whose object is not there is left out.
func TestNote(t *testing.T) {
	script := []para{
		{element: 2, runs: []run{{text: "INT. HALL - DAY"}, {note: []byte("Check the light.\r\rAnd the door.")}}},
		{element: 3, runs: []run{{text: "Empty."}}},
	}
	got := rows(parse(t, file(script, nil, nil)))
	want := "scene: INT. HALL - DAY [[Check the light.\n  \nAnd the door.]]"
	if len(got) == 0 || got[0] != want {
		t.Errorf("got %q, want %q", got, want)
	}
	f, err := Decode(file(script, nil, nil))
	if err != nil {
		t.Fatal(err)
	}
	if r := f.Script.Paragraphs[0].Runs; len(r) != 2 || r[1].Object == nil || r[1].Text != "" {
		t.Errorf("runs %+v: want the heading and its note, without the anchor's []", r)
	}
}

// TestTitlePage: the title page is the third block, its paragraphs'
// alignment read: centred title, credit and author, the contact on the
// left.
func TestTitlePage(t *testing.T) {
	want := map[string]string{"Title": "THE STORM", "Credit": "written by", "Author": "A. Writer",
		"Contact": "1 Harbour Road"}
	centred := func(key string) para { return para{element: 1, align: 1, runs: []run{{text: want[key]}}} }
	title := []para{p(1, ""), centred("Title"), centred("Credit"), centred("Author"), p(1, ""), p(1, want["Contact"])}
	s := parse(t, file([]para{p(3, "Waves.")}, title, nil))
	got := map[string]string{}
	for _, l := range s {
		if !lex.IsBodyType(l.Type) && l.Type != lex.TypeNewPage && l.Type != lex.TypeEmpty {
			got[l.Type] = l.Contents
		}
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s = %q, want %q (all: %q)", k, got[k], v, got)
		}
	}
}

// TestCodepage: the text is read in the codepage its punctuation tells,
// or, without any, its letters.
func TestCodepage(t *testing.T) {
	for name, c := range map[string]struct{ text, want string }{
		"mac":             {inMac("“Café,” she says — it’s late…"), "“Café,” she says — it’s late…"},
		"windows":         {inWin("“Café,” she says — it’s late…"), "“Café,” she says — it’s late…"},
		"letters":         {inWin("Die Straße ist glatt, über öde Pässe."), "Die Straße ist glatt, über öde Pässe."},
		"mac letters":     {inMac("Adiós, señor, aquí pasó."), "Adiós, señor, aquí pasó."},
		"windows letters": {inWin("RAMÓN, ANDRÉ."), "RAMÓN, ANDRÉ."},
	} {
		got := rows(parse(t, file([]para{p(3, c.text)}, nil, nil)))
		if len(got) != 1 || got[0] != "action: "+c.want {
			t.Errorf("%s: got %q, want %q", name, got, c.want)
		}
	}
}

// TestSavedOn: the codepage is the one the script's settings say, the
// text's bytes whatever they would suggest.
func TestSavedOn(t *testing.T) {
	defer func() { savedOn = 0 }()
	for on, want := range map[int64]string{savedOnMac: "Café, Ok.", savedOnWindows: "CafŽ, Ok."} {
		savedOn = on
		got := rows(parse(t, file([]para{p(3, "Caf\x8E, Ok.")}, nil, nil)))
		if len(got) != 1 || got[0] != "action: "+want {
			t.Errorf("saved on %X: got %q, want %q", on, got, want)
		}
	}
}

// TestDualDialogue: an object of two documents anchored in a paragraph
// is read as dual dialogue (inferred: Final Draft 7's samples have such
// objects, none of them anchored).
func TestDualDialogue(t *testing.T) {
	left := []para{p(4, "ANNA"), p(6, "Now!")}
	right := []para{p(4, "BEN"), p(6, "Later!")}
	script := []para{
		p(3, "They argue."),
		{element: 1, runs: []run{{dual: [2][]para{left, right}}}},
		p(3, "Silence."),
	}
	var types []string
	for _, l := range parse(t, file(script, nil, nil)) {
		if l.Type != lex.TypeEmpty && l.Type != lex.TypeTitlePage && l.Type != lex.TypeNewPage {
			types = append(types, l.Type+" "+l.Contents)
		}
	}
	want := "action They argue.|dualspeaker_open |speaker ANNA|dialog Now!|" +
		"dualspeaker_next |speaker BEN|dialog Later!|dualspeaker_close |action Silence."
	if got := strings.Join(types, "|"); got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

// TestNotFDR: other files are refused, not read.
func TestNotFDR(t *testing.T) {
	blockless := append([]byte{0xFD, 0xFD, 0xFD, 0xFD, 0, 0, 0, 0}, bytes.Repeat([]byte{0xFF}, 8)...)
	for _, data := range [][]byte{nil, []byte("INT. HOUSE - DAY"), {0xFD, 0xFD, 0xFD, 0xFD}, blockless} {
		if _, err := Parse(bytes.NewReader(data)); err == nil {
			t.Errorf("%q: read, want an error", data)
		}
	}
}

// FuzzParse: no file makes the reader panic.
func FuzzParse(f *testing.F) {
	noted := para{element: 3, runs: []run{{text: "x", bold: true}, {note: []byte("n")}}}
	f.Add(file([]para{p(2, "INT. A - DAY"), noted}, []para{p(1, "T")}, map[int]string{9: "Lyrics"}))
	f.Add(file([]para{{element: 1, runs: []run{{dual: [2][]para{{p(4, "A")}, {p(4, "B")}}}}}}, nil, nil))
	f.Add([]byte{0xFD, 0xFD, 0xFD, 0xFD})
	f.Fuzz(func(t *testing.T, data []byte) {
		if s, err := Parse(bytes.NewReader(data)); err != nil && s != nil {
			t.Errorf("a screenplay and an error: %v", err)
		}
	})
}

var update = flag.Bool("update", false, "rewrite testdata/lighthouse.fdr")

// lighthouse is testdata/lighthouse.fdr: a script of Lexington's own,
// built by these tests, for the command line's tests and for trying the
// reader (go test ./fdr -run TestFixture -update writes it again).
func lighthouse() []byte {
	savedOn = savedOnMac // its dialogue's dash and apostrophe are the Mac's
	defer func() { savedOn = 0 }()
	script := []para{
		{element: 2, runs: []run{{text: "INT. LIGHTHOUSE - NIGHT"}, {note: []byte("Shot on the coast.")}}},
		{element: 3, runs: []run{{text: "The lamp turns. "}, {text: "Slowly", italic: true}, {text: "."}}},
		p(4, "KEEPER"),
		p(5, "(to the gulls)"),
		p(6, inMac("Not tonight — it’s too dark.")),
		p(7, "CUT TO:"),
	}
	title := []para{
		{element: 1, align: 1, runs: []run{{text: "THE LAMP"}}},
		{element: 1, align: 1, runs: []run{{text: "by"}}},
		{element: 1, align: 1, runs: []run{{text: "A. Keeper"}}},
	}
	return file(script, title, nil)
}

func TestFixture(t *testing.T) {
	const name = "testdata/lighthouse.fdr"
	if *update {
		if err := os.WriteFile(name, lighthouse(), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	data, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(data, lighthouse()) {
		t.Errorf("%s is stale (go test ./fdr -run TestFixture -update)", name)
	}
}

// TestLockedPages: the locked pages are read from the block after the
// rVIS table, as Final Draft 7 writes it (a file Joop locked): each page's
// start, the last entry (FFFFFDD5) ending them.
func TestLockedPages(t *testing.T) {
	entry := func(pos uint32, index uint32) []byte {
		b := binary.BigEndian.AppendUint32(nil, pos)
		return block(append(binary.BigEndian.AppendUint32(b, index), make([]byte, 8)...))
	}
	list := binary.BigEndian.AppendUint32(nil, 4)
	list = append(list, entry(0, 0)...)
	list = append(list, entry(961, 1)...)
	list = append(list, entry(1800, 2)...)
	list = append(list, block(append(binary.BigEndian.AppendUint32(nil, 0xFFFFFDD5), block(nil)...))...)
	data := []byte{0xFD, 0xFD, 0xFD, 0xFD, 0, 0, 0, 8, 0xFF, 0xFF, 0xFF, 0xFF}
	data = append(data, "rVIS"...)
	data = binary.BigEndian.AppendUint32(data, 14)
	data = append(data, make([]byte, 14)...)
	data = append(data, block(block(list))...)
	if got := lockedPages(data, 2000); len(got) != 3 || got[1] != 961 || got[2] != 1800 {
		t.Errorf("locked pages at %v, want [0 961 1800]", got)
	}
}

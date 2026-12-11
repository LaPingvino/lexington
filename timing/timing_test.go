package timing

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/LaPingvino/lexington/timecode"
)

func readFile(t *testing.T, name string) []Entry {
	t.Helper()
	f, err := os.Open(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	es, bad, err := Read(f, name, "", timecode.R24)
	if err != nil {
		t.Fatal(err)
	}
	if name != "bad.srt" && len(bad) > 0 {
		t.Errorf("%s: %v", name, bad)
	}
	return es
}

// The four files say the same: twelve lines, at the same times (the
// CSV's at 24 fps, to the frame), the speakers where the file has them.
func TestReadFormats(t *testing.T) {
	for _, name := range []string{"film.srt", "film.vtt", "film.labels.txt", "film.timing.csv"} {
		es := readFile(t, name)
		if len(es) != 12 {
			t.Errorf("%s: %d entries", name, len(es))
			for _, e := range es {
				t.Logf("%+v", e)
			}
			continue
		}
		if es[0].Start != time.Second || es[0].Text != "Is the lamp still burning?" {
			t.Errorf("%s: first %+v", name, es[0])
		}
		if !strings.EqualFold(es[0].Speaker, "anna") {
			t.Errorf("%s: speaker %q", name, es[0].Speaker)
		}
		if w := strings.Join(strings.Fields(es[4].Text), " "); w != "The harbour master closed the harbour at six." {
			t.Errorf("%s: two lines %q", name, es[4].Text)
		}
		if es[5].Text != "Are you sure?" || es[6].Text != "Yes." {
			t.Errorf("%s: two speakers %q %q", name, es[5].Text, es[6].Text)
		}
	}
	srt := readFile(t, "film.srt")
	if srt[5].Start != srt[6].Start || srt[5].End != srt[6].End || srt[2].Text != "Then we wait for the boat." {
		t.Errorf("srt: %+v %+v %q", srt[5], srt[6], srt[2].Text)
	}
	vtt := readFile(t, "film.vtt")
	if vtt[0].ID != "intro" || vtt[6].Speaker != "Tom" || vtt[8].Speaker != "Anna" ||
		vtt[9].Text != "It's the boat after all." {
		t.Errorf("vtt: %+v %+v %+v", vtt[0], vtt[6], vtt[9])
	}
	csv := readFile(t, "film.timing.csv")
	if csv[4].Reason != "wrong word" || csv[4].Notes != "say port" || csv[1].End != 3625*time.Millisecond {
		t.Errorf("csv: %+v %+v", csv[4], csv[1])
	}
}

func TestReadCSVWithoutHeader(t *testing.T) {
	es, _, err := ReadCSV(strings.NewReader("1.5,3,\"Hello, you\",MARY,noise\n00:00:04.000,00:00:05.000,Bye\n"),
		timecode.R25)
	if err != nil || len(es) != 2 || es[0].Text != "Hello, you" || es[0].Speaker != "MARY" ||
		es[0].Reason != "noise" || es[1].Start != 4*time.Second {
		t.Errorf("%+v %v", es, err)
	}
	if _, _, err := ReadCSV(strings.NewReader("start,end,text\nsoon,later,x\n"), timecode.R25); err == nil {
		t.Error("bad times read")
	}
}

func TestVTTEntities(t *testing.T) {
	es, _,
		err := ReadVTT(strings.NewReader("WEBVTT\n\n00:01.000 --> 00:02.000\n<v.loud Mr. Smith>Tom &amp; Jerry " +
		"&lt;3<00:01.500> <c.x>now</c>\n"))
	if err != nil || len(es) != 1 || es[0].Speaker != "Mr. Smith" || es[0].Text != "Tom & Jerry <3 now" {
		t.Errorf("%+v %v", es, err)
	}
}

// What the writers write, the readers read back the same.
func TestWriteRoundTrip(t *testing.T) {
	es := readFile(t, "film.vtt")
	var b bytes.Buffer
	if err := WriteVTT(&b, es); err != nil {
		t.Fatal(err)
	}
	back, _, err := ReadVTT(&b)
	if err != nil || len(back) != len(es) {
		t.Fatalf("%d of %d (%v)", len(back), len(es), err)
	}
	for i := range es {
		if back[i].Start != es[i].Start || back[i].End != es[i].End || back[i].Speaker != es[i].Speaker ||
			back[i].Text != es[i].Text {
			t.Errorf("vtt %d: %+v, was %+v", i, back[i], es[i])
		}
	}
	b.Reset()
	if err = WriteSRT(&b, es); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(b.String(), "6\n00:00:11,500 --> 00:00:12,400\n- Are you sure?\n- Yes.\n") {
		t.Errorf("srt:\n%s", b.String())
	}
	back, _, err = ReadSRT(&b)
	if err != nil || len(back) != len(es) || back[6].Text != "Yes." || back[6].Start != es[6].Start {
		t.Errorf("srt back: %d %v", len(back), err)
	}
}

// What is not a timed line as it should be is said, line by line, and
// the rest read: a cue without a timing line, one without text, one
// that ends before it starts (kept).
func TestMalformed(t *testing.T) {
	f, err := os.Open(filepath.Join("testdata", "bad.srt"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	es, bad, err := Read(f, "bad.srt", "", timecode.R24)
	if err != nil {
		t.Fatal(err)
	}
	var texts []string
	for _, e := range es {
		texts = append(texts, e.Text)
	}
	if len(es) != 3 || es[1].Start != 3*time.Second || es[2].End != 8*time.Second {
		t.Errorf("entries: %q", texts)
	}
	want := []struct {
		line int
		what string
	}{{9, "no timing line"}, {13, "without text"}, {16, "before it starts"}, {20, "without text"}}
	if len(bad) != len(want) {
		t.Fatalf("malformed: %v", bad)
	}
	for i, w := range want {
		if bad[i].Line != w.line || !strings.Contains(bad[i].What, w.what) {
			t.Errorf("malformed %d: %v, want line %d %q", i, bad[i], w.line, w.what)
		}
	}
	if s := bad[0].String(); !strings.HasPrefix(s, `line 9: no timing line (start --> end) but "soon --> later"`) {
		t.Errorf("%s", s)
	}
	// the same in the other formats
	_, bad, err = ReadVTT(strings.NewReader("WEBVTT\n\nNOTE fine\n\n00:01.000 --> 00:02.000\n\nx\n00:03.000\nWhat?\n"))
	if err != nil || len(bad) != 2 || bad[0].Line != 5 || bad[1].Line != 7 {
		t.Errorf("vtt: %v", bad)
	}
	_, bad, err = ReadLabels(strings.NewReader("1\t2\tHello\n3\t4\t\n6\t5\tBye\n"))
	if err != nil || len(bad) != 2 || bad[0].Line != 2 || bad[1].Line != 3 {
		t.Errorf("labels: %v", bad)
	}
	es, bad, err = ReadCSV(strings.NewReader("start,end,text,character,reason\n1,2,Hello\n3,4,\n\"6\",5,\"Bye,\nthen\"\n"+
		"7,8,,MARA,breath\n"), timecode.R24)
	if err != nil || len(bad) != 3 || bad[0].Line != 3 || bad[1].Line != 4 || bad[2].Line != 6 ||
		!strings.Contains(bad[2].What, "kept") || len(es) != 3 || es[2].Reason != "breath" {
		t.Errorf("csv: %v %+v", bad, es)
	}
}

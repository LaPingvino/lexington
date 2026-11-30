package fdx

import (
	"bytes"
	"strings"
	"testing"

	"github.com/LaPingvino/lexington/fountain"
	"github.com/LaPingvino/lexington/lex"
	"github.com/LaPingvino/lexington/writer"
)

// A locked script with an A-scene and an omitted one: Number keeps
// "10A", and OMITTED is the heading's text with its number, as
// OpenDraft's golden file writes it (exportGolden/locked-omitted-scenes.fdx;
// how Final Draft itself writes one is not verified). The omitted
// scene's boneyard is a script note (roundtrip, the default), read back
// as the boneyard so that the scene can be restored; clean, for a file
// to hand on, it is not in the FDX. Read back, OMITTED is a forced
// heading again.
func TestLockedNumbersFDX(t *testing.T) {
	scenes := []string{"INT", "EXT"}
	o, _ := fountain.OmitScene("INT. GONE - DAY #11#\n\nAnna leaves.\n\n")
	src := "INT. ONE - DAY #10#\n\nHi.\n\nINT. NEW - NIGHT #10A#\n\nHo.\n\n" + o + "EXT. TWO - DAY #12#\n\nBye.\n"
	var clean bytes.Buffer
	if err := (&FDXWriter{Mode: writer.Clean}).Write(&clean, fountain.Parse(scenes, strings.NewReader(src))); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(clean.String(), "Anna leaves") || !strings.Contains(clean.String(), `Number="11"`) {
		t.Errorf("clean, the omitted scene's text is in the FDX, or its heading is not:\n%s", clean.String())
	}
	var b bytes.Buffer
	if err := (&FDXWriter{}).Write(&b, fountain.Parse(scenes, strings.NewReader(src))); err != nil {
		t.Fatal(err)
	}
	out := b.String()
	for _, want := range []string{
		`<Paragraph Type="Scene Heading" Number="10A">`,
		`<Paragraph Type="Scene Heading" Number="11">`,
		`<Text>OMITTED</Text>`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("no %s in\n%s", want, out)
		}
	}
	// the omitted scene's text, a boneyard, is a script note, read back
	// as the boneyard (so that the scene can be restored)
	if note := strings.Index(out, "<ScriptNote"); note < 0 || !strings.Contains(out[note:], "Anna leaves") {
		t.Errorf("the omitted scene's text is not a script note:\n%s", out)
	}
	var heads []string
	kept := false
	for _, l := range Parse(strings.NewReader(out)) {
		if l.Type == lex.TypeScene {
			heads = append(heads, l.Contents)
		}
		kept = kept || l.Type == lex.TypeBoneyard && l.Contents == "Anna leaves."
	}
	if !kept {
		t.Error("the omitted scene's text is not read back as its boneyard")
	}
	if strings.Join(heads, "|") != "INT. ONE - DAY #10#|INT. NEW - NIGHT #10A#|OMITTED #11#|EXT. TWO - DAY #12#" {
		t.Errorf("read back %q", heads)
	}
	var f bytes.Buffer
	if err := (&fountain.FountainWriter{}).Write(&f, Parse(strings.NewReader(out))); err != nil {
		t.Skip("no Fountain writer by that name:", err)
	}
	if !strings.Contains(f.String(), ".OMITTED #11#") {
		t.Errorf("Fountain from the FDX:\n%s", f.String())
	}
}

// ".OMITTED #12-14#" is one scene labelled "12-14", a fixed label like
// any dashed one: read, numbered and printed as written, never split
// and never a neighbour (the new scene after it counts on from 11).
func TestOmittedDashedLabel(t *testing.T) {
	src := "INT. ONE - DAY #11#\n\nHi.\n\n.OMITTED #12-14#\n\nEXT. TWO - DAY\n\nBye.\n"
	s := lex.NumberScenes(fountain.Parse([]string{"INT", "EXT"}, strings.NewReader(src)), lex.NumberOptions{Locked: true})
	var heads []string
	for _, l := range s {
		if l.Type == lex.TypeScene {
			heads = append(heads, l.Contents)
		}
	}
	if got := strings.Join(heads, "|"); got != "INT. ONE - DAY #11#|OMITTED #12-14#|EXT. TWO - DAY #12#" {
		t.Errorf("read and numbered: %q", got)
	}
	if got := len(lex.MergeOmittedRuns(s)); got != len(s) {
		t.Errorf("merged a single OMITTED heading: %d rows of %d", got, len(s))
	}
	var b bytes.Buffer
	if err := (&FDXWriter{}).Write(&b, s); err != nil {
		t.Fatal(err)
	}
	if out := b.String(); !strings.Contains(out, `Number="12-14"`) || strings.Contains(out, `Number="13"`) {
		t.Errorf("FDX:\n%s", out)
	}
	var f bytes.Buffer
	if err := (&fountain.FountainWriter{}).Write(&f, s); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(f.String(), ".OMITTED #12-14#") {
		t.Errorf("Fountain:\n%s", f.String())
	}
}

package fix

import (
	"bytes"
	"slices"
	"strings"
	"testing"

	"github.com/LaPingvino/lexington/fdr"
	"github.com/LaPingvino/lexington/fdx"
	"github.com/LaPingvino/lexington/lex"
	"github.com/LaPingvino/lexington/rules"
)

// fdrRoundTrip is a screenplay written as a Final Draft 7 file in the
// format set and read back, as the command line reads one, with the
// format it brings.
func fdrRoundTrip(t *testing.T, s lex.Screenplay, set rules.Set) (lex.Screenplay, rules.Set) {
	t.Helper()
	var b bytes.Buffer
	if err := (&fdr.FDRWriter{Elements: set}).Write(&b, s); err != nil {
		t.Fatal(err)
	}
	f, err := fdr.Decode(b.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	read, err := fdx.ParseWithError(bytes.NewReader(f.FDX()))
	if err != nil {
		t.Fatal(err)
	}
	format, err := fdx.ParseFormat(bytes.NewReader(f.FDX()), "test.fdr")
	if err != nil {
		return read, nil
	}
	return read, format.Elements
}

// A Final Draft script whose underlines are in its text (the runs of
// headings and transitions underlined, as a template typed over leaves
// them): Remove underlining takes them all off, the rest of the
// emphasis kept.
func TestFDRUnderlinesInText(t *testing.T) {
	s := lex.Screenplay{
		{Type: lex.TypeScene, Contents: "_INT. LIGHTHOUSE - NIGHT_"},
		{Type: lex.TypeEmpty},
		{Type: lex.TypeAction, Contents: "The lamp turns. A **bold** gull."},
		{Type: lex.TypeEmpty},
		{Type: lex.TypeTrans, Contents: "_CUT TO:_"},
		{Type: lex.TypeEmpty},
		{Type: lex.TypeScene, Contents: "_EXT. ROCKS - DAWN_"},
		{Type: lex.TypeEmpty},
		{Type: lex.TypeSpeaker, Contents: "KEEPER"},
		{Type: lex.TypeDialog, Contents: "_Nobody_ comes."},
	}
	read, _ := fdrRoundTrip(t, s, nil)
	under := 0
	for _, r := range read {
		if hasEmphasis(r.Contents, rules.EmphasisUnderline) {
			under++
		}
	}
	if under != 4 {
		t.Fatalf("%d underlined rows read, want 4: %+v", under, read)
	}
	out, res, err := Apply(read, []string{"remove-underlines"},
		[]rules.Correction{preset(t, "remove-underlines")}, EnvOf(en))
	if err != nil || len(res[0].Changes) != 4 {
		t.Fatalf("%v: %d changes", err, len(res[0].Changes))
	}
	for _, r := range out {
		if hasEmphasis(r.Contents, rules.EmphasisUnderline) {
			t.Errorf("underlined still: %+v", r)
		}
	}
	var text []string
	for _, r := range out {
		text = append(text, r.Contents)
	}
	if j := strings.Join(text, "|"); !strings.Contains(j, "INT. LIGHTHOUSE - NIGHT|") ||
		!strings.Contains(j, "A **bold** gull") ||
		!strings.Contains(j, "|CUT TO:|") || !strings.Contains(j, "Nobody comes.") {
		t.Errorf("%s", j)
	}
}

// A template whose headings and transitions are underlined by their
// element (Final Draft's "Scene Heading" style): the underlining is the
// format's, read into the script's format and not its text. No
// correction changes it; FormatEmphasis says where it is.
func TestFDRUnderlinesInFormat(t *testing.T) {
	set := rules.Set{}
	for k, v := range rules.Default {
		set[k] = v
	}
	h, tr := set[lex.TypeScene], set[lex.TypeTrans]
	h.Style, tr.Style = "u", "u"
	set[lex.TypeScene], set[lex.TypeTrans] = h, tr
	s := lex.Screenplay{
		{Type: lex.TypeScene, Contents: "INT. LIGHTHOUSE - NIGHT"},
		{Type: lex.TypeEmpty},
		{Type: lex.TypeAction, Contents: "The lamp turns."},
		{Type: lex.TypeEmpty},
		{Type: lex.TypeTrans, Contents: cutTo},
	}
	read, format := fdrRoundTrip(t, s, set)
	_, res, err := Apply(read, nil, []rules.Correction{preset(t, "remove-underlines")}, EnvOf(en))
	if err != nil || len(res[0].Changes) != 0 {
		t.Fatalf("%v: %d changes to a text with no underlining", err, len(res[0].Changes))
	}
	if got := FormatEmphasis(format, preset(t, "remove-underlines")); !slices.Equal(got,
		[]string{lex.TypeScene, lex.TypeTrans}) {
		t.Errorf("underlined by the format: %v (format %+v)", got, format)
	}
	if got := FormatEmphasis(rules.Default, preset(t, "remove-underlines")); len(got) != 0 {
		t.Errorf("the screenplay's: %v", got)
	}
}

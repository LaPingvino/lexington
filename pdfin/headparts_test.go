package pdfin

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/LaPingvino/lexington/lex"
	"github.com/LaPingvino/lexington/pdf"
	"github.com/LaPingvino/lexington/rules"
)

// headingsBack are the headings of a script printed to PDF with formats
// over the screenplay's, read back with opts.
func headingsBack(t *testing.T, over rules.Set, lang rules.Language, opts Options, headings ...string) []string {
	t.Helper()
	set := rules.Set{}
	for k, f := range rules.Default {
		set[k] = f
	}
	for k, f := range over {
		set[k] = f
	}
	var sp lex.Screenplay
	for _, h := range headings {
		sp = append(sp, lex.Line{Type: lex.TypeScene, Contents: h}, lex.Line{Type: lex.TypeEmpty},
			lex.Line{Type: lex.TypeAction, Contents: "She waits by the window, the lights off."}, lex.Line{Type: lex.TypeEmpty})
	}
	file := filepath.Join(t.TempDir(), "headings.pdf")
	if err := (&pdf.PDFWriter{OutputFile: file, Elements: set, ScriptLanguage: lang}).Write(nil, sp); err != nil {
		t.Fatal(err)
	}
	got, err := ReadFileWith(file, opts)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, l := range got {
		if l.Type == lex.TypeScene {
			out = append(out, l.Contents)
		}
	}
	return out
}

// A heading printed with its parts placed apart, or by a pattern, reads
// back as the script has it: the time or the scene word at the right of
// the line put back; a pattern's number (12/, 12.) as #12#, and the
// headings the format numbered with the number it gave them; a pattern
// that changes the separators read back by that pattern (Options.Pattern).
func TestHeadingPartsRoundTrip(t *testing.T) {
	scene := rules.Default["scene"]
	with := func(p string) rules.Format { f := scene; f.Pattern = p; return f }
	in := []string{"INT. HOUSE - NIGHT #12#", "EXT. GARDEN - DAY", "INT./EXT. CAR - MOVING"}
	same := []string{"INT. HOUSE - NIGHT #12#", "EXT. GARDEN - DAY", "INT./EXT. CAR - MOVING"}
	numbered := []string{"INT. HOUSE - NIGHT #12#", "EXT. GARDEN - DAY #13#", "INT./EXT. CAR - MOVING #14#"}
	uk := "{n}. {io} {place}. {time}."
	for _, c := range []struct {
		name string
		over rules.Set
		opts Options
		want []string
	}{
		{"time aside", rules.Set{"time": {Join: rules.JoinRight}}, Options{}, same},
		{"io aside", rules.Set{"io": {Join: rules.JoinRight}}, Options{}, same},
		{"pattern", rules.Set{"scene": with("{n}. {io} {place} - {time}")}, Options{}, numbered},
		{"number", rules.Set{"scene": {Left: scene.Left, Right: scene.Right, Number: "%s/"}}, Options{}, numbered},
		{"full stops", rules.Set{"scene": with(uk)}, Options{Pattern: uk}, numbered},
	} {
		if got := headingsBack(t, c.over, rules.Language{}, c.opts, in...); !slices.Equal(got, c.want) {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
	// in the script's language: German words, the time put aside
	de := rules.DefaultConf().Language("de")
	aside := rules.Set{"time": {Join: rules.JoinRight}}
	got := headingsBack(t, aside, de, Options{Scenes: de.Scenes}, "INNEN. KÜCHE - TAG")
	if !slices.Equal(got, []string{"INNEN. KÜCHE - TAG"}) {
		t.Errorf("de: %q", got)
	}
}

package fountain

import (
	"slices"
	"testing"

	"github.com/LaPingvino/lexington/lex"
)

// TestEndBlockOpens: lex.EndBlockOpens, by which the formats that keep a
// boneyard as a note leave Accolade's end blocks out, are the end blocks
// here and the language line.
func TestEndBlockOpens(t *testing.T) {
	var want []string
	for _, n := range append(slices.Clone(EndBlockNames), EndNotes) {
		want = append(want, EndBlockMarks(n).Open)
	}
	want = append(want, LanguageLinePrefix)
	if !slices.Equal(lex.EndBlockOpens, want) {
		t.Errorf("lex.EndBlockOpens %q, want %q", lex.EndBlockOpens, want)
	}
	for _, b := range []string{"/* Notes\nThe pad.\n*/", "/* Language: eo */", "/* Characters"} {
		if !lex.IsEndBlock(b) {
			t.Errorf("%q is not an end block", b)
		}
	}
	for _, b := range []string{"/* Notes about the cut */", "/* A cut moment */", "/* Omitted 11"} {
		if lex.IsEndBlock(b) {
			t.Errorf("%q is an end block", b)
		}
	}
}

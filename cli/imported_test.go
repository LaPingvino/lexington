package cli

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LaPingvino/lexington/fdr"
	"github.com/LaPingvino/lexington/lex"
	"github.com/LaPingvino/lexington/rules"
)

// A Final Draft script whose transitions its element definitions
// underline: in Fountain without underscores; its format, written with
// -saveformat, underlines them, and lays the script out with -formats;
// written to .fdr again by it, the transitions are underlined in the
// definitions.
func TestImportedFormat(t *testing.T) {
	dir := t.TempDir()
	set := rules.Set{}
	for k, f := range rules.Default {
		set[k] = f
	}
	tr := set["trans"]
	tr.Style = "u"
	set["trans"] = tr
	var b bytes.Buffer
	script := lex.Screenplay{{Type: lex.TypeScene, Contents: "INT. HOUSE - NIGHT"}, {Type: lex.TypeEmpty},
		{Type: lex.TypeAction, Contents: "She waits."}, {Type: lex.TypeEmpty},
		{Type: lex.TypeTrans, Contents: "CUT TO:"}, {Type: lex.TypeEmpty}}
	if err := (&fdr.FDRWriter{Elements: set}).Write(&b, script); err != nil {
		t.Fatal(err)
	}
	in := filepath.Join(dir, "Underlined.fdr")
	if err := os.WriteFile(in, b.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	formats := filepath.Join(dir, "formats")
	if err := os.Mkdir(formats, 0o755); err != nil {
		t.Fatal(err)
	}
	saved := filepath.Join(formats, "from-underlined.toml")
	out := filepath.Join(dir, "u.fountain")
	if code := Main(context.Background(), []string{"-saveformat", saved, in, out}); code != 0 {
		t.Fatalf("exit %d", code)
	}
	text, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(text), "CUT TO:") || strings.Contains(string(text), "_") {
		t.Errorf("the script:\n%s", text)
	}
	list, err := rules.PresetsIn(formats)
	if err != nil {
		t.Fatal(err)
	}
	var mine *rules.Preset
	for i := range list {
		if list[i].Key == "from-underlined" {
			mine = &list[i]
		}
	}
	if mine == nil || mine.Name != "From Underlined.fdr" || !strings.Contains(mine.Elements.Get("trans").Style, "u") {
		t.Fatalf("the saved format: %+v", mine)
	}
	again := filepath.Join(dir, "again.fdr")
	if code := Main(context.Background(), []string{"-formats", formats, "-e", "from-underlined", out, again}); code != 0 {
		t.Fatalf("exit %d", code)
	}
	data, err := os.ReadFile(again)
	if err != nil {
		t.Fatal(err)
	}
	f, err := fdr.Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if !f.Styles[7].Underline {
		t.Errorf("written again: the transition's definition %+v", f.Styles[7])
	}
	// without -e, a PDF of the .fdr is laid out by its own format
	if code := Main(context.Background(), []string{in, filepath.Join(dir, "u.pdf")}); code != 0 {
		t.Fatalf("exit %d", code)
	}
}

package cli

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LaPingvino/lexington/fountain"
	"github.com/LaPingvino/lexington/rules"
)

const script = "Title: The Barn\n\nINT. BARN - DAY\n\nRain falls.\n\nANNA\nIt's coming.\n"

func TestConvert(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "barn.fountain")
	if err := os.WriteFile(in, []byte(script), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, f := range Formats {
		if f.Needs != "" {
			continue
		}
		out := filepath.Join(dir, "barn."+f.Key)
		o := Options{Input: in, Output: out, ConfigFile: filepath.Join(dir, "none.toml")}
		if err := Convert(context.Background(), o); err != nil {
			t.Errorf("%s: %v", f.Key, err)
			continue
		}
		if data, err := os.ReadFile(out); err != nil || len(data) == 0 {
			t.Errorf("%s: %d bytes, %v", f.Key, len(data), err)
		}
	}
}

func TestWriteParsedScreenplay(t *testing.T) {
	out := filepath.Join(t.TempDir(), "barn.html")
	s := fountain.Parse(nil, strings.NewReader(script))
	if err := Write(context.Background(), s, Options{To: "html", Output: out, ConfigFile: "none.toml"}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "It&#39;s coming.") && !strings.Contains(string(data), "It's coming.") {
		t.Errorf("html lacks the dialogue:\n%s", data)
	}
}

func TestMainExitCodes(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "barn.fountain")
	if err := os.WriteFile(in, []byte(script), 0o644); err != nil {
		t.Fatal(err)
	}
	for args, want := range map[string]int{
		"-i " + in + " -o " + filepath.Join(dir, "x.html"):              0,
		"-i " + in + " -to nonsense -o " + filepath.Join(dir, "x.none"): 1,
		"-i " + filepath.Join(dir, "missing.fountain"):                  1,
		"-presets":      0,
		"-no-such-flag": 2,
	} {
		full := append(strings.Fields(args), "-config", filepath.Join(dir, "none.toml"))
		if got := Main(context.Background(), full); got != want {
			t.Errorf("%s: exit %d, want %d", args, got, want)
		}
	}
}

// The formats made with other programs, where those are installed (CI's
// integration job installs them).
func TestExternalFormats(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "barn.fountain")
	if err := os.WriteFile(in, []byte(script), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, f := range Formats {
		if f.Needs == "" {
			continue
		}
		if !f.Available() {
			t.Logf("%s: %s is not installed", f.Key, f.Needs)
			continue
		}
		t.Run(f.Key, func(t *testing.T) {
			t.Parallel() // (the programs are slow to start: Calibre, LaTeX)
			out := filepath.Join(dir, "barn-"+f.Key+"."+f.Extension())
			o := Options{Input: in, Output: out, To: f.Key, ConfigFile: filepath.Join(dir, "none.toml")}
			if err := Convert(context.Background(), o); err != nil {
				if calibreBroken(f.Key, err) {
					t.Logf("this Calibre's own PDB writer fails (%v)", err)
					return
				}
				t.Fatal(err)
			}
			if data, err := os.ReadFile(out); err != nil || len(data) == 0 {
				t.Errorf("%d bytes, %v", len(data), err)
			}
		})
	}
}

// calibreBroken tells whether err is Calibre's own failure making format,
// not Lexington's: the PDB writer of the Calibre Ubuntu ships (CI's)
// reads a TXT option it never gets (AttributeError:
// use_alt_text_for_images), whatever the input.
func calibreBroken(format string, err error) bool {
	return format == "pdb" && strings.Contains(err.Error(), "use_alt_text_for_images")
}

// A folder of format files: one based on a preset, with Accolade's part,
// which Lexington skips.
func TestFormatDir(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "strip.toml"), []byte("Name = \"Strip\"\nBase = \"bd\"\nPage = \"a4\"\n\n[Elements.action]\nLeft = 2.0\n\n[[Accolade.Buttons]]\nLabel = \"Plaat\"\nInsert = \".PLAAT {n}\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	list, err := rules.PresetsIn(dir)
	if err != nil {
		t.Fatal(err)
	}
	bd, _ := rules.GetPreset("bd")
	var strip rules.Preset
	for _, p := range list {
		if p.Key == "strip" {
			strip = p
		}
	}
	if strip.Name != "Strip" || strip.Elements["action"].Left != 2.0 || strip.Elements["speaker"] != bd.Elements["speaker"] {
		t.Errorf("strip: %+v", strip)
	}
	in := filepath.Join(dir, "s.fountain")
	_ = os.WriteFile(in, []byte("INT. HOUSE - DAY\n\nRain.\n"), 0o644)
	o := Options{Input: in, Output: filepath.Join(dir, "s.pdf"), To: "pdf", Elements: "strip", FormatDir: dir, ConfigFile: "/nonexistent"}
	if err := Convert(context.Background(), o); err != nil {
		t.Fatal(err)
	}
	if pageFor(o) != "a4" {
		t.Errorf("page %q", pageFor(o))
	}
}

// A later folder's file takes the place of an earlier's; one with only a
// Base keeps its base's name and paper.
func TestFormatDirs(t *testing.T) {
	a, b := t.TempDir(), t.TempDir()
	_ = os.WriteFile(filepath.Join(a, "comic.toml"), []byte("Base = \"comic\"\n"), 0o644)
	_ = os.WriteFile(filepath.Join(a, "series.toml"), []byte("Name = \"TV series\"\nBase = \"default\"\n"), 0o644)
	_ = os.WriteFile(filepath.Join(b, "series.toml"), []byte("Name = \"My series\"\nBase = \"default\"\nPage = \"a4\"\n"), 0o644)
	list, err := rules.PresetsIn(a, b)
	if err != nil {
		t.Fatal(err)
	}
	comic, _ := rules.GetPreset("comic")
	got := map[string]rules.Preset{}
	for _, p := range list {
		got[p.Key] = p
	}
	if got["comic"].Name != comic.Name || got["series"].Name != "My series" || got["series"].Page != "a4" {
		t.Errorf("comic %q, series %q %q", got["comic"].Name, got["series"].Name, got["series"].Page)
	}
	if pageFor(Options{Elements: "series", FormatDir: a + string(os.PathListSeparator) + b}) != "a4" {
		t.Error("the later folder's paper")
	}
}

// -keeploose writes a script that relied on the old reading so that it
// reads so under the spec; -loose reads it the old way.
func TestKeepLoose(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "old.fountain")
	old := "INT. BARN - DAY\n\nRain falls.\nANNA\nIt's coming.\n"
	if err := os.WriteFile(in, []byte(old), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "kept.fountain")
	if code := Main(context.Background(), []string{"-keeploose", "-config", filepath.Join(dir, "none.toml"), "-i", in, "-o", out}); code != 0 {
		t.Fatalf("exit %d", code)
	}
	data, _ := os.ReadFile(out)
	if want := "INT. BARN - DAY\n\nRain falls.\n\nANNA\nIt's coming.\n"; string(data) != want {
		t.Errorf("kept %q, want %q", data, want)
	}
	for _, loose := range []bool{false, true} {
		html := filepath.Join(dir, "old.html")
		o := Options{Input: in, Output: html, ConfigFile: filepath.Join(dir, "none.toml"), Loose: loose}
		if err := Convert(context.Background(), o); err != nil {
			t.Fatal(err)
		}
		data, _ := os.ReadFile(html)
		if got := strings.Contains(string(data), `class="speaker"`); got != loose {
			t.Errorf("loose %v: a cue in the HTML: %v", loose, got)
		}
	}
}

// A file with a language's own extension is read with it: Hekaya's by
// default, one's own from [Extensions]; written back with it, it keeps it.
func TestExtensionLanguages(t *testing.T) {
	dir := t.TempDir()
	script := "مطر.\n\n@سمير\nأهلا.\n\nسمير\nكلام.\n\n- قطع -\n\nخارجي - شارع - ليل\n"
	conf := filepath.Join(dir, "lexington.toml")
	os.WriteFile(conf, []byte("[Extensions]\nkissa = \"ar\"\n"), 0o644)
	for _, name := range []string{"film.hekaya", "film.kissa"} {
		in := filepath.Join(dir, name)
		os.WriteFile(in, []byte(script), 0o644)
		out := filepath.Join(dir, name+".lex")
		o := Options{Input: in, Output: out, To: "lex", ConfigFile: conf}
		if err := Convert(context.Background(), o); err != nil {
			t.Fatal(err)
		}
		b, _ := os.ReadFile(out)
		if got := string(b); !strings.Contains(got, "speaker: سمير\ndialog: كلام") || !strings.Contains(got, "trans: - قطع -") {
			t.Errorf("%s not read with its language:\n%s", name, got)
		}
		// written back to the same extension: Fountain as typed, the cues as they were
		again := filepath.Join(dir, "again-"+name)
		if err := Convert(context.Background(), Options{Input: in, Output: again, ConfigFile: conf}); err != nil {
			t.Fatal(err)
		}
		if b, err := os.ReadFile(again); err != nil || !strings.Contains(string(b), "سمير") {
			t.Errorf("%s written back: %v\n%s", name, err, b)
		}
	}
}

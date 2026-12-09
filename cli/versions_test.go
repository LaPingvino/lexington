package cli

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LaPingvino/lexington/bundle"
	"github.com/LaPingvino/lexington/fountain"
	"github.com/LaPingvino/lexington/scriptdiff"
	"github.com/LaPingvino/lexington/versions"
)

const verScript = "Title: Test\n\nINT. HOUSE - DAY\n\nAnna walks in.\n\nANNA\nHello there.\n\n" +
	"EXT. GARDEN - NIGHT\n\nBob waits.\n"

// newAccolade writes an .accolade holding text, a version of it kept as
// First.
func newAccolade(t *testing.T, text string) (dir, acc string) {
	t.Helper()
	dir = t.TempDir()
	acc = filepath.Join(dir, "s.accolade")
	if _, err := bundle.Write(nil, acc, bundle.Zip, bundle.New([]byte(text), false, ""), nil); err != nil {
		t.Fatal(err)
	}
	run(t, Options{Input: acc, SaveVersion: "First"})
	return dir, acc
}

// runOut runs o and is what it wrote to its output.
func runOut(t *testing.T, o Options) string {
	t.Helper()
	o.Output = filepath.Join(t.TempDir(), "out.txt")
	run(t, o)
	data, err := os.ReadFile(o.Output)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// history is the versions of the bundle at path.
func history(t *testing.T, path string) *versions.History {
	t.Helper()
	b, err := bundle.Read(path)
	if err != nil {
		t.Fatal(err)
	}
	h, err := versions.Read(bundleStore{b})
	if err != nil {
		t.Fatal(err)
	}
	return h
}

// putFile writes text to name in dir.
func putFile(t *testing.T, dir, name, text string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

// -saveversion keeps the text once; -versions lists it; -atversion
// reads it as the input.
func TestSaveListExport(t *testing.T) {
	dir, acc := newAccolade(t, verScript)
	run(t, Options{Input: acc, SaveVersion: "Again"}) // the same text: not kept again
	if vs := history(t, acc).Versions; len(vs) != 1 || vs[0].Name != "First" {
		t.Fatalf("versions: %+v", vs)
	}
	list := runOut(t, Options{Input: acc, Versions: true})
	if !strings.Contains(list, "First") || !strings.Contains(list, "01-first") {
		t.Errorf("list:\n%s", list)
	}
	out := filepath.Join(dir, "v1.fountain")
	run(t, Options{Input: acc, AtVersion: "1", Output: out})
	if got := mustRead(t, out); !strings.Contains(got, "Hello there.") {
		t.Errorf("exported:\n%s", got)
	}
	for _, sel := range []string{"first", "01-first"} {
		run(t, Options{Input: acc, AtVersion: sel, Output: out})
	}
	err := Convert(context.Background(), Options{Input: acc, AtVersion: "7", Output: out, ConfigFile: "none.toml"})
	if err == nil {
		t.Error("no version 7: no error")
	}
	if err := Convert(context.Background(), Options{Input: putFile(t, dir, "x.fountain", verScript), Versions: true,
		ConfigFile: "none.toml"}); err == nil {
		t.Error("versions of a plain file: no error")
	}
}

// putText writes text as the bundle's text.
func putText(t *testing.T, acc, text string) {
	t.Helper()
	b, err := bundle.Read(acc)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := bundle.SaveText(b, acc, bundle.Auto, []byte(text), false, ""); err != nil {
		t.Fatal(err)
	}
}

// -compare: word by word, line by line, in counts.
func TestCompare(t *testing.T) {
	_, acc := newAccolade(t, verScript)
	putText(t, acc, strings.Replace(verScript, "Hello there.", "Hello there, Bob.", 1))
	words := runOut(t, Options{Input: acc, Compare: "1,now"})
	if !strings.Contains(words, "@@ INT. HOUSE - DAY") || !strings.Contains(words, "Hello there{+, Bob+}.") {
		t.Errorf("words:\n%s", words)
	}
	lines := runOut(t, Options{Input: acc, Compare: "First", PerLine: true})
	if !strings.Contains(lines, "-Hello there.\n+Hello there, Bob.\n") {
		t.Errorf("lines:\n%s", lines)
	}
	if sum := runOut(t, Options{Input: acc, Compare: "1", Summary: true}); !strings.Contains(sum, "1 changed, 0 cut") {
		t.Errorf("summary:\n%s", sum)
	}
}

// -importversion keeps a file as a version received; with -document, a
// version of a document beside the script, which -document exports.
func TestImportVersion(t *testing.T) {
	dir, acc := newAccolade(t, verScript)
	theirs := putFile(t, dir, "anna.fountain", strings.Replace(verScript, "Bob waits.", "Bob waits, alone.", 1))
	run(t, Options{Input: acc, ImportVersion: theirs, VersionFrom: "Anna"})
	h := history(t, acc)
	d, ok := h.ByID("02-anna")
	if !ok || !d.Received || d.From != "Anna" || len(d.Parents) == 0 || d.Parents[0] != "01-first" {
		t.Fatalf("imported: %+v", d)
	}
	syn := putFile(t, dir, "syn.md", "# Synopsis\n\nAnna meets Bob.\n")
	run(t, Options{Input: acc, ImportVersion: syn, Document: "Synopsis", VersionFrom: "me"})
	out := filepath.Join(dir, "syn.txt")
	run(t, Options{Input: acc, Document: "Synopsis", Output: out})
	if got := mustRead(t, out); !strings.Contains(got, "Anna meets Bob.") {
		t.Errorf("document:\n%s", got)
	}
	err := Convert(context.Background(), Options{Input: acc, Document: "Treatment", Output: out, ConfigFile: "none.toml"})
	if err == nil || !strings.Contains(err.Error(), "Synopsis") {
		t.Errorf("no such document: %v", err)
	}
}

// -merge takes a copy's changes; a conflict is refused, or merged as
// -conflicts says; -dryrun writes nothing.
func TestMerge(t *testing.T) {
	dir, acc := newAccolade(t, verScript)
	putText(t, acc, strings.Replace(verScript, "Anna walks in.", "Anna strolls in.", 1))
	theirs := putFile(t, dir, "t.fountain",
		strings.NewReplacer("Bob waits.", "Bob waits, alone.", "Anna walks in.", "Anna runs in.").Replace(verScript))
	list := runOut(t, Options{Input: acc, Merge: theirs, DryRun: true})
	if !strings.Contains(list, "made from First") || !strings.Contains(list, "Bob waits{+, alone+}.") ||
		!strings.Contains(list, "-! ") {
		t.Errorf("dry run:\n%s", list)
	}
	if _, text := read(t, acc); strings.Contains(text, "alone") {
		t.Fatal("-dryrun wrote")
	}
	o := Options{Input: acc, Merge: theirs, ConfigFile: "none.toml", Output: filepath.Join(dir, "list.txt")}
	if err := Convert(context.Background(), o); err == nil || !strings.Contains(err.Error(), "1 conflict") {
		t.Fatalf("conflict: %v", err)
	}
	if _, text := read(t, acc); strings.Contains(text, "alone") {
		t.Fatal("a refused merge wrote")
	}
	o.Conflicts = "notes"
	run(t, o)
	_, text := read(t, acc)
	if !strings.Contains(text, "Bob waits, alone.") || !strings.Contains(text, "Anna strolls in.") ||
		!strings.Contains(text, "[[t.fountain: Anna runs in.]]") {
		t.Errorf("merged:\n%s", text)
	}
	h := history(t, acc)
	last := h.Ordered()[len(h.Ordered())-1]
	if last.MergedFrom != "t.fountain" || last.Base != "01-first" || h.Head != last.ID {
		t.Errorf("merged version: %+v (head %s)", last, h.Head)
	}
	if len(h.Versions) != 3 { // First, before merging, merged
		t.Errorf("%d versions", len(h.Versions))
	}
	o.Conflicts = "sideways"
	if err := Convert(context.Background(), o); err == nil {
		t.Error("-conflicts sideways: no error")
	}
}

// -conflicts theirs takes theirs where both changed.
func TestMergeTheirs(t *testing.T) {
	dir, acc := newAccolade(t, verScript)
	putText(t, acc, strings.Replace(verScript, "Anna walks in.", "Anna strolls in.", 1))
	theirs := putFile(t, dir, "t.fountain", strings.Replace(verScript, "Anna walks in.", "Anna runs in.", 1))
	run(t, Options{Input: acc, Merge: theirs, Conflicts: "theirs", Output: filepath.Join(dir, "o.txt")})
	if _, text := read(t, acc); !strings.Contains(text, "Anna runs in.") || strings.Contains(text, "strolls") {
		t.Errorf("merged:\n%s", text)
	}
}

// A conflict of several paragraphs stays whole in its note: a blank line
// in it is two spaces, as Fountain keeps them in a note.
func TestTheirsNote(t *testing.T) {
	c := scriptdiff.Change{Ours: "Anna strolls in.", Theirs: "Anna runs in.\n\nBob follows [[quietly]]."}
	got := withTheirsNote(c, "t.fountain", false)
	if got != "Anna strolls in.\n\n[[t.fountain: Anna runs in.\n  \nBob follows (quietly).]]" {
		t.Errorf("note: %q", got)
	}
	for _, l := range fountain.Parse(nil, strings.NewReader("INT. HOUSE - DAY\n\n"+got+"\n")) {
		if strings.Contains(l.Contents, "Bob follows") && !strings.Contains(l.Contents, "[[") {
			t.Errorf("theirs spilled into the script: %+v", l)
		}
	}
	if c.Ours = ""; withTheirsNote(c, "t", true) != "<!-- t: Anna runs in.\n\nBob follows [[quietly]]. -->" {
		t.Errorf("markdown, ours cut: %q", withTheirsNote(c, "t", true))
	}
}

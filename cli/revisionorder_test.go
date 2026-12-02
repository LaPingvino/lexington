package cli

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// -nextrevision names the set after the input's latest in -revisionorder,
// or the settings file's RevisionOrder.
func TestNextRevision(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "script.fdx")
	fdx := `<?xml version="1.0" encoding="UTF-8" standalone="no" ?>
<FinalDraft DocumentType="Script" Template="No" Version="5">
<Content>
<Paragraph Type="Action"><Text RevisionID="2">Anna sits.</Text></Paragraph>
</Content>
<Revisions ActiveSet="2">
<Revision ID="1" Mark="*" Name="Blue Rev. (mm/dd/yy)"/>
<Revision ID="2" Mark="*" Name="Pink Rev. (mm/dd/yy)"/>
</Revisions>
</FinalDraft>`
	if err := os.WriteFile(in, []byte(fdx), 0o644); err != nil {
		t.Fatal(err)
	}
	conf := filepath.Join(dir, "lexington.toml")
	next := func(conf string, args ...string) string {
		t.Helper()
		out := filepath.Join(dir, "next.txt")
		o, ok, err := parseFlags(append([]string{"-config", conf, "-i", in, "-nextrevision", "-o", out}, args...))
		if err != nil || !ok {
			t.Fatal(ok, err)
		}
		if err := Convert(context.Background(), o); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	if got := next(conf); got != "Yellow\n" {
		t.Errorf("WGA: %q", got)
	}
	if got := next(conf, "-revisionorder", "bbc"); got != "Blue\n" {
		t.Errorf("BBC: %q", got)
	}
	if err := os.WriteFile(conf, []byte("RevisionOrder = \"bbc\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := next(conf); got != "Blue\n" {
		t.Errorf("settings file's BBC: %q", got)
	}
	o, _, _ := parseFlags([]string{"-config", conf, "-i", in, "-nextrevision", "-revisionorder", "puce", "-o", filepath.Join(dir, "x")})
	if err := Convert(context.Background(), o); err == nil {
		t.Error("an unknown order taken")
	}
}

// An order of one's own in the settings file, and a colour of one's own
// on the FDX's set.
func TestRevisionOrderOfOnesOwn(t *testing.T) {
	dir := t.TempDir()
	conf := filepath.Join(dir, "lexington.toml")
	settings := `RevisionOrder = "studio"

[RevisionOrders.studio]
Name = "Our studio"
Colours = ["White", "Pink", "Puce"]
Next = "2nd"

[RevisionColours]
Puce = "#CC8899"
`
	if err := os.WriteFile(conf, []byte(settings), 0o644); err != nil {
		t.Fatal(err)
	}
	in := filepath.Join(dir, "script.fdx")
	fdx := `<?xml version="1.0" encoding="UTF-8" standalone="no" ?>
<FinalDraft DocumentType="Script" Template="No" Version="5">
<Content>
<Paragraph Type="Action"><Text RevisionID="1">Anna sits.</Text></Paragraph>
</Content>
<Revisions ActiveSet="1">
<Revision ID="1" Mark="*" Name="Puce"/>
</Revisions>
</FinalDraft>`
	if err := os.WriteFile(in, []byte(fdx), 0o644); err != nil {
		t.Fatal(err)
	}
	run := func(args ...string) string {
		t.Helper()
		out := filepath.Join(dir, "out")
		o, ok, err := parseFlags(append([]string{"-config", conf, "-i", in, "-o", out}, args...))
		if err != nil || !ok {
			t.Fatal(ok, err)
		}
		if err := Convert(context.Background(), o); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	if got := run("-nextrevision"); got != "2nd Pink\n" {
		t.Errorf("after Puce: %q", got)
	}
	if got := run("-to", "fdx", "-revisions"); !strings.Contains(got, `Name="Puce"`) || !strings.Contains(got, `PageColor="#CCCC88889999"`) {
		t.Errorf("the FDX's set:\n%s", got)
	}
	if err := os.WriteFile(conf, []byte(settings+"\n[RevisionOrders.bad]\nColours = []\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	o, _, _ := parseFlags([]string{"-config", conf, "-i", in, "-nextrevision", "-revisionorder", "bad", "-o", filepath.Join(dir, "x")})
	if err := Convert(context.Background(), o); err == nil || !strings.Contains(err.Error(), `"bad"`) {
		t.Errorf("a bad order: %v", err)
	}
}

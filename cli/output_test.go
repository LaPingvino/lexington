package cli

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The output is written whole or not at all; the status file says why a
// run failed, and is gone after one that did not.
func TestAtomicOutputAndStatus(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "barn.fountain")
	if err := os.WriteFile(in, []byte(script), 0o644); err != nil {
		t.Fatal(err)
	}
	out, status := filepath.Join(dir, "barn.pdf"), filepath.Join(dir, "barn.err")
	if err := os.WriteFile(out, []byte("the old one"), 0o644); err != nil {
		t.Fatal(err)
	}
	// a failure: the old output kept, nothing left beside it, the reason told
	args := []string{flagIn, in, flagOut, out, "-e", "nosuchpreset", "--status-file", status}
	if code := Main(context.Background(), args); code == 0 {
		t.Fatal("no failure")
	}
	if data := fileText(out); data != "the old one" {
		t.Errorf("the output was touched: %.20q", data)
	}
	if why, err := os.ReadFile(status); err != nil || !strings.Contains(string(why), "nosuchpreset") {
		t.Errorf("the status: %q, %v", why, err)
	}
	// a flag that fails is told too
	if code := Main(context.Background(), []string{"-nosuchflag", "-status-file=" + status}); code != 2 {
		t.Errorf("exit %d", code)
	}
	if why := fileText(status); !strings.Contains(why, "nosuchflag") {
		t.Errorf("the status of a bad flag: %q", why)
	}
	// a success: the new output, no status file
	if code := Main(context.Background(), []string{flagIn, in, flagOut, out, "-status-file", status}); code != 0 {
		t.Fatalf("exit %d", code)
	}
	if data := fileText(out); !strings.HasPrefix(data, "%PDF") {
		t.Errorf("no new PDF: %.20q", data)
	}
	if _, err := os.Stat(status); !os.IsNotExist(err) {
		t.Errorf("the status file is still there: %v", err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	if len(names) != 2 {
		t.Errorf("left in the folder: %v", names)
	}
	// a language in the name is still read from it
	fr := filepath.Join(dir, "barn.fr.fountain")
	if code := Main(context.Background(), []string{flagIn, in, flagOut, fr}); code != 0 {
		t.Fatalf("exit %d", code)
	}
	if data := fileText(fr); !strings.Contains(data, "BARN") {
		t.Errorf("barn.fr.fountain: %q", data)
	}
}

func TestStatusFileOf(t *testing.T) {
	for want, args := range map[string][]string{
		"a.err": {flagIn, "x", "--status-file", "a.err"},
		"b.err": {"-status-file=b.err", "x.fountain"},
		"":      {"x.fountain", "--", "-status-file", "c.err"},
	} {
		if got := statusFileOf(args); got != want {
			t.Errorf("%v: %q", args, got)
		}
	}
}

// fileText is a file's text, "" if it cannot be read.
func fileText(name string) string {
	data, err := os.ReadFile(name)
	if err != nil {
		return ""
	}
	return string(data)
}

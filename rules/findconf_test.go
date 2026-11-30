package rules

import (
	"bytes"
	"log"
	"os"
	"path/filepath"
	"testing"
)

// The settings file of the default name is the working folder's, else
// $XDG_CONFIG_HOME/lexington/'s; with none the defaults, and nothing said.
func TestFindConf(t *testing.T) {
	xdg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", xdg)
	t.Chdir(t.TempDir())
	var said bytes.Buffer
	log.SetOutput(&said)
	defer log.SetOutput(os.Stderr)
	if p, ok := FindConf(); ok && filepath.Dir(p) != filepath.Join(os.Getenv("HOME"), ".config", "lexington") {
		t.Errorf("found %s in empty folders", p)
	}
	if _, ok := FindConf(); !ok {
		GetConf(DefaultConfigName)
		if said.Len() != 0 {
			t.Errorf("said with no settings file: %s", said.String())
		}
	}
	mine := filepath.Join(xdg, "lexington", DefaultConfigName)
	if err := os.MkdirAll(filepath.Dir(mine), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(mine, []byte("Standard = \"en\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if p, ok := FindConf(); !ok || p != mine {
		t.Errorf("found %q, %v; want %s", p, ok, mine)
	}
	if err := os.WriteFile(DefaultConfigName, []byte("Standard = \"en\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if p, ok := FindConf(); !ok || p != DefaultConfigName {
		t.Errorf("found %q, %v; want the working folder's", p, ok)
	}
	said.Reset()
	GetConf(filepath.Join(xdg, "missing.toml"))
	if said.Len() == 0 {
		t.Error("a settings file named and missing is not said")
	}
}

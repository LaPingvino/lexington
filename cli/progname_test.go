package cli

import (
	"io"
	"os"
	"strings"
	"testing"
)

// The help names the program as it was started: accolade when Accolade
// runs the command line.
func TestHelpNamesProgram(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	stderr := os.Stderr
	os.Stderr = w
	args := os.Args
	os.Args = []string{`/opt/accolade/accolade.exe`}
	code := Main(t.Context(), []string{"-help"})
	os.Args = args
	os.Stderr = stderr
	if cerr := w.Close(); cerr != nil || code != 0 {
		t.Fatalf("exit %d, %v", code, cerr)
	}
	out, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(out), "usage: accolade [flags]") || strings.Contains(string(out), "usage: lexington") {
		t.Errorf("the help begins %.80q", out)
	}
}

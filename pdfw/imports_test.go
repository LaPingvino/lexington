package pdfw

import (
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// The engine stands on its own: nothing in pdfw or under it imports the
// rest of Lexington (it is to move to a module of its own).
func TestImportsOnlyItself(t *testing.T) {
	const module = "github.com/LaPingvino/lexington/"
	err := filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") {
			return err
		}
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		for _, im := range f.Imports {
			p, qerr := strconv.Unquote(im.Path.Value)
			if qerr != nil {
				return qerr
			}
			if strings.HasPrefix(p, module) && !strings.HasPrefix(p, module+"pdfw") {
				t.Errorf("%s imports %s", path, p)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

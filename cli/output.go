package cli

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// statusFileOf is the -status-file the arguments give ("" none), read
// before the flags are, so that a flag that fails is told there too.
func statusFileOf(args []string) string {
	for i, a := range args {
		if a == "--" {
			break
		}
		name, value, ok := strings.Cut(strings.TrimLeft(a, "-"), "=")
		if !strings.HasPrefix(a, "-") || name != "status-file" {
			continue
		}
		if ok {
			return value
		}
		if i+1 < len(args) {
			return args[i+1]
		}
	}
	return ""
}

// writeStatus writes why a run failed to the status file, whole or not
// at all (a file beside it, renamed).
func writeStatus(name string, why error) error {
	text := "failed"
	if why != nil {
		text = strings.TrimSpace(why.Error())
	}
	f, err := os.CreateTemp(filepath.Dir(name), "."+filepath.Base(name)+".*")
	if err != nil {
		return err
	}
	_, err = f.WriteString(text + "\n")
	if err = errors.Join(err, f.Close()); err != nil {
		return errors.Join(err, os.Remove(f.Name()))
	}
	if err := os.Chmod(f.Name(), 0o644); err != nil {
		return errors.Join(err, os.Remove(f.Name()))
	}
	return os.Rename(f.Name(), name)
}

// convertAtomic converts as Convert does, the output file written whole
// or not at all: into a folder of its own beside it, under its own name
// (its format and language as the name says), then moved in its place.
// A bundle, a .fadein and an output that is the input are rewritten in
// place, as Convert does.
func convertAtomic(ctx context.Context, o Options) error {
	if !atomicOutput(o) {
		return Convert(ctx, o)
	}
	final := o.Output
	dir, err := os.MkdirTemp(filepath.Dir(final), "."+filepath.Base(final)+".")
	if err != nil {
		return Convert(ctx, o) // a folder not to be written in: said when it is
	}
	defer os.RemoveAll(dir)
	o.Output, o.final = filepath.Join(dir, filepath.Base(final)), final
	if err := Convert(ctx, o); err != nil {
		return err
	}
	if _, err := os.Stat(o.Output); err != nil {
		return nil // nothing written (-lint only)
	}
	return os.Rename(o.Output, final)
}

// atomicOutput tells whether o's output is a file convertAtomic writes.
func atomicOutput(o Options) bool {
	out := o.Output
	switch {
	case out == "" || out == "-" || isBundleOutput(out) || o.KeepLoose:
		return false
	case strings.EqualFold(filepath.Ext(out), ".fadein") || o.To == formatFadeIn:
		return false
	case o.Input != "" && o.Input != "-" && sameFile(o.Input, out):
		return false
	}
	if st, err := os.Lstat(out); err == nil && !st.Mode().IsRegular() {
		return false // a folder, a link, a device
	}
	return true
}

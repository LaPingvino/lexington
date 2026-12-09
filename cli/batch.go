package cli

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/LaPingvino/lexington/bundle"
	"github.com/LaPingvino/lexington/internal"
	"github.com/LaPingvino/lexington/osf"
	"github.com/LaPingvino/lexington/pdfin"
	"github.com/LaPingvino/lexington/rules"
)

// Many files at once, for an archive (a folder of old Final Draft
// scripts into Fountain): -i a folder (-r its subfolders too), a glob
// ('old/*.fdr', 'old/**/*.fdr'), given more than once, or IN... OUT; -o a
// folder, or a pattern of ImageMagick's escapes (%d %t %e %f %%). Every
// file Lexington can read is converted with the same options, the rest
// skipped; an output that is there is kept without -force; one file's
// failure stops no other; a summary says what became of each.

// BatchResult is what became of one input of a batch.
type BatchResult struct {
	Input, Output string
	// Encoding is the codepage the input's text was in, where its reader
	// knows it (Final Draft 5–7's: Mac Roman or Windows-1252).
	Encoding string
	// Note is what the summary says of it besides: why its name is not
	// the plain one.
	Note string
	Err  error
}

// Summary is what a batch did: the files converted, the files skipped
// (Unknown: not a format Lexington reads; Exists: the output is there and
// -force was not given) and the files that failed.
type Summary struct {
	Converted, Unknown, Exists, Failed []BatchResult
}

// Total is the number of files the batch looked at.
func (s *Summary) Total() int {
	return len(s.Converted) + len(s.Unknown) + len(s.Exists) + len(s.Failed)
}

// Print writes the summary: a line a file, then the counts.
func (s *Summary) Print(w io.Writer) {
	for _, r := range s.Converted {
		enc := ""
		if r.Encoding != "" {
			enc = " (" + r.Encoding + ")"
		}
		note := ""
		if r.Note != "" {
			note = "; " + r.Note
		}
		fmt.Fprintf(w, "converted  %s -> %s%s%s\n", r.Input, r.Output, enc, note)
	}
	for _, r := range s.Unknown {
		fmt.Fprintf(w, "skipped    %s: not a format Lexington reads\n", r.Input)
	}
	for _, r := range s.Exists {
		fmt.Fprintf(w, "skipped    %s: %s is there already (-force overwrites it)\n", r.Input, r.Output)
	}
	for _, r := range s.Failed {
		fmt.Fprintf(w, "failed     %s: %v\n", r.Input, r.Err)
	}
	fmt.Fprintf(w, "%d converted, %d skipped (%d not a format Lexington reads, %d there already), %d failed\n",
		len(s.Converted), len(s.Unknown)+len(s.Exists), len(s.Unknown), len(s.Exists), len(s.Failed))
}

// isBatch tells whether o asks for many files at once: several inputs, a
// glob, a folder that is no bundle (but not with a plain file as -o: a
// folder bundle's text, as before), or an output pattern.
func isBatch(o Options) bool {
	if len(o.inputs) > 1 {
		return true
	}
	in := o.Input
	if in == "" || in == "-" {
		return false
	}
	if hasEscape(o.Output) || outputFolder(o.Output) {
		return true
	}
	st, err := os.Stat(in)
	if err != nil {
		return hasMeta(in)
	}
	return st.IsDir() && !bundle.Is(in) && !osf.IsFadeIn(in) && !plainFileOutput(o.Output)
}

// plainFileOutput tells whether an output names one file: not standard
// output, no folder that is there, nor one by its trailing slash, with
// an extension.
func plainFileOutput(out string) bool {
	if out == "" || out == "-" || strings.HasSuffix(out, "/") || strings.HasSuffix(out, string(filepath.Separator)) {
		return false
	}
	if st, err := os.Stat(out); err == nil && st.IsDir() {
		return false
	}
	return filepath.Ext(out) != ""
}

// outputFolder tells whether an output is a folder, not a bundle's: one
// that is there, or a name ending in a slash (a file into it, as the
// shell's glob of one match gives).
func outputFolder(out string) bool {
	if out == "" || out == "-" || isUnit(out) {
		return false
	}
	if strings.HasSuffix(out, "/") || strings.HasSuffix(out, string(filepath.Separator)) {
		return true
	}
	st, err := os.Stat(out)
	return err == nil && st.IsDir()
}

// hasMeta tells whether a name is a glob.
func hasMeta(s string) bool { return strings.ContainsAny(s, "*?[") }

// hasEscape tells whether an output is a pattern: it has one of
// ImageMagick's escapes, %d, %t, %e, %f or %%.
func hasEscape(s string) bool {
	for i := 0; i+1 < len(s); i++ {
		if s[i] == '%' && strings.IndexByte("dtef%", s[i+1]) >= 0 {
			return true
		}
	}
	return false
}

// expandPattern is the output pattern for the input at p: %d its folder,
// %t its name without its extension, %e the extension (no dot), %f its
// name, %% a %.
func expandPattern(pattern, p string) (string, error) {
	p = strings.TrimRight(p, `/\`)
	base := filepath.Base(p)
	ext := filepath.Ext(base)
	var b strings.Builder
	for i := 0; i < len(pattern); i++ {
		c := pattern[i]
		if c != '%' {
			b.WriteByte(c)
			continue
		}
		if i+1 == len(pattern) {
			return "", fmt.Errorf("-o %s: a %% at the end; write %%%% for a %% itself", pattern)
		}
		i++
		switch pattern[i] {
		case 'd':
			b.WriteString(filepath.Dir(p))
		case 't':
			b.WriteString(strings.TrimSuffix(base, ext))
		case 'e':
			b.WriteString(strings.TrimPrefix(ext, "."))
		case 'f':
			b.WriteString(base)
		case '%':
			b.WriteByte('%')
		default:
			return "", fmt.Errorf("-o %s: no escape %%%c; use %%d, %%t, %%e, %%f or %%%%", pattern, pattern[i])
		}
	}
	return filepath.FromSlash(b.String()), nil
}

// batchItem is an input of a batch: its path, and its path relative to
// the folder or the glob's fixed start it was found in (its name for a
// file given by name), which a folder output mirrors.
type batchItem struct {
	path, rel string
}

// RunBatch converts many files as o asks (isBatch): every input file in
// a format Lexington reads, each with o's options. An error is for the
// whole: the command line's (no -o, an output pattern's bad escape); a
// file's own is in the summary.
func RunBatch(ctx context.Context, o Options) (*Summary, error) {
	if o.ConfigFile == "" {
		o.ConfigFile = rules.DefaultConfigName
	}
	inputs := o.inputs
	if len(inputs) == 0 {
		inputs = []string{o.Input}
	}
	if o.DryRun {
		return dryRunBatch(ctx, o, inputs)
	}
	pattern := hasEscape(o.Output)
	switch {
	case o.Output == "" || o.Output == "-":
		return nil, errors.New("many inputs need -o: a folder, or a pattern ('out/%t.fountain')")
	case pattern:
		if _, err := expandPattern(o.Output, "x.y"); err != nil {
			return nil, err
		}
	case o.LockPages:
		return nil, errors.New("-lockpages with many inputs: give -o as a pattern ('out/%t.lock')")
	case o.To == "" && !writesTable(o):
		return nil, fmt.Errorf("-o %s is a folder: give the format with -to (%s), or a pattern ('%s')",
			o.Output, formatKeys(false), filepath.Join(o.Output, "%t.fountain"))
	}
	if o.To != "" {
		if _, ok := FormatFor(o.To); !ok {
			return nil, fmt.Errorf("%s is not a supported output type; choose from %s, or with other programs %s",
				o.To, formatKeys(false), formatKeys(true))
		}
	}
	for _, in := range inputs {
		if in == "" || in == "-" {
			return nil, errors.New("standard input (-) cannot be one of many inputs")
		}
	}
	outDir := ""
	if !pattern {
		outDir, _ = filepath.Abs(o.Output)
	}
	sum := &Summary{}
	conf := confOf(o)
	var items []batchItem
	for _, in := range inputs {
		found, err := collect(in, o.recursive, outDir)
		if err != nil {
			sum.Failed = append(sum.Failed, BatchResult{Input: in, Err: err})
		}
		items = append(items, found...)
	}
	items = dedupItems(items)

	type job struct {
		item     batchItem
		out, to  string
		absOut   string
		absInput string
		note     string
	}
	var jobs []job
	for _, it := range items {
		if !readable(o, conf, it.path) {
			sum.Unknown = append(sum.Unknown, BatchResult{Input: it.path})
			continue
		}
		out, to, err := batchOutput(o, it)
		if err != nil {
			sum.Failed = append(sum.Failed, BatchResult{Input: it.path, Err: err})
			continue
		}
		absOut, _ := filepath.Abs(out)
		absIn, _ := filepath.Abs(it.path)
		jobs = append(jobs, job{item: it, out: out, to: to, absOut: absOut, absInput: absIn})
	}
	outputs := func() map[string][]string {
		byOut := map[string][]string{}
		for _, j := range jobs {
			byOut[j.absOut] = append(byOut[j.absOut], j.item.path)
		}
		return byOut
	}
	byOut := outputs()
	if !pattern {
		// into a folder, two inputs onto one name (Film.fdr, Film.fdt):
		// those keep their extension in it, Film.fdr.fountain
		for i, j := range jobs {
			if len(byOut[j.absOut]) < 2 {
				continue
			}
			name := filepath.Base(strings.TrimRight(j.item.path, `/\`))
			out := filepath.Join(filepath.Dir(j.out), name+filepath.Ext(j.out))
			jobs[i].out, jobs[i].note = out, "named with its extension: another input has its name"
			jobs[i].absOut, _ = filepath.Abs(out)
		}
		byOut = outputs()
	}
	// two inputs onto one output still (a pattern's names): neither is written
	for _, j := range jobs {
		res := BatchResult{Input: j.item.path, Output: j.out, Note: j.note}
		if others := byOut[j.absOut]; len(others) > 1 {
			res.Err = fmt.Errorf("%s would be the output of %s too; give a pattern that tells them apart ('%%t.%%e.fountain')",
				j.out, strings.Join(slices.DeleteFunc(slices.Clone(others), func(s string) bool { return s == j.item.path }), ", "))
			sum.Failed = append(sum.Failed, res)
			continue
		}
		if j.absOut == j.absInput || bundle.SameFile(j.item.path, j.out) {
			res.Err = fmt.Errorf("its output %s is the input itself", j.out)
			sum.Failed = append(sum.Failed, res)
			continue
		}
		if _, err := os.Lstat(j.out); err == nil && !o.force {
			sum.Exists = append(sum.Exists, res)
			continue
		}
		if err := ctx.Err(); err != nil {
			res.Err = err
			sum.Failed = append(sum.Failed, res)
			continue
		}
		if err := os.MkdirAll(filepath.Dir(j.out), 0o755); err != nil {
			res.Err = err
			sum.Failed = append(sum.Failed, res)
			continue
		}
		fo := o
		fo.inputs = nil
		fo.Input, fo.Output, fo.To = j.item.path, j.out, j.to
		fo.encoding = &res.Encoding
		if err := convertAtomic(ctx, fo); err != nil {
			res.Err = err
			sum.Failed = append(sum.Failed, res)
			continue
		}
		sum.Converted = append(sum.Converted, res)
	}
	for _, l := range [][]BatchResult{sum.Converted, sum.Unknown, sum.Exists, sum.Failed} {
		slices.SortStableFunc(l, func(a, b BatchResult) int { return cmp.Compare(a.Input, b.Input) })
	}
	return sum, nil
}

// batchOutput is the output an input of a batch is written to, and its
// format: by the pattern, else in the output folder under the input's
// name with the format's extension; the format -to's, else the output's
// extension's.
func batchOutput(o Options, it batchItem) (out, to string, err error) {
	if hasEscape(o.Output) {
		if out, err = expandPattern(o.Output, it.path); err != nil {
			return "", "", err
		}
	} else {
		ext := "csv" // -report's, -pages'
		if f, ok := FormatFor(o.To); ok && (!writesTable(o) || o.Report != "" && f.Key == internal.FormatHTML) {
			ext = f.Extension()
		}
		name := filepath.Base(strings.TrimRight(it.path, `/\`))
		name = strings.TrimSuffix(name, filepath.Ext(name))
		out = filepath.Join(o.Output, filepath.Dir(it.rel), name+"."+ext)
	}
	if o.To != "" || writesTable(o) || o.LockPages || bundle.Is(out) {
		return out, o.To, nil
	}
	ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(out), "."))
	if f, ok := FormatFor(ext); ok {
		return out, f.Key, nil
	}
	for _, f := range Formats {
		if f.Extension() == ext {
			return out, f.Key, nil
		}
	}
	return "", "", fmt.Errorf("%s: no output format by its extension; give one with -to", out)
}

// readable tells whether Lexington reads the file at p: -from says it
// does, or its name (a format's extension, a bundle's, a language's own),
// else its content (a web page or a laid-out .txt by what it holds).
func readable(o Options, conf rules.TOMLConf, p string) bool {
	if inputKey(o.From) {
		return true
	}
	if f, ok := InputFor(p); ok && f.Key != formatText {
		return true
	}
	if bundle.Is(p) || osf.IsFadeIn(p) {
		return true
	}
	if _, ok := conf.ExtensionLanguage(filepath.Base(p)); ok {
		return true
	}
	data, err := os.ReadFile(p)
	if err != nil {
		return false
	}
	// a page or a .txt only when it holds a script to read: a script
	// archive's page, a typescript; not any web page or text, nor the
	// HTML Lexington exported (a second run over the folder would read
	// its own outputs back)
	switch k := Sniff(data); k {
	case "":
		return pdfin.LaidOut(data)
	case formatText:
		return pdfin.ScriptHTML(data)
	}
	return true
}

// dedupItems is the items each once (an input given twice, or found by
// two globs), in order.
func dedupItems(items []batchItem) []batchItem {
	seen := map[string]bool{}
	var out []batchItem
	for _, it := range items {
		abs, err := filepath.Abs(it.path)
		if err != nil {
			abs = it.path
		}
		if !seen[abs] {
			seen[abs] = true
			out = append(out, it)
		}
	}
	return out
}

// isUnit tells whether a folder is one input: a bundle's or a Fade In
// document's.
func isUnit(p string) bool { return bundle.Is(p) || osf.IsFadeIn(p) }

// collect is the files an input names: a file (or a bundle) itself, a
// folder's files (recursive: its subfolders' too), a glob's matches.
// Hidden files and folders are left out of a folder, and so is outDir
// (the output folder, when it is inside).
func collect(in string, recursive bool, outDir string) ([]batchItem, error) {
	st, err := os.Stat(in)
	switch {
	case err == nil && (!st.IsDir() || isUnit(in)):
		return []batchItem{{path: in, rel: filepath.Base(strings.TrimRight(in, `/\`))}}, nil
	case err == nil:
		return walkFolder(in, recursive, outDir)
	case hasMeta(in):
		items, err := glob(in, outDir)
		if err == nil && len(items) == 0 {
			err = fmt.Errorf("no file matches %s", in)
		}
		return items, err
	}
	return nil, err
}

// walkFolder is a folder's files, and its subfolders' with recursive.
func walkFolder(dir string, recursive bool, outDir string) ([]batchItem, error) {
	var items []batchItem
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if p == dir {
			return nil
		}
		hidden := strings.HasPrefix(d.Name(), ".")
		rel, _ := filepath.Rel(dir, p)
		if d.IsDir() {
			switch {
			case hidden || isOutDir(p, outDir):
				return filepath.SkipDir
			case isUnit(p):
				items = append(items, batchItem{path: p, rel: rel})
				return filepath.SkipDir
			case !recursive:
				return filepath.SkipDir
			}
			return nil
		}
		if !hidden && d.Type().IsRegular() {
			items = append(items, batchItem{path: p, rel: rel})
		}
		return nil
	})
	return items, err
}

func isOutDir(p, outDir string) bool {
	if outDir == "" {
		return false
	}
	abs, err := filepath.Abs(p)
	return err == nil && abs == outDir
}

// glob is the files a pattern matches: each part between slashes as
// path.Match has it (* not across a slash), ** any number of folders
// (none too). The folders before the first part with a wildcard are where
// it looks; what is under them is the items' rel.
func glob(pattern, outDir string) ([]batchItem, error) {
	slashed := filepath.ToSlash(pattern)
	parts := strings.Split(slashed, "/")
	fixed := 0
	for fixed < len(parts) && !hasMeta(parts[fixed]) {
		fixed++
	}
	root := strings.Join(parts[:fixed], "/")
	switch {
	case root == "" && strings.HasPrefix(slashed, "/"):
		root = "/"
	case root == "":
		root = "."
	}
	pat := slices.DeleteFunc(slices.Clone(parts[fixed:]), func(s string) bool { return s == "" })
	for _, p := range pat {
		if _, err := path.Match(p, ""); err != nil {
			return nil, fmt.Errorf("%s: %w", pattern, err)
		}
	}
	deep := slices.Contains(pat, "**")
	dotted := slices.ContainsFunc(pat, func(p string) bool { return strings.HasPrefix(p, ".") }) // hidden files asked for
	root = filepath.FromSlash(root)
	var items []batchItem
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if p == root {
			return nil
		}
		rel, _ := filepath.Rel(root, p)
		segs := strings.Split(filepath.ToSlash(rel), "/")
		name := d.Name()
		hidden := strings.HasPrefix(name, ".") && !dotted
		if d.IsDir() {
			if hidden || isOutDir(p, outDir) {
				return filepath.SkipDir
			}
			if isUnit(p) {
				if matchParts(pat, segs) {
					items = append(items, batchItem{path: p, rel: rel})
				}
				return filepath.SkipDir
			}
			if !deep && len(segs) >= len(pat) {
				return filepath.SkipDir
			}
			return nil
		}
		if !hidden && d.Type().IsRegular() && matchParts(pat, segs) {
			items = append(items, batchItem{path: p, rel: rel})
		}
		return nil
	})
	return items, err
}

// matchParts tells whether a path's parts match a pattern's (glob).
func matchParts(pat, segs []string) bool {
	if len(pat) == 0 {
		return len(segs) == 0
	}
	if pat[0] == "**" {
		for i := 0; i <= len(segs); i++ {
			if matchParts(pat[1:], segs[i:]) {
				return true
			}
		}
		return false
	}
	if len(segs) == 0 {
		return false
	}
	ok, _ := path.Match(pat[0], segs[0])
	return ok && matchParts(pat[1:], segs[1:])
}

// dryRunBatch is -dryrun over many inputs: each one's report of what its
// corrections would change, nothing written (no -o needed).
func dryRunBatch(ctx context.Context, o Options, inputs []string) (*Summary, error) {
	if !fixing(o) && o.Renumber == "" {
		return nil, errors.New("-dryrun over many inputs is for -fix, -fixes and -renumber")
	}
	sum := &Summary{}
	conf := confOf(o)
	var items []batchItem
	for _, in := range inputs {
		if in == "" || in == "-" {
			return nil, errors.New("standard input (-) cannot be one of many inputs")
		}
		found, err := collect(in, o.recursive, "")
		if err != nil {
			sum.Failed = append(sum.Failed, BatchResult{Input: in, Err: err})
		}
		items = append(items, found...)
	}
	for _, it := range dedupItems(items) {
		res := BatchResult{Input: it.path, Output: "nothing written (-dryrun)"}
		if !readable(o, conf, it.path) {
			sum.Unknown = append(sum.Unknown, res)
			continue
		}
		fo := o
		fo.inputs = nil
		fo.Input, fo.Output = it.path, "-"
		if err := ctx.Err(); err != nil {
			res.Err = err
		} else {
			res.Err = Convert(ctx, fo)
		}
		if res.Err != nil {
			sum.Failed = append(sum.Failed, res)
			continue
		}
		sum.Converted = append(sum.Converted, res)
	}
	return sum, nil
}

// writesTable tells whether a run writes a table (-report, -pages) in
// place of the script.
func writesTable(o Options) bool { return o.Report != "" || o.ListPages }

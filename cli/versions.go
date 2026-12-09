package cli

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/LaPingvino/lexington/bundle"
	"github.com/LaPingvino/lexington/fountain"
	"github.com/LaPingvino/lexington/internal"
	"github.com/LaPingvino/lexington/scriptdiff"
	"github.com/LaPingvino/lexington/versions"
)

// A bundle's versions (Accolade's Versions view, the versions package):
// -versions lists them; -atversion reads one as the input, to be
// written as any input is (a companion document's with -document);
// -compare A,B compares two (now: the bundle's text as it is), word by
// word, -perline line by line, -summary in counts; -saveversion keeps
// the bundle's text as a version; -importversion keeps a file from
// someone else as one (-versionfrom who); -merge takes a copy edited
// elsewhere into the bundle's text, against the version it was made
// from (-dryrun lists the changes, -conflicts says what happens where
// both changed the same place).

// nowName names the bundle's text as it is now, among the versions.
const nowName = "now"

// The choices of -conflicts.
const (
	conflictsRefuse = "refuse"
	conflictsOurs   = "ours"
	conflictsTheirs = "theirs"
	conflictsNotes  = "notes"
)

// bundleStore is a bundle as the versions' store.
type bundleStore struct{ b *bundle.Bundle }

func (s bundleStore) ReadExtra(rel string) ([]byte, error) { return s.b.ReadFile(rel) }
func (s bundleStore) Names() []string                      { return s.b.Files }

// versionsAsked tells whether o asks something of a bundle's versions.
func versionsAsked(o Options) bool {
	return o.Versions || o.AtVersion != "" || o.Document != "" || o.Compare != "" || o.SaveVersion != "" ||
		o.ImportVersion != "" || o.Merge != ""
}

// versionsCommand does what o asks of src's versions. export is true
// when o now reads a version (or a document) as its input: the run goes
// on, converting it.
func versionsCommand(ctx context.Context, o *Options, src *bundle.Bundle) (export bool, err error) {
	if src == nil {
		return false, fmt.Errorf("%s is no bundle: versions are kept in an .accolade (or a bundle folder)", o.Input)
	}
	asked := 0
	for _, on := range []bool{o.Versions, o.Compare != "", o.SaveVersion != "", o.ImportVersion != "", o.Merge != "",
		o.AtVersion != ""} {
		if on {
			asked++
		}
	}
	if asked > 1 {
		return false, errors.New("one of -versions, -atversion, -compare, -saveversion, -importversion, -merge at a time")
	}
	if o.DryRun && o.Merge == "" {
		return false, errors.New("-dryrun with the versions is for -merge")
	}
	r := bundleStore{src}
	h, err := versions.Read(r)
	if err != nil {
		return false, err
	}
	switch {
	case o.Versions:
		return false, listVersions(*o, h)
	case o.Compare != "":
		return false, compareVersions(*o, src, h)
	case o.SaveVersion != "" && o.Document != "":
		return false, errors.New("a document's versions are kept with -importversion FILE -document NAME")
	case o.SaveVersion != "":
		return false, saveVersion(*o, src)
	case o.ImportVersion != "":
		return false, importVersion(ctx, *o, src, h)
	case o.Merge != "":
		return false, mergeCopy(ctx, *o, src, h)
	}
	return true, exportVersion(o, src, h)
}

// documentOf is the id of the document -document names ("" the script).
func documentOf(h *versions.History, name string) (string, error) {
	if name == "" {
		return "", nil
	}
	id, ok := h.DocumentNamed(name)
	if !ok {
		var names []string
		for _, d := range h.DocumentIDs() {
			names = append(names, h.DocName(d))
		}
		if len(names) == 0 {
			return "", fmt.Errorf("no document %q beside the script: it has none", name)
		}
		return "", fmt.Errorf("no document %q beside the script: %s", name, strings.Join(names, ", "))
	}
	return id, nil
}

// pickVersion is the version sel names among doc's versions ("" the
// script's): its number in -versions' list, its id, or its name (any
// case; the newest of that name).
func pickVersion(h *versions.History, doc, sel string) (versions.Version, error) {
	vs := h.OrderedOf(doc)
	if n, err := strconv.Atoi(sel); err == nil {
		if n < 1 || n > len(vs) {
			return versions.Version{}, fmt.Errorf("no version %d: there are %d", n, len(vs))
		}
		return vs[n-1], nil
	}
	for _, d := range vs {
		if d.ID == sel {
			return d, nil
		}
	}
	for i := len(vs) - 1; i >= 0; i-- {
		if strings.EqualFold(vs[i].Name, sel) {
			return vs[i], nil
		}
	}
	return versions.Version{}, fmt.Errorf("no version %q (-versions lists them)", sel)
}

// listVersions writes the versions, the script's and then each
// document's: number, name, kind, from, line, date, colour, id.
func listVersions(o Options, h *versions.History) error {
	var b bytes.Buffer
	tw := tabwriter.NewWriter(&b, 0, 0, 2, ' ', 0)
	docs := append([]string{""}, h.DocumentIDs()...)
	for di, doc := range docs {
		vs := h.OrderedOf(doc)
		if doc != "" {
			if di > 0 {
				fmt.Fprintln(tw)
			}
			fmt.Fprintf(tw, "Document: %s\n", h.DocName(doc))
		} else if len(vs) == 0 {
			fmt.Fprintln(tw, "No versions of the script.")
			continue
		}
		fmt.Fprintln(tw, "#\tName\tKind\tFrom\tLine\tDate\tColour\tID")
		for i, d := range vs {
			mark := ""
			if doc == "" && d.ID == h.Head {
				mark = " *"
			}
			fmt.Fprintf(tw, "%d%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\n", i+1, mark, d.Name, versions.KindName(d), d.From,
				h.LineName(d.Line), d.Date.Local().Format("2006-01-02 15:04"), d.Colour, d.ID)
		}
	}
	if h.Head != "" {
		fmt.Fprintln(tw, "\n* the version the script continues from")
	}
	if err := tw.Flush(); err != nil {
		return err
	}
	return writeOutputText(o, b.String())
}

// exportVersion makes the version (or the document) o names o's input.
func exportVersion(o *Options, src *bundle.Bundle, h *versions.History) error {
	doc, err := documentOf(h, o.Document)
	if err != nil {
		return err
	}
	var d versions.Version
	if o.AtVersion == "" { // a document as it is now: its newest
		var ok bool
		if d, ok = h.LatestOf(doc); !ok {
			return fmt.Errorf("the document %q has no versions", o.Document)
		}
	} else if d, err = pickVersion(h, doc, o.AtVersion); err != nil {
		return err
	}
	text, err := src.ReadFile(d.Text)
	if err != nil {
		return fmt.Errorf("version %s: %w", d.ID, err)
	}
	o.in = text
	o.Input = strings.TrimSuffix(filepath.Base(src.Path), filepath.Ext(src.Path)) + "-" + d.ID + filepath.Ext(d.Text)
	if isMarkdownName(d.Text) {
		o.From = formatMarkdown
	} else {
		o.From = internal.FormatFountain
	}
	return nil
}

// versionText is the text sel names: "now" the bundle's, else a version
// of the script (or of the document doc).
func versionText(src *bundle.Bundle, h *versions.History, doc, sel string) (name, text string, err error) {
	if strings.EqualFold(sel, nowName) && doc == "" {
		data, rerr := src.ReadText()
		return nowName, string(data), rerr
	}
	d, err := pickVersion(h, doc, sel)
	if err != nil {
		return "", "", err
	}
	data, err := src.ReadFile(d.Text)
	return d.Name, string(data), err
}

// headingOf tells a scene's heading: in a Markdown text a # heading,
// else as the script's language has them (a section too).
func headingOf(o Options, markdown bool) func(string) bool {
	if markdown {
		return func(l string) bool { return strings.HasPrefix(l, "#") }
	}
	lang := confOf(o).Language(o.SceneIn)
	return func(l string) bool { return lang.IsHeading(l) || strings.HasPrefix(l, "# ") }
}

// compareVersions writes how two versions differ: -compare A,B (A
// alone: A with the text now).
func compareVersions(o Options, src *bundle.Bundle, h *versions.History) error {
	a, b, _ := strings.Cut(o.Compare, ",")
	a, b = strings.TrimSpace(a), strings.TrimSpace(b)
	if b == "" {
		b = nowName
	}
	doc, err := documentOf(h, o.Document)
	if err != nil {
		return err
	}
	an, at, err := versionText(src, h, doc, a)
	if err != nil {
		return err
	}
	bn, bt, err := versionText(src, h, doc, b)
	if err != nil {
		return err
	}
	markdown := doc != "" || src.Markdown()
	var out strings.Builder
	fmt.Fprintf(&out, "--- %s\n+++ %s\n", an, bn)
	switch {
	case o.PerLine:
		perLine(&out, at, bt)
	default:
		heading := headingOf(o, markdown)
		if !markdown {
			at, bt = at[:bodyEnd(at)], bt[:bodyEnd(bt)]
		}
		rows := scriptdiff.Diff(scriptdiff.Split(at, heading), scriptdiff.Split(bt, heading))
		if o.Summary {
			summarize(&out, rows)
		} else {
			wordDiff(&out, rows)
		}
	}
	return writeOutputText(o, out.String())
}

// bodyEnd is where a script proper ends: before Accolade's end blocks.
func bodyEnd(text string) int {
	_, body := fountain.EndBlocks(text)
	return body
}

// wordDiff writes the changed elements, their words marked: [-cut-]
// {+added+}; an element cut whole "- ", one added "+ ", each scene's
// heading before its changes.
func wordDiff(w io.Writer, rows []scriptdiff.Row) {
	for _, sc := range scriptdiff.Group(rows) {
		if !sc.Changed {
			continue
		}
		fmt.Fprintf(w, "\n@@ %s\n", cmpOr(sc.Heading, "(before the first scene)"))
		for _, r := range sc.Rows {
			switch r.Kind {
			case scriptdiff.Removed:
				fmt.Fprintln(w, prefixLines("- ", r.Old))
			case scriptdiff.Added:
				fmt.Fprintln(w, prefixLines("+ ", r.New))
			case scriptdiff.Changed:
				ws := r.Words
				if ws == nil {
					ws = scriptdiff.Words(r.Old, r.New)
				}
				fmt.Fprintln(w, prefixLines("~ ", markWords(ws)))
			}
		}
	}
}

// markWords is words as one text: [-cut-] {+added+}.
func markWords(ws []scriptdiff.Word) string {
	var b strings.Builder
	for _, x := range ws {
		switch x.Kind {
		case scriptdiff.Removed:
			b.WriteString("[-" + x.Text + "-]")
		case scriptdiff.Added:
			b.WriteString("{+" + x.Text + "+}")
		default:
			b.WriteString(x.Text)
		}
	}
	return b.String()
}

// prefixLines is text with p before each of its lines.
func prefixLines(p, text string) string {
	return p + strings.ReplaceAll(text, "\n", "\n"+p)
}

// perLine writes the lines that differ, as diff does: "-" the old's,
// "+" the new's.
func perLine(w io.Writer, a, b string) {
	al, bl := strings.Split(a, "\n"), strings.Split(b, "\n")
	i, j := 0, 0
	for _, k := range scriptdiff.Lines(al, bl) {
		switch k {
		case scriptdiff.Removed:
			fmt.Fprintf(w, "-%s\n", al[i])
			i++
		case scriptdiff.Added:
			fmt.Fprintf(w, "+%s\n", bl[j])
			j++
		default:
			i, j = i+1, j+1
		}
	}
}

// summarize writes how much changed, and in which scenes.
func summarize(w io.Writer, rows []scriptdiff.Row) {
	removed, added, changed := scriptdiff.Count(rows)
	fmt.Fprintf(w, "%d changed, %d cut, %d added\n", changed, removed, added)
	for _, sc := range scriptdiff.Group(rows) {
		n := 0
		for _, r := range sc.Rows {
			if r.Kind != scriptdiff.Same {
				n++
			}
		}
		if n > 0 {
			fmt.Fprintf(w, "%4d  %s\n", n, cmpOr(sc.Heading, "(before the first scene)"))
		}
	}
}

// writeStore writes files into src (and leaves gone out), in its place.
func writeStore(src *bundle.Bundle, files []bundle.File) error {
	_, err := bundle.Write(src, src.Path, bundle.Auto, files, nil)
	return err
}

// saveVersion keeps the bundle's text as a version named o.SaveVersion
// (not if a version holds it already).
func saveVersion(o Options, src *bundle.Bundle) error {
	text, err := src.ReadText()
	if err != nil {
		return err
	}
	d, files, ok, err := versions.NewAs(bundleStore{src}, versions.Version{Name: o.SaveVersion, Kind: versions.KindDraft},
		text, versions.Ext(src.Markdown()), nil, time.Now(), true)
	if err != nil {
		return err
	}
	if !ok {
		fmt.Fprintln(os.Stderr, "a version holds this text already: nothing kept")
		return nil
	}
	if err := writeStore(src, files); err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "kept as version %q (%s)\n", d.Name, d.ID)
	return nil
}

// The extensions of plain text: a script that is read as it is (Fountain,
// its text kept whole), a copy that loses nothing of it.
const (
	extText     = ".txt"
	extFountain = ".fountain"
	extSPMD     = ".spmd"
)

var (
	textExts     = []string{extFountain, extSPMD, extText}
	losslessExts = []string{extFountain, extSPMD, extText, ".highland", ".accolade", ".textbundle", ".textpack"}
)

// copyText is a file read as the bundle's text is kept: Markdown as it
// is (a document read into Markdown), a script as Fountain.
func copyText(ctx context.Context, o Options, path string, markdown bool) (string, error) {
	if isBundleInput(path) {
		b, err := bundle.Read(path)
		if err != nil {
			return "", err
		}
		data, err := b.ReadText()
		return string(data), err
	}
	ext := strings.ToLower(filepath.Ext(path))
	if markdown || slices.Contains(textExts, ext) { // as it is; a document read into Markdown
		po := o
		po.Input, po.in, po.From, po.To = path, nil, formatMarkdown, formatMarkdown
		if markdown && !isMarkdownName(path) && ext != extText {
			po.From = ""
		}
		return proseText(ctx, po)
	}
	ro := Options{ConfigFile: o.ConfigFile, Conf: o.Conf, SceneIn: o.SceneIn, OCR: o.OCR, FormatDir: o.FormatDir}
	s, err := ReadScreenplay(ctx, path, ro)
	if err != nil {
		return "", err
	}
	conf := confOf(ro)
	lang := conf.Language(o.SceneIn)
	var b bytes.Buffer
	if err := (&fountain.FountainWriter{SceneConfig: conf.Scenes(o.SceneIn), Language: &lang}).Write(&b, s); err != nil {
		return "", err
	}
	return b.String(), nil
}

// readVersion reads the version text of r.
func readVersion(r versions.Reader) func(versions.Version) (string, bool) {
	return func(d versions.Version) (string, bool) {
		data, err := r.ReadExtra(d.Text)
		return string(data), err == nil
	}
}

// importVersion keeps a file from someone else as a version: theirs, on
// a line of their own, based on the version it resembles most (of the
// document -document names, a document of that name made if it is new).
func importVersion(ctx context.Context, o Options, src *bundle.Bundle, h *versions.History) error {
	markdown := src.Markdown() || o.Document != ""
	text, err := copyText(ctx, o, o.ImportVersion, markdown)
	if err != nil {
		return err
	}
	f := &versions.Received{Name: filepath.Base(o.ImportVersion), Text: text}
	if st, serr := os.Stat(o.ImportVersion); serr == nil {
		f.Date = st.ModTime()
	}
	from := cmpOr(strings.TrimSpace(o.VersionFrom), "someone else")
	p := versions.Plan{From: from, Files: []*versions.Received{f}, Ext: versions.Ext(markdown)}
	if o.Document != "" {
		p.DocName, p.Ext = o.Document, versions.DocExt
		if strings.EqualFold(from, "me") {
			p.From = versions.Me
		}
	} else {
		now, rerr := src.ReadText()
		if rerr != nil {
			return rerr
		}
		r := bundleStore{src}
		heading := headingOf(o, markdown)
		p.Base = h.GuessBase(readVersion(r), string(now), text,
			versions.MergeOptions(text, false, markdown, heading, bodyEnd))
	}
	ds, files, err := versions.ImportReceived(bundleStore{src}, p, time.Now())
	if err != nil {
		return err
	}
	if err := writeStore(src, files); err != nil {
		return err
	}
	for _, d := range ds {
		based := ""
		if len(d.Parents) > 0 {
			if b, ok := h.ByID(d.Parents[0]); ok {
				based = ", based on " + b.Name
			}
		}
		fmt.Fprintf(os.Stderr, "kept %s as version %q (%s) from %s%s\n", f.Name, d.Name, d.ID, d.From, based)
	}
	return nil
}

// mergeCopy takes the changes of a copy edited elsewhere (o.Merge) into
// the bundle's text: compared three ways with the version it was most
// likely made from. Their changes are taken; where both changed the
// same place, -conflicts says: refuse (the default: nothing written,
// the conflicts listed), ours, theirs, or notes (ours kept, theirs in a
// note beside it). The text as it was and as merged are kept as
// versions. -dryrun lists the changes and writes nothing.
func mergeCopy(ctx context.Context, o Options, src *bundle.Bundle, h *versions.History) error {
	conflicts := cmpOr(o.Conflicts, conflictsRefuse)
	if !slices.Contains([]string{conflictsRefuse, conflictsOurs, conflictsTheirs, conflictsNotes}, conflicts) {
		return fmt.Errorf("-conflicts %s: refuse, ours, theirs or notes", o.Conflicts)
	}
	markdown := src.Markdown()
	theirs, err := copyText(ctx, o, o.Merge, markdown)
	if err != nil {
		return err
	}
	data, err := src.ReadText()
	if err != nil {
		return err
	}
	ours := string(data)
	lossy := !markdown && !slices.Contains(losslessExts, strings.ToLower(filepath.Ext(o.Merge)))
	opts := versions.MergeOptions(theirs, lossy, markdown, headingOf(o, markdown), bodyEnd)
	baseID, base, baseName := mergeBase(src, h, theirs, ours, opts)
	name := filepath.Base(o.Merge)
	ms := versions.NewMergeState(name, baseID, "", baseID, base, ours, theirs, lossy, opts)
	ms.TakeAll()
	clash := chooseConflicts(ms, conflicts, name, markdown)
	var out strings.Builder
	fmt.Fprintf(&out, "Merging %s, made from %s: %s\n", name, baseName, ms.Summary())
	listChanges(&out, ms)
	if o.DryRun || conflicts == conflictsRefuse && len(clash) > 0 {
		if o.DryRun {
			return writeOutputText(o, out.String())
		}
		fmt.Fprint(os.Stderr, out.String()) // the output is not written: the run fails
		return fmt.Errorf("%s (you changed it too): nothing merged; "+
			"-conflicts ours, theirs or notes says what to do with them", plural(len(clash), "conflict", "conflicts"))
	}
	after, _, _, err := ms.Apply(ours)
	if errors.Is(err, versions.ErrNothingTaken) {
		fmt.Fprintln(os.Stderr, out.String()+"Nothing to merge.")
		return nil
	}
	if err != nil {
		return err
	}
	if err := writeMerged(src, ms, data, []byte(after), markdown); err != nil {
		return err
	}
	fmt.Fprint(os.Stderr, out.String())
	fmt.Fprintf(os.Stderr, "merged into %s, kept as a new version\n", filepath.Base(src.Path))
	return nil
}

// mergeBase is the version a copy (theirs) was most likely made from:
// its id ("" the text now), text and name.
func mergeBase(src *bundle.Bundle, h *versions.History, theirs, ours string,
	opts scriptdiff.MergeOptions) (id, text, name string) {
	vs := slices.Clone(h.MainVersions())
	slices.Reverse(vs) // newest first
	id = versions.FindBase(vs, readVersion(bundleStore{src}), theirs, ours, opts)
	if d, ok := h.ByID(id); ok {
		if data, err := src.ReadFile(d.Text); err == nil {
			return id, string(data), d.Name
		}
	}
	return id, ours, "the text now"
}

// chooseConflicts chooses the conflicts as -conflicts says (refuse and
// ours leave them ours); they are returned.
func chooseConflicts(ms *versions.MergeState, conflicts, name string, markdown bool) (clash []int) {
	for id, c := range ms.M.Changes {
		if !c.Conflict {
			continue
		}
		clash = append(clash, id)
		switch conflicts {
		case conflictsTheirs:
			ms.Choose(id, versions.ChoiceTake, "")
		case conflictsNotes:
			if versions.Editable(c) {
				ms.Choose(id, versions.ChoiceEdit, withTheirsNote(c, name, markdown))
			}
		}
	}
	return clash
}

// writeMerged writes the merged text into src, the text before and
// after kept as versions.
func writeMerged(src *bundle.Bundle, ms *versions.MergeState, before, after []byte, markdown bool) error {
	r := bundleStore{src}
	now := time.Now()
	_, kept, _, err := versions.NewAs(r, ms.BeforeVersion(), before, versions.Ext(markdown), nil, now, true)
	if err != nil {
		return err
	}
	// the merged text is kept as a version after the one before it: read
	// the store as it will be
	over := overlayStore{r, kept}
	_, merged, _, err := versions.NewAs(over, ms.MergedVersion(), after, versions.Ext(markdown), nil, now, false)
	if err != nil {
		return err
	}
	return writeStore(src, append(append(kept, merged...), bundle.File{Name: src.Text, Data: after}))
}

// overlayStore is a store with files about to be written laid over it.
type overlayStore struct {
	r     versions.Reader
	files []bundle.File
}

func (s overlayStore) ReadExtra(rel string) ([]byte, error) {
	for i := len(s.files) - 1; i >= 0; i-- {
		if s.files[i].Name == rel {
			return s.files[i].Data, nil
		}
	}
	return s.r.ReadExtra(rel)
}

// withTheirsNote is a conflict's text as -conflicts notes merges it:
// ours, theirs beside it in a note (a Markdown document's: a comment).
// A Fountain note keeps its blank lines as lines of two spaces, as the
// spec has them, so that theirs stays in it.
func withTheirsNote(c scriptdiff.Change, from string, markdown bool) string {
	var note string
	if markdown {
		note = "<!-- " + from + ": " + strings.ReplaceAll(c.Theirs, "--", "- -") + " -->"
	} else {
		theirs := strings.NewReplacer("[[", "(", "]]", ")").Replace(strings.TrimSpace(c.Theirs))
		lines := strings.Split(theirs, "\n")
		for i, l := range lines {
			if strings.TrimSpace(l) == "" {
				lines[i] = "  "
			}
		}
		note = "[[" + from + ": " + strings.Join(lines, "\n") + "]]"
	}
	if strings.TrimSpace(c.Ours) == "" {
		return note
	}
	return c.Ours + "\n\n" + note
}

// choiceMarks mark a change as -merge lists it: taken, left, edited.
var choiceMarks = map[string]string{versions.ChoiceTake: "+", versions.ChoiceLeave: "-", versions.ChoiceEdit: "~"}

// listChanges writes the merge's changes, by scene: each taken (+),
// left (-) or edited (~), a conflict marked !.
func listChanges(w io.Writer, ms *versions.MergeState) {
	for si, sc := range ms.M.Scenes {
		fmt.Fprintf(w, "\n@@ %s\n", ms.SceneTitle(si))
		for _, id := range sc.Changes {
			c := ms.M.Changes[id]
			mark := choiceMarks[ms.Choice(id)]
			if c.Conflict {
				mark += "!"
			}
			fmt.Fprintf(w, "%-3s%s\n", mark, changeLine(c))
		}
	}
}

// changeLine is a change in a line: its words marked as -compare marks
// them, an element added or cut by its text.
func changeLine(c scriptdiff.Change) string {
	switch {
	case c.Theirs == "":
		return "(cut) " + oneLine(c.Base)
	case len(c.Words) > 0:
		return oneLine(markWords(c.Words))
	}
	return oneLine(c.Theirs)
}

// oneLine is a text on one line (its line breaks " / "), shortened.
func oneLine(s string) string {
	s = strings.Join(strings.Fields(strings.ReplaceAll(strings.TrimSpace(s), "\n", " / ")), " ")
	if r := []rune(s); len(r) > 100 {
		s = string(r[:99]) + "…"
	}
	return s
}

// addVersionFlags adds the flags of a bundle's versions.
func addVersionFlags(fs *flag.FlagSet, o *Options) {
	fs.BoolVar(&o.Versions, "versions", false,
		"List the versions an .accolade keeps (and its documents'): number, name, kind, who from, line, date, colour, id.")
	fs.StringVar(&o.AtVersion, "atversion", "",
		"Read this version of the .accolade (its number in -versions' list, its id or its name) as the input, "+
			"to write as any input.")
	fs.StringVar(&o.Document, "document", "",
		"With the versions: a document kept beside the script (a synopsis, a treatment) by its name, "+
			"its newest version without -atversion.")
	fs.StringVar(&o.Compare, "compare", "",
		"Compare two versions, A,B (now: the text as it is; A alone: A with now), word by word: "+
			"[-cut-] {+added+} in each changed element, by scene.")
	fs.BoolVar(&o.PerLine, "perline", false, "With -compare: line by line, as diff does.")
	fs.BoolVar(&o.Summary, "summary", false,
		"With -compare: how many elements changed, were cut or added, and in which scenes.")
	fs.StringVar(&o.SaveVersion, "saveversion", "",
		"Keep the .accolade's text as a version of this name (not if one holds it already).")
	fs.StringVar(&o.ImportVersion, "importversion", "",
		"Keep this file (any script format; a document's: Markdown, Word, OpenDocument…) as a version received, "+
			"based on the version it resembles most; with -document, a version of that document (made if new).")
	fs.StringVar(&o.VersionFrom, "versionfrom", "", "With -importversion: who it came from (default: someone else).")
	fs.StringVar(&o.Merge, "merge", "",
		"Merge a copy edited elsewhere into the .accolade's text: "+
			"their changes since the version it was made from are taken, "+
			"the text before and after kept as versions. -dryrun lists the changes.")
	fs.StringVar(&o.Conflicts, "conflicts", "",
		"With -merge, where you both changed the same place: refuse (the default: nothing merged, the conflicts listed), "+
			"ours, theirs, or notes (yours kept, theirs in a note beside it).")
}

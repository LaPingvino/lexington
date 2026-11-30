package cli

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/LaPingvino/lexington/internal"
	"github.com/LaPingvino/lexington/internal/formattest"
	"github.com/LaPingvino/lexington/lex"
	"github.com/LaPingvino/lexington/writer"
)

var updateFormats = flag.Bool("update-formats", false, "rewrite web/formats.json and the README's table of formats")

// The format matrix: every format Lexington reads and writes, its round
// trip from Fountain over the rich test scripts, and per feature whether
// it survives, degrades or is lost. It is web/formats.json, which the
// web version's Formats page shows, and the README's table; both are
// made here, and the test fails when the committed ones are stale
// (go test ./cli -run TestFormatMatrix -update-formats rewrites them).

// Status is what a round trip does to a feature.
type Status string

// The statuses.
const (
	Survives Status = "survives"
	Degrades Status = "degrades"
	Lost     Status = "lost"
)

// matrixFeature is a feature and how to find it in a script.
type matrixFeature struct {
	Key  string `json:"key"`
	Name string `json:"name"`
	// of are what of the feature a script has, in order
	of func(lex.Screenplay) []string
}

// Cell is a feature's status in a format, with a note.
type Cell struct {
	Status Status `json:"status"`
	Note   string `json:"note,omitempty"`
	// Measured is what the round trip measured, for a declared cell
	// (declared): so that a change in it shows here too.
	Measured string `json:"measured,omitempty"`
}

// MatrixFormat is a format: whether it is read and written, what it
// needs, and its features' cells (round-trip formats only), written in
// the default mode (roundtrip); Clean are its cells written -mode clean,
// for a format with modes (Format.Modes).
type MatrixFormat struct {
	Key   string `json:"key"`
	Name  string `json:"name"`
	Read  bool   `json:"read"`
	Write bool   `json:"write"`
	Needs string `json:"needs,omitempty"`
	// Bundle is a container with Fountain inside (.highland, .accolade):
	// its score is the Fountain text's plus what the container keeps
	// (bundleNote), and the tables mark it with an asterisk.
	Bundle   bool            `json:"bundle,omitempty"`
	Features map[string]Cell `json:"features,omitempty"`
	Clean    map[string]Cell `json:"clean,omitempty"`
	// Score and CleanScore are how complete Features and Clean are
	// (scoring); a format written only has neither.
	Score      *Score `json:"score,omitempty"`
	CleanScore *Score `json:"cleanScore,omitempty"`
}

// Score is how much of the features a format's round trip keeps: Points
// of Of, and as a percentage.
type Score struct {
	Points  float64 `json:"points"`
	Of      int     `json:"of"`
	Percent int     `json:"percent"`
}

// Matrix is web/formats.json.
type Matrix struct {
	About   string `json:"about"`
	Scoring string `json:"scoring"`
	// BundleNote is the footnote to a bundle's asterisk.
	BundleNote string          `json:"bundleNote"`
	Features   []matrixFeature `json:"features"`
	Formats    []MatrixFormat  `json:"formats"`
}

// scoring is how a format is scored and ranked, as the README and the
// Formats page say it.
const scoring = "Each format is scored on how complete its round trip is: " +
	"a feature that survives counts 1, one that degrades ½, one that is lost 0, " +
	"summed over the features its test scripts try and given as a share of them. " +
	"A round trip is a write and a read, so one score covers both. " +
	"The formats are ranked by it, best first " +
	"(a format with modes by its default, roundtrip; ties in Lexington's order); " +
	"a format Lexington only writes has no round trip to measure, so it has no score and is listed apart."

// bundleNote is the footnote to the asterisk on a bundle's name; the
// bundles' extras follow it (bundleFootnote).
const bundleNote = "Fountain inside a bundle: the score is the Fountain text's it carries, " +
	"on the features every format here shares (as Fountain's is), so a bundle ranks by its Fountain; " +
	"ties keep Lexington's order, Fountain first. " +
	"This matrix is Lexington's own test, so a format that Lexington's own app (Accolade) writes has an inside track. " +
	"Highland is checked against Lexington's reading of Highland 2 files, not against Highland itself: " +
	"of the real files in bundle/testdata/highland, only MarkerTest.highland was saved by Highland 2 " +
	"(the other four were written by highwater-too's scripts as Highland 2 writes a new document, and opened in it)."

// matrixBundles are the bundles with a screenplay inside that the matrix
// round-trips as it does the formats: written by their extension
// (-o x.highland), the script inside as Fountain. Extras are what only
// the container keeps, which is not scored.
var matrixBundles = []struct{ Key, Name, Extras string }{
	{"highland", "Highland", "its settings in info.json (the template among them), " +
		"characters.json, navigatorFilters.json, sprints.json and assets/"},
	{"accolade", "Accolade", "its sources (assets/source.md), drafts (assets/drafts/), " +
		"production data (assets/production/), the settings it carries for Lexington, " +
		"`[[from: …]]` links and the images in assets/"},
}

// bundleFootnote is the footnote to a bundle's asterisk, with what each
// container keeps besides.
func bundleFootnote() string {
	var extras []string
	for _, bf := range matrixBundles {
		extras = append(extras, bf.Name+": "+bf.Extras)
	}
	return bundleNote + " Container extras, not scored yet " +
		"(a Production group of features is to score them for every format): " + strings.Join(extras, "; ") + "."
}

// bundleMark is a bundle's name with its asterisk, as Markdown.
func bundleMark(f MatrixFormat) string {
	if f.Bundle {
		return f.Name + `\*`
	}
	return f.Name
}

// statusPoints are what a status counts in a score.
var statusPoints = map[Status]float64{Survives: 1, Degrades: 0.5, Lost: 0}

// score is cells' score; nil without cells.
func score(cells map[string]Cell) *Score {
	if len(cells) == 0 {
		return nil
	}
	s := &Score{Of: len(cells)}
	for _, c := range cells {
		s.Points += statusPoints[c.Status]
	}
	s.Percent = int(math.Round(100 * s.Points / float64(s.Of)))
	return s
}

// rank scores the formats and orders them by score, best first: by
// points as a share, ties in their order; those with no score after.
func rank(formats []MatrixFormat) {
	for i := range formats {
		formats[i].Score, formats[i].CleanScore = score(formats[i].Features), score(formats[i].Clean)
	}
	share := func(s *Score) float64 {
		if s == nil {
			return -1
		}
		return s.Points / float64(s.Of)
	}
	slices.SortStableFunc(formats, func(a, b MatrixFormat) int {
		return cmp.Compare(share(b.Score), share(a.Score))
	})
}

// scoreBar is a score as a short bar of ten and its percentage.
func scoreBar(s *Score) string {
	full := int(math.Round(float64(s.Percent) / 10))
	return strings.Repeat("█", full) + strings.Repeat("░", 10-full) + fmt.Sprintf(" %d%%", s.Percent)
}

// outside are the rows outside the title page.
func outside(s lex.Screenplay, keep func(lex.Line) []string) []string {
	var out []string
	inTitle := false
	for _, l := range s {
		switch l.Type {
		case lex.TypeTitlePage:
			inTitle = true
			continue
		case lex.TypeNewPage:
			if inTitle {
				inTitle = false
				continue
			}
		}
		if !inTitle {
			out = append(out, keep(l)...)
		}
	}
	return out
}

// plain is a row's text without its notes, its spaces one.
func plain(c lex.Content) string {
	return strings.Join(strings.Fields(lex.StripNotes(string(c))), " ")
}

// ofType are the rows of a type, as plain text, that keep takes.
func ofType(t lex.ElementType, keep func(string) bool) func(lex.Screenplay) []string {
	return func(s lex.Screenplay) []string {
		return outside(s, func(l lex.Line) []string {
			if p := plain(l.Contents); l.Type == t && p != "" && (keep == nil || keep(p)) {
				return []string{p}
			}
			return nil
		})
	}
}

// actBreak tells a first-level section (# Act One) from a deeper one.
func actBreak(p string) bool { return strings.HasPrefix(p, "# ") }

// The features' keys, and the formats' that need it here.
const (
	featEmphasis, featDual = writer.FeatEmphasis, writer.FeatDual
	featNotes, featCentred = writer.FeatNotes, writer.FeatCentred
	featTitle, featTrans   = writer.FeatTitlePage, writer.FeatTransitions
	featOutline, featActs  = writer.FeatOutline, writer.FeatActs
	featBones, featNumbers = writer.FeatBoneyard, writer.FeatNumbers
	featLines              = writer.FeatLines
	keyTrelby, keyCeltx    = formatTrelby, formatCeltx
)

var matrixFeatures = []matrixFeature{
	{Key: featEmphasis, Name: writer.FeatureNames[featEmphasis], of: func(s lex.Screenplay) []string {
		return outside(s, func(l lex.Line) []string {
			var out []string
			for _, sp := range lex.Emphasis(lex.StripNotes(string(l.Contents))) {
				if t := strings.TrimSpace(sp.Text); t != "" && (sp.Bold || sp.Italic || sp.Underline) {
					out = append(out, fmt.Sprintf("%v%v%v:%s", sp.Bold, sp.Italic, sp.Underline, t))
				}
			}
			return out
		})
	}},
	{Key: featDual, Name: writer.FeatureNames[featDual], of: func(s lex.Screenplay) []string {
		var out []string
		in := false
		for _, l := range s {
			switch l.Type {
			case lex.TypeDualOpen:
				in = true
				out = append(out, "(")
			case lex.TypeDualNext:
				out = append(out, "|")
			case lex.TypeDualClose:
				in = false
				out = append(out, ")")
			case lex.TypeSpeaker:
				if in {
					out = append(out, strings.ToUpper(plain(l.Contents)))
				}
			}
		}
		return out
	}},
	{Key: featNotes, Name: writer.FeatureNames[featNotes], of: func(s lex.Screenplay) []string {
		return outside(s, func(l lex.Line) []string {
			var out []string
			for _, n := range lex.Notes(string(l.Contents)) {
				if n = strings.Join(strings.Fields(n), " "); n != "" {
					out = append(out, n)
				}
			}
			return out
		})
	}},
	{Key: featCentred, Name: writer.FeatureNames[featCentred], of: ofType(lex.TypeCenter, nil)},
	{Key: featTitle, Name: writer.FeatureNames[featTitle], of: func(s lex.Screenplay) []string {
		var out []string
		inTitle := false
		for _, l := range s {
			switch {
			case l.Type == lex.TypeTitlePage:
				inTitle = true
			case l.Type == lex.TypeNewPage:
				inTitle = false
			case inTitle && l.Type != lex.TypeEmpty:
				v := strings.Join(strings.Fields(lex.Unstyled(string(l.Contents))), " ")
				out = append(out, strings.ToLower(string(l.Type))+": "+v)
			}
		}
		slices.Sort(out) // the fields' order is the format's
		return out
	}},
	{Key: featTrans, Name: writer.FeatureNames[featTrans], of: ofType(lex.TypeTrans, nil)},
	{Key: featOutline, Name: writer.FeatureNames[featOutline], of: func(s lex.Screenplay) []string {
		return slices.Concat(ofType(lex.TypeSection, func(p string) bool { return !actBreak(p) })(s),
			ofType(lex.TypeSynopsis, nil)(s))
	}},
	{Key: featActs, Name: writer.FeatureNames[featActs], of: ofType(lex.TypeSection, actBreak)},
	{Key: featBones, Name: writer.FeatureNames[featBones], of: func(s lex.Screenplay) []string {
		// a block a row: its lines, their spaces one
		return runs(s, func(t lex.ElementType) string {
			if t == lex.TypeBoneyard {
				return "boneyard"
			}
			return ""
		}, func(rows []string) string {
			return strings.Join(strings.Fields(strings.Join(rows, " ")), " ")
		}, 1)
	}},
	{Key: featNumbers, Name: writer.FeatureNames[featNumbers], of: func(s lex.Screenplay) []string {
		return outside(s, func(l lex.Line) []string {
			if _, n := lex.SceneNumber(l.Contents); l.Type == lex.TypeScene && n != "" {
				return []string{n}
			}
			return nil
		})
	}},
	{Key: featLines, Name: writer.FeatureNames[featLines], of: func(s lex.Screenplay) []string {
		// a paragraph of action, or a speech (sung or not: a lyric is
		// a format's dialogue), of more than one line: its lines, in one
		// row
		return runs(s, func(t lex.ElementType) string {
			switch t {
			case lex.TypeAction:
				return "action"
			case lex.TypeDialog, lex.TypeLyrics:
				return "speech"
			}
			return ""
		}, func(rows []string) string { return strings.Join(rows, " / ") }, 2)
	}},
}

// runs are the runs of rows of one kind (kind's name for their type, ""
// for a type not counted) outside the title page, of at least least
// rows, each as join makes it of their plain texts.
func runs(s lex.Screenplay, kind func(lex.ElementType) string, join func([]string) string, least int) []string {
	var out, cur []string
	last := ""
	end := func() {
		if len(cur) >= least {
			out = append(out, last+": "+join(cur))
		}
		cur = nil
	}
	outside(s, func(l lex.Line) []string {
		k := kind(l.Type)
		if k != last {
			end()
		}
		last = k
		if k != "" {
			text := lex.Unstyled(plain(l.Contents)) // (emphasis is a feature of its own)
			if l.Type == lex.TypeBoneyard {
				text = strings.Join(strings.Fields(l.Contents), " ")
			}
			cur = append(cur, text)
		}
		return nil
	})
	end()
	return out
}

// declared are what a round trip cannot see, or says better: a feature
// that comes back whole to Lexington but is kept in the other program in
// a way of its own (Fountain's markers in the text), and where a lost or
// changed one goes. The test fails if one declared kept is lost.
var declared = map[string]map[string]Cell{
	keyTrelby: {
		featEmphasis: {Status: Degrades,
			Note: "as Fountain's markers in the text (`**bold**`): Trelby styles only whole element types"},
		featDual: {Status: Degrades, Note: "a caret after the second speaker (`BOB ^`), the speeches one after the other"},
		featCentred: {Status: Degrades, Note: "action indented to the centre, as Trelby's own Fountain import does; " +
			"a line nearly as wide as the page keeps `> <`"},
		featOutline: {Status: Degrades, Note: "a deeper section and a synopsis are notes (`## …`, `= …`)"},
		featActs:    {Status: Degrades, Note: "Trelby's act break, in capitals"},
		featNumbers: {Status: Degrades, Note: "as Fountain's marker on the heading (`#1#`): Trelby numbers scenes itself"},
		featBones:   boneyardNote,
	},
	keyCeltx: {
		featDual:    {Status: Degrades, Note: "a caret after the second speaker (`BOB ^`), as through Trelby"},
		featCentred: {Status: Degrades, Note: "as Fountain's markers (`> THE END <`)"},
		featOutline: {Status: Degrades, Note: "sections and synopses not on a heading as notes (`# …`, `= …`)"},
		featNumbers: {Status: Degrades, Note: "as Fountain's marker on the heading (`#1#`): Celtx numbers scenes itself"},
		featBones:   boneyardNote,
	},
	internal.FormatFDX: {featBones: boneyardNote},
	internal.FormatPDF: {
		featBones: {Status: Lost, Note: "a PDF has no notes to keep it in"},
	},
}

// boneyardNote is the boneyard's cell in a format that keeps it as a
// note (lex.NoteBlocks).
var boneyardNote = Cell{Status: Degrades,
	Note: "a note at its place, `/* … */` and all, which the other program shows as a note"}

func init() {
	// OSF has no outline: Fade In's and the OSF's are alike
	osf := map[string]Cell{
		featNotes: {Status: Survives, Note: "the outline comes back in notes as well"},
		featOutline: {Status: Degrades,
			Note: "a section, and a synopsis not on a heading, go in the next paragraph's note: OSF has no outline"},
		featActs:  {Status: Lost, Note: "in the next paragraph's note"},
		featBones: boneyardNote,
	}
	declared["fadein"], declared["osf"] = osf, osf
}

// matrixScripts are the rich test scripts by name, and which a format
// reads: the PDF only the synthetic one and the round trip's (it is
// slow, under -race).
func matrixScripts(t *testing.T) (map[string]string, func(format, name string) bool) {
	all := formattest.Inputs(t)
	return all, func(format, name string) bool {
		return format != internal.FormatPDF || name == "script" || name == "roundtrip.fountain"
	}
}

// scriptName is how a note names a test script.
func scriptName(name string) string {
	if name == "script" {
		return "the synthetic script"
	}
	return "testdata/input/" + name
}

// roundTrip writes src as format, in mode, and reads it back.
func roundTrip(t *testing.T, dir, src, format string, mode writer.Mode) (lex.Screenplay, error) {
	ext := format // a bundle's key is its extension
	if f, ok := FormatFor(format); ok {
		ext = f.Extension()
	}
	out := filepath.Join(dir, strings.TrimSuffix(filepath.Base(src), ".fountain")+"."+ext)
	if code := Main(context.Background(), []string{flagMode, string(mode), flagIn, src, flagOut, out}); code != 0 {
		return nil, fmt.Errorf("writing %s: exit %d", format, code)
	}
	return ReadScreenplay(context.Background(), out, Options{})
}

// compare is a feature's status in one script: want what it had, got
// what came back.
func compare(want, got []string) (Status, string) {
	switch {
	case slices.Equal(want, got):
		return Survives, ""
	case len(got) == 0:
		return Lost, ""
	case slices.EqualFunc(want, got, strings.EqualFold):
		return Degrades, "in capitals"
	}
	rest := slices.Clone(got)
	kept := 0
	for _, w := range want {
		if i := slices.Index(rest, w); i >= 0 {
			kept++
			rest = slices.Delete(rest, i, i+1)
		}
	}
	switch {
	case kept == len(want) && len(rest) == 0:
		return Degrades, "all come back, in another order"
	case kept == len(want):
		return Degrades, "all come back, with more beside them"
	}
	return Degrades, fmt.Sprintf("%d of %d come back as they were", kept, len(want))
}

func buildMatrix(t *testing.T) Matrix {
	scripts, reads := matrixScripts(t)
	names := slices.Sorted(func(yield func(string) bool) {
		for n := range scripts {
			if !yield(n) {
				return
			}
		}
	})
	dir := t.TempDir()
	m := Matrix{
		About: "What each format keeps of a screenplay, made by cli/matrix_test.go (TestFormatMatrix): " +
			"each format Lexington both reads and writes, written from Fountain and read back, over its rich test scripts; " +
			"a format with modes in both, roundtrip (the default: what it has no place for as Fountain's markers) " +
			"and clean (only what the other program shows as its own).",
		Scoring:    scoring,
		BundleNote: bundleFootnote(),
		Features:   matrixFeatures,
	}
	readable := map[string]bool{}
	for _, in := range Inputs {
		readable[in.Key] = true
	}
	srcs := map[string]string{}
	for _, name := range names {
		src := filepath.Join(dir, strings.TrimSuffix(name, ".fountain")+".fountain")
		if err := os.WriteFile(src, []byte(scripts[name]), 0o644); err != nil {
			t.Fatal(err)
		}
		srcs[name] = src
	}
	for _, f := range Formats {
		mf := MatrixFormat{Key: f.Key, Name: f.Name, Read: readable[f.Key], Write: true, Needs: f.Needs}
		if !mf.Read || f.Needs != "" {
			m.Formats = append(m.Formats, mf)
			continue
		}
		measured := measure(t, dir, f.Key, writer.Roundtrip, names, srcs, reads)
		mf.Features = map[string]Cell{}
		for k, c := range measured {
			if d, ok := declared[f.Key][k]; ok {
				if c.Status == Lost && d.Status != Lost {
					t.Errorf("%s %s is declared %s (%s), but lost", f.Key, k, d.Status, d.Note)
				}
				d.Measured = c.said()
				c = d
			}
			mf.Features[k] = c
		}
		if f.Modes {
			mf.Clean = cleanCells(t, f, measured, measure(t, dir, f.Key, writer.Clean, names, srcs, reads))
			// what clean keeps as roundtrip does (its Clean names it not):
			// kept as roundtrip says it is
			for k, d := range declared[f.Key] {
				if c, ok := mf.Clean[k]; ok && c.Measured == "" && c.said() == measured[k].said() {
					d.Measured = c.said()
					mf.Clean[k] = d
				}
			}
		}
		m.Formats = append(m.Formats, mf)
	}
	for _, bf := range matrixBundles {
		m.Formats = append(m.Formats, MatrixFormat{Key: bf.Key, Name: bf.Name, Read: true, Write: true, Bundle: true,
			Features: measure(t, dir, bf.Key, writer.Roundtrip, names, srcs, reads)})
	}
	rank(m.Formats)
	return m
}

// said is a measured cell as a declared one's Measured says it.
func (c Cell) said() string {
	if c.Note != "" {
		return string(c.Status) + ": " + c.Note
	}
	return string(c.Status)
}

// statusRank orders the statuses from kept to lost.
var statusRank = map[Status]int{Survives: 0, Degrades: 1, Lost: 2}

// cleanCells are a format's cells written -mode clean: as measured,
// with the note of the format's Clean on a feature it names; a feature
// that clean keeps less of than roundtrip must be named there, as must
// be what it names, so that what Accolade says clean drops (Format.Clean)
// is what it drops.
func cleanCells(t *testing.T, f Format, roundtrip, clean map[string]Cell) map[string]Cell {
	t.Helper()
	notes := map[string]string{}
	for _, d := range f.Clean {
		notes[d.Feature] = d.Note
	}
	out := map[string]Cell{}
	for k, c := range clean {
		note, named := notes[k]
		if statusRank[c.Status] > statusRank[roundtrip[k].Status] && !named {
			t.Errorf("%s clean: %s %s (roundtrip: %s), which its Clean does not name", f.Key, k, c.said(), roundtrip[k].said())
		}
		if named {
			c = Cell{Status: c.Status, Note: note, Measured: c.said()}
		}
		out[k] = c
	}
	for _, d := range f.Clean {
		known := slices.ContainsFunc(matrixFeatures, func(ft matrixFeature) bool { return ft.Key == d.Feature })
		if _, ok := clean[d.Feature]; !ok && known {
			t.Errorf("%s clean names %s, which no test script has", f.Key, d.Feature)
		}
	}
	return out
}

// measure writes each script as format in mode and reads it back: its
// features' cells, as measured.
func measure(t *testing.T, dir, format string, mode writer.Mode, names []string, srcs map[string]string,
	reads func(format, name string) bool) map[string]Cell {
	t.Helper()
	worst := map[string]Cell{}
	seen := map[string]int{}
	lost := map[string]int{}
	for _, name := range names {
		if !reads(format, name) {
			continue
		}
		want, err := ReadScreenplay(context.Background(), srcs[name], Options{})
		if err != nil {
			t.Fatal(err)
		}
		sub := filepath.Join(dir, format+"-"+string(mode))
		if err = os.MkdirAll(sub, 0o755); err != nil {
			t.Fatal(err)
		}
		back, err := roundTrip(t, sub, srcs[name], format, mode)
		if err != nil {
			t.Fatalf("%s %s, %s: %v", format, mode, name, err)
		}
		for _, ft := range matrixFeatures {
			w := ft.of(want)
			if len(w) == 0 {
				continue
			}
			seen[ft.Key]++
			st, note := compare(w, ft.of(back))
			switch st {
			case Lost:
				lost[ft.Key]++
			case Degrades:
				if worst[ft.Key].Status != Degrades {
					worst[ft.Key] = Cell{Status: Degrades, Note: note + " (in " + scriptName(name) + ")"}
				}
			}
		}
	}
	out := map[string]Cell{}
	for _, ft := range matrixFeatures {
		c := Cell{Status: Survives}
		switch {
		case seen[ft.Key] == 0:
			continue
		case lost[ft.Key] == seen[ft.Key]:
			c = Cell{Status: Lost}
		case worst[ft.Key].Status == Degrades:
			c = worst[ft.Key]
		case lost[ft.Key] > 0:
			c = Cell{Status: Degrades, Note: fmt.Sprintf("lost in %d of %d scripts", lost[ft.Key], seen[ft.Key])}
		}
		out[ft.Key] = c
	}
	return out
}

// matrixMarks are the cells as the tables show them.
var matrixMarks = map[Status]string{Survives: "✓", Degrades: "~", Lost: "✗"}

// readmeTable is the matrix as the README's table, with its notes.
func readmeTable(m Matrix) string {
	var b strings.Builder
	b.WriteString("| Format | Score | Read | Write |")
	for _, f := range m.Features {
		b.WriteString(" " + f.Name + " |")
	}
	b.WriteString("\n|---|---|---|---|" + strings.Repeat("---|", len(m.Features)) + "\n")
	var notes []string
	var only []string
	for _, f := range m.Formats {
		if f.Features == nil {
			name := f.Name
			if f.Needs != "" {
				name += " (" + f.Needs + ")"
			}
			only = append(only, name)
			continue
		}
		row := func(name string, cells map[string]Cell, sc *Score) {
			b.WriteString("| " + name + " | " + scoreBar(sc) + " | ✓ | ✓ |")
			for _, ft := range m.Features {
				c, ok := cells[ft.Key]
				switch {
				case !ok:
					b.WriteString(" |")
				case c.Note != "":
					i := slices.Index(notes, c.Note)
					if i < 0 {
						notes = append(notes, c.Note)
						i = len(notes) - 1
					}
					fmt.Fprintf(&b, " %s<sup>%d</sup> |", matrixMarks[c.Status], i+1)
				default:
					b.WriteString(" " + matrixMarks[c.Status] + " |")
				}
			}
			b.WriteString("\n")
		}
		if f.Clean == nil {
			row(bundleMark(f), f.Features, f.Score)
			continue
		}
		row(f.Name+", roundtrip", f.Features, f.Score)
		row(f.Name+", clean", f.Clean, f.CleanScore)
	}
	b.WriteString("\n✓ survives the round trip, ~ degrades, ✗ is lost; " +
		"an empty cell: the format is not tried with it. A format with two rows is written in either mode " +
		"(`-mode roundtrip`, the default, or `-mode clean`); its third mode, `-mode full`, keeps what roundtrip does " +
		"(its row) and Accolade's end blocks (`/* Notes`, `/* Source`, …, the language line) as notes too, " +
		"so that a whole Accolade script comes back (cli's TestRoundTripFull).\n\n\\* " + m.BundleNote + "\n\n" + scoring + "\n\n")
	for i, n := range notes {
		fmt.Fprintf(&b, "%d. %s.\n", i+1, strings.TrimSuffix(n, "."))
	}
	b.WriteString("\nWhat `-mode clean` leaves out, or writes otherwise, that roundtrip keeps as Fountain's markers " +
		"(each format's `CleanDrops`, as `cli.Format.Clean` has them):\n\n")
	for _, f := range Formats {
		if !f.Modes {
			continue
		}
		var parts []string
		for _, d := range f.Clean {
			parts = append(parts, writer.FeatureNames[d.Feature]+": "+d.Note)
		}
		b.WriteString("- **" + f.Name + "**: " + strings.Join(parts, "; ") + ".\n")
	}
	b.WriteString("\nWritten only: " + strings.Join(only, ", ") + ".\n")
	return b.String()
}

const readmeStart, readmeEnd = "<!-- formats:start -->\n", "<!-- formats:end -->"

func TestFormatMatrix(t *testing.T) {
	m := buildMatrix(t)
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	data = append(data, '\n')
	jsonPath := filepath.Join("..", "web", "formats.json")
	readmePath := filepath.Join("..", "README.md")
	readme, err := os.ReadFile(readmePath)
	if err != nil {
		t.Fatal(err)
	}
	before, rest, ok1 := strings.Cut(string(readme), readmeStart)
	_, after, ok2 := strings.Cut(rest, readmeEnd)
	if !ok1 || !ok2 {
		t.Fatalf("the README has no %q … %q", readmeStart, readmeEnd)
	}
	newReadme := before + readmeStart + readmeTable(m) + readmeEnd + after
	if *updateFormats {
		if err = os.WriteFile(jsonPath, data, 0o644); err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(readmePath, []byte(newReadme), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	committed, err := os.ReadFile(jsonPath)
	if err != nil || !bytes.Equal(committed, data) {
		t.Errorf("web/formats.json is stale (go test ./cli -run TestFormatMatrix -update-formats):\n%s", data)
	}
	if newReadme != string(readme) {
		t.Errorf("the README's table of formats is stale (go test ./cli -run TestFormatMatrix -update-formats)")
	}
}

// TestRank: survives 1, degrades ½, lost 0, as a share of the cells a
// format has; best first, ties in their order, a format with no cells
// (written only) after the scored ones.
func TestRank(t *testing.T) {
	cells := func(sts ...Status) map[string]Cell {
		out := map[string]Cell{}
		for i, st := range sts {
			out[fmt.Sprint(i)] = Cell{Status: st}
		}
		return out
	}
	formats := []MatrixFormat{
		{Key: "written"},
		{Key: "half", Features: cells(Survives, Lost)},
		{Key: "some", Features: cells(Survives, Degrades, Lost, Lost)},
		{Key: "full", Features: cells(Survives, Survives), Clean: cells(Survives, Degrades)},
		{Key: "fewer", Features: cells(Degrades)}, // two cells fewer: a share, not a sum
		{Key: "alsofull", Features: cells(Survives)},
		{Key: "alsowritten"},
	}
	rank(formats)
	var order []string
	for _, f := range formats {
		order = append(order, f.Key)
	}
	want := []string{"full", "alsofull", "half", "fewer", "some", "written", "alsowritten"}
	if !slices.Equal(order, want) {
		t.Errorf("ranked %v, want %v", order, want)
	}
	if s := formats[0].Score; *s != (Score{Points: 2, Of: 2, Percent: 100}) {
		t.Errorf("full scores %+v", *s)
	}
	if s := formats[0].CleanScore; *s != (Score{Points: 1.5, Of: 2, Percent: 75}) {
		t.Errorf("full, clean, scores %+v", *s)
	}
	if s := formats[4].Score; *s != (Score{Points: 1.5, Of: 4, Percent: 38}) {
		t.Errorf("some scores %+v", *s)
	}
	if formats[5].Score != nil || formats[5].CleanScore != nil {
		t.Errorf("a format written only is scored: %+v", formats[5])
	}
	if got, want := scoreBar(&Score{Points: 6.5, Of: 8, Percent: 81}), "████████░░ 81%"; got != want {
		t.Errorf("scoreBar = %q, want %q", got, want)
	}
}

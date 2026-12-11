// Package cli is Lexington's command line, for the lexington command and
// for programs that offer the same conversions (Accolade, a graphical
// Lexington): Main runs it with arguments, Convert and Write run a
// conversion with Options, and Formats are the output formats.
package cli

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/LaPingvino/inquire/canvas"
	"github.com/LaPingvino/lexington/bundle"
	"github.com/LaPingvino/lexington/celtx"
	"github.com/LaPingvino/lexington/fdr"
	"github.com/LaPingvino/lexington/fdx"
	"github.com/LaPingvino/lexington/fountain"
	"github.com/LaPingvino/lexington/html"
	"github.com/LaPingvino/lexington/internal"
	"github.com/LaPingvino/lexington/kitsp"
	"github.com/LaPingvino/lexington/latex"
	"github.com/LaPingvino/lexington/layout"
	"github.com/LaPingvino/lexington/lex"
	"github.com/LaPingvino/lexington/linter"
	"github.com/LaPingvino/lexington/markdown"
	"github.com/LaPingvino/lexington/office"
	"github.com/LaPingvino/lexington/osf"
	"github.com/LaPingvino/lexington/pdf"
	"github.com/LaPingvino/lexington/pdfin"
	"github.com/LaPingvino/lexington/report"
	"github.com/LaPingvino/lexington/rules"
	"github.com/LaPingvino/lexington/timecode"
	"github.com/LaPingvino/lexington/titlepage"
	"github.com/LaPingvino/lexington/trelby"
	"github.com/LaPingvino/lexington/writer"
)

// Version information, shown by -version (the lexington command sets it
// from its build flags).
var (
	Version = "dev"
	Commit  = "unknown"
	Date    = "unknown"
)

// What some formats need.
const (
	needsPandoc  = "pandoc"
	needsLaTeX   = "LaTeX"
	needsCalibre = "Calibre" // its ebook-convert
)

// Format is an output format.
type Format struct {
	// Key is what -to takes, and the file extension.
	Key string
	// Name is how people call it.
	Name string
	// Needs is the program it is made with ("" for none): pandoc,
	// Calibre, wkhtmltopdf, or a LaTeX (pdflatex, xelatex or lualatex).
	Needs string
	// InQuire: written by InQuire's format registry (its Key is
	// InQuire's name for it), from the screenplay laid out as a document
	// (office.Bundle; Markdown from the screenplay's Markdown).
	InQuire bool
	// Ext is the file extension, when it is not Key.
	Ext string
	// Modes: the format takes Options.Mode, writing what it has no place
	// for as Fountain's markers (writer.Roundtrip, writer.Full) or
	// leaving them out (writer.Clean); Clean is what clean leaves out or
	// writes otherwise (the writer package's CleanDrops). A format
	// without Modes writes no Fountain markers either way.
	Modes bool
	Clean []writer.Drop
}

// Extension is the format's file extension.
func (f Format) Extension() string {
	if f.Ext != "" {
		return f.Ext
	}
	return f.Key
}

// The keys of the formats with modes.
const formatFadeIn, formatOSF, formatTrelby, formatCeltx = "fadein", "osf", "trelby", "celtx"

// formatFDR is Final Draft 5–7's own (.fdr).
const formatFDR = "fdr"

// Formats are the output formats, Lexington's own first.
var Formats = []Format{
	{Key: internal.FormatPDF, Name: "PDF"},
	{Key: "html", Name: "HTML"},
	{Key: "docx", Name: "Word (DOCX)"},
	{Key: "odt", Name: "OpenDocument (ODT)"},
	{Key: formatDOC, Name: "Word 97–2003 (DOC)", InQuire: true},
	{Key: "fdx", Name: "Final Draft (FDX)", Modes: true, Clean: fdx.CleanDrops},
	{Key: formatFDR, Name: "Final Draft 5–7 (FDR)"},
	{Key: formatFadeIn, Name: "Fade In", Modes: true, Clean: osf.CleanDrops},
	{Key: formatOSF, Name: "Open Screenplay Format (OSF)", Modes: true, Clean: osf.CleanDrops},
	{Key: formatTrelby, Name: "Trelby", Modes: true, Clean: trelby.CleanDrops},
	{Key: "kitsp", Name: "KIT Scenarist"},
	{Key: formatCeltx, Name: "Celtx", Modes: true, Clean: celtx.CleanDrops},
	{Key: "fountain", Name: "Fountain"},
	{Key: "latex", Name: "LaTeX", Ext: "tex"},
	{Key: "lex", Name: "Lexington's own (lex)"},
	{Key: "htmlpdf", Name: "PDF through HTML", Needs: "wkhtmltopdf", Ext: internal.FormatPDF},
	{Key: "latexpdf", Name: "PDF through LaTeX", Needs: needsLaTeX, Ext: internal.FormatPDF},
	{Key: "epub", Name: "EPUB", InQuire: true},
	{Key: "fb2", Name: "FictionBook (FB2)", InQuire: true},
	{Key: "rtf", Name: "Rich Text (RTF)", InQuire: true},
	{Key: formatPandocMarkdown, Name: "Markdown", InQuire: true, Ext: "md"},
	{Key: "azw3", Name: "Kindle (AZW3)", Needs: needsCalibre},
	{Key: "mobi", Name: "Mobipocket (MOBI)", Needs: needsCalibre},
	{Key: "prc", Name: "Mobipocket (PRC)", Needs: needsCalibre},
	{Key: "pdb", Name: "eReader (PDB)", Needs: needsCalibre},
	{Key: "lrf", Name: "Sony Reader (LRF)", Needs: needsCalibre},
	{Key: "lit", Name: "Microsoft Reader (LIT)", Needs: needsCalibre},
	{Key: "rst", Name: "reStructuredText", Needs: needsPandoc},
	{Key: "json", Name: "Pandoc JSON", Needs: needsPandoc},
	{Key: "native", Name: "Pandoc native", Needs: needsPandoc},
	{Key: "man", Name: "Manual page", Needs: needsPandoc},
	{Key: "textile", Name: "Textile", Needs: needsPandoc},
	{Key: "mediawiki", Name: "MediaWiki", Needs: needsPandoc},
	{Key: "org", Name: "Org mode", Needs: needsPandoc},
	{Key: "asciidoc", Name: "AsciiDoc", Needs: needsPandoc},
}

// FormatFor is the output format with key.
func FormatFor(key string) (Format, bool) {
	for _, f := range Formats {
		if f.Key == key {
			return f, true
		}
	}
	return Format{}, false
}

// Available reports whether the program a format needs is installed.
func (f Format) Available() bool {
	switch f.Needs {
	case "":
		return true
	case needsLaTeX:
		return latexCommand() != ""
	case needsCalibre:
		_, err := exec.LookPath("ebook-convert")
		return err == nil
	}
	_, err := exec.LookPath(f.Needs)
	return err == nil
}

func inputKeys() string {
	var keys []string
	for _, f := range Inputs {
		keys = append(keys, f.Key)
	}
	return strings.Join(keys, ", ")
}

func formatKeys(needs bool) string {
	var keys []string
	for _, f := range Formats {
		if (f.Needs != "") == needs {
			keys = append(keys, f.Key)
		}
	}
	return strings.Join(keys, ", ")
}

// Options are a conversion's settings: what the command line's flags set.
type Options struct {
	ConfigFile   string          // the settings file (lexington.toml)
	Conf         *rules.TOMLConf // if not nil, the settings themselves, in place of ConfigFile's
	FormatDir    string          // folders of format (preset) files of one's own, as a path list, or ""
	SceneIn      string          // the scene heading language of the input ("en")
	SceneOut     string          // and of the output
	Direction    string          // "rtl" or "ltr" for the script's lines with no direction of their own; "" for its language's (or its title page's Direction:)
	Elements     string          // the element settings: a preset or a set from the settings file
	Page         string          // paper for pdf, docx and odt: letter, a4, a5; "" for the preset's
	Input        string          // file name, "-" for standard input
	Output       string          // file name, "-" for standard output
	From         string          // input format (Inputs' keys: fountain, fdx, fdr, pdf, fadein, osf, trelby, kitsp, celtx, lex)
	To           string          // output format (Formats)
	TemplatePath string          // a template for HTML, FDX or LaTeX
	Lint         bool            // run the Fountain linter
	// OCR is how a PDF's pages without a text layer are read: "auto" (or
	// "") with OCR, tesseract if it is installed, else the built-in one;
	// "redo" so, and a scan's own text layer (a poor OCR's) read again
	// with OCR in its place; "off" not at all (a PDF of scans only is an
	// error).
	OCR string
	// Script is the script to read of a project with several (a Celtx
	// project): its number from 1 or its title; "" the first.
	Script string
	// Loose reads Fountain input as Lexington did before 1.19
	// (fountain.ParseLoose), not as the spec has it.
	Loose bool
	// KeepLoose writes the Fountain input, as Fountain, so that it reads
	// under the spec as Lexington before 1.19 read it (fountain.KeepLoose:
	// blank lines and force marks added), instead of converting it.
	KeepLoose bool
	// Strip is what to take out of the Fountain input before anything
	// else (fountain.ParseStrip: a comma list of options and presets,
	// "clean" for Accolade's data only); "" takes nothing out. Fountain
	// out is the stripped text as it is, not rewritten.
	Strip string
	// Colors prints scene headings and sections in their notes' colors
	// (rules.Set.WithColors).
	Colors bool
	// ColorStyle is how colors show (lex.ColorStyle: line, marker,
	// background, text); giving one switches colors on.
	ColorStyle string
	// ColorScope is what a marker, background or text color covers: heading (the
	// default) or block (the scene, or the section whole, with the color).
	ColorScope string
	// ColorTint puts a light tint under a line's block. A scope or a tint
	// switches colors on too.
	ColorTint bool
	// ColorPatterns draws a line's bar in its color's pattern
	// (lex.BarPattern), for those who tell colors apart badly.
	ColorPatterns bool
	// Pagination is how pdf, docx, odt and printed html break pages
	// (rules.ParsePagination): "all" (keep headings, names and
	// parentheticals with what follows, transitions with what is before,
	// two lines of a paragraph on each side of a break, speeches broken
	// with (MORE) and CONT'D), "none", or some of keep, widows and more
	// joined with "+". "" is the format's own (all, unless its settings
	// say otherwise).
	Pagination string
	// Tags keep only the scenes and sections with one of them as a note
	// (lex.FilterTags).
	Tags []string
	// Character and Sides keep a character's sides (lex.Sides): Sides is
	// full, cue or isolated, needed with a Character; CueWords, for cue,
	// the last words of the speech before (0: all of it).
	Character string
	Sides     string
	CueWords  int
	// Number numbers the scenes without a number (lex.NumberScenes):
	// "count" on from the last whole number, "10A" or "A11" as a locked
	// script does (lex.NumberStyle); "" leaves them.
	Number string
	// Report writes a production report as CSV (report.Kinds: scenes,
	// locations, characters, cast) instead of the script; with To html,
	// as a web page to print (report.WriteHTML).
	Report string
	// Timing is a run with the timing of the script's cut (timing.go):
	// To says what it writes (adr, spotting, srt, vtt, timing).
	Timing TimingOptions
	// timingTo is what -to said in a run with a timing (To is then
	// the script's own: lex).
	timingTo string
	// Revisions prints the lines' revisions (lex.Line.Revision): the PDF's
	// marks, changed pages' headers, those pages only or on coloured
	// paper; the FDX's <Revisions> and RevisionIDs. nil: none.
	Revisions *lex.Revisions
	// RevisionOrder is the order of the revision sets: one of the
	// settings file's RevisionOrders, or a built-in one (wga, the default,
	// tan, finaldraft, double, ivory, bbc); "" the settings file's
	// RevisionOrder. It says what a PDF's unnamed marks are, and the next
	// set's name (NextRevision).
	RevisionOrder string
	// NextRevision writes, instead of the script, the name of the
	// revision set after the input's latest in RevisionOrder.
	NextRevision bool
	// Lock keeps the locked pages in the PDF (A-pages for what grew) and
	// writes them as the FDX's <LockedPages>; LockFile is a file it is
	// read from (lex.ParsePageLock). LockPages writes, instead of the
	// script, the lock of its pages as the PDF prints them (with a lock:
	// locked again, its A-pages kept).
	Lock      *lex.PageLock
	LockFile  string
	LockPages bool
	// Continueds prints the scenes' CONTINUEDs in the PDF (a lock's own
	// setting wins).
	Continueds bool
	// DualNames prints dual dialogue whose sides have the same name (a
	// speech and its translation) with the name once, where a speech's
	// name stands, in the PDF, HTML, DOCX and ODT (lex.DualOptions); the
	// settings file's DualNames switches it on too.
	DualNames bool
	// ParenMerge is when a parenthetical both sides of dual dialogue have
	// at the same place is one across both columns: in the PDF, HTML,
	// DOCX and ODT, printed once; read from a PDF, given to both sides (lex.ParenMerge: never,
	// speaker, always); "" the settings file's ParenMerge, else never.
	ParenMerge string
	// SideParen: -sideparen
	SideParen bool
	// ImportNotes: -importnotes, a PDF read with its readings in doubt
	// as notes (pdfin.Options.ImportNotes).
	ImportNotes bool
	// Doubts: -doubts, "list" or the numbers of the import notes of a
	// Fountain input to take (doubts.go).
	Doubts string
	// DualContd is what a dual dialogue broken over pages has again under
	// NAME (CONT'D) (lex.DualContd: name, labels, parens); "" the
	// settings file's DualContd, else labels.
	DualContd string
	// Breakdown is the script's breakdown categories and elements, and
	// LineTags the words tagged as them by the rows' Source line
	// (fountain.ParseLines): the FDX's <TagData> and TagNumbers.
	Breakdown *lex.TagSet
	LineTags  map[int][]lex.LineTag
	// SceneLengths writes each scene's page and length in eighths in the
	// FDX's SceneProperties, as the PDF prints it with these settings.
	SceneLengths bool
	// MergeOmitted prints a run of OMITTED headings as one, "12-14
	// OMITTED 12-14" (lex.MergeOmittedRuns), in every format but FDX,
	// Fountain and lex, which keep one heading a number; the pages, the
	// lock and the measures are the merged PDF's.
	MergeOmitted bool
	// Record, writing a PDF, is filled with its pages as drawn
	// (canvas.Recorder): what a program shows of it without reading it.
	Record *canvas.Drawing
	// Resume, writing a PDF, draws its pages into Record from a page's
	// start (pdf.Resume): no PDF is made, Output is not written.
	Resume *pdf.Resume
	// Pictures, writing a PDF, prints the storyboard frames under their
	// lines: the pictures' files by the name their board notes give
	// (pdf.PDFWriter.Pictures; nil: not printed).
	Pictures map[string][]byte
	// OSFVersion is the Open Screenplay Format version an osf or fadein
	// is written in: 4.0 (""), 2.0 or 1.2.
	OSFVersion string
	// Mode is how a format with Modes (Trelby, Celtx, Fade In, OSF,
	// Final Draft) writes what it has no place for: writer.Roundtrip
	// ("", the default), as Fountain's markers that read back as they
	// were, the boneyard as notes; writer.Clean, only what the other
	// program shows as its own, no boneyard; writer.Full, roundtrip and
	// Accolade's end blocks as notes too.
	Mode writer.Mode
	// BundleForm is the form a bundle written (-o x.highland, .accolade,
	// .textbundle, .textpack) takes: "zip", "folder", or "" for the
	// bundle's own when it is rewritten, else its type's (bundle.FormOf).
	BundleForm string
	// IncludeFrom is the file Highland's {{INCLUDE: file}}s are relative
	// to ("": Input; neither, the working folder). Every output that
	// prints the script puts the files in (ResolveIncludes).
	IncludeFrom string
	// Header and Footer are a {{HEADER: …}} and {{FOOTER: …}}'s value
	// for a script that has none of its own (lex/highland.go): its own
	// wins.
	Header, Footer string
	// TitlePage is the title page template's name (rules.TOMLConf
	// TitlePage: one's own or a preset, standard, bold, poster); "" the
	// standard one, Fountain's.
	TitlePage string
	// TitlePictures are the files the title page's pictures name, by
	// their names (Picture: art.png). nil: read from beside Input, or
	// from its bundle (as it is, or in assets/).
	TitlePictures map[string][]byte
	// NoTitlePage leaves the script's title page out of what is written.
	NoTitlePage bool
	// SceneNumbers is where the PDF prints scene numbers: "" or both in
	// both margins, left, right, or none; left, right and both number the
	// scenes with none (as Number count does, unless Number is given).
	SceneNumbers string
	// More and Contd are what a speech the PDF breaks over two pages gets
	// below its first part and after the name above its rest: "" (MORE)
	// and (CONT'D).
	More, Contd string

	// SaveFormat is where -saveformat writes the format a Final Draft
	// input brings (its element definitions: importedFormat), as a
	// format file; "" not written.
	SaveFormat string

	// Fix names the corrections to apply to the script, as a comma list
	// (rules.Correction: the presets, the settings file's own, "script"
	// for the Fountain script's own Fix-Up block), in that order; Fixes
	// is a file of corrections, all of them applied when Fix is "" (else
	// Fix names them among the others). DryRun writes nothing: it reports
	// what each would change, as a diff (cli/fix.go).
	Fix, Fixes string
	DryRun     bool

	// Translate is the language to write the Fountain input's scene
	// headings in (cli/translate.go: rules.TranslatedLines), the words the
	// matchups propose for its own; Words changes or clears them, as
	// INT=BIN,EST= (cleared: kept as typed). The run reads the text in
	// Translate from there on; Fountain out is the text as it is.
	Translate, Words string
	// Renumber renumbers the Fountain input's scenes by a strategy
	// (cli/renumber.go: lex.ParseRenumberWords, fountain.RenumberText):
	// clean, or keep LIST, only LIST, from A, to B, fold, letters,
	// omitted drop|keep|runs. The run reads the renumbered text; Fountain
	// out is the text as it is.
	Renumber string
	// ListPages writes, instead of the script, its pages as CSV: a PDF
	// input's as it prints them (pdfin.ReadPages), any other's as
	// Lexington's PDF would (Pages).
	ListPages bool

	// A Markdown document's page setup (cli/prose.go, mddoc.Setup):
	// DocTitlePage prints a title page from its front matter (title:,
	// author:, date:), Notes where its notes go (foot, chapter, end),
	// NotesPerChapter numbers them again in each chapter, AltCaptions
	// captions its pictures by their alt text; Library is the file its
	// citations are taken from when the document names none.
	DocTitlePage, NotesPerChapter, AltCaptions bool
	Notes, Library                             string

	// A bundle's versions (cli/versions.go): Versions lists them,
	// AtVersion reads one as the input (of the document Document names,
	// whose newest is read without AtVersion), Compare compares two
	// (PerLine line by line, Summary in counts), SaveVersion keeps the
	// text as one, ImportVersion keeps a file as one (VersionFrom
	// who sent it), Merge takes a copy's changes into the text
	// (Conflicts: refuse, ours, theirs, notes).
	Versions, PerLine, Summary                                            bool
	AtVersion, Document, Compare, SaveVersion, ImportVersion, VersionFrom string
	Merge, Conflicts                                                      string

	// printed, if not nil, is set to a PDF input's pages as it prints them (-pages).
	printed *[]pdfin.PrintedPage

	fixOut     io.Writer      // where -dryrun reports (nil: standard output)
	imported   *rules.Preset  // the format a Final Draft input brings, when no -e names one (cli/imported.go)
	in         []byte         // the input's text, read from a bundle (nil: Input's)
	noIncludes bool           // {{INCLUDE: …}}s left as they are: a script sent to a server reads no files
	src        *bundle.Bundle // the bundle the input was read from
	script     string         // a Fountain input's text, kept for its breakdown (cli/production.go)
	tpl        *titlepage.Template
	sink       *bytes.Buffer // where the output goes, to be put in a bundle
	final      string        // the output's own name, Output a temporary file's (convertAtomic): pictures go beside it
	carried    *carried      // the settings an .accolade input brought (cli/bundle.go)
	encoding   *string       // if not nil, set to the input's codepage where its reader knows it (FDR's)
	inputs     []string      // the inputs, when more than one is given (-i twice, IN... OUT): a batch (cli/batch.go)
	recursive  bool          // -r: a folder input's subfolders too
	force      bool          // -force: a batch overwrites outputs that exist
}

// inputFlag is -i: the first sets Options.Input, every one is in inputs.
type inputFlag Options

func (f *inputFlag) String() string {
	if f == nil {
		return ""
	}
	return f.Input
}

func (f *inputFlag) Set(v string) error {
	if len(f.inputs) == 0 {
		f.Input = v
	}
	f.inputs = append(f.inputs, v)
	return nil
}

// colorScheme is the color scheme o asks for, on the settings' own.
func colorScheme(o Options, sch lex.ColorScheme) (lex.ColorScheme, error) {
	var err error
	if o.ColorStyle != "" {
		if sch, err = lex.ParseColorScheme(o.ColorStyle); err != nil {
			return sch, err
		}
	}
	switch strings.ToLower(o.ColorScope) {
	case "":
	case "heading":
		sch.Block = false
	case "block":
		sch.Block = true
	default:
		return sch, fmt.Errorf("no color scope %q: choose heading or block", o.ColorScope)
	}
	if o.ColorTint {
		sch.Tint = true
	}
	if o.ColorPatterns {
		sch.Patterns = true
	}
	return lex.ParseColorScheme(sch.String()) // a combination that is one
}

// tagList is a flag that can be given more than once.
type tagList []string

func (t *tagList) String() string     { return strings.Join(*t, ", ") }
func (t *tagList) Set(v string) error { *t = append(*t, v); return nil }

// filter applies o's filters to a screenplay, made ready to print
// (forPrint): the tags, then the sides.
func filter(o Options, s lex.Screenplay) (lex.Screenplay, error) {
	s = forPrint(o, s) // its includes, its header and footer
	if (o.Character == "") != (o.Sides == "") {
		return nil, errors.New("give a character's sides as -character NAME with -sides full, cue or isolated")
	}
	if o.NoTitlePage {
		s = withoutTitlePage(s)
	}
	number := o.Number
	switch strings.ToLower(o.SceneNumbers) {
	case "", "none":
	case "left", "right", "both":
		number = cmp.Or(number, "count")
	default:
		return nil, fmt.Errorf("-scenenumbers %s: give left, right, both or none", o.SceneNumbers)
	}
	switch strings.ToLower(number) {
	case "":
	case "count", "yes", "true":
		s = lex.NumberScenes(s, lex.NumberOptions{})
	case "10a", "a11", "locked":
		s = lex.NumberScenes(s, lex.NumberOptions{Locked: true, Style: lex.ParseNumberStyle(number)})
	default:
		return nil, fmt.Errorf("-number %s: give count, 10A or A11", number)
	}
	if len(o.Tags) > 0 {
		s = lex.FilterTags(s, o.Tags...)
	}
	if o.Character != "" {
		mode, err := lex.ParseSidesMode(o.Sides)
		if err != nil {
			return nil, err
		}
		s = lex.Sides(s, o.Character, mode, o.CueWords)
	}
	return s, nil
}

// Main runs the command line with args (without the program's name) and
// returns the exit code.
func Main(ctx context.Context, args []string) int {
	if len(args) > 0 && args[0] == "check" {
		return checkBundles(args[1:])
	}
	if len(args) > 0 && args[0] == helpCommand {
		return helpMain(args[1:])
	}
	if len(args) > 0 && args[0] == "serve" {
		return serveMain(ctx, args[1:])
	}
	if len(args) > 0 && (strings.TrimLeft(args[0], "-") == "celtx-render" ||
		strings.HasPrefix(strings.TrimLeft(args[0], "-"), "celtx-render=")) {
		return serveMain(ctx, args) // serve --celtx-render, as a program that takes options only calls it
	}
	status := statusFileOf(args)
	if status != "" {
		_ = os.Remove(status) // a failure before this run's is no news of it
	}
	failed := func(code int, err error) int {
		if status != "" {
			if werr := writeStatus(status, err); werr != nil {
				log.Printf("Writing the status file: %v", werr)
			}
		}
		return code
	}
	o, ok, err := parseFlags(args)
	if err != nil {
		return failed(2, err)
	}
	if !ok {
		return 0
	}
	if isBatch(o) {
		sum, err := RunBatch(ctx, o)
		if err != nil {
			log.Print(err)
			return failed(2, err)
		}
		sum.Print(os.Stderr)
		if len(sum.Failed) > 0 {
			return failed(1, fmt.Errorf("%d of %d files failed", len(sum.Failed), sum.Total()))
		}
		return 0
	}
	if err := convertAtomic(ctx, o); err != nil {
		log.Print(err)
		return failed(1, err)
	}
	return 0
}

// ProgramName is the name the command line's help calls it by; "" the
// name it was started by (os.Args[0]'s, without .exe): accolade when
// Accolade runs it.
var ProgramName = ""

func progName() string {
	if ProgramName != "" {
		return ProgramName
	}
	if len(os.Args) == 0 {
		return "lexington"
	}
	name := filepath.Base(os.Args[0])
	if ext := filepath.Ext(name); strings.EqualFold(ext, ".exe") {
		name = strings.TrimSuffix(name, ext)
	}
	if name == "" || name == "." || name == string(filepath.Separator) {
		return "lexington"
	}
	return name
}

// flagState is what the flags set: the options, and the flags that are
// not a conversion's.
type flagState struct {
	o                                        Options
	dump, help, presets, titlePages, version bool
	scripts, corrections                     bool
	languages, ocrLanguages                  bool
	revisions, revisionOrders                bool
	status                                   string // -status-file: read before (statusFileOf)
}

// newFlagSet is the command line's flags, set into st.
func newFlagSet(st *flagState) *flag.FlagSet {
	name := progName()
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.Usage = func() { // after a flag it does not know: where the help is, not all of it
		fmt.Fprintf(fs.Output(), "%s -h: the common uses and the help's topics; %s help FLAG: one flag\n", name, name)
	}
	fs.StringVar(&st.o.ConfigFile, "config", rules.DefaultConfigName, "Configuration file to use.")
	fs.StringVar(&st.o.FormatDir, "formats", "", "Folders of format files of your own (name.toml, as Lexington's presets), as a path list, to use with -e.")
	fs.BoolVar(&st.dump, "dumpconfig", false,
		"Dump the default configuration to the location of --config to be adapted manually.")
	fs.StringVar(&st.o.SceneIn, "scenein", "",
		"The script's language (en, eo, de, ...: -languages lists them): which lines are scene headings, "+
			"cues and transitions, and the language OCR reads scans in (default: the input's name says, "+
			"script.eo.fountain, else en).")
	fs.StringVar(&st.o.SceneOut, "sceneout", "",
		"The language the output is read in: Fountain gets force marks where it would read a line otherwise "+
			"(default: the output's name says, else en).")
	fs.StringVar(&st.o.Elements, "e", "",
		"Element settings to use: a preset (see -presets) or a set from the settings file "+
			"(default: an .accolade's own format, else default).")
	fs.StringVar(&st.o.SaveFormat, "saveformat", "",
		"Write the format a Final Draft input (.fdr, .fdt, .fdx) brings, its element definitions, to this file "+
			"(name.toml, for a -formats folder). Without -e such an input prints by that format.")
	fs.StringVar(&st.o.Page, "page", "",
		"Paper size for pdf, docx and odt: letter, a4 or a5 (default: the preset's suggestion, else letter).")
	fs.StringVar(&st.o.Header, "header", "",
		"The page's header for a script with no {{HEADER: …}} of its own, as Highland writes one: \"Title | %p.\" (%p the page, %pp the last page, %# the section; left | centre | right).")
	fs.StringVar(&st.o.Footer, "footer", "", "The page's footer for a script with no {{FOOTER: …}} of its own, as -header.")
	fs.BoolVar(&st.presets, "presets", false, "List the presets for -e (stage play, radio, ...).")
	fs.StringVar(&st.o.TitlePage, "titlepage", "",
		"The title page template: standard (Fountain's, the default), bold, poster, or one of the [TitlePages] in the settings file (see -titlepages).")
	fs.BoolVar(&st.titlePages, "titlepages", false, "List the title page templates for -titlepage.")
	st.o.Input = "-"
	fs.Var((*inputFlag)(&st.o), "i", "Input from provided filename. - means standard input. "+
		"A bundle (.accolade, .highland, .textbundle, .textpack, zipped or a folder) is read for its text; a .fadein too, zipped or a folder. "+
		"Many files at once: give -i more than once, a folder (its files; -r its subfolders too) or a glob in quotes ('old/*.fdr', 'old/**/*.fdr' in subfolders too), "+
		"with -o a folder or a pattern; each file Lexington can read (by its name, else its content) is converted, the rest skipped, and a summary printed.")
	fs.StringVar(&st.o.Output, "o", "-", "Output to provided filename. - means standard output. "+
		"A bundle (.accolade, .highland, .textbundle, .textpack) gets the script as Fountain, all else in it kept; a .fadein its OSF document. "+
		"For many inputs: a folder (made if missing; a folder input's subfolders mirrored, each file named as its input with -to's extension), "+
		"or a pattern of ImageMagick's escapes: %d the input's folder, %t its name without extension, %e its extension, %f its name, %% a % "+
		"('out/%t.fountain', '%d/%t.fdx' beside the inputs; the format -to's, else the pattern's extension). Two inputs onto one name in a folder keep their extension in it (Film.fdr.fountain); with a pattern they fail. An existing file is not overwritten without -force.")
	fs.BoolVar(&st.o.recursive, "r", false, "With a folder as -i: its subfolders' files too, into the same subfolders of -o.")
	fs.BoolVar(&st.o.force, "force", false, "With many inputs: overwrite output files that exist (else they are skipped).")
	fs.BoolVar(&st.o.force, "f", false, "Short for -force.")
	fs.StringVar(&st.o.BundleForm, "form", "",
		"The form of a bundle written: zip or folder (default: the bundle's own when rewritten, else zip, a .textbundle a folder).")
	fs.StringVar(&st.o.OCR, "ocr", "auto", "A PDF's pages without a text layer (a scan): auto reads them with OCR "+
		"(tesseract if it is installed, else the built-in one, English only); redo reads a scan's own text layer again with OCR too "+
		"(a poor OCR's, made with the scan: slow, a few seconds a page); off leaves them out.")
	fs.StringVar(&st.o.From, "from", "", "Input file type: "+inputKeys()+" (default: as the input's name, else its content, says).")
	fs.StringVar(&st.o.Script, "script", "",
		"The document to read of a Celtx project with several (a screenplay and its stage play, a novel's text): "+
			"its number from 1 or its title (default: the first script; -scripts lists them).")
	fs.BoolVar(&st.scripts, "scripts", false,
		"List the documents of the Celtx project IN (scripts, then text documents), for -script.")
	fs.StringVar(&st.o.OSFVersion, "osfversion", "",
		"The Open Screenplay Format version osf and fadein are written in: 5.0 (the default, Fade In 5's), 4.0, 2.0 or 1.2.")
	fs.Func("mode", "How Trelby, Celtx, Fade In, OSF and Final Draft get what they have no place for: "+
		"roundtrip (the default), as Fountain's markers (**bold**, BOB ^, > THE END <) and the boneyard as notes (/* … */), "+
		"which read back as they were; "+
		"clean, only what that program shows as its own, to hand on "+
		"(emphasis it cannot style dropped, dual dialogue as two speeches, centred text as its centring or action, no boneyard); "+
		"or full, roundtrip with Accolade's end blocks (/* Notes, /* Source, …) as notes too, so that the whole file comes back.",
		func(v string) (err error) {
			st.o.Mode, err = writer.ParseMode(v)
			return err
		})
	fs.StringVar(&st.o.To, "to", "",
		"Output file type. Choose from "+formatKeys(false)+", or external formats requiring other programs: "+
			formatKeys(true)+".")
	fs.StringVar(&st.o.Fix, "fix", "",
		"Corrections to apply to the script, as a comma list, in that order: the presets and your own in the settings file "+
			"(-corrections lists them), or script for the corrections a Fountain script keeps in its Fix-Up block. "+
			"Each matches lines by their element, "+
			"a pattern or an emphasis, and says what to make of them; "+
			"a Fountain script written as Fountain keeps every line they do not change.")
	fs.StringVar(&st.o.Fixes, "fixes", "",
		"A file of corrections ([Corrections.name] tables as in the settings file, or [[Correction]]s): "+
			"all of them applied, in its order, or with -fix the ones it names.")
	fs.BoolVar(&st.o.DryRun, "dryrun", false,
		"With -fix or -fixes: write nothing, and say how many lines each correction matches and changes, with a diff; "+
			"with -doubts, what each note taken would change; with -translate, the words proposed; "+
			"with -renumber, each heading's old and new number.")
	fs.BoolVar(&st.corrections, "corrections", false,
		"List the corrections for -fix (the presets and your own), each in plain words.")
	fs.BoolVar(&st.o.Lint, "lint", false, "Run the Fountain linter on the input file")
	fs.BoolVar(&st.o.Loose, "loose", false,
		"Read Fountain as Lexington before 1.19 did: a scene word starts a heading anywhere, capitals after action are a name, any line ending in \" TO:\" is a transition, a line of spaces ends a speech.")
	fs.BoolVar(&st.o.KeepLoose, "keeploose", false,
		"Write the Fountain input so that it reads under the spec as Lexington before 1.19 read it (blank lines and force marks added), instead of converting it; says how many places changed.")
	fs.StringVar(&st.o.Strip, "strip", "",
		"Take out of the Fountain input, as a comma list: Accolade's data always (its end blocks, the language line, [[from: …]] links), and "+
			stripHelp()+". Fountain out (the default with -strip) is the text as it was, less what went.")
	fs.BoolVar(&st.o.Colors, "colors", false,
		"Print scene headings and sections in the colors of their notes ([[red]], [[COLOR BLUE]], [[#3366ff]]).")
	fs.StringVar(&st.o.ColorStyle, "colorstyle", "",
		"How -colors shows a color: line (a bar beside the scene, the default), marker, background or text (or with -colorscope, -colortint: marker+block, line+tint, ...); switches colors on.")
	fs.StringVar(&st.o.ColorScope, "colorscope", "",
		"What a marker, background or text color covers: heading (the default) or block (the scene, or a section whole, with the color).")
	fs.BoolVar(&st.o.ColorTint, "colortint", false, "With the line style: a light tint under the block too.")
	fs.BoolVar(&st.o.ColorPatterns, "colorpatterns", false,
		"With the line style: each color's bar in a pattern of its own (dashes, dots, double, ...), not told apart by hue alone.")
	fs.StringVar(&st.o.Pagination, "pagination", "",
		"How pages break in pdf, docx, odt and printed html: all (the default: headings, names and parentheticals never last on a page, transitions never first, two lines of a paragraph on each side of a break, speeches broken after a sentence with (MORE) and CONT'D), none, or keep, widows and more joined with + (keep+widows).")
	fs.Var((*tagList)(&st.o.Tags), "tag",
		"Keep only the scenes and sections with this note ([[London]]) or color, with all under them; give it more than once for any of several.")
	fs.StringVar(&st.o.Character, "character", "", "Keep this character's sides; needs -sides.")
	fs.StringVar(&st.o.Sides, "sides", "",
		"With -character: full (the scenes they speak in), cue (their speeches after their cues) or isolated (their speeches only).")
	fs.IntVar(&st.o.CueWords, "cuewords", 0, "With -sides cue: the cue's last words only, this many (0: the whole speech before).")
	fs.StringVar(&st.o.Number, "number", "",
		"Number the scenes without a number: count (on from the last whole number), or as a locked script, keeping the numbers there are: 10A (a new scene after 10 is 10A, the default style) or A11 (before 11).")
	fs.StringVar(&st.o.Report, "report", "",
		"Write a report as CSV instead of the script: scenes (number, heading, page, length in eighths, who speaks), "+
			"locations, characters or cast (numbered by size); breakdown (the breakdown sheets), elements, "+
			"oneliner or dood (Day Out of Days) of an .accolade's breakdown and shooting schedule (else Beat's tags); "+
			"ics, its shoot days as a calendar. With -to html (or OUT a .html) as a page to print; "+
			"breakdown, oneliner and dood with -to pdf (or OUT a .pdf) as Accolade prints them. "+
			"A Fountain script's cast is who speaks and who is introduced in capitals in the action. "+
			"Pages are measured as -e and -page print them.")
	fs.StringVar(&st.o.Timing.File, "timing", "",
		"The timing of the script's cut: SRT, WebVTT, Audacity labels (start⇥end⇥text) "+
			"or CSV (start,end,text[,character][,reason][,notes]; a header row names the columns), "+
			"or a timing layer -to timing wrote. Its lines are matched to the script's, in order; -to says what to write: "+
			"adr (the lines to record again: those with a reason, and those the script has changed), "+
			"spotting (every line), as csv, html or pdf (-to adr.pdf, or the output's name says); "+
			"srt or vtt, subtitles of the script's text at the cut's times "+
			"(-to film.srt: as a file's name says it; the file is OUT); timing, the match as JSON for Accolade. "+
			"How the lines matched (added, ambiguous, cut) is said as it runs.")
	fs.StringVar(&st.o.Timing.FPS, "fps", "",
		"With -timing: the frame rate of the timecodes: "+strings.Join(timecode.RateNames(), ", ")+
			" (default 24; df: drop-frame).")
	fs.StringVar(&st.o.Timing.Cue, "cue", "",
		"With -timing: how ADR cues are numbered: {initials} (JOHN: JOH), {name}, {reel}, "+
			"{n} (the line's number among those the rest gives the same text), {n:03} with zeros "+
			"(default "+report.DefaultCuePattern+").")
	fs.StringVar(&st.o.Timing.Reel, "reel", "",
		"With -timing: how long a reel runs, for the reel column and {reel}: "+
			"20m, 1200 (seconds) or 00:20:00:00 (default: one reel).")
	fs.IntVar(&st.o.Timing.MaxLine, "sublength", 0,
		"With -timing and -to srt or vtt: the most characters a subtitle's line takes (default 42); "+
			"longer lines are reported, never cut.")
	fs.Float64Var(&st.o.Timing.MaxCPS, "subspeed", 0,
		"With -timing and -to srt or vtt: the most characters a second a subtitle asks to be read at (default 17); "+
			"faster ones are reported.")
	fs.BoolVar(&st.o.Timing.SDH, "sdh", false,
		"With -timing: match the action lines too (subtitles for the deaf and hard of hearing: [a gull cries]).")
	fs.BoolVar(&st.o.Timing.Changed, "changed", false,
		"With -timing and -to adr: put the lines the script has changed since they were shot on the sheet too, "+
			"reason \"line changed\" (off by default: a transcription's slips would read as changes).")
	fs.StringVar(&st.o.LockFile, "lock", "",
		"Keep the locked pages in this file (as -lockpages writes them): each page's breaks and number, A-pages (12A) for text that grew; the FDX gets them as <LockedPages>.")
	fs.BoolVar(&st.o.LockPages, "lockpages", false,
		"Write the lock of the script's pages as the PDF prints them (with -lock: locked again, A-pages kept), instead of the script.")
	fs.BoolVar(&st.o.Continueds, "continueds", false,
		"Print the scenes' CONTINUEDs in the PDF: (CONTINUED) at the foot of a page a scene goes on from, CONTINUED: at the top of the next.")
	fs.BoolVar(&st.o.DualNames, "dualnames", false,
		"In the PDF, HTML, DOCX and ODT, print dual dialogue whose two sides have the same name "+
			"(a speech and its translation, NAME and NAME ^) with the name once, where a speech's name stands; "+
			"what differs goes above each column, an opening parenthetical both have prints once, and a side marked (SUBTITLE) or (TRANSLATION) prints without its name.")
	fs.StringVar(&st.o.ParenMerge, "parenmerge", "",
		"When a parenthetical both sides of dual dialogue have at the same place in the middle is one across both columns: never (the default), speaker (only when both sides have the same name) or always. "+
			"The PDF, HTML, DOCX and ODT print it once, at the parenthetical's indent; "+
			"a PDF read gives such a one, across both columns, to both sides.")
	fs.BoolVar(&st.o.SideParen, "sideparen", false,
		"With -dualnames: keep an opening parenthetical only one side has over that side's column. "+
			"By default it prints once in the middle, under the name, like one both sides have.")
	fs.BoolVar(&st.o.ImportNotes, "importnotes", false,
		"Reading a PDF, write the readings it was in doubt about into the script as notes, each with what else it may be: "+
			"[[import KIND: REASON — \"READING\" → \"ALTERNATIVE\"]] (a word in small capitals that may be a name, "+
			"a paragraph a page break may have cut, a name a letter off another...). "+
			"Off by default: the notes are for a program that lists them and applies the choice (Accolade); "+
			"elsewhere they are clutter in the text.")
	fs.StringVar(&st.o.Doubts, "doubts", "",
		"The import notes (-importnotes) of a Fountain script: list lists them by group, numbered; "+
			"numbers (3,7:2, :2 a note's second alternative) take those, and only those, and write the script (-dryrun: "+
			"say what each would change).")
	fs.StringVar(&st.o.DualContd, "dualcontd", "",
		"What dual dialogue broken over pages has again over its columns' rest, under NAME (CONT'D): "+
			"name (the name only, the strict standard), labels (the default: "+
			"the name and the labels over the columns, from the cues' extensions) or parens (also the opening parentheticals "+
			"both sides had). A stage direction one side had never comes back.")
	fs.BoolVar(&st.o.MergeOmitted, "mergeomitted", false,
		"Print a run of OMITTED scenes as one heading, 12-14 OMITTED (not in FDX, Fountain or lex, which keep one a number).")
	fs.BoolVar(&st.o.SceneLengths, "lengths", false,
		"Write each scene's page and length in eighths into the FDX (SceneProperties Page and Length), measured as -e and -page print them.")
	fs.BoolVar(&st.o.NoTitlePage, "notitlepage", false, "Leave the script's title page out.")
	fs.StringVar(&st.o.RevisionOrder, "revisionorder", "",
		"The order of the revision colours: "+revisionOrders()+", or one of the settings file's [RevisionOrders] (-revisionorders lists them; "+
			"default: the settings file's RevisionOrder, else wga). See docs/revision-colours.md.")
	fs.BoolVar(&st.revisionOrders, "revisionorders", false, "List the revision orders for -revisionorder, the settings file's own too.")
	fs.BoolVar(&st.o.NextRevision, "nextrevision", false,
		"Write the name of the next revision set (after the input's latest, in -revisionorder) instead of the script.")
	fs.BoolVar(&st.revisions, "revisions", false,
		"Print the revisions the input has (an FDX's, or a PDF's marks, page headers and title page list): the PDF the marks and the changed pages' headers, the FDX its revision sets.")
	fs.StringVar(&st.o.SceneNumbers, "scenenumbers", "",
		"Where the PDF prints scene numbers: left, right, both (the scenes without one numbered, "+
			"as -number count) or none (default: both, for the scenes with a number).")
	fs.StringVar(&st.o.More, "more", "", "What the PDF prints below a speech broken over a page (default: (MORE)).")
	fs.StringVar(&st.o.Contd, "contd", "",
		"What the PDF prints after the name above a broken speech's rest (default: (CONT'D)).")
	fs.StringVar(&st.o.TemplatePath, "template", "",
		"Path to a custom template file (e.g., for HTML, FDX, or LaTeX output).")
	fs.StringVar(&st.o.Translate, "translate", "",
		"Write the Fountain input's scene headings in this language's words (eo, de, ...: -languages lists them), "+
			"each scene word as the matchups propose (INT. to EN.), and read it in that language from there on. "+
			"Fountain out is the text with only its headings changed. -dryrun lists the proposals.")
	fs.StringVar(&st.o.Renumber, "renumber", "",
		"Number the Fountain input's scenes again, as Accolade's Renumber Scenes does: "+
			"clean (every scene 1…n, A-numbers folded, OMITTED scenes dropped, their old text kept as boneyard), "+
			"or a strategy in words: keep LIST (these numbers stay, the rest numbered around them) "+
			"or only LIST (only these renumbered), "+
			"from A and to B (only the scenes between; a scene's number or (3) the third), "+
			"fold or letters (A-scenes numbered whole, or kept lettered), "+
			"omitted drop, keep or runs (kept, a run printed as one): -renumber 'keep 1-40 letters omitted keep'. "+
			"A locked script keeps its lock's lettering, and its production block follows "+
			"(the numbers typed before the lock, the locked pages). "+
			"Fountain out is the text with only its headings changed. -dryrun says what would change.")
	fs.StringVar(&st.o.Words, "words", "",
		"With -translate: what a scene word becomes, as a comma list, INT=BIN,EXT=EKST; WORD= keeps it as typed.")
	fs.BoolVar(&st.languages, "languages", false,
		"List the languages for -scenein, -sceneout and -translate, with their scene words and heading patterns.")
	fs.BoolVar(&st.ocrLanguages, "ocrlanguages", false,
		"List the languages OCR reads scans in (tesseract's installed ones); a script's language says which.")
	fs.BoolVar(&st.o.ListPages, "pages", false,
		"Write the script's pages as CSV instead of the script: a PDF's as it prints them "+
			"(page, label, revision, kind: title or omitted, marked lines, first line), "+
			"any other's as -to pdf would (page, label, revision, kind: new for an A-page).")
	fs.StringVar(&st.status, "status-file", "",
		"Write why the run failed to this file (and remove it first): for a caller that cannot see the exit code.")
	addProseFlags(fs, &st.o)
	addVersionFlags(fs, &st.o)
	fs.BoolVar(&st.help, "help", false, "Show the help: the common uses and the topics; -help TOPIC a topic's flags.")
	fs.BoolVar(&st.help, "h", false, "Short for -help.")
	fs.BoolVar(&st.version, "version", false, "Show version information")
	return fs
}

// parseFlags reads the arguments; ok is false when there is nothing to
// convert (help, presets, version, dumped settings). The files can be
// given as -i and -o, or plainly, IN [OUT], with the flags before,
// between or after them; not both ways at once.
func parseFlags(args []string) (o Options, ok bool, err error) {
	st := &flagState{}
	fs := newFlagSet(st)
	var files []string
	for {
		if err := fs.Parse(args); err != nil {
			return st.o, false, err
		}
		if fs.NArg() == 0 {
			break
		}
		files, args = append(files, fs.Arg(0)), fs.Args()[1:]
	}
	if st.help { // -h TOPIC: the words after it are the topic
		if herr := printHelp(os.Stdout, fs, files); herr != nil {
			fmt.Fprintln(fs.Output(), herr)
			return st.o, false, herr
		}
		return st.o, false, nil
	}
	if len(files) > 0 {
		named := false
		fs.Visit(func(f *flag.Flag) { named = named || f.Name == "i" || f.Name == "o" })
		switch {
		case named:
			err = fmt.Errorf("give the files as IN [OUT] or as -i and -o, not both: %s", strings.Join(files, " "))
		}
		if err != nil {
			fmt.Fprintln(fs.Output(), err)
			return st.o, false, err
		}
		st.o.Input = files[0]
		if len(files) >= 2 {
			st.o.Output = files[len(files)-1]
		}
		if len(files) > 2 { // IN... OUT: many inputs, as ImageMagick takes them
			st.o.inputs = files[:len(files)-1]
		}
	}
	return st.after(fs)
}

// after does what the flags that are no conversion's ask.
func (st *flagState) after(fs *flag.FlagSet) (Options, bool, error) {
	o := st.o
	if st.revisions && o.Revisions == nil {
		o.Revisions = &lex.Revisions{}
	}
	switch {
	case st.presets:
		list, err := rules.PresetsIn(filepath.SplitList(o.FormatDir)...)
		if err != nil {
			log.Print(err)
		}
		for _, p := range list {
			fmt.Printf("%-12s %s\n%-12s %s\n\n", p.Key, p.Name, "", p.Description)
		}
	case st.titlePages:
		conf := rules.GetConf(o.ConfigFile)
		for _, k := range conf.TitlePageNames() {
			t, _ := conf.TitlePage(k)
			fmt.Printf("%-12s %s\n%-12s %s\n\n", k, cmp.Or(t.Name, k), "", t.Description)
		}
	case st.revisionOrders:
		conf := rules.GetConf(o.ConfigFile)
		for _, k := range conf.RevisionOrderNames() {
			q, err := conf.RevisionSequence(k)
			if err != nil {
				fmt.Printf("%-12s %v\n\n", k, err)
				continue
			}
			var names []string
			for n := range len(q.Colors) + 2 {
				names = append(names, q.Name(n))
			}
			fmt.Printf("%-12s %s\n%-12s %s …\n\n", k, cmp.Or(conf.RevisionOrderName(k), k), "", strings.Join(names, ", "))
		}
	case st.corrections:
		listCorrections(rules.GetConf(o.ConfigFile))
	case st.languages:
		listLanguages(os.Stdout, rules.GetConf(o.ConfigFile))
	case st.ocrLanguages:
		listOCRLanguages(os.Stdout)
	case st.scripts:
		if err := listScripts(o.Input); err != nil {
			return o, false, err
		}
	case st.version:
		log.Printf("Lexington version %s (commit: %s, built: %s)", Version, Commit, Date)
	case st.dump:
		if err := rules.Dump(o.ConfigFile); err != nil {
			log.Printf("Error dumping configuration: %v", err)
		} else {
			log.Printf("Configuration dumped to %s", o.ConfigFile)
		}
	default:
		return o, true, nil
	}
	return o, false, nil
}

// Convert reads the input, and writes it as the output, as the command
// line does. Formats and scene languages missing from o are taken from
// the file names (script.fr.fountain: French scene headings).
func Convert(ctx context.Context, o Options) error {
	if o.DryRun && !fixing(o) && o.Doubts == "" && o.Translate == "" && o.Renumber == "" && o.Merge == "" {
		return errors.New("-dryrun is for -fix, -fixes, -doubts, -translate, -renumber and -merge")
	}
	if o.ConfigFile == "" {
		o.ConfigFile = rules.DefaultConfigName
	}
	src, err := readBundleInput(&o)
	if err != nil {
		return err
	}
	if versionsAsked(o) {
		export, verr := versionsCommand(ctx, &o, src)
		if verr != nil || !export {
			return verr
		}
		if o.From == formatMarkdown {
			return proseConvert(ctx, o, src)
		}
		src = nil // the version is the input, as Fountain
	}
	if proseIn(o, src) && !isBundleOutput(o.Output) {
		return proseConvert(ctx, o, src)
	}
	if o.Output == "" && o.KeepLoose && src != nil {
		o.Output = o.Input // back into the bundle
	}
	if isBundleOutput(o.Output) {
		return convertToBundle(ctx, o, src)
	}
	if src != nil && src.Kind() != bundle.Fountain {
		return fmt.Errorf("%s holds %s (%s), not a screenplay: Lexington can only repack it into another bundle",
			filepath.Base(o.Input), src.Kind(), src.Text)
	}
	return convert(ctx, o)
}

func convert(ctx context.Context, o Options) error {
	if o.Timing.File != "" { // -to is the timing's output; the script is read as itself
		o.timingTo, o.To = o.To, internal.FormatLex
	}
	conf := confOf(o)
	detectFormats(&o, conf)
	if err := sniffInput(&o); err != nil {
		return err
	}
	if err := openFadeIn(&o); err != nil {
		return err
	}
	if err := openOPML(&o, conf); err != nil {
		return err
	}
	if err := celtxDefaults(&o); err != nil {
		return err
	}
	if err := importedFormat(&o); err != nil {
		return err
	}
	if o.imported != nil {
		conf = confOf(o)
	}
	setDefaults(&o)
	if _, ok := conf.Elements[o.Elements]; !ok && o.carried != nil && o.carried.chosen {
		// one of Accolade's formats (TV series: the screenplay with
		// buttons), which an .accolade does not carry
		log.Printf("%s: its format %q is Accolade's own; printed as the screenplay", filepath.Base(o.Input), o.Elements)
		o.Elements = rules.ScreenplayPreset
	}
	if _, ok := conf.Elements[o.Elements]; !ok {
		return fmt.Errorf("no element settings %q in %s or the presets (see -presets)", o.Elements, o.ConfigFile)
	}
	in, closeIn, err := openInput(o)
	if err != nil {
		return err
	}
	defer func() {
		if cerr := closeIn(); cerr != nil {
			log.Printf("Closing the input: %v", cerr)
		}
	}()
	if o.Doubts != "" {
		return doubtsCommand(o, conf, in)
	}
	if o.Translate != "" {
		text, done, terr := translateInput(&o, conf, in)
		if terr != nil || done {
			return terr
		}
		in = strings.NewReader(text)
		if headingsOnly(o) && o.Renumber == "" {
			return writeFountain(o, conf, text) // the text, its headings changed
		}
	}
	if o.Renumber != "" {
		text, done, rerr := renumberInput(o, conf, in)
		if rerr != nil || done {
			return rerr
		}
		in = strings.NewReader(text)
		if headingsOnly(o) {
			return writeFountain(o, conf, text) // the text, its headings changed
		}
	}
	fixText := "" // the Fountain input's text, for its own corrections
	if fixing(o) && o.KeepLoose {
		return errors.New("-fix and -keeploose: correct the script first, then keep its loose reading")
	}
	if o.Strip != "" {
		stripped, err := stripInput(o, conf, in)
		if err != nil {
			return err
		}
		if fixing(o) && fixAsText(o) {
			fixed, done, err := fixFountain(o, conf, stripped)
			if err != nil || done {
				return err
			}
			stripped = fixed
		}
		if o.KeepLoose || o.To == internal.FormatFountain {
			return writeFountain(o, conf, stripped)
		}
		in, fixText = strings.NewReader(stripped), stripped
	} else if o.KeepLoose {
		return keepLoose(o, conf, in)
	} else if fixing(o) && o.From == internal.FormatFountain {
		var done bool
		if fixText, done, err = fixFountainInput(o, conf, in); err != nil || done {
			return err
		}
		in = strings.NewReader(fixText)
	}
	if o.RevisionOrder == "" {
		o.RevisionOrder = conf.RevisionOrder
	}
	seq, err := conf.RevisionSequence(o.RevisionOrder)
	if err != nil {
		return fmt.Errorf("-revisionorder: %w", err)
	}
	var printed []pdfin.PrintedPage
	if o.ListPages {
		o.printed = &printed
	}
	if in, err = keepScript(&o, in); err != nil {
		return err
	}
	screenplay, sets, err := parseInputSets(o, conf, in)
	if err != nil {
		return err
	}
	if err = withBundleTags(&o, conf); err != nil {
		return err
	}
	if o.ListPages && o.From == internal.FormatPDF {
		return writePrintedPages(o, screenplay, printed)
	}
	if fixing(o) && (o.From != internal.FormatFountain || !fixAsText(o)) {
		var done bool
		if screenplay, done, err = fixRows(o, conf, screenplay, fixText); err != nil || done {
			return err
		}
	}
	if len(sets) == 0 {
		sets = usedSets(screenplay, seq)
	}
	if o.NextRevision {
		latest := ""
		if len(sets) > 0 {
			latest = sets[len(sets)-1].Name
		}
		return writeOutputText(o, seq.After(latest)+"\n")
	}
	if o.Revisions != nil && (len(o.Revisions.Sets) == 0 || o.Revisions.Colours == nil) {
		r := *o.Revisions
		if len(r.Sets) == 0 {
			r.Sets = sets
		}
		if r.Colours == nil {
			if r.Colours, err = conf.RevisionShades(); err != nil {
				return err
			}
		}
		o.Revisions = &r
	}
	if o.Direction == "" {
		o.Direction = lex.TitleDirection(screenplay) // Hekaya's Direction: rtl
	}
	if o.Lint && lint(screenplay) && o.To == "" && o.Output == "-" {
		return nil // only linting
	}
	if o.Output == "" {
		if ins := strings.Split(o.Input, "."); len(ins) > 0 && ins[0] != "" {
			o.Output = ins[0] + "." + o.To
		}
	}
	return write(ctx, o, conf, screenplay)
}

// Write writes a screenplay as o.To to o.Output (a file, or "-" for
// standard output), with o's settings.
func Write(ctx context.Context, screenplay lex.Screenplay, o Options) error {
	if isBundleOutput(o.Output) {
		return writeToBundle(ctx, screenplay, o)
	}
	setDefaults(&o)
	conf := confOf(o)
	if _, ok := conf.Elements[o.Elements]; !ok {
		return fmt.Errorf("no element settings %q in %s or the presets", o.Elements, o.ConfigFile)
	}
	return write(ctx, o, conf, screenplay)
}

func write(ctx context.Context, o Options, conf rules.TOMLConf, screenplay lex.Screenplay) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if o.ListPages { // as the PDF prints it: Pages makes it ready to print
		return writePages(o, screenplay)
	}
	screenplay, err := readyToPrint(&o, conf, screenplay)
	if err != nil {
		return err
	}
	if o.Timing.File != "" {
		return writeTiming(o, conf, screenplay)
	}
	if o.Report != "" {
		return writeReport(o, conf, screenplay)
	}
	if o.LockPages {
		return writeLock(o, conf, screenplay)
	}
	if conf, err = printConf(o, conf); err != nil {
		return err
	}
	f, ok := FormatFor(o.To)
	if !ok {
		return fmt.Errorf("%s is not a supported output type; choose from %s, or with other programs %s",
			o.To, formatKeys(false), formatKeys(true))
	}
	if _, err = writer.ParseMode(string(o.Mode)); err != nil {
		return err
	}
	if mergesOmitted(o) {
		screenplay = lex.MergeOmittedRuns(screenplay)
	}
	if f.Needs != "" {
		return external(o, conf, screenplay)
	}
	w, err := createWriter(o, conf)
	if err != nil {
		return err
	}
	if fw, ok := w.(*fdx.FDXWriter); ok && o.SceneLengths {
		lw, werr := pdfWriter(o, conf)
		if werr != nil {
			return werr
		}
		for _, l := range lw.Measure(screenplay) {
			fw.Scenes = append(fw.Scenes, fdx.SceneProperty{Page: l.Page, Length: l.Eighths})
		}
	}
	if fw, ok := w.(*fdx.FDXWriter); ok && usesLastPage(screenplay) { // a header's %pp
		lw, werr := pdfWriter(o, conf)
		if werr != nil {
			return werr
		}
		if pages := lw.Pages(screenplay); len(pages) > 0 {
			fw.LastPage = pages[len(pages)-1].Label
		}
	}
	if o.Resume != nil && o.To == internal.FormatPDF {
		return w.Write(nil, screenplay) // the drawing only
	}
	if o.To == "fadein" && o.Output != "-" && o.sink == nil {
		return writeFadeIn(o, screenplay) // its other files kept, a zip or a folder
	}
	out, closeOut, err := openOutput(o)
	if err != nil {
		return err
	}
	if err := w.Write(out, screenplay); err != nil {
		return errors.Join(err, closeOut())
	}
	if o.To == internal.FormatPDF {
		if warning := PDFWarning(screenplay); warning != "" {
			log.Print(warning)
		}
	}
	return closeOut()
}

// printConf is the settings with o's colors and pagination in its
// element set, for every writer.
func printConf(o Options, conf rules.TOMLConf) (rules.TOMLConf, error) {
	if o.Colors || o.ColorStyle != "" || o.ColorScope != "" || o.ColorTint || o.ColorPatterns {
		// the element settings with colors on, for every writer
		set := conf.Elements[o.Elements]
		sch, err := colorScheme(o, set.ColorScheme())
		if err != nil {
			return conf, err
		}
		elements := map[string]rules.Set{}
		for k, set := range conf.Elements {
			elements[k] = set
		}
		elements[o.Elements] = set.WithColorScheme(sch)
		conf.Elements = elements
	}
	if o.Pagination != "" {
		p, err := rules.ParsePagination(o.Pagination)
		if err != nil {
			return conf, err
		}
		elements := map[string]rules.Set{}
		for k, set := range conf.Elements {
			elements[k] = set
		}
		elements[o.Elements] = conf.Elements[o.Elements].WithPagination(p)
		conf.Elements = elements
	}
	return conf, nil
}

// Report makes the screenplay's production reports, its pages measured as
// o's PDF would print them (its element settings, paper and pagination:
// ro.PDF, when not given), its headings read in o.SceneIn's language
// (ro.Scenes, when not given).
func Report(screenplay lex.Screenplay, o Options, ro report.Options) (report.Report, error) {
	setDefaults(&o)
	conf := confOf(o)
	if _, ok := conf.Elements[o.Elements]; !ok {
		return report.Report{}, fmt.Errorf("no element settings %q in %s or the presets", o.Elements, o.ConfigFile)
	}
	screenplay, err := filter(o, screenplay)
	if err != nil {
		return report.Report{}, err
	}
	return makeReport(o, conf, screenplay, ro)
}

func makeReport(o Options, conf rules.TOMLConf, screenplay lex.Screenplay, ro report.Options) (report.Report, error) {
	if ro.PDF == nil {
		w, err := pdfWriter(o, conf)
		if err != nil {
			return report.Report{}, err
		}
		ro.PDF = w
	}
	if ro.Scenes == nil {
		ro.Scenes = conf.Scenes(o.SceneIn)
	}
	return report.Make(screenplay, ro), nil
}

// writeLock writes the lock of the script's pages to o.Output.
func writeLock(o Options, conf rules.TOMLConf, screenplay lex.Screenplay) error {
	w, err := pdfWriter(o, conf)
	if err != nil {
		return err
	}
	return writeOutputText(o, w.LockPages(screenplay).Text()+"\n")
}

// revisionOrders are the revision orders for -help.
func revisionOrders() string {
	var out []string
	for i, q := range lex.RevisionSequences {
		if i == 0 {
			out = append(out, q.Key+" (recommended: WGA)")
			continue
		}
		out = append(out, q.Key+" ("+q.Title+")")
	}
	return strings.Join(out, ", ")
}

// writeOutputText writes text to o.Output.
func writeOutputText(o Options, text string) error {
	if o.sink != nil {
		_, err := o.sink.WriteString(text)
		return err
	}
	if o.Output == "-" || o.Output == "" {
		_, err := os.Stdout.WriteString(text)
		return err
	}
	return os.WriteFile(o.Output, []byte(text), 0o644)
}

// lockWriter is the PDF writer that lays the script out as o prints it,
// to lock or list its pages.
// pdfWriter is the PDF writer o's settings make: Write's PDF (but for
// where it goes, its drawing and a resume), and the same for what counts
// its pages (Pages, LockPages, Lines, a report, an FDX's scene lengths),
// so that they count what it prints.
func pdfWriter(o Options, conf rules.TOMLConf) (*pdf.PDFWriter, error) {
	elements := conf.Elements[o.Elements]
	if o.Pagination != "" {
		p, err := rules.ParsePagination(o.Pagination)
		if err != nil {
			return nil, err
		}
		elements = elements.WithPagination(p)
	}
	dual, err := dualOptions(o, conf)
	if err != nil {
		return nil, err
	}
	contd, err := lex.ParseDualContd(cmpOr(o.DualContd, conf.DualContd))
	if err != nil {
		return nil, err
	}
	return &pdf.PDFWriter{Elements: elements, Page: pageFor(o), Revisions: o.Revisions, Lock: o.Lock,
		Continueds: o.Continueds, MergeOmitted: o.MergeOmitted, RTL: rtlFor(conf, o), Language: fontLanguage(o),
		ScriptLanguage: conf.Language(o.SceneIn), Pictures: o.Pictures, TitlePage: o.tpl, TitlePictures: o.TitlePictures,
		SceneNumbers: o.SceneNumbers, More: o.More, Contd: o.Contd,
		DualNames: dual.Names, SideParen: dual.SideParen, ParenMerge: dual.ParenMerge, DualContd: contd}, nil
}

// dualOptions are how o prints dual dialogue (the name once, a
// parenthetical across both columns), in every writer that lays a
// script out: the PDF, HTML, DOCX and ODT.
func dualOptions(o Options, conf rules.TOMLConf) (lex.DualOptions, error) {
	merge, err := lex.ParseParenMerge(cmpOr(o.ParenMerge, conf.ParenMerge))
	if err != nil {
		return lex.DualOptions{}, err
	}
	return lex.DualOptions{Names: o.DualNames || conf.DualNames, SideParen: o.SideParen || conf.SideParen,
		ParenMerge: merge}, nil
}

// readyToPrint is a screenplay as o prints it (filter), with what it prints
// with: o's locked pages from its LockFile, its title page's template.
func readyToPrint(o *Options, conf rules.TOMLConf, screenplay lex.Screenplay) (lex.Screenplay, error) {
	screenplay, err := filter(*o, screenplay)
	if err != nil {
		return nil, err
	}
	if o.Lock == nil && o.LockFile != "" {
		data, err := os.ReadFile(o.LockFile)
		if err != nil {
			return nil, err
		}
		if o.Lock = lex.ParsePageLock(string(data)); o.Lock == nil {
			return nil, fmt.Errorf("no locked pages in %s", o.LockFile)
		}
	}
	return screenplay, titlePageFor(o, conf, screenplay)
}

// pdfPrinted is the PDF writer and the screenplay as Write's PDF prints it
// with o's settings (its filters, locked pages, title page, pictures,
// colours and pagination), for what counts that PDF's pages and lines.
func pdfPrinted(screenplay lex.Screenplay, o Options) (*pdf.PDFWriter, lex.Screenplay, error) {
	o.To, o.Output = internal.FormatPDF, "" // (what filter and the rest do for a PDF)
	setDefaults(&o)
	conf := confOf(o)
	if _, ok := conf.Elements[o.Elements]; !ok {
		return nil, nil, fmt.Errorf("no element settings %q in %s or the presets", o.Elements, o.ConfigFile)
	}
	screenplay, err := readyToPrint(&o, conf, screenplay)
	if err != nil {
		return nil, nil, err
	}
	if conf, err = printConf(o, conf); err != nil {
		return nil, nil, err
	}
	if mergesOmitted(o) {
		screenplay = lex.MergeOmittedRuns(screenplay)
	}
	w, err := pdfWriter(o, conf)
	return w, screenplay, err
}

// LockPages are the pages of a screenplay as the PDF prints it with o's
// settings, locked (with o.Lock: locked again, its A-pages kept).
func LockPages(screenplay lex.Screenplay, o Options) (lex.PageLock, error) {
	w, screenplay, err := pdfPrinted(screenplay, o)
	if err != nil {
		return lex.PageLock{}, err
	}
	return w.LockPages(screenplay), nil
}

// Pages are the pages of a screenplay as the PDF prints it with o's
// settings: their numbers (a lock's) and revisions.
func Pages(screenplay lex.Screenplay, o Options) ([]pdf.Page, error) {
	w, screenplay, err := pdfPrinted(screenplay, o)
	if err != nil {
		return nil, err
	}
	return w.Pages(screenplay), nil
}

// Lines are the lines of a screenplay as its PDF prints them with o's
// settings (pdf.PDFWriter.Lines), laid out without the PDF made.
func Lines(ctx context.Context, screenplay lex.Screenplay, o Options) ([]layout.Line, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	w, screenplay, err := pdfPrinted(screenplay, o)
	if err != nil {
		return nil, err
	}
	return w.Lines(screenplay), nil
}

// writeReport writes o.Report as CSV to o.Output.
func writeReport(o Options, conf rules.TOMLConf, screenplay lex.Screenplay) error {
	kind := strings.ToLower(o.Report)
	if !slices.Contains(reportKinds(), kind) {
		return fmt.Errorf("no report %q: choose from %s", o.Report, strings.Join(reportKinds(), ", "))
	}
	if o.script != "" || slices.Contains(productionKinds, kind) {
		rd, err := productionReports(o, conf, screenplay)
		if err != nil {
			return err
		}
		return writeProductionReport(o, rd, kind)
	}
	r, err := makeReport(o, conf, screenplay, report.Options{})
	if err != nil {
		return err
	}
	t, err := r.Table(kind)
	if err != nil {
		return err
	}
	out, closeOut, err := openOutput(o)
	if err != nil {
		return err
	}
	write := t.WriteCSV
	if o.To == internal.FormatHTML { // a page to print, as Accolade's Reports print it
		write = func(w io.Writer) error {
			return report.WriteHTML(w, reportTitle(o), "", t)
		}
	}
	if err := write(out); err != nil {
		return errors.Join(err, closeOut())
	}
	return closeOut()
}

// reportTitle is an HTML report's title: the report and the script's name.
func reportTitle(o Options) string {
	title := strings.ToUpper(o.Report[:1]) + strings.ToLower(o.Report[1:])
	if o.Input != "" && o.Input != "-" {
		title += ": " + filepath.Base(o.Input)
	}
	return title
}

// PDFWarning says what a PDF of the screenplay cannot print as written,
// and what to do instead; "" when it prints well.
func PDFWarning(s lex.Screenplay) string {
	missing, _ := pdf.Unsupported(s)
	scripts := pdf.Unshaped(s)
	var why []string
	if len(missing) > 0 {
		shown := missing
		if len(shown) > 12 {
			shown = shown[:12]
		}
		why = append(why, fmt.Sprintf("no font on this computer has %s (%d characters), which print as blanks", string(shown), len(missing)))
	}
	if len(scripts) > 0 {
		why = append(why, fmt.Sprintf("its %s letters that join would print unjoined: the PDF cannot shape them", strings.Join(scripts, ", ")))
	}
	if len(why) == 0 {
		return ""
	}
	return "The PDF cannot print this script as written: " + strings.Join(why, "; and ") +
		". Export HTML and print it from a browser (Save as PDF) instead."
}

// detectFormats reads the formats (and scene languages) from the file
// names alone: script.en.fountain — a dot in a folder's name is no part of it.
func detectFormats(o *Options, conf rules.TOMLConf) {
	defer func() {
		if o.Strip != "" && o.To == "" {
			o.To = internal.FormatFountain // a clean copy of the script
		}
	}()
	if lang, ok := conf.ExtensionLanguage(filepath.Base(o.Input)); ok {
		// a language's own extension ([Extensions]: film.hekaya is
		// Fountain in Hekaya's Arabic)
		if o.From == "" {
			o.From = internal.FormatFountain
		}
		if o.SceneIn == "" {
			o.SceneIn = lang
		}
	} else if ins := strings.Split(filepath.Base(o.Input), "."); len(ins) > 1 {
		if o.From == "" {
			o.From = ins[len(ins)-1]
		}
		if len(ins) > 2 && o.SceneIn == "" && nameLanguage(conf, ins[len(ins)-2]) {
			o.SceneIn = ins[len(ins)-2]
		}
	}
	if lang, ok := conf.ExtensionLanguage(filepath.Base(o.Output)); ok {
		if o.To == "" {
			o.To = internal.FormatFountain
		}
		if o.SceneOut == "" {
			o.SceneOut = lang
		}
	} else if outs := strings.Split(filepath.Base(o.Output), "."); len(outs) > 1 {
		if o.To == "" {
			o.To = outs[len(outs)-1]
		}
		if len(outs) > 2 && o.SceneOut == "" && nameLanguage(conf, outs[len(outs)-2]) {
			o.SceneOut = outs[len(outs)-2]
		}
	}
}

// nameLanguage tells whether the part of a file's name before its
// extension names a language (script.zh.fountain, script.de-CH.fountain,
// one of the configuration's own): script.back.fountain or film.v2.fdx
// is no language's, and is English.
func nameLanguage(conf rules.TOMLConf, part string) bool {
	_, ok := conf.Lookup(part)
	return ok
}

// rtlFor tells whether the script's lines with no direction of their own
// run right to left: o.Direction, else its language's.
func rtlFor(conf rules.TOMLConf, o Options) bool {
	switch strings.ToLower(strings.TrimSpace(o.Direction)) {
	case "rtl":
		return true
	case "ltr":
		return false
	}
	return conf.RTL(o.SceneIn)
}

// fontLanguage is the language the PDF asks the computer's fonts in
// (pdf.PDFWriter.Language): the script's, "" for the standard one
// (English, Fountain's own), which leaves the choice of a Han face to the
// computer's default.
func fontLanguage(o Options) string {
	if o.SceneIn == "en" {
		return ""
	}
	return o.SceneIn
}

func setDefaults(o *Options) {
	if o.ConfigFile == "" {
		o.ConfigFile = rules.DefaultConfigName
	}
	if o.Elements == "" {
		o.Elements = "default"
	}
	if o.From == "" {
		o.From = internal.FormatFountain
	}
	if o.To == "" && o.Output == "-" {
		o.To = internal.FormatLex
	}
	if o.SceneIn == "" {
		o.SceneIn = "en"
	}
	if o.SceneOut == "" {
		o.SceneOut = "en"
	}
}

func openInput(o Options) (io.Reader, func() error, error) {
	if o.in != nil {
		return bytes.NewReader(o.in), func() error { return nil }, nil
	}
	name := o.Input
	if name == "-" || name == "" {
		return os.Stdin, func() error { return nil }, nil
	}
	f, err := os.Open(name)
	if err != nil {
		return nil, nil, err
	}
	return f, f.Close, nil
}

func openOutput(o Options) (io.Writer, func() error, error) {
	if o.sink != nil {
		return o.sink, func() error { return nil }, nil
	}
	name := o.Output
	if name == "-" {
		return os.Stdout, func() error { return nil }, nil
	}
	f, err := os.Create(name)
	if err != nil {
		return nil, nil, err
	}
	return f, f.Close, nil
}

// keepLoose writes the Fountain input as fountain.KeepLoose has it, to
// o.Output (the input itself when it is "": read whole first).
func keepLoose(o Options, conf rules.TOMLConf, in io.Reader) error {
	if o.From != internal.FormatFountain {
		return fmt.Errorf("-keeploose reads Fountain, not %s", o.From)
	}
	data, err := io.ReadAll(in)
	if err != nil {
		return err
	}
	text := string(data)
	crlf := strings.Contains(text, "\r\n") // the lines added end as the others do
	kept, places := fountain.KeepLooseIn(strings.ReplaceAll(text, "\r\n", "\n"), conf.Language(o.SceneIn))
	if crlf {
		kept = strings.ReplaceAll(kept, "\n", "\r\n")
	}
	if o.Output == "" {
		o.Output = o.Input
	}
	out, closeOut, err := openOutput(o)
	if err != nil {
		return err
	}
	if _, err := io.WriteString(out, kept); err != nil {
		return errors.Join(err, closeOut())
	}
	if places == 0 {
		log.Print("The script reads the same under the spec: nothing changed")
	} else {
		log.Printf("Changed %d places so the script reads as before 1.19", places)
	}
	return closeOut()
}

// stripInput is the Fountain input as fountain.Strip has it, with what
// o.Strip says taken out.
func stripInput(o Options, conf rules.TOMLConf, in io.Reader) (string, error) {
	if o.From != internal.FormatFountain {
		return "", fmt.Errorf("-strip reads Fountain, not %s", o.From)
	}
	so, err := fountain.ParseStrip(o.Strip)
	if err != nil {
		return "", err
	}
	data, err := io.ReadAll(in)
	if err != nil {
		return "", err
	}
	return fountain.StripIn(string(data), conf.Language(o.SceneIn), so), nil
}

// writeFountain writes the stripped input to o.Output as it is (with
// -keeploose as fountain.KeepLoose has it): a copy, never over the input.
func writeFountain(o Options, conf rules.TOMLConf, text string) error {
	if o.Output == "" || (o.Input != "-" && o.Output != "-" && sameFile(o.Input, o.Output)) {
		return errors.New("-strip, -translate and -renumber write a copy: give -o another file than the input")
	}
	if o.KeepLoose {
		crlf := strings.Contains(text, "\r\n")
		kept, places := fountain.KeepLooseIn(strings.ReplaceAll(text, "\r\n", "\n"), conf.Language(o.SceneIn))
		if crlf {
			kept = strings.ReplaceAll(kept, "\n", "\r\n")
		}
		text = kept
		log.Printf("Changed %d places so the script reads as before 1.19", places)
	}
	out, closeOut, err := openOutput(o)
	if err != nil {
		return err
	}
	if _, err := io.WriteString(out, text); err != nil {
		return errors.Join(err, closeOut())
	}
	return closeOut()
}

// headingsOnly tells whether the run, once -translate or -renumber
// changed the Fountain input's headings, has nothing more to do than
// write that text.
func headingsOnly(o Options) bool {
	return o.To == internal.FormatFountain && o.Strip == "" && !o.KeepLoose && !fixing(o) &&
		!writesTable(o) && !o.LockPages && !o.NextRevision && !o.Lint
}

// sameFile reports whether two names are one file.
func sameFile(a, b string) bool {
	if fa, err := os.Stat(a); err == nil {
		if fb, err := os.Stat(b); err == nil {
			return os.SameFile(fa, fb)
		}
	}
	aa, _ := filepath.Abs(a)
	ab, _ := filepath.Abs(b)
	return aa == ab
}

// stripHelp lists -strip's presets and options for -help.
func stripHelp() string {
	var parts []string
	for _, p := range fountain.StripPresets {
		parts = append(parts, p.Key+" ("+p.Help+")")
	}
	var keys []string
	for _, k := range fountain.StripKeys {
		keys = append(keys, k.Key+" ("+k.Help+")")
	}
	return "the presets " + strings.Join(parts, ", ") + "; or the options " + strings.Join(keys, ", ") + ". They add up: writer,notes"
}

// readFDR reads a Final Draft 5–7 file, and the codepage its text was in
// (fdr.File's Encoding, "(guessed)" after it when it was).
func readFDR(input io.Reader) (lex.Screenplay, string, error) {
	data, err := io.ReadAll(input)
	if err != nil {
		return nil, "", err
	}
	f, err := fdr.Decode(data)
	if err != nil {
		return nil, "", err
	}
	enc := f.Encoding
	if f.EncodingGuessed {
		enc += " (guessed)"
	}
	s, err := fdx.ParseWithError(bytes.NewReader(f.FDX()))
	return s, enc, err
}

func parseInput(o Options, conf rules.TOMLConf, input io.Reader) (lex.Screenplay, error) {
	s, _, err := parseInputSets(o, conf, input)
	return s, err
}

// usedSets are the revision sets the lines are in, in their order (as
// seq has it, else as they come).
func usedSets(s lex.Screenplay, seq lex.RevisionSequence) []lex.RevisionSet {
	var names []string
	for _, l := range s {
		if l.Revision != "" && !slices.Contains(names, l.Revision) {
			names = append(names, l.Revision)
		}
	}
	slices.SortStableFunc(names, func(a, b string) int {
		ia, ib := seq.Index(a), seq.Index(b)
		if ia < 0 || ib < 0 {
			return 0
		}
		return ia - ib
	})
	var out []lex.RevisionSet
	for _, n := range names {
		out = append(out, lex.RevisionSet{Name: n})
	}
	return out
}

// parseInputSets reads the input, with the revision sets it names (an
// FDX's, a PDF's; nil for the others).
func parseInputSets(o Options, conf rules.TOMLConf, input io.Reader) (lex.Screenplay, []lex.RevisionSet, error) {
	switch o.From {
	case internal.FormatLex:
		return lex.Parse(input), nil, nil
	case internal.FormatFountain:
		if o.Loose {
			return fountain.ParseLoose(conf.Scenes(o.SceneIn), input), nil, nil
		}
		return fountain.ParseIn(conf.Language(o.SceneIn), input), nil, nil
	case internal.FormatFDX:
		s, sets, err := fdx.ParseRevisions(input)
		if err != nil {
			return nil, nil, fmt.Errorf("could not read FDX input: %w", err)
		}
		return s, sets, nil
	case "osf":
		s, err := osf.Parse(input)
		if err != nil {
			return nil, nil, fmt.Errorf("could not read the OSF document: %w", err)
		}
		return s, nil, nil
	case formatFDR:
		s, enc, err := readFDR(input)
		if err != nil {
			return nil, nil, fmt.Errorf("could not read the Final Draft 5–7 script: %w", err)
		}
		if o.encoding != nil {
			*o.encoding = enc
		}
		return s, nil, nil
	case "trelby":
		s, err := trelby.Parse(input)
		if err != nil {
			return nil, nil, fmt.Errorf("could not read the Trelby screenplay: %w", err)
		}
		return s, nil, nil
	case "kitsp":
		s, err := kitsp.Parse(input)
		if err != nil {
			return nil, nil, fmt.Errorf("could not read the KIT Scenarist project: %w", err)
		}
		return s, nil, nil
	case "celtx":
		s, err := readCeltx(o, input)
		return s, nil, err
	case internal.FormatPDF, formatText:
		// a PDF is read at random places, so it is read whole first (a
		// screenplay set out as text is read as a PDF's lines are)
		data, err := io.ReadAll(input)
		if err != nil {
			return nil, nil, fmt.Errorf("could not read the %s: %w", strings.ToUpper(o.From), err)
		}
		opts := pdfin.Options{Scenes: conf.Scenes(o.SceneIn), Extensions: conf.Language(cmpOr(o.SceneIn, "en")).Extensions,
			RevisionOrder: cmpOr(o.RevisionOrder, conf.RevisionOrder)}
		opts.RevisionOrders, _ = conf.RevisionSequences() // a wrong one is said where it is chosen
		merge, err := lex.ParseParenMerge(cmpOr(o.ParenMerge, conf.ParenMerge))
		if err != nil {
			return nil, nil, err
		}
		opts.ParenMerge = merge
		opts.ImportNotes = o.ImportNotes
		// the format the PDF was printed with (-e), when its headings
		// print by a pattern: they are read back by it
		opts.Pattern = conf.Elements[o.Elements][rules.KeyScene.String()].ScenePattern()
		opts.Language = conf.Language(o.SceneIn)
		if o.From == formatText {
			return readText(data, opts)
		}
		// pages without a text layer (a scan) are read with OCR: tesseract
		// if it is installed, else the built-in one
		switch o.OCR {
		case "", "auto", ocrRedo:
			ocr, done := pdfOCR(o.SceneIn)
			if ocr != nil {
				defer done()
				opts.OCR = &announcedOCR{OCR: ocr, redo: o.OCR == ocrRedo}
				opts.OCRText = o.OCR == ocrRedo
			}
		case "off":
		default:
			return nil, nil, fmt.Errorf("-ocr %q: auto, redo or off", o.OCR)
		}
		opts.Skipped = func(page int, err error) { log.Printf("Left out page %d: %v", page, err) }
		var s lex.Screenplay
		var sets []lex.RevisionSet
		if o.printed != nil {
			s, sets, *o.printed, err = pdfin.ReadPages(bytes.NewReader(data), int64(len(data)), opts)
		} else {
			s, sets, err = pdfin.ReadRevisions(bytes.NewReader(data), int64(len(data)), opts)
		}
		if err != nil {
			return nil, nil, fmt.Errorf("could not read the PDF: %w", err)
		}
		return s, sets, nil
	}
	return nil, nil, fmt.Errorf("%s is not a valid input type", o.From)
}

// readText reads a screenplay set out as text: a typescript's, a web
// page's (a script archive's).
func readText(data []byte, opts pdfin.Options) (lex.Screenplay, []lex.RevisionSet, error) {
	read := pdfin.ReadText
	if pdfin.IsHTML(data) {
		read = pdfin.ReadHTML
	}
	s, sets, err := read(data, opts)
	if err != nil {
		return nil, nil, fmt.Errorf("could not read the script: %w", err)
	}
	return s, sets, nil
}

// lint reports the linter's findings; it reports whether it ran.
func lint(screenplay lex.Screenplay) bool {
	l := linter.NewLinter()
	l.Lint(screenplay)
	if l.HasErrors() {
		log.Println(l.FormatErrors())
	} else {
		log.Println("Linting complete: No errors found.")
	}
	return true
}

// confOf is the settings with the format files' element sets, which take
// the place of the presets of their names.
func confOf(o Options) rules.TOMLConf {
	var conf rules.TOMLConf
	if o.Conf != nil {
		conf = o.Conf.WithPresets()
	} else {
		conf = rules.GetConf(o.ConfigFile)
	}
	if o.FormatDir != "" {
		list, err := rules.PresetsIn(filepath.SplitList(o.FormatDir)...)
		if err != nil {
			log.Print(err)
		}
		for _, p := range list {
			conf.Elements[p.Key] = p.Elements
		}
	}
	if p := o.imported; p != nil {
		conf.Elements[p.Key] = p.Elements
	}
	if c := o.carried; c != nil {
		conf = conf.With(c.conf)
		for _, p := range c.presets(o) {
			if _, ok := c.formats[p.Key]; ok {
				conf.Elements[p.Key] = p.Elements
			}
		}
	}
	return conf
}

// pageFor is the paper size: o.Page, or the one the preset suggests.
func pageFor(o Options) string {
	if o.Page != "" {
		return o.Page
	}
	list, _ := rules.PresetsIn(filepath.SplitList(o.FormatDir)...)
	if o.carried != nil {
		list = o.carried.presets(o)
	}
	for _, p := range list {
		if p.Key == o.Elements {
			return p.Page
		}
	}
	return ""
}

func createWriter(o Options, conf rules.TOMLConf) (writer.Writer, error) {
	elements := conf.Elements[o.Elements]
	switch o.To {
	case internal.FormatPDF:
		if o.Output == "-" && o.Resume == nil {
			return nil, errors.New("cannot write PDF to standard output: give an output file (-o output.pdf)")
		}
		w, err := pdfWriter(o, conf)
		if err != nil {
			return nil, err
		}
		w.OutputFile, w.Record, w.Resume = o.Output, o.Record, o.Resume
		return w, nil
	case internal.FormatLex:
		return &lex.LexWriter{}, nil
	case formatPandocMarkdown:
		return &inquireWriter{format: o.To, titlePage: o.tpl}, nil
	case formatDOC, "epub", "fb2", "rtf":
		dual, err := dualOptions(o, conf)
		if err != nil {
			return nil, err
		}
		return &bundleWriter{format: o.To, opt: office.BundleOptions{Elements: elements,
			ScriptLanguage: conf.Language(o.SceneIn), Page: pageFor(o), TitlePage: o.tpl,
			TitlePictures: o.TitlePictures, Dual: dual, PageNumbers: o.To == formatDOC}}, nil
	case internal.FormatFountain:
		lang := conf.Language(o.SceneOut)
		return &fountain.FountainWriter{SceneConfig: conf.Scenes(o.SceneOut), Language: &lang}, nil
	case internal.FormatFDX:
		return &fdx.FDXWriter{TemplatePath: o.TemplatePath, Revisions: o.Revisions, Lock: o.Lock,
			Tags: o.Breakdown, LineTags: o.LineTags, Mode: o.Mode, Elements: elements}, nil
	case internal.FormatHTML:
		dual, err := dualOptions(o, conf)
		if err != nil {
			return nil, err
		}
		return &html.HTMLWriter{Elements: elements, ScriptLanguage: conf.Language(o.SceneIn), Page: pageFor(o),
			RTL: rtlFor(conf, o), TitlePage: o.tpl,
			TitlePictures: o.TitlePictures, Dual: dual}, nil
	case internal.FormatLaTeX:
		return &latex.LaTeXWriter{Template: o.TemplatePath, Elements: elements, ScriptLanguage: conf.Language(o.SceneIn),
			TitlePage: o.tpl}, nil
	case formatFDR:
		return &fdr.FDRWriter{Revisions: o.Revisions, Elements: elements}, nil
	case "osf":
		return &osf.OSFWriter{Version: o.OSFVersion, Mode: o.Mode}, nil
	case "fadein":
		return &fadeInWriter{osf.OSFWriter{Version: o.OSFVersion, Mode: o.Mode}}, nil
	case "trelby":
		return &trelby.TrelbyWriter{Mode: o.Mode}, nil
	case "kitsp":
		return &kitsp.KITWriter{}, nil
	case "celtx":
		return &celtx.CeltxWriter{Tags: o.Breakdown, LineTags: o.LineTags, Mode: o.Mode, Kind: celtx.KindFor(o.Elements)}, nil
	case "docx":
		dual, err := dualOptions(o, conf)
		if err != nil {
			return nil, err
		}
		return &office.DOCXWriter{Elements: elements, ScriptLanguage: conf.Language(o.SceneIn), Page: pageFor(o),
			TitlePage: o.tpl, TitlePictures: o.TitlePictures,
			Dual: dual}, nil
	case "odt":
		dual, err := dualOptions(o, conf)
		if err != nil {
			return nil, err
		}
		return &office.ODTWriter{Elements: elements, ScriptLanguage: conf.Language(o.SceneIn), Page: pageFor(o),
			TitlePage: o.tpl, TitlePictures: o.TitlePictures,
			Dual: dual}, nil
	}
	return nil, fmt.Errorf("%s is not a supported output type", o.To)
}

// mergesOmitted tells whether o prints OMITTED runs as one in its
// format: not FDX, Fountain or lex, which keep one heading a number, nor
// the PDF, whose writer merges them itself (in its measures too).
func mergesOmitted(o Options) bool {
	switch o.To {
	case internal.FormatFDX, internal.FormatFountain, internal.FormatLex, internal.FormatPDF:
		return false
	}
	return o.MergeOmitted
}

// external makes the formats that need another program.
func external(o Options, conf rules.TOMLConf, screenplay lex.Screenplay) error {
	if o.Output == "-" || o.Output == "" {
		return fmt.Errorf("%s needs an output file (-o)", o.To)
	}
	switch o.To {
	case "htmlpdf":
		return htmlPDF(o, conf, screenplay)
	case "latexpdf":
		return latexPDF(o, conf, screenplay)
	}
	if f, _ := FormatFor(o.To); f.Needs == needsCalibre {
		return calibre(o, conf, screenplay)
	}
	return pandoc(o, screenplay)
}

// writeAs writes the screenplay as format (HTML or LaTeX, which another
// program makes o.To from) with o's settings, its title page template
// among them, as createWriter makes that format's writer.
func writeAs(format string, o Options, conf rules.TOMLConf, screenplay lex.Screenplay) (*bytes.Buffer, error) {
	o.To = format
	w, err := createWriter(o, conf)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err := w.Write(&buf, screenplay); err != nil {
		return nil, err
	}
	return &buf, nil
}

// runProgram runs another program, its output shown on standard error
// as it comes; when it fails, the error says the program and the line
// that tells why: a TeX error (a line that starts "! "), else its last.
func runProgram(cmd *exec.Cmd) error {
	var said bytes.Buffer
	out := io.MultiWriter(os.Stderr, &said)
	cmd.Stderr = out
	if cmd.Stdout == nil {
		cmd.Stdout = out
	}
	err := cmd.Run()
	if err == nil {
		return nil
	}
	why := ""
	for _, line := range strings.Split(said.String(), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "! ") {
			why = line
			break
		}
		if line != "" {
			why = line
		}
	}
	name := filepath.Base(cmd.Path)
	if why == "" {
		return fmt.Errorf("%s: %w", name, err)
	}
	return fmt.Errorf("%s: %w: %s", name, err, why)
}

// tempFile writes data to a temporary file with the pattern's extension;
// remove removes it.
func tempFile(pattern string, data []byte) (name string, remove func(), err error) {
	f, err := os.CreateTemp("", pattern)
	if err != nil {
		return "", nil, err
	}
	remove = func() { os.Remove(f.Name()) }
	if _, err := f.Write(data); err != nil {
		f.Close()
		remove()
		return "", nil, err
	}
	if err := f.Close(); err != nil {
		remove()
		return "", nil, err
	}
	return f.Name(), remove, nil
}

func htmlPDF(o Options, conf rules.TOMLConf, screenplay lex.Screenplay) error {
	wkhtmltopdf, err := exec.LookPath("wkhtmltopdf")
	if err != nil {
		return errors.New("'htmlpdf' output requires wkhtmltopdf, but it could not be found in your system's PATH")
	}
	buf, err := writeAs(internal.FormatHTML, o, conf, screenplay)
	if err != nil {
		return fmt.Errorf("converting to HTML for wkhtmltopdf: %w", err)
	}
	name, remove, err := tempFile("lexington_*.html", buf.Bytes())
	if err != nil {
		return err
	}
	defer remove()
	cmd := exec.Command(wkhtmltopdf,
		"--page-size", "Letter",
		"--margin-top", "0.75in",
		"--margin-right", "0.75in",
		"--margin-bottom", "0.75in",
		"--margin-left", "0.75in",
		"--encoding", "UTF-8",
		"--print-media-type",
		name, o.Output)
	log.Printf("Running wkhtmltopdf to create PDF from HTML...")
	return runProgram(cmd)
}

// latexCommand is the LaTeX installed: pdflatex, xelatex or lualatex.
func latexCommand() string {
	for _, c := range []string{"pdflatex", "xelatex", "lualatex"} {
		if _, err := exec.LookPath(c); err == nil {
			return c
		}
	}
	return ""
}

func latexPDF(o Options, conf rules.TOMLConf, screenplay lex.Screenplay) error {
	latexCmd := latexCommand()
	if latexCmd == "" {
		return errors.New("'latexpdf' output requires pdflatex, xelatex, or lualatex, " +
			"but none could be found in your system's PATH")
	}
	buf, err := writeAs(internal.FormatLaTeX, o, conf, screenplay)
	if err != nil {
		return fmt.Errorf("converting to LaTeX: %w", err)
	}
	// in a folder of its own: LaTeX writes its .aux and .log beside the PDF
	dir, err := os.MkdirTemp("", "lexington-latex-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	tex := filepath.Join(dir, "script.tex")
	if err = os.WriteFile(tex, buf.Bytes(), 0o644); err != nil {
		return err
	}
	log.Printf("Running %s to create PDF from LaTeX...", latexCmd)
	cmd := exec.Command(latexCmd, "-interaction=nonstopmode", "-output-directory", dir, tex)
	if err = runProgram(cmd); err != nil {
		return err
	}
	data, err := os.ReadFile(filepath.Join(dir, "script.pdf"))
	if err != nil {
		return err
	}
	return os.WriteFile(o.Output, data, 0o644)
}

func pandoc(o Options, screenplay lex.Screenplay) error {
	pandoc, err := exec.LookPath("pandoc")
	if err != nil {
		return fmt.Errorf("'%s' output requires pandoc (InQuire, Lexington's document engine, does not write it), "+
			"but it could not be found in your system's PATH", o.To)
	}
	title, author := titleAuthor(screenplay)
	var buf bytes.Buffer
	if err := (&markdown.MarkdownWriter{TitlePage: o.tpl}).Write(&buf, screenplay); err != nil {
		return fmt.Errorf("converting to Markdown for pandoc: %w", err)
	}
	args := []string{"--from=markdown", "--to=" + o.To, "-o", o.Output}
	if title != "" {
		args = append(args, "--metadata", "title="+title)
	}
	if author != "" {
		args = append(args, "--metadata", "author="+author)
	}
	cmd := exec.Command(pandoc, args...)
	cmd.Stdin = &buf
	log.Printf("Running pandoc to create %s...", o.Output)
	return runProgram(cmd)
}

// titleAuthor are the title page's title and author.
func titleAuthor(screenplay lex.Screenplay) (title, author string) {
	for _, line := range screenplay {
		switch line.Type {
		case "Title":
			title = lex.Unstyled(lex.StripNotes(line.Contents))
		case "Author":
			author = lex.Unstyled(lex.StripNotes(line.Contents))
		}
	}
	return title, author
}

// calibre makes the e-book formats with Calibre's ebook-convert, from
// Lexington's HTML (its layout and styles); a PRC is a MOBI.
func calibre(o Options, conf rules.TOMLConf, screenplay lex.Screenplay) error {
	convert, err := exec.LookPath("ebook-convert")
	if err != nil {
		return fmt.Errorf("'%s' output requires Calibre's ebook-convert (InQuire, Lexington's document engine, "+
			"writes EPUB, not this), but it could not be found in your system's PATH", o.To)
	}
	dir, err := os.MkdirTemp("", "lexington-ebook-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	buf, err := writeAs(internal.FormatHTML, o, conf, screenplay)
	if err != nil {
		return fmt.Errorf("converting to HTML for ebook-convert: %w", err)
	}
	in := filepath.Join(dir, "script.html")
	if err = os.WriteFile(in, buf.Bytes(), 0o644); err != nil {
		return err
	}
	ext := o.To
	if ext == "prc" {
		ext = "mobi"
	}
	out := filepath.Join(dir, "book."+ext)
	args := []string{in, out}
	if title, author := titleAuthor(screenplay); title != "" || author != "" {
		if title != "" {
			args = append(args, "--title", title)
		}
		if author != "" {
			args = append(args, "--authors", author)
		}
	}
	cmd := exec.Command(convert, args...)
	log.Printf("Running ebook-convert to create %s...", o.Output)
	if err = runProgram(cmd); err != nil {
		return err
	}
	data, err := os.ReadFile(out)
	if err != nil {
		return err
	}
	return os.WriteFile(o.Output, data, 0o644)
}

// fadeInWriter writes a .fadein's zip, its OSF document alone in it (to
// standard output; a file gets writeFadeIn).
type fadeInWriter struct{ osf.OSFWriter }

func (w *fadeInWriter) Write(out io.Writer, s lex.Screenplay) error {
	data, err := osf.FadeInZip(w.Document(s), nil)
	if err != nil {
		return err
	}
	_, err = out.Write(data)
	return err
}

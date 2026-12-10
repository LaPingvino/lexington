package pdfin

import (
	"context"

	"github.com/LaPingvino/inquire/pdfread"

	"github.com/LaPingvino/lexington/lex"
	"github.com/LaPingvino/lexington/rules"
)

// Options for reading a PDF.
type Options struct {
	// RevisionOrder is the order of the revision sets (a key of
	// lex.RevisionSequences, "" the WGA's) ReadRevisions sorts the sets of
	// one day by and takes the set of a mark from when the PDF names none.
	RevisionOrder string
	// RevisionOrders are orders of one's own by key (a settings file's),
	// one named as a built-in taking its place.
	RevisionOrders map[string]lex.RevisionSequence
	// OCR reads pages without text (a scanned script); without it such
	// a PDF is an error.
	OCR pdfread.OCR
	// OCRText has OCR read the scanned pages that carry a text layer too
	// (a poor OCR's, made with the scan: see pdfread.GarbledPages), in place of
	// it; a page OCR cannot read keeps its layer.
	OCRText bool
	// Progress, if set, is told how many of the pages are read.
	Progress func(done, pages int)
	// Skipped, if set, is told of a page that could not be read (a broken
	// stream, a scan in a format that cannot be decoded); the script is
	// read without it.
	Skipped func(page int, err error)
	// Context, if set, stops the reading when it is done (a Cancel
	// button): reading returns its error.
	Context context.Context
	// MaxPages, if more than 0, reads only the first so many pages: enough
	// to tell what a PDF is (a title page and the pages after it) without
	// reading a whole book.
	MaxPages int
	// Scenes are the words scene headings start with in the script's
	// language (Lexington's settings: Scenes["ru"]); nil is English.
	Scenes []string
	// Extensions are a cue's extensions in the script's language
	// (Lexington's settings: Language("ru").Extensions), English's too:
	// what OCR misreads on a cue's line is put right to the nearest.
	Extensions []string
	// ParenMerge is when a parenthetical centred across a speech's two
	// columns (a speech and its translation side by side) goes to both
	// sides of the dual dialogue it is read as: "" or never, the first
	// side only.
	ParenMerge lex.ParenMerge
	// ImportNotes writes the readings in doubt into the script as notes
	// (lex.Doubt: "[[import proper-noun: … — \"jews\" → \"Jews\"]]"),
	// for the writer to decide (fountain.Doubts, fountain.ApplyDoubt).
	ImportNotes bool
	// Pattern is the heading pattern the PDF's format printed its scene
	// headings by (rules.Format.ScenePattern: "{n}. {io} {place}.
	// {time}."), when it is known: a heading that reads by it comes back
	// as the script has it (rules.Language.Unprinted: INT. HOUSE - NIGHT
	// #12#), read in Language (the zero Language: English). A number
	// the format gave a heading without one comes back as its own.
	Pattern  string
	Language rules.Language
}

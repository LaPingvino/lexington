package cli

import (
	"encoding/csv"
	"errors"
	"strconv"

	"github.com/LaPingvino/lexington/lex"
	"github.com/LaPingvino/lexington/pdfin"
)

// -pages: a script's pages as CSV. A PDF's are its own, as it prints
// them (pdfin.ReadPages: the number on the page, the revision its header
// or marks say, an OMITTED page); any other script's are the pages
// Lexington's PDF prints it on with the same settings (Pages: their
// labels, a lock's A-pages, the revised ones).

// pageColumn is the pages' first column, and the help's topic of the page.
const pageColumn = "page"

// writePrintedPages writes a PDF input's pages, as it prints them.
func writePrintedPages(o Options, s lex.Screenplay, pages []pdfin.PrintedPage) error {
	rows := [][]string{{pageColumn, "label", "revision", "kind", "marked lines", "first line"}}
	for _, p := range pages {
		kind := ""
		switch {
		case p.Title:
			kind = "title"
		case p.Omitted:
			kind = "omitted"
		}
		first := ""
		if p.From >= 0 && p.From < p.To && p.From < len(s) {
			first = lex.Unstyled(s[p.From].Contents)
		}
		rows = append(rows, []string{strconv.Itoa(p.Number), p.Label, p.Set.Name, kind,
			strconv.Itoa(len(p.Marked)), first})
	}
	return writeCSV(o, rows)
}

// writePages writes the pages Lexington's PDF prints the script on.
func writePages(o Options, s lex.Screenplay) error {
	pages, err := Pages(s, o)
	if err != nil {
		return err
	}
	rows := [][]string{{pageColumn, "label", "revision", "kind"}}
	for i, p := range pages {
		kind := ""
		if p.New {
			kind = "new"
		}
		rows = append(rows, []string{strconv.Itoa(i + 1), p.Label, p.Revision, kind})
	}
	return writeCSV(o, rows)
}

// writeCSV writes rows as CSV to o.Output.
func writeCSV(o Options, rows [][]string) error {
	out, closeOut, err := openOutput(o)
	if err != nil {
		return err
	}
	w := csv.NewWriter(out)
	if err := w.WriteAll(rows); err != nil {
		return errors.Join(err, closeOut())
	}
	return closeOut()
}

// SPDX-License-Identifier: MIT OR GPL-3.0-or-later

package versions

import (
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/LaPingvino/lexington/bundle"
	"github.com/LaPingvino/lexington/lex"
)

// Import as Version (Accolade's docs/help/versions.md): a file from
// someone else becomes a version "from their side": received, on a line
// of its own (theirs), based on the version of ours it resembles most,
// never changing the script's text. Several files at once (a folder of
// revised PDFs, White, Blue, Pink) rebuild a history: in the order of
// their sets, each based on the one before; their sets are their
// colours, and the marks they came with (a PDF's *, an FDX's revision
// marks) are kept beside each one (Version.Marks). Its line becomes the
// official one if none is yet, or if chosen.

// Received is a file from someone else, read: what ImportReceived keeps
// of it.
type Received struct {
	// Name is its file's name
	Name string
	// Text is its text, as a version of the script (or of a document)
	// keeps it
	Text string
	// Sets are the sets it names, oldest first; Marks its marked lines
	Sets  []lex.RevisionSet
	Marks []Mark
	// Date is its latest set's (Dated), else the file's
	Date  time.Time
	Dated bool
	// Colour is the set it is (its latest), "" none
	Colour string
}

// Title is how an import names the version: its set, else the file's
// name without its extension.
func (f *Received) Title() string {
	if f.Colour != "" {
		return f.Colour
	}
	return strings.TrimSuffix(f.Name, filepath.Ext(f.Name))
}

// Plan is what ImportReceived does with the files read.
type Plan struct {
	From string // who they came from
	// Base is the version the first is based on ("" none)
	Base string
	// Official: their line becomes the official one
	Official bool
	Files    []*Received // in order
	Ext      string      // the snapshots' extension (Ext)
	// DocName: the files are versions of the document beside the script
	// of that name, read in DocLang; "" the script's
	DocName, DocLang string
}

// documentIn is the document the plan's files are versions of (its id,
// declared in h), "" the script; one's own document versions go on
// one's own line.
func (p Plan) documentIn(h *History, line *string) string {
	if strings.TrimSpace(p.DocName) == "" {
		return ""
	}
	id, _ := h.DocumentNamed(p.DocName)
	h.EnsureDocument(id, strings.TrimSpace(p.DocName), p.DocLang)
	if p.From == Me {
		*line = MainLine
	}
	return id
}

// ReceivedLine is the line of versions from from: the one named so, else
// a new one named after them.
func (h *History) ReceivedLine(from string) string {
	for _, l := range h.Lines {
		if l.Name != "" && strings.EqualFold(l.Name, from) {
			return l.ID
		}
	}
	base := Slug(from)
	if base == KindDraft || base == MainLine {
		base = "theirs"
	}
	id := base
	for i := 2; slices.ContainsFunc(h.Lines, func(l Line) bool { return l.ID == id }) ||
		slices.ContainsFunc(h.Versions, func(d Version) bool { return d.Line == id }); i++ {
		id = fmt.Sprintf("%s-%d", base, i)
	}
	return id
}

// like is the version the plan's i'th file becomes, on line, a version of
// doc ("" the script), based on prev ("" nothing).
func (p Plan) like(i int, line, doc, prev string) Version {
	f := p.Files[i]
	like := Version{Name: f.Title(), Kind: KindDraft, From: p.From, Line: line, Document: doc}
	if f.Colour != "" {
		like.Kind, like.Colour = KindIssue, f.Colour
		if f.Dated {
			like.Issued = f.Date.Format("2006-01-02")
		}
	}
	if prev != "" {
		like.Parents = []string{prev}
	} else {
		like.Parents = []string{}
	}
	return like
}

// dateOf is the date of the plan's i'th file: its own, or the next's when
// only the file's time is known and the next went out before it.
func (p Plan) dateOf(i int) time.Time {
	f := p.Files[i]
	date := f.Date
	if !f.Dated && i+1 < len(p.Files) && p.Files[i+1].Dated && p.Files[i+1].Date.Before(date) {
		date = p.Files[i+1].Date // the file's time, not when it went out: not after the next
	}
	return date
}

// marksFile is the file of the marks f came with, for its version d (whose
// Marks it sets).
func marksFile(f *Received, d *Version) (bundle.File, error) {
	set := MarkSet{From: f.Name, Draft: d.ID, Marks: f.Marks}
	for _, s := range f.Sets {
		set.Sets = append(set.Sets, MarkedSet{Name: s.Name, Date: s.Date})
	}
	data, err := json.MarshalIndent(set, "", "  ")
	if err != nil {
		return bundle.File{}, err
	}
	d.Marks = Dir + d.ID + "/marks.json"
	return bundle.File{Name: d.Marks, Data: append(data, '\n')}, nil
}

// ImportReceived is what to write for the plan in the store r has: the
// versions (oldest first) and their files, history.toml with them.
func ImportReceived(r Reader, p Plan, now time.Time) ([]Version, []bundle.File, error) {
	h, err := Read(r)
	if err != nil {
		return nil, nil, err
	}
	if len(p.Files) == 0 {
		return nil, nil, errors.New(T("no file to import"))
	}
	if p.Base != "" {
		if _, ok := h.ByID(p.Base); !ok {
			return nil, nil, errors.New(T("version “%s” is not in the history", p.Base))
		}
	}
	line := h.ReceivedLine(p.From)
	doc := p.documentIn(h, &line)
	var out []Version
	var files []bundle.File
	prev := p.Base
	for i, f := range p.Files {
		like := p.like(i, line, doc, prev)
		d, fs := h.Stored(r, like, []byte(f.Text), p.Ext, nil, now)
		if date := p.dateOf(i); !date.IsZero() {
			d.Date = date.UTC().Truncate(time.Second)
		}
		if len(f.Marks) > 0 {
			marks, merr := marksFile(f, &d)
			if merr != nil {
				return nil, nil, merr
			}
			fs = append(fs, marks)
		}
		if doc != "" {
			d = h.AddToDocument(d)
		} else {
			d = h.AddReceived(d, p.Official)
		}
		for i, l := range h.Lines {
			if l.ID == line && l.Name == "" && line != MainLine {
				h.Lines[i].Name = p.From
			}
		}
		files = append(files, fs...)
		out = append(out, d)
		prev = d.ID
	}
	idx, err := h.Files()
	if err != nil {
		return nil, nil, err
	}
	return out, append(files, idx...), nil
}

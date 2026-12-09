// SPDX-License-Identifier: MIT OR GPL-3.0-or-later

// Package versions is a script's versions as Accolade keeps them in its
// bundle (an .accolade, or a folder holding its extras): a graph of
// snapshots, each never changed once kept, with what is known of it (its
// name, kind, who it came from and went to, its date, colour, parents and
// line), in assets/drafts/history.toml beside the snapshots. Documents
// beside the script (a synopsis, a treatment, a source) are versions in
// the same history.
//
// It reads and checks the history (Read, Parse, Check), keeps a version
// (NewAs, Stored, Add), imports files from someone else as versions
// (ImportReceived), takes one out or marks it withdrawn (Without,
// MarkWithdrawn, Back), and merges a copy edited elsewhere into the
// script (MergeState). Nothing here writes a file: each returns the
// files to write (bundle.File, names relative to the bundle), which the
// caller writes as it writes its bundle.
//
// Accolade uses it for its Versions view; lexington -versions and the
// flags beside it (cli) for the command line.
package versions

import (
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/LaPingvino/lexington/msgs"
)

// Dir is the store's folder among a bundle's files.
const Dir = "assets/drafts/"

// KindSource is a source lock's kind: the source as it was when a stage
// was locked.
const KindSource = "source"

// RevisionsName is the imported revisions' file (the marks an FDX came
// with, on the issue its text was kept as) among a bundle's files.
const RevisionsName = "assets/production/revisions.json"

// Reader reads one of the store's files by its name in the bundle
// (fs.ErrNotExist: it is not there). One that also has Names() []string
// (every file's name) is checked against those, without reading each.
type Reader interface {
	ReadExtra(rel string) ([]byte, error)
}

// T is a message, through msgs.Translate (Accolade's translates it).
func T(format string, args ...any) string { return msgs.Translate(format, args...) }

// TN is a message with a count, through msgs.TranslateN.
func TN(n int, one, other string, a ...any) string { return msgs.TranslateN(n, one, other, a...) }

// TL marks a message to translate where it is shown, not here.
func TL(s string) string { return s }

// ErrLaterIssue: an issue a later one is built on is not taken out.
var ErrLaterIssue = errors.New(TL("a later issue is built on it"))

// RevisionsFile is revisions.json (RevisionsName): the marks an FDX
// came with.
type RevisionsFile struct {
	Version  int      `json:"version"`
	Imported *MarkSet `json:"imported,omitempty"`
}

// MarkSet are the marks a received file came with (an FDX's revision
// marks, a revised PDF's *), on the version its text was kept as.
type MarkSet struct {
	From  string      `json:"from"`  // the file's name
	Draft string      `json:"draft"` // the version's id
	Sets  []MarkedSet `json:"sets"`  // the sets its text uses, oldest first
	Marks []Mark      `json:"marks"` // by line of the version's text
}

// MarkedSet is a revision set a file names, with its date.
type MarkedSet struct {
	Name string    `json:"name"`
	Date time.Time `json:"date,omitzero"`
}

// Mark is a marked line.
type Mark struct {
	Line int    `json:"line"` // from 0
	Set  string `json:"set"`
	Text string `json:"text"` // the line's text, to check
}

// ReadMarks are the marks the version d came with (its Marks file: a
// revised PDF's *, an FDX's revision marks), nil if none or unreadable.
func ReadMarks(r Reader, d Version) *MarkSet {
	if d.Marks == "" {
		return nil
	}
	data, err := r.ReadExtra(d.Marks)
	if err != nil {
		return nil
	}
	var m MarkSet
	if json.Unmarshal(data, &m) != nil {
		return nil
	}
	return &m
}

// On are the marks by line of lines (a version's body), each kept only
// where its line still says what it said.
func (m *MarkSet) On(lines []string) []string {
	out := make([]string, len(lines))
	for _, k := range m.Marks {
		if k.Line >= 0 && k.Line < len(lines) && strings.TrimSpace(lines[k.Line]) == strings.TrimSpace(k.Text) {
			out[k.Line] = k.Set
		}
	}
	return out
}

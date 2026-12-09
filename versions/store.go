// SPDX-License-Identifier: MIT OR GPL-3.0-or-later

package versions

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"
	"time"
	"unicode"

	"golang.org/x/text/unicode/norm"

	"github.com/LaPingvino/lexington/bundle"
)

// The store (Accolade's drafts, Joop 2026-11-20): earlier versions of
// the script, and of its source, kept with it so one can go back. A
// version is kept under a name at any time; production's issues (White,
// Blue …) are versions of the kind "issue", in the same store.
//
// The store is among the script's extras (a bundle's assets/drafts/, or
// a folder holding them as a bundle does):
//
//	assets/drafts/drafts.json            the index
//	assets/drafts/01-first-draft/text.fountain
//	assets/drafts/02-for-anna/text.fountain
//	assets/drafts/02-for-anna/source.md  the source, when it changed
//
// The index names each draft's text and source by their files, so a text
// (or a source) the same as one stored already is not stored again: the
// new draft names the one there. A draft whose text and source are both
// stored already has no folder of its own.

// IndexName is drafts.json, the index from before history.toml.
const IndexName = Dir + "drafts.json"

// A version's kind: one saved while writing, or an issued
// revision (step 4).
const (
	KindDraft = "draft"
	KindIssue = "issue"
)

// Version is one version in the store: a snapshot that is never
// changed once kept, and what is known of it.
type Version struct {
	ID   string    `json:"id"` // its folder's name: 02-for-anna
	Name string    `json:"name"`
	Date time.Time `json:"date"`
	Kind string    `json:"kind"`
	// Colour is an issue's revision set ("Blue": lex.RevisionName), and
	// Issued the date it was issued with ("2026-11-20"), which may be
	// another than the day it was kept (revisions.go)
	Colour string `json:"colour,omitempty"`
	Issued string `json:"issued,omitempty"`
	// Text is the file holding its text, in the bundle's names; Source
	// its source's ("" none, or kept in the script itself)
	Text   string `json:"text"`
	Source string `json:"source,omitempty"`
	// Made is what an issue changed in the production block, so that
	// Withdraw Last Issue… takes back what it made and nothing else
	// (issue_undo.go); nil for a draft, an import and an issue kept
	// before Accolade noted it
	Made *IssueMade `json:"made,omitempty"`
	// Withdrawn is the day an issue was marked withdrawn ("2026-12-03";
	// "" not). An issue that may have gone out is never taken out of the
	// store (issue_undo.go): withdrawn, it keeps its text, and its colour
	// is never given to other changes; it is only no longer a set of its
	// own (the open set counts from the issue before it)
	Withdrawn string `json:"withdrawn,omitempty"`
	// MergedFrom is the outside copy a merge took changes from (its
	// file's name), and Base the draft it was compared against
	// (merge.go); "" for any other draft
	MergedFrom string `json:"mergedFrom,omitempty"`
	Base       string `json:"base,omitempty"`
	// What history.toml adds (history.go): the versions it is based on,
	// the line it is on, who it came from (Me: kept here) and went
	// to, and whether it was received from someone else
	Parents  []string `json:"parents,omitempty"`
	Line     string   `json:"line,omitempty"`
	From     string   `json:"from,omitempty"`
	To       string   `json:"to,omitempty"`
	Received bool     `json:"received,omitempty"`
	// Marks is the file of the marks a received version came with (a
	// revised PDF's *, an FDX's RevisionIDs: MarkSet), used where
	// there is no version before it to diff (revisions.go); "" none
	Marks string `json:"marks,omitempty"`
	// Document is the document beside the script this is a version of
	// (history.go's documents: a synopsis, a treatment, a source), its
	// snapshot Markdown; "" the script (or the Markdown document) itself
	Document string `json:"document,omitempty"`
	// Extra are history.toml's keys for it that this package does not
	// know, written back as read
	Extra map[string]any `json:"-"`
	// AlsoBasedOn is a second parent for History.Add (a merge's: the
	// received version its changes were taken from); not kept
	AlsoBasedOn string `json:"-"`
}

// IssueMade is what an issue changed in the production block besides
// its revision line.
type IssueMade struct {
	// Revision is the revision line's value before ("" none)
	Revision string `json:"revision"`
	// SceneLock: the issue locked the scene numbers (the first does, if
	// they were not)
	SceneLock bool `json:"sceneLock,omitempty"`
	// PageLock: the issue wrote the page lock (locked the pages first or
	// again); PagesBefore are the lock's lines before it ("" none)
	PageLock    bool   `json:"pageLock,omitempty"`
	PagesBefore string `json:"pagesBefore,omitempty"`
}

// Index is drafts.json.
type Index struct {
	Version int       `json:"version"`
	Drafts  []Version `json:"drafts"`
}

// IndexIn is the drafts' index if files hold it, else "".
func IndexIn(files []bundle.File) string {
	idx := ""
	for _, f := range files {
		switch f.Name {
		case HistoryName:
			return HistoryName
		case IndexName:
			idx = IndexName
		}
	}
	return idx
}

// ReadMain are the drafts in the store, oldest first as kept (none if
// there is no index): history.toml's versions, or drafts.json's from
// before it (history.go).
func ReadMain(r Reader) ([]Version, error) {
	h, err := Read(r)
	if err != nil {
		return nil, err
	}
	return h.MainVersions(), nil
}

// Slug is a draft's name as a folder's: letters and digits in lower
// case, accents taken off, the rest a dash; at most 40 long.
func Slug(name string) string {
	var b strings.Builder
	dash := false
	for _, r := range norm.NFD.String(name) {
		switch {
		case unicode.Is(unicode.Mn, r):
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			if r < 128 {
				b.WriteRune(unicode.ToLower(r))
				dash = false
			} else if !dash && b.Len() > 0 {
				b.WriteByte('-')
				dash = true
			}
		default:
			if !dash && b.Len() > 0 {
				b.WriteByte('-')
				dash = true
			}
		}
		if b.Len() >= 40 {
			break
		}
	}
	s := strings.Trim(b.String(), "-")
	if s == "" {
		return KindDraft
	}
	return s
}

// New is what to add to the store for a draft: its entry and the
// files to write (the index among them). text is the script; ext its
// text file's extension (.fountain, .md); source is the source's
// Markdown, nil for none. A text (and a source) the same as one stored is
// not stored again. With skipSame, nothing is added if the text and the
// source are both the same as a stored draft's (no files, ok false).
func New(r Reader, name, kind string, text []byte, ext string, source []byte, now time.Time,
	skipSame bool) (d Version, files []bundle.File, ok bool, err error) {
	return NewAs(r, Version{Name: name, Kind: kind}, text, ext, source, now, skipSame)
}

// NewAs is New for a draft as like is (its name, kind, an
// issue's colour and date).
func NewAs(r Reader, like Version, text []byte, ext string, source []byte, now time.Time,
	skipSame bool) (d Version, files []bundle.File, ok bool, err error) {
	h, err := Read(r)
	if err != nil {
		return Version{}, nil, false, err
	}
	d, files = h.Stored(r, like, text, ext, source, now)
	if skipSame && len(files) == 0 {
		return Version{}, nil, false, nil
	}
	d = h.Add(d)
	idx, err := h.Files()
	if err != nil {
		return Version{}, nil, false, err
	}
	return d, append(files, idx...), true, nil
}

// stored is a version as like is, with its id and its text's (and
// source's) file in the store, and the files to write for them: none for
// a text (or source) the same as one stored already. It is not in the
// History yet (add, addReceived).
func (h *History) Stored(r Reader, like Version, text []byte, ext string, source []byte,
	now time.Time) (d Version, files []bundle.File) {
	name, kind := like.Name, like.Kind
	ds := h.Versions
	name = strings.TrimSpace(name)
	if name == "" {
		name = T("Version %d", len(ds)+1)
	}
	d = like
	d.Name, d.Date, d.Kind = name, now.UTC().Truncate(time.Second), cmp.Or(kind, KindDraft)
	d.Text, d.Source, d.Withdrawn = "", "", ""
	d.ID = h.freeID(name)
	// stored already? the latest first
	d.Text = h.storedAs(r, text, func(o Version) string { return o.Text })
	if source != nil {
		d.Source = h.storedAs(r, source, func(o Version) string { return o.Source })
	}
	if d.Text == "" {
		d.Text = Dir + d.ID + "/text" + ext
		files = append(files, bundle.File{Name: d.Text, Data: text})
	}
	if source != nil && d.Source == "" {
		d.Source = Dir + d.ID + "/source.md"
		files = append(files, bundle.File{Name: d.Source, Data: source})
	}
	return d, files
}

// freeID is a new version's id for name: its number and its name's slug,
// with a number after it if another version has that id.
func (h *History) freeID(name string) string {
	taken := map[string]bool{}
	for _, o := range h.Versions {
		taken[o.ID] = true
	}
	base := fmt.Sprintf("%02d-%s", len(h.Versions)+1, Slug(name))
	id := base
	for i := 2; taken[id]; i++ {
		id = fmt.Sprintf("%s-%d", base, i)
	}
	return id
}

// storedAs is the file of the store already holding data, as a version
// names it (file: its text's or its source's), the latest first; "" none.
func (h *History) storedAs(r Reader, data []byte, file func(Version) string) string {
	for i := len(h.Versions) - 1; i >= 0; i-- {
		ref := file(h.Versions[i])
		if ref == "" {
			continue
		}
		if got, err := r.ReadExtra(ref); err == nil && bytes.Equal(got, data) {
			return ref
		}
	}
	return ""
}

// stillThere are the ids of ids that are versions in the History.
func (h *History) stillThere(ids []string) []string {
	var out []string
	for _, id := range ids {
		if _, ok := h.ByID(id); ok {
			out = append(out, id)
		}
	}
	return out
}

// Ext is the extension of a draft's text file.
func Ext(markdown bool) string {
	if markdown {
		return ".md"
	}
	return ".fountain"
}

// Taken is a draft taken out of the store (an issue withdrawn
// or undone: issue_undo.go), its files as they were, so that it can be
// put back as it was: kept for the session only.
type Taken struct {
	Version Version
	Files   []bundle.File // its text and source, read before they went
	Head    bool          // it was the history's head
}

// MarkWithdrawn is the index to write to mark the draft id withdrawn on
// day ("" takes the mark off): nothing else changes, its files stay.
func MarkWithdrawn(r Reader, id, day string) ([]bundle.File, error) {
	return WriteWith(r, func(h *History) error {
		at := slices.IndexFunc(h.Versions, func(d Version) bool { return d.ID == id })
		if at < 0 {
			return errors.New(T("the drafts store has no %s", id))
		}
		h.Versions[at].Withdrawn = day
		return nil
	})
}

// Without is what to write to take the draft id out of the store:
// the index without it (files) and the files only it named (gone; a
// text or source another draft names stays), and the draft as it was.
func Without(r Reader, id string) (files []bundle.File, gone []string, kept Taken, err error) {
	h, err := Read(r)
	if err != nil {
		return nil, nil, kept, err
	}
	ds := h.Versions
	at := slices.IndexFunc(ds, func(d Version) bool { return d.ID == id })
	if at < 0 {
		return nil, nil, kept, errors.New(T("the drafts store has no %s", id))
	}
	kept.Version = ds[at]
	if kept.Version.Withdrawn != "" { // it may have gone out: never deleted (issue_undo.go)
		return nil, nil, kept, errors.New(T("%s was marked withdrawn: it may have gone out, so it stays", kept.Version.Name))
	}
	if kept.Version.Kind == KindIssue &&
		slices.ContainsFunc(ds[at+1:], func(d Version) bool { return d.Kind == KindIssue }) {
		return nil, nil, kept, ErrLaterIssue
	}
	rest := slices.Delete(slices.Clone(ds), at, at+1)
	named := map[string]bool{}
	for _, d := range rest {
		named[d.Text], named[d.Source] = true, true
	}
	for _, f := range []string{kept.Version.Text, kept.Version.Source} {
		if f == "" {
			continue
		}
		data, rerr := r.ReadExtra(f)
		if rerr != nil {
			return nil, nil, kept, errors.New(T("could not read %s: %v", f, rerr))
		}
		kept.Files = append(kept.Files, bundle.File{Name: f, Data: data})
		if !named[f] {
			gone = append(gone, f)
		}
	}
	// its own folder too, once nothing in it is left
	own := Dir + kept.Version.ID + "/"
	if slices.ContainsFunc(gone, func(f string) bool { return strings.HasPrefix(f, own) }) &&
		!slices.ContainsFunc(rest, func(d Version) bool {
			return strings.HasPrefix(d.Text, own) || strings.HasPrefix(d.Source, own)
		}) {
		gone = append(gone, own)
	}
	kept.Head = h.Head == id
	h.Remove(id)
	idx, err := h.Files()
	if err != nil {
		return nil, nil, kept, err
	}
	return idx, gone, kept, nil
}

// Back is what to write to put a withdrawn draft back, last in the
// store: its files where they were if those places are free or hold the
// same, else under a folder of its own (its id taken since: a new id),
// and the index. d is the draft as it is now in the store.
func Back(r Reader, k Taken) (d Version, files []bundle.File, err error) {
	h, err := Read(r)
	if err != nil {
		return d, nil, err
	}
	d = k.Version
	if _, taken := h.ByID(d.ID); taken {
		d.ID = h.freeID(d.Name)
	}
	for _, f := range k.Files {
		got, rerr := r.ReadExtra(f.Name)
		switch {
		case rerr == nil && bytes.Equal(got, f.Data):
			continue // there as it was (another draft names it, or left)
		case errors.Is(rerr, fs.ErrNotExist) && d.ID == k.Version.ID:
			files = append(files, f)
			continue
		}
		moved := Dir + d.ID + "/" + path.Base(f.Name)
		if f.Name == d.Text {
			d.Text = moved
		}
		if f.Name == d.Source {
			d.Source = moved
		}
		files = append(files, bundle.File{Name: moved, Data: f.Data})
	}
	d.Parents = h.stillThere(d.Parents) // based on what it was based on, those still there
	h.EnsureLine(d.Line)
	h.Versions = append(h.Versions, d)
	if k.Head {
		h.Head = d.ID
	}
	if SentOut(d) && h.Official == "" {
		h.Official = d.Line
	}
	idx, err := h.Files()
	if err != nil {
		return d, nil, err
	}
	return d, append(files, idx...), nil
}

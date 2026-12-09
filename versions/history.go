// SPDX-License-Identifier: MIT OR GPL-3.0-or-later

package versions

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"io/fs"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/BurntSushi/toml"

	"github.com/LaPingvino/lexington/bundle"
)

// Versions (docs/help/versions.md; the production map's §5): the drafts
// store (drafts.go) is a graph of versions. Each version is a snapshot
// that is never changed once kept (its text and source files), with what
// is known of it: its name, its kind (saved, sent out, received,
// withdrawn, or a source lock), who it came from and went to, its date,
// the colour it went out as, the versions it is based on (its parents)
// and the line it is on. One line can be the official one: its sent-out
// versions are the revision sets (revisions.go).
//
// The relations live in assets/drafts/history.toml, beside the
// snapshots, wherever the drafts live (a bundle, a plain script's kept
// copy, Name.production/). It is meant to be read and edited by hand:
// editing it changes only what is compared with what, never a text.
// history.toml is checked whenever it is read: a parent that is not
// there, a cycle, a snapshot missing, two versions with one id or an
// official line that is not clear stop it with an error naming the
// version and the line of the file, and nothing writes over it until it
// is right again.
//
// A store from before (drafts.json alone) is read as a History in
// memory (Migrate) and written as history.toml the first time the
// store is written to. drafts.json is written again with every write,
// made from the History (projection), for an older Accolade.
//
// Documents beside the script (a synopsis, a treatment, a source read
// from a PDF) are versions in the same History, each with the document
// it belongs to (document = "synopsis") beside its kind, their snapshots
// Markdown, their names in [documents]. A document's versions are a
// graph of their own: based on its own versions only, never the head
// (the script's text is not theirs), never a revision set; its newest
// is what it is now (latestOf). Lines stay who a version came from, for
// the script and its documents alike. The script's versions alone are
// what the revisions, the margin, Continue from Here and drafts.json
// see (mainVersions, ordered).

const (
	HistoryName = Dir + "history.toml"
	// Me is the person writing, as a version's from: the versions
	// kept in this window
	Me = "me"
	// MainLine is the line the versions kept here go on, unless another
	// is chosen
	MainLine = "me"
)

// The kinds of version as history.toml names them (KindName): saved,
// sent out, received from someone else, withdrawn, a source lock.
const (
	Saved         = "saved"
	Sent          = "sent"
	ReceivedKind  = "received"
	WithdrawnKind = "withdrawn"
	SourceKind    = "source"
)

// Line is a line of versions: one origin's (mine, a producer's,
// the production office's).
type Line struct {
	ID    string
	Name  string
	Extra map[string]any
}

// History is history.toml: the versions, oldest first as kept, and the
// relations between them.
type History struct {
	// Official is the official line's id ("" none yet, or the one line
	// that has sent-out versions: officialLine)
	Official string
	// Head is the version the script's text now comes from: the next
	// version kept is based on it
	Head  string
	Lines []Line
	// Documents are the documents beside the script, by id, with
	// their names ([documents.synopsis] name = "Synopsis")
	Documents []Line
	Versions  []Version
	// Extra are the keys this package does not know, written back as read
	Extra map[string]any
	// Migrated: read from drafts.json, history.toml not written yet
	Migrated bool
}

// Error is history.toml that cannot be used, with where.
type Error struct {
	Line int // in the file, from 1 (0: not known)
	Msg  string
}

func (e *Error) Error() string {
	if e.Line > 0 {
		return T("history.toml, line %d: %s", e.Line, e.Msg)
	}
	return "history.toml: " + e.Msg
}

// Read reads the store's history: history.toml, else drafts.json
// as it would be (migrated), else an empty one. With a reader that can
// read the snapshots, a missing one is an error.
func Read(r Reader) (*History, error) {
	data, err := r.ReadExtra(HistoryName)
	switch {
	case err == nil:
		return readChecked(data, r)
	case !errors.Is(err, fs.ErrNotExist):
		return nil, err
	}
	data, err = r.ReadExtra(IndexName)
	if errors.Is(err, fs.ErrNotExist) {
		return &History{}, nil
	}
	if err != nil {
		return nil, err
	}
	var idx Index
	if err := json.Unmarshal(data, &idx); err != nil {
		return nil, errors.New(T("the drafts' index cannot be read: %v", err))
	}
	imported, from := importedDraftOf(r)
	return Migrate(idx.Drafts, imported, from), nil
}

// readChecked is history.toml's data read and checked against r.
func readChecked(data []byte, r Reader) (*History, error) {
	h, err := Parse(data)
	if err != nil {
		return nil, err
	}
	if err := h.Check(data, r); err != nil {
		return nil, err
	}
	return h, nil
}

// importedDraftOf is the version an FDX's revisions were kept on
// (revisions.json), and the file they came from.
func importedDraftOf(r Reader) (id, from string) {
	data, err := r.ReadExtra(RevisionsName)
	if err != nil {
		return "", ""
	}
	var imp RevisionsFile
	if json.Unmarshal(data, &imp) != nil || imp.Imported == nil {
		return "", ""
	}
	return imp.Imported.Draft, imp.Imported.From
}

// Migrate is the History of a store from before history.toml
// (the production map's §5.7): every draft and issue on one line, mine,
// each based on the one kept before it (a merge on the draft it was
// compared against too); the issues are sent out and the line official;
// an FDX's imported issue (importedID) is received from its file.
// Nothing is lost: every field drafts.json had is kept.
func Migrate(ds []Version, importedID, importedFrom string) *History {
	h := &History{Migrated: true}
	prev := ""
	for _, d := range ds {
		d.Line = MainLine
		d.From = Me
		if d.ID == importedID && importedID != "" {
			d.Received = true
			d.From = cmp.Or(importedFrom, T("an imported file"))
		}
		d.Parents = nil
		if prev != "" {
			d.Parents = append(d.Parents, prev)
		}
		if d.Base != "" && d.Base != prev {
			d.Parents = append(d.Parents, d.Base)
		}
		if d.Kind == KindIssue {
			h.Official = MainLine
		}
		h.Versions = append(h.Versions, d)
		prev = d.ID
	}
	if len(ds) > 0 {
		h.Lines = []Line{{ID: MainLine}}
		h.Head = prev
	}
	return h
}

// The file's own reading and writing.

// Parse reads history.toml (without checking it against the
// snapshots: check).
func Parse(data []byte) (*History, error) {
	var raw map[string]any
	if _, err := toml.Decode(string(data), &raw); err != nil {
		var pe toml.ParseError
		if errors.As(err, &pe) {
			return nil, &Error{Line: pe.Position.Line, Msg: pe.Message}
		}
		return nil, &Error{Msg: err.Error()}
	}
	h := &History{}
	at := func(id string) int { return lineOfID(data, id) }
	for k, v := range raw {
		switch k {
		case "version":
		case "official":
			h.Official = asString(v)
		case "head":
			h.Head = asString(v)
		case "lines":
			m, ok := v.(map[string]any)
			if !ok {
				return nil, &Error{Msg: T("[lines] is a table of lines")}
			}
			h.Lines = namedTables(m)
		case "documents":
			m, ok := v.(map[string]any)
			if !ok {
				return nil, &Error{Msg: T("[documents] is a table of documents")}
			}
			h.Documents = namedTables(m)
		case "versions", "checkpoint": // [[checkpoint]]: the production map's first name for them
			ds, err := versionsOf(v, at)
			if err != nil {
				return nil, err
			}
			h.Versions = append(h.Versions, ds...)
		default:
			if h.Extra == nil {
				h.Extra = map[string]any{}
			}
			h.Extra[k] = v
		}
	}
	return h, nil
}

// versionsOf is a [[versions]] list as versions; at gives the line of
// the file a version's id is on, for the error.
func versionsOf(v any, at func(id string) int) ([]Version, error) {
	list, ok := v.([]map[string]any)
	if !ok {
		return nil, &Error{Msg: T("[[versions]] is a list of versions")}
	}
	var out []Version
	for _, t := range list {
		d, err := versionOf(t)
		if err != nil {
			return nil, &Error{Line: at(d.ID), Msg: err.Error()}
		}
		out = append(out, d)
	}
	return out, nil
}

// asString is v if it is a string, else "".
func asString(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}

// asBool is v if it is a bool, else false.
func asBool(v any) bool {
	if b, ok := v.(bool); ok {
		return b
	}
	return false
}

// namedTables are [lines]' or [documents]' tables, by id: each one's
// name, its other keys kept as read.
func namedTables(m map[string]any) []Line {
	ids := make([]string, 0, len(m))
	for id := range m {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	var out []Line
	for _, id := range ids {
		l := Line{ID: id}
		if t, ok := m[id].(map[string]any); ok {
			for k, v := range t {
				if k == "name" {
					l.Name = asString(v)
					continue
				}
				if l.Extra == nil {
					l.Extra = map[string]any{}
				}
				l.Extra[k] = v
			}
		}
		out = append(out, l)
	}
	return out
}

// versionOf is a [[versions]] table as a version.
func versionOf(t map[string]any) (Version, error) {
	var d Version
	str := func(k string) string {
		switch v := t[k].(type) {
		case string:
			return v
		case time.Time: // a date written bare: 2026-11-20
			return v.Format("2006-01-02")
		}
		return ""
	}
	d.ID = str("id")
	if d.ID == "" {
		return d, errors.New(T("a version without an id"))
	}
	d.Name, d.Line, d.From, d.To = str("name"), str("line"), str("from"), str("to")
	d.Colour, d.Issued, d.Withdrawn = str("colour"), str("sent"), str("withdrawn")
	d.Text, d.Source, d.Marks = str("snapshot"), str("source"), str("marks")
	d.MergedFrom, d.Base = str("merged_from"), str("base")
	d.Document = str("document")
	date, err := dateOf(t["date"], d.ID)
	if err != nil {
		return d, err
	}
	d.Date = date
	d.Parents = parentsOf(t["parents"])
	if d.Text == "" {
		return d, errors.New(T("version “%s” has no snapshot", d.ID))
	}
	if err := setKind(&d, str("kind")); err != nil {
		return d, err
	}
	if r, ok := t["received"].(bool); ok && r { // withdrawn after it was received
		d.Received = true
	}
	if m, ok := t["made"].(map[string]any); ok {
		d.Made = &IssueMade{
			Revision:    asString(m["revision"]),
			SceneLock:   asBool(m["scene_lock"]),
			PageLock:    asBool(m["page_lock"]),
			PagesBefore: asString(m["pages_before"]),
		}
	}
	for k, v := range t {
		if !knownVersionKeys[k] {
			if d.Extra == nil {
				d.Extra = map[string]any{}
			}
			d.Extra[k] = v
		}
	}
	return d, nil
}

// knownVersionKeys are the [[versions]] keys versionOf reads; the others
// are kept as read (Version.Extra).
var knownVersionKeys = map[string]bool{
	"id": true, "name": true, "kind": true, "line": true, "from": true, "to": true, "date": true,
	"sent": true, "colour": true, "withdrawn": true, "parents": true, "snapshot": true, "source": true,
	"merged_from": true, "base": true, "made": true, "received": true, "marks": true, "document": true,
}

// dateOf is a version's date as written (a TOML date, RFC 3339 or
// 2026-11-20 as text), in UTC; the zero time when it has none.
func dateOf(v any, id string) (time.Time, error) {
	switch v := v.(type) {
	case time.Time:
		return v.UTC(), nil
	case string:
		tm, err := time.Parse(time.RFC3339, v)
		if err != nil {
			if tm, err = time.ParseInLocation("2006-01-02", v, time.Local); err != nil {
				return time.Time{}, errors.New(T("version “%s”: the date %q is written as 2026-11-20", id, v))
			}
		}
		return tm.UTC(), nil
	}
	return time.Time{}, nil
}

// parentsOf is a version's parents as written: a list, or one id.
func parentsOf(v any) []string {
	var out []string
	if ps, ok := v.([]any); ok {
		for _, p := range ps {
			if s, ok := p.(string); ok {
				out = append(out, s)
			}
		}
	} else if s, ok := v.(string); ok && s != "" {
		out = []string{s}
	}
	return out
}

// setKind sets d's kind (and what goes with it) from its kind as
// history.toml names it.
func setKind(d *Version, kind string) error {
	switch kind {
	case Saved, "":
		d.Kind = KindDraft
	case Sent:
		d.Kind = KindIssue
	case WithdrawnKind:
		d.Kind = KindIssue
		d.Withdrawn = cmp.Or(d.Withdrawn, d.Issued, d.Date.Local().Format("2006-01-02"))
	case ReceivedKind:
		d.Received = true
		d.Kind = KindDraft
		if d.Colour != "" { // a revision set: one of the line's issues
			d.Kind = KindIssue
		}
	case SourceKind:
		d.Kind = KindSource
	default:
		return errors.New(T("version “%s”: the kind %q is one of saved, sent, received, withdrawn", d.ID, kind))
	}
	return nil
}

// KindName is a version's kind as history.toml names it.
func KindName(d Version) string {
	switch {
	case d.Kind == KindSource:
		return SourceKind
	case d.Kind == KindIssue && d.Withdrawn != "":
		return WithdrawnKind
	case d.Received:
		return ReceivedKind
	case d.Kind == KindIssue:
		return Sent
	}
	return Saved
}

// lineOfID is the line of the file where the version id is written (0
// none).
func lineOfID(data []byte, id string) int {
	if id == "" {
		return 0
	}
	re := regexp.MustCompile(`(?m)^\s*id\s*=\s*["']` + regexp.QuoteMeta(id) + `["']`)
	loc := re.FindIndex(data)
	if loc == nil {
		return 0
	}
	return bytes.Count(data[:loc[0]], []byte("\n")) + 1
}

// files is what to write for the history: history.toml, checked first
// (a History that would not read back is not written).
func (h *History) Files() ([]bundle.File, error) {
	data := h.Encode()
	if err := h.Check(data, nil); err != nil {
		return nil, err
	}
	proj, err := h.Projection()
	if err != nil {
		return nil, err
	}
	return []bundle.File{{Name: HistoryName, Data: data}, proj}, nil
}

// projection is drafts.json made from the History, written with it so
// that an Accolade from before history.toml (0.19) still finds every
// draft and issue. Once history.toml is there it is never read back:
// history.toml is the source, drafts.json only follows it.
func (h *History) Projection() (bundle.File, error) {
	idx, err := json.MarshalIndent(Index{Version: 1, Drafts: h.MainVersions()}, "", "  ")
	if err != nil {
		return bundle.File{}, err
	}
	return bundle.File{Name: IndexName, Data: append(idx, '\n')}, nil
}

// Checking.

// check finds what makes the History unusable: an id twice, a parent
// not there, a cycle, a version on a line or an official line that is
// not clear; with r, a snapshot that is not there. data is the file, for
// the lines the errors name.
func (h *History) Check(data []byte, r Reader) error {
	at := func(id string) int { return lineOfID(data, id) }
	ids := map[string]bool{}
	for _, d := range h.Versions {
		if ids[d.ID] {
			return &Error{Line: at(d.ID), Msg: T("two versions have the id “%s”", d.ID)}
		}
		ids[d.ID] = true
	}
	for _, d := range h.Versions {
		for _, p := range d.Parents {
			if p == d.ID {
				return &Error{Line: at(d.ID), Msg: T("version “%s” is based on itself", d.ID)}
			}
			if !ids[p] {
				return &Error{Line: at(d.ID), Msg: T("version “%s” is based on “%s”, which is not in the history", d.ID, p)}
			}
			if o, _ := h.ByID(p); o.Document != d.Document {
				return &Error{Line: at(d.ID), Msg: T("version “%s” is based on “%s”, a version of another document", d.ID, p)}
			}
		}
	}
	if c := h.Cycle(); c != nil {
		return &Error{Line: at(c[0]), Msg: T("the versions are based on each other in a circle: %s", strings.Join(c, " → "))}
	}
	if h.Head != "" && !ids[h.Head] {
		return &Error{Msg: T("head = “%s”, which is not in the history", h.Head)}
	}
	if d, _ := h.ByID(h.Head); d.Document != "" {
		return &Error{Msg: T("head = “%s”, a version of a document beside the script, not of the script", h.Head)}
	}
	if _, err := h.OfficialLine(); err != nil {
		return err
	}
	if r != nil {
		return h.checkSnapshots(r, at)
	}
	return nil
}

// checkSnapshots finds a version's snapshot (text, source or marks) that
// r does not have; at gives the line of the file a version's id is on.
func (h *History) checkSnapshots(r Reader, at func(id string) int) error {
	there := func(f string) bool {
		_, err := r.ReadExtra(f)
		return err == nil
	}
	if n, ok := r.(interface{ Names() []string }); ok {
		names := n.Names()
		there = func(f string) bool { return slices.Contains(names, f) }
	}
	for _, d := range h.Versions {
		for _, f := range []string{d.Text, d.Source, d.Marks} {
			if f == "" {
				continue
			}
			if !there(f) {
				return &Error{Line: at(d.ID), Msg: T("version “%s”: its snapshot %s is not there", d.ID, f)}
			}
		}
	}
	return nil
}

// cycle is a circle of parents (the ids around it), nil if there is none.
func (h *History) Cycle() []string {
	parents := map[string][]string{}
	for _, d := range h.Versions {
		parents[d.ID] = d.Parents
	}
	const (
		white = iota
		grey
		black
	)
	state := map[string]int{}
	var path []string
	var found []string
	var visit func(id string) bool
	visit = func(id string) bool {
		state[id] = grey
		path = append(path, id)
		for _, p := range parents[id] {
			switch state[p] {
			case grey:
				i := slices.Index(path, p)
				found = append(slices.Clone(path[i:]), p)
				return true
			case white:
				if visit(p) {
					return true
				}
			}
		}
		path = path[:len(path)-1]
		state[id] = black
		return false
	}
	for _, d := range h.Versions {
		if state[d.ID] == white && visit(d.ID) {
			return found
		}
	}
	return nil
}

// SentOut tells whether a version went out as a revision set.
func SentOut(d Version) bool { return d.Kind == KindIssue }

// officialLine is the official line: the one history.toml names, else
// the one line with sent-out versions ("" when none has any). Sent-out
// versions on more than one line with none named is an error, as is a
// named line that has no version or no sent-out one.
func (h *History) OfficialLine() (string, error) {
	lines := map[string]bool{}
	var sentLines []string
	for _, d := range h.MainVersions() { // a document's are never revision sets
		lines[d.Line] = true
		if SentOut(d) && !slices.Contains(sentLines, d.Line) {
			sentLines = append(sentLines, d.Line)
		}
	}
	if h.Official != "" {
		if !lines[h.Official] {
			return "", &Error{Msg: T("official = “%s”, but no version is on that line", h.Official)}
		}
		if !slices.Contains(sentLines, h.Official) {
			return "", &Error{Msg: T("official = “%s”, but nothing on that line was sent out", h.Official)}
		}
		return h.Official, nil
	}
	switch len(sentLines) {
	case 0:
		return "", nil
	case 1:
		return sentLines[0], nil
	}
	return "", &Error{Msg: T(
		"versions on the lines %s were sent out: official = names the one whose sets are the revisions",
		strings.Join(quoted(sentLines), ", "))}
}

func quoted(ss []string) []string {
	out := make([]string, len(ss))
	for i, s := range ss {
		out[i] = strconv.Quote(s)
	}
	return out
}

// ordered are the script's versions with each after the versions it is
// based on, otherwise as kept (the file's order).
func (h *History) Ordered() []Version { return h.OrderedOf("") }

// orderedOf is ordered for the document doc ("" the script).
func (h *History) OrderedOf(doc string) []Version {
	pos := map[string]int{}
	for i, d := range h.Versions {
		if d.Document == doc {
			pos[d.ID] = i
		}
	}
	done := map[string]bool{}
	var out []Version
	var put func(i int)
	put = func(i int) {
		d := h.Versions[i]
		if done[d.ID] {
			return
		}
		done[d.ID] = true // a cycle is checked before: no loop here
		for _, p := range d.Parents {
			if j, ok := pos[p]; ok {
				put(j)
			}
		}
		out = append(out, d)
	}
	for i, d := range h.Versions {
		if d.Document == doc {
			put(i)
		}
	}
	return out
}

// mainVersions are the script's versions, as kept: none of the
// documents' beside it.
func (h *History) MainVersions() []Version {
	return slices.DeleteFunc(slices.Clone(h.Versions), func(d Version) bool { return d.Document != "" })
}

// byID is the version with id (ok false if none).
func (h *History) ByID(id string) (Version, bool) {
	i := slices.IndexFunc(h.Versions, func(d Version) bool { return d.ID == id })
	if i < 0 {
		return Version{}, false
	}
	return h.Versions[i], true
}

// lineName is how the line id is named.
func (h *History) LineName(id string) string {
	for _, l := range h.Lines {
		if l.ID == id && l.Name != "" {
			return l.Name
		}
	}
	if id == MainLine || id == "" {
		return T("Mine")
	}
	return id
}

// ensureLine declares the line id if it is not yet.
func (h *History) EnsureLine(id string) {
	if id != "" && !slices.ContainsFunc(h.Lines, func(l Line) bool { return l.ID == id }) {
		h.Lines = append(h.Lines, Line{ID: id})
	}
}

// add puts d last in the History, based on the head (or what like says),
// on the head's line (or like's), and makes it the head. The first
// sent-out version makes its line official, if none is.
func (h *History) Add(d Version) Version {
	if d.Document != "" {
		return h.AddToDocument(d)
	}
	if d.Parents == nil {
		d.Parents = h.defaultParents(d)
	}
	if off, err := h.OfficialLine(); d.Line == "" && SentOut(d) && err == nil && off != "" {
		d.Line = off // a revision set: on the official line, whatever the head's
	}
	if d.Line == "" {
		d.Line = MainLine
		if len(d.Parents) > 0 {
			if p, ok := h.ByID(d.Parents[0]); ok && p.Line != "" {
				d.Line = p.Line
			}
		}
	}
	d.From = cmp.Or(d.From, Me)
	off, err := h.OfficialLine()
	h.EnsureLine(d.Line)
	h.Versions = append(h.Versions, d)
	h.Head = d.ID
	if SentOut(d) && h.Official == "" && err == nil {
		// the first sent out makes its line official; one there already,
		// named now so that a send from another line does not blur it
		h.Official = cmp.Or(off, d.Line)
	}
	return d
}

// defaultParents are what a version of the script kept here is based on
// when nothing says: the head (else the script's last version), and the
// version a merge compared against and took changes from.
func (h *History) defaultParents(d Version) []string {
	var ps []string
	if h.Head != "" {
		ps = []string{h.Head}
	} else if ms := h.MainVersions(); len(ms) > 0 { // the script's last: a document's is not its
		ps = []string{ms[len(ms)-1].ID}
	}
	if d.Base != "" && !slices.Contains(ps, d.Base) {
		ps = append(ps, d.Base)
	}
	if d.AlsoBasedOn != "" && !slices.Contains(ps, d.AlsoBasedOn) {
		ps = append(ps, d.AlsoBasedOn)
	}
	return ps
}

// addReceived puts d last in the History as it is: a version from
// someone else (Import as Version), on its own line, based on what its
// Parents say. The head stays: the script's text is not this version.
// With official, its line becomes the official one (its sets the
// revision sets); without, the official line stays as it is, named now
// if it was only the one line with sent-out versions, so that the
// received sets do not blur it.
func (h *History) AddReceived(d Version, official bool) Version {
	d.Received = true
	d.From = cmp.Or(d.From, T("someone else"))
	if d.Line == "" {
		d.Line = MainLine
	}
	off, err := h.OfficialLine()
	h.EnsureLine(d.Line)
	h.Versions = append(h.Versions, d)
	switch {
	case official && SentOut(d):
		h.Official = d.Line
	case h.Official == "" && err == nil && off != "" && off != d.Line:
		h.Official = off
	}
	return d
}

// remove takes the version id out (an issue undone before it went out):
// the versions based on it are based on its parents instead, and the
// head goes back to its first parent.
func (h *History) Remove(id string) {
	i := slices.IndexFunc(h.Versions, func(d Version) bool { return d.ID == id })
	if i < 0 {
		return
	}
	gone := h.Versions[i]
	h.Versions = slices.Delete(h.Versions, i, i+1)
	for k := range h.Versions {
		if j := slices.Index(h.Versions[k].Parents, id); j >= 0 {
			ps := slices.Delete(slices.Clone(h.Versions[k].Parents), j, j+1)
			for _, p := range gone.Parents {
				if !slices.Contains(ps, p) {
					ps = append(ps, p)
				}
			}
			h.Versions[k].Parents = ps
		}
	}
	if h.Head == id {
		h.Head = ""
		if len(gone.Parents) > 0 {
			h.Head = gone.Parents[0]
		}
	}
	if h.Official != "" &&
		!slices.ContainsFunc(h.Versions, func(d Version) bool { return d.Line == h.Official && SentOut(d) }) {
		h.Official = "" // nothing left sent out on it
	}
}

// WriteWith is the history.toml to write after edit changed the
// store's History r has: checked, never written over one that does not
// read (the error says why).
func WriteWith(r Reader, edit func(h *History) error) ([]bundle.File, error) {
	h, err := Read(r)
	if err != nil {
		return nil, err
	}
	if err := edit(h); err != nil {
		return nil, err
	}
	return h.Files()
}

// ReadIssues are the official line's sent-out versions (withdrawn ones
// too), each after those it is based on: the issues as the revision
// sets count them (readRevisionChain).
func ReadIssues(r Reader) ([]Version, error) {
	h, err := Read(r)
	if err != nil {
		return nil, err
	}
	official, err := h.OfficialLine()
	if err != nil {
		return nil, err
	}
	var out []Version
	for _, d := range h.Ordered() {
		if SentOut(d) && d.Line == official {
			out = append(out, d)
		}
	}
	return out, nil
}

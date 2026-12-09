// SPDX-License-Identifier: MIT OR GPL-3.0-or-later

package versions

import (
	"encoding/json"
	"errors"
	"io/fs"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/LaPingvino/lexington/bundle"
)

// memExtras is a store in memory.
type memExtras map[string][]byte

func (m memExtras) ReadExtra(rel string) ([]byte, error) {
	if d, ok := m[rel]; ok {
		return d, nil
	}
	return nil, fs.ErrNotExist
}

func (m memExtras) write(files []bundle.File) {
	for _, f := range files {
		m[f.Name] = f.Data
	}
}

// oldStore is a drafts.json from before history.toml, with every kind
// and field it had: a draft, White issued (with what it made), a
// withdrawn Pink, a merge, a source lock, an FDX's imported issue first.
func oldStore(t *testing.T) memExtras {
	t.Helper()
	at := func(s string) time.Time {
		tm, err := time.Parse(time.RFC3339, s)
		if err != nil {
			t.Fatal(err)
		}
		return tm
	}
	ds := []Version{
		{ID: "01-blue-imported", Name: "Blue (imported)", Date: at("2026-11-01T09:15:42Z"), Kind: KindIssue,
			Colour: "Blue", Issued: "2026-10-30", Text: "assets/drafts/01-blue-imported/text.fountain"},
		{ID: "02-first", Name: "First", Date: at("2026-11-02T10:00:01Z"), Kind: KindDraft,
			Text: "assets/drafts/02-first/text.fountain", Source: "assets/drafts/02-first/source.md"},
		{ID: "03-pink", Name: "Pink", Date: at("2026-11-03T11:30:00Z"), Kind: KindIssue, Colour: "Pink", Issued: "2026-11-03",
			Text: "assets/drafts/03-pink/text.fountain", Withdrawn: "2026-11-04",
			Made: &IssueMade{Revision: "Blue, 2026-10-30", PageLock: true, PagesBefore: "1 INT. HOUSE\n2 \"Night\""}},
		{ID: "04-merged", Name: "Merged from anna.fountain", Date: at("2026-11-05T12:00:00Z"), Kind: KindDraft,
			Text: "assets/drafts/04-merged/text.fountain", MergedFrom: "anna.fountain", Base: "02-first"},
		{ID: "05-source", Name: "Source lock", Date: at("2026-11-06T08:00:00Z"), Kind: KindSource,
			Text: "assets/drafts/04-merged/text.fountain", Source: "assets/drafts/05-source/source.md"},
		{ID: "06-yellow", Name: "Yellow", Date: at("2026-11-07T08:00:00Z"), Kind: KindIssue,
			Colour: "Yellow", Issued: "2026-11-07", Text: "assets/drafts/06-yellow/text.fountain",
			Made: &IssueMade{Revision: "Pink, 2026-11-03", SceneLock: true}},
	}
	m := memExtras{}
	for _, d := range ds {
		m[d.Text] = []byte("INT. HOUSE - " + d.ID + "\n")
		if d.Source != "" {
			m[d.Source] = []byte("# " + d.ID + "\n")
		}
	}
	idx, err := json.MarshalIndent(Index{Version: 1, Drafts: ds}, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	m[IndexName] = idx
	imp, err := json.Marshal(RevisionsFile{Version: 1, Imported: &MarkSet{From: "office.fdx", Draft: "01-blue-imported"}})
	if err != nil {
		t.Fatal(err)
	}
	m[RevisionsName] = imp
	return m
}

// A store from before is read as a History without losing a field, and
// history.toml written from it reads back the same; drafts.json is
// written again from it, every draft as it was, for an older Accolade.
func TestHistoryMigration(t *testing.T) {
	m := oldStore(t)
	old := string(m[IndexName])
	h, err := Read(m)
	if err != nil {
		t.Fatal(err)
	}
	if !h.Migrated || h.Official != MainLine || h.Head != "06-yellow" || len(h.Versions) != 6 {
		t.Fatalf("Migrated: official %q head %q, %d versions", h.Official, h.Head, len(h.Versions))
	}
	var idx Index
	if err = json.Unmarshal(m[IndexName], &idx); err != nil {
		t.Fatal(err)
	}
	for i, d := range h.Versions {
		o := idx.Drafts[i]
		// what drafts.json had, as it had it
		if d.ID != o.ID || d.Name != o.Name || !d.Date.Equal(o.Date) || d.Kind != o.Kind ||
			d.Colour != o.Colour || d.Issued != o.Issued || d.Text != o.Text || d.Source != o.Source ||
			d.Withdrawn != o.Withdrawn || d.MergedFrom != o.MergedFrom || d.Base != o.Base ||
			!reflect.DeepEqual(d.Made, o.Made) {
			t.Errorf("%s changed:\n%+v\n%+v", o.ID, d, o)
		}
		if d.Line != MainLine {
			t.Errorf("%s on line %q", d.ID, d.Line)
		}
	}
	// based on the one kept before; the merge on its base too
	parents := map[string][]string{"01-blue-imported": nil, "02-first": {"01-blue-imported"}, "03-pink": {"02-first"},
		"04-merged": {"03-pink", "02-first"}, "05-source": {"04-merged"}, "06-yellow": {"05-source"}}
	for _, d := range h.Versions {
		if !reflect.DeepEqual(d.Parents, parents[d.ID]) {
			t.Errorf("%s based on %v, want %v", d.ID, d.Parents, parents[d.ID])
		}
	}
	if d := h.Versions[0]; !d.Received || d.From != "office.fdx" || KindName(d) != ReceivedKind {
		t.Errorf("the imported issue: %+v", d)
	}
	kinds := []string{ReceivedKind, Saved, WithdrawnKind, Saved, SourceKind, Sent}
	for i, d := range h.Versions {
		if KindName(d) != kinds[i] {
			t.Errorf("%s is %s, want %s", d.ID, KindName(d), kinds[i])
		}
	}

	// written and read back: the same, the time of day kept
	files, err := h.Files()
	if err != nil {
		t.Fatal(err)
	}
	m.write(files)
	var proj Index
	if err = json.Unmarshal(m[IndexName], &proj); err != nil {
		t.Fatal(err)
	}
	var was Index
	if err = json.Unmarshal([]byte(old), &was); err != nil {
		t.Fatal(err)
	}
	if len(proj.Drafts) != len(was.Drafts) {
		t.Fatalf("drafts.json: %d drafts, was %d", len(proj.Drafts), len(was.Drafts))
	}
	for i, d := range was.Drafts {
		p := proj.Drafts[i]
		if p.ID != d.ID || p.Name != d.Name || !p.Date.Equal(d.Date) || p.Kind != d.Kind ||
			p.Text != d.Text || p.Source != d.Source || p.Colour != d.Colour || p.Issued != d.Issued ||
			p.Withdrawn != d.Withdrawn || p.Base != d.Base || !reflect.DeepEqual(p.Made, d.Made) {
			t.Errorf("drafts.json's %s: %+v, was %+v", d.ID, p, d)
		}
	}
	// and only history.toml is read: drafts.json changed by hand is not
	m[IndexName] = []byte(`{"version":1,"drafts":[]}`)
	if h3, err3 := Read(m); err3 != nil || len(h3.Versions) != 6 {
		t.Errorf("drafts.json read back over history.toml: %v", err3)
	}
	h2, err := Read(m)
	if err != nil {
		t.Fatalf("%v\n%s", err, m[HistoryName])
	}
	h.Migrated = false
	if !reflect.DeepEqual(h, h2) {
		t.Errorf("round trip:\n%+v\n%+v\n%s", h, h2, m[HistoryName])
	}
	// and the same issues read, the withdrawn one marked so
	is, err := ReadIssues(m)
	if err != nil {
		t.Fatal(err)
	}
	if len(is) != 3 || is[0].Colour != "Blue" || is[1].Colour != "Pink" || is[1].Withdrawn == "" ||
		is[2].Colour != "Yellow" {
		t.Errorf("issues: %+v", is)
	}
}

// Keeping a version adds files and history.toml, never writes over a
// snapshot; editing the relations writes history.toml alone.
func TestHistoryImmutable(t *testing.T) {
	m := oldStore(t)
	before := map[string]string{}
	for k, v := range m {
		before[k] = string(v)
	}
	now := time.Date(2026, 12, 3, 9, 0, 0, 0, time.UTC)
	d, files, ok, err := New(m, "Green", KindDraft, []byte("INT. HOUSE - new\n"), ".fountain", nil, now, false)
	if err != nil || !ok {
		t.Fatal(err)
	}
	for _, f := range files {
		if _, was := before[f.Name]; was && f.Name != HistoryName && f.Name != IndexName {
			t.Errorf("%s written over", f.Name)
		}
	}
	m.write(files)
	if !reflect.DeepEqual(d.Parents, []string{"06-yellow"}) || d.Line != MainLine || d.From != Me {
		t.Errorf("new version %+v", d)
	}
	files, err = WriteWith(m, func(h *History) error {
		for i := range h.Versions {
			if h.Versions[i].ID == "06-yellow" {
				h.Versions[i].Parents = []string{"02-first"}
				h.Versions[i].Colour = "Goldenrod"
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 2 || files[0].Name != HistoryName || files[1].Name != IndexName {
		t.Errorf("an edit writes %v", files)
	}
	m.write(files)
	for k, v := range before {
		if k != HistoryName && k != IndexName && string(m[k]) != v {
			t.Errorf("%s changed", k)
		}
	}
	h, err := Read(m)
	if err != nil {
		t.Fatal(err)
	}
	if y, _ := h.ByID("06-yellow"); y.Colour != "Goldenrod" || y.Parents[0] != "02-first" {
		t.Errorf("edit lost: %+v", y)
	}
}

// history.toml's mistakes are found, each with the version and the line.
func TestHistoryValidation(t *testing.T) {
	base := func() memExtras {
		m := memExtras{"assets/drafts/a/text.fountain": []byte("A\n"), "assets/drafts/b/text.fountain": []byte("B\n"),
			"assets/drafts/c/text.fountain": []byte("C\n")}
		return m
	}
	const ok = `version = 1
official = "me"

[lines.me]
name = "Joop"

[[versions]]
id = "a"
kind = "sent"
line = "me"
date = 2026-11-01T10:00:00Z
colour = "White"
parents = []
snapshot = "assets/drafts/a/text.fountain"

[[versions]]
id = "b"
kind = "saved"
line = "me"
date = 2026-11-02
parents = ["a"]
snapshot = "assets/drafts/b/text.fountain"
artifact = "assets/drafts/b/sent.pdf"
`
	m := base()
	m[HistoryName] = []byte(ok)
	h, err := Read(m)
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := h.ByID("b"); b.Extra["artifact"] != "assets/drafts/b/sent.pdf" || b.Date.IsZero() {
		t.Errorf("b: %+v", b)
	}
	if !strings.Contains(string(h.Encode()), `artifact = "assets/drafts/b/sent.pdf"`) {
		t.Errorf("an unknown key is not written back:\n%s", h.Encode())
	}
	cases := []struct{ name, from, to, want string }{
		{"missing parent", `parents = ["a"]`, `parents = ["x"]`,
			`line 17: version “b” is based on “x”, which is not in the history`},
		{"cycle", `parents = []`, `parents = ["b"]`, "in a circle: a → b → a"},
		{"itself", `parents = ["a"]`, `parents = ["b"]`, "“b” is based on itself"},
		{"duplicate", `id = "b"`, `id = "a"`, "two versions have the id “a”"},
		{"missing snapshot", `assets/drafts/b/text.fountain"`, `assets/drafts/z/text.fountain"`,
			"line 17: version “b”: its snapshot assets/drafts/z/text.fountain is not there"},
		{"official unknown", `official = "me"`, `official = "office"`, "no version is on that line"},
		{"another line", `line = "me"
date = 2026-11-02`, `line = "other"
date = 2026-11-02`, ""},
		{"official not sent", `kind = "sent"`, `kind = "saved"`, "nothing on that line was sent out"},
		{"bad kind", `kind = "saved"`, `kind = "kept"`, `the kind "kept" is one of`},
		{"no snapshot", `snapshot = "assets/drafts/b/text.fountain"`, ``, "“b” has no snapshot"},
		{"syntax", `parents = ["a"]`, `parents = ["a"`, "line 22: expected a comma"},
	}
	for _, c := range cases {
		mc := base()
		mc[HistoryName] = []byte(strings.Replace(ok, c.from, c.to, 1))
		_, err := Read(mc)
		var he *Error
		switch {
		case c.want == "" && err != nil:
			t.Errorf("%s: %v", c.name, err)
		case c.want == "":
		case err == nil:
			t.Errorf("%s: no error", c.name)
		case !errors.As(err, &he) || !strings.Contains(err.Error(), c.want):
			t.Errorf("%s: %v, want %q", c.name, err, c.want)
		}
	}
	// sent out on two lines, none named official: which is it?
	m = base()
	two := strings.Replace(strings.Replace(ok, `official = "me"`, "", 1), `kind = "saved"
line = "me"`, `kind = "sent"
line = "office"`, 1)
	m[HistoryName] = []byte(two)
	if _, err := Read(m); err == nil || !strings.Contains(err.Error(), "official =") {
		t.Errorf("two official lines: %v", err)
	}
	// a store that does not read is never written over
	m[HistoryName] = []byte("version = [")
	if _, _, _, err := New(m, "x", KindDraft, []byte("X"), ".fountain", nil, time.Now(), false); err == nil {
		t.Error("kept a version over a History that does not read")
	}
	if string(m[HistoryName]) != "version = [" {
		t.Error("history.toml written over")
	}
}

// The next version is based on the head: after Continue from Here, on
// the version continued from.
func TestHistoryHead(t *testing.T) {
	m := memExtras{}
	now := time.Date(2026, 12, 3, 9, 0, 0, 0, time.UTC)
	keep := func(name, kind, text string) Version {
		d, files, _, err := New(m, name, kind, []byte(text), ".fountain", nil, now, false)
		if err != nil {
			t.Fatal(err)
		}
		m.write(files)
		return d
	}
	a := keep("A", KindDraft, "a")
	b := keep("B", KindIssue, "b")
	if !reflect.DeepEqual(b.Parents, []string{a.ID}) {
		t.Errorf("B based on %v", b.Parents)
	}
	h, err := Read(m)
	if err != nil {
		t.Fatal(err)
	}
	if h.Official != MainLine {
		t.Errorf("the first sent out made no line official: %q", h.Official)
	}
	files, err := WriteWith(m, func(h *History) error { h.Head = a.ID; return nil })
	if err != nil {
		t.Fatal(err)
	}
	m.write(files)
	c := keep("C", KindDraft, "c")
	if !reflect.DeepEqual(c.Parents, []string{a.ID}) {
		t.Errorf("C based on %v, not on A it continued from", c.Parents)
	}
	// an issue undone before it went out: its children on its parent
	files, gone, k, err := Without(m, b.ID)
	if err != nil {
		t.Fatal(err)
	}
	_ = gone
	m.write(files)
	if h, err = Read(m); err != nil {
		t.Fatal(err)
	}
	if h.Official != "" || len(h.Versions) != 2 {
		t.Errorf("after the undo: official %q, %d versions", h.Official, len(h.Versions))
	}
	d, files, err := Back(m, k)
	if err != nil {
		t.Fatal(err)
	}
	m.write(files)
	if h, err = Read(m); err != nil {
		t.Fatal(err)
	}
	if got, _ := h.ByID(d.ID); !reflect.DeepEqual(got.Parents, []string{a.ID}) || h.Official != MainLine {
		t.Errorf("redone: %+v official %q", got, h.Official)
	}
}

// The revision sets are the official line's sent-out versions, each
// after the ones it is based on; another line's are kept and compared,
// but set no colour until its line is made official.
func TestHistoryOfficialLine(t *testing.T) {
	m := memExtras{}
	for _, id := range []string{"w", "b", "p", "x"} {
		m["assets/drafts/"+id+"/text.fountain"] = []byte("INT. HOUSE - DAY\n\n" + strings.Repeat(id+" acts.\n\n", 3))
	}
	const file = `version = 1
official = "me"
[[versions]]
id = "w"
kind = "sent"
line = "me"
colour = "White"
date = 2026-11-01T10:00:00Z
snapshot = "assets/drafts/w/text.fountain"
[[versions]]
id = "x"
kind = "sent"
line = "office"
colour = "Goldenrod"
parents = ["w"]
date = 2026-11-02T10:00:00Z
snapshot = "assets/drafts/x/text.fountain"
[[versions]]
id = "p"
kind = "sent"
line = "me"
colour = "Pink"
parents = ["b"]
date = 2026-11-04T10:00:00Z
snapshot = "assets/drafts/p/text.fountain"
[[versions]]
id = "b"
kind = "sent"
line = "me"
colour = "Blue"
parents = ["w"]
date = 2026-11-03T10:00:00Z
snapshot = "assets/drafts/b/text.fountain"
`
	m[HistoryName] = []byte(file)
	sets := func() []string {
		t.Helper()
		is, err := ReadIssues(m)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, d := range is {
			out = append(out, d.Colour)
		}
		return out
	}
	// Pink is kept before Blue in the file, but based on it
	if got := sets(); !reflect.DeepEqual(got, []string{"White", "Blue", "Pink"}) {
		t.Errorf("sets %v", got)
	}
	is, err := ReadIssues(m)
	if err != nil {
		t.Fatal(err)
	}
	if len(is) != 3 || is[2].ID != "p" {
		t.Errorf("issues %v", is)
	}
	// the office's line made official
	m[HistoryName] = []byte(strings.Replace(file, `official = "me"`, `official = "office"`, 1))
	if got := sets(); !reflect.DeepEqual(got, []string{"Goldenrod"}) {
		t.Errorf("the office's sets %v", got)
	}
	// none named: two lines sent out, so it says which to name
	m[HistoryName] = []byte(strings.Replace(file, `official = "me"`, ``, 1))
	if _, err := ReadIssues(m); err == nil || !strings.Contains(err.Error(), "official =") {
		t.Errorf("no official line named: %v", err)
	}
	// re-based: Blue after Pink now
	rebased := strings.Replace(file, `parents = ["b"]`, `parents = ["w"]`, 1)
	m[HistoryName] = []byte(strings.Replace(rebased, `parents = ["w"]
date = 2026-11-03`, `parents = ["p"]
date = 2026-11-03`, 1))
	if got := sets(); !reflect.DeepEqual(got, []string{"White", "Pink", "Blue"}) {
		t.Errorf("re-based: %v", got)
	}
}

// Unknown tables at the top (the map's own example's) are written back;
// [[checkpoint]], the map's first name for a version, reads as one.
func TestHistoryUnknownTablesAndCheckpoint(t *testing.T) {
	m := memExtras{"assets/drafts/a/text.fountain": []byte("A\n")}
	m[HistoryName] = []byte(`version = 1
note = "kept"

[[checkpoint]]
id = "a"
kind = "saved"
date = 2026-11-01T10:00:00Z
snapshot = "assets/drafts/a/text.fountain"

[production]
office = "Prod. office"
`)
	h, err := Read(m)
	if err != nil {
		t.Fatal(err)
	}
	if len(h.Versions) != 1 || h.Versions[0].ID != "a" {
		t.Fatalf("[[checkpoint]] not read: %+v", h.Versions)
	}
	out := string(h.Encode())
	for _, want := range []string{`note = "kept"`, `[production]`, `office = "Prod. office"`} {
		if !strings.Contains(out, want) {
			t.Errorf("%s lost:\n%s", want, out)
		}
	}
	m[HistoryName] = h.Encode()
	if h2, err := Read(m); err != nil || len(h2.Versions) != 1 || h2.Extra["production"] == nil {
		t.Errorf("read back: %v %+v", err, h2)
	}
}

// A version sent out goes on the official line, even when the script
// continues from a version on another line: its colour is a revision set.
func TestHistorySentOutOnOfficialLine(t *testing.T) {
	m := memExtras{}
	now := time.Date(2026, 12, 3, 9, 0, 0, 0, time.UTC)
	keep := func(name, kind, text string) Version {
		d, files, _, err := New(m, name, kind, []byte(text), ".fountain", nil, now, false)
		if err != nil {
			t.Fatal(err)
		}
		m.write(files)
		return d
	}
	keep("White", KindIssue, "w")
	notes := keep("Notes", KindDraft, "n")
	files, err := WriteWith(m, func(h *History) error {
		h.Versions[1].Line = "anna"
		h.EnsureLine("anna")
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	m.write(files)
	blue := keep("Blue", KindIssue, "b")
	if blue.Line != MainLine || blue.Parents[0] != notes.ID {
		t.Errorf("Blue on %q, based on %v", blue.Line, blue.Parents)
	}
	if is, err := ReadIssues(m); err != nil || len(is) != 2 {
		t.Errorf("the official line's sets: %d (%v)", len(is), err)
	}
}

// An FDX's imported issue marked withdrawn keeps that it was received,
// and from whom, when history.toml is written and read again.
func TestHistoryWithdrawnReceived(t *testing.T) {
	m := oldStore(t)
	files, err := MarkWithdrawn(m, "01-blue-imported", "2026-12-03")
	if err != nil {
		t.Fatal(err)
	}
	m.write(files)
	for range 2 { // written, read, written again
		h, err := Read(m)
		if err != nil {
			t.Fatal(err)
		}
		d, _ := h.ByID("01-blue-imported")
		if !d.Received || d.From != "office.fdx" || d.Withdrawn != "2026-12-03" || KindName(d) != WithdrawnKind ||
			d.Colour != "Blue" {
			t.Fatalf("withdrawn import: %+v\n%s", d, m[HistoryName])
		}
		files, err := h.Files()
		if err != nil {
			t.Fatal(err)
		}
		m.write(files)
	}
}

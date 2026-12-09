// SPDX-License-Identifier: MIT OR GPL-3.0-or-later

package versions

import (
	"bytes"
	"fmt"
	"strings"
	"time"

	"github.com/BurntSushi/toml"
)

// history.toml as written (history.go reads it): its comments and keys
// are the file's, not the interface's.

// tomlStr is s as a TOML basic string.
func tomlStr(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch {
		case r == '"' || r == '\\':
			b.WriteByte('\\')
			b.WriteRune(r)
		case r == '\n':
			b.WriteString(`\n`)
		case r == '\t':
			b.WriteString(`\t`)
		case r < 0x20 || r == 0x7f:
			fmt.Fprintf(&b, `\u%04X`, r)
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}

// tomlExtra writes the keys Accolade does not know, as TOML.
func tomlExtra(b *bytes.Buffer, extra map[string]any) {
	if len(extra) == 0 {
		return
	}
	var tmp bytes.Buffer
	if err := toml.NewEncoder(&tmp).Encode(extra); err == nil {
		b.Write(tmp.Bytes())
	}
}

// encode is history.toml's text.
func (h *History) Encode() []byte {
	var b bytes.Buffer
	b.WriteString("# Accolade's versions of this script: what each one is and what it came from.\n")
	b.WriteString("# The snapshots are never changed; editing this file changes only what is\n")
	b.WriteString("# compared with what (docs/help/versions.md). Kinds: saved, sent, received,\n")
	b.WriteString("# withdrawn, source. A version with a document = is one of a document\n")
	b.WriteString("# beside the script ([documents]), not of the script.\n")
	b.WriteString("version = 1\n")
	if h.Official != "" {
		fmt.Fprintf(&b, "official = %s  # the line whose sent-out versions are the revision sets\n", tomlStr(h.Official))
	}
	if h.Head != "" {
		fmt.Fprintf(&b, "head = %s      # the version the script now continues from\n", tomlStr(h.Head))
	}
	tables := map[string]any{} // the unknown tables, written last
	if len(h.Extra) > 0 {
		// top-level keys before any table
		plain := map[string]any{}
		for k, v := range h.Extra {
			switch v.(type) {
			case map[string]any, []map[string]any:
				tables[k] = v
			default:
				plain[k] = v
			}
		}
		tomlExtra(&b, plain)
	}
	for _, l := range h.Lines {
		fmt.Fprintf(&b, "\n[lines.%s]\n", tomlKey(l.ID))
		if l.Name != "" {
			fmt.Fprintf(&b, "name = %s\n", tomlStr(l.Name))
		}
		tomlExtra(&b, l.Extra)
	}
	for _, l := range h.Documents {
		fmt.Fprintf(&b, "\n[documents.%s]\n", tomlKey(l.ID))
		if l.Name != "" {
			fmt.Fprintf(&b, "name = %s\n", tomlStr(l.Name))
		}
		tomlExtra(&b, l.Extra)
	}
	for _, d := range h.Versions {
		encodeVersion(&b, d)
	}
	if len(tables) > 0 {
		b.WriteString("\n")
		tomlExtra(&b, tables)
	}
	return b.Bytes()
}

// encodeVersion writes a version's [[versions]] table.
func encodeVersion(b *bytes.Buffer, d Version) {
	b.WriteString("\n[[versions]]\n")
	kv := func(k, v string) {
		if v != "" {
			fmt.Fprintf(b, "%-9s = %s\n", k, tomlStr(v))
		}
	}
	kv("id", d.ID)
	kv("name", d.Name)
	kv("kind", KindName(d))
	kv("document", d.Document) // a document beside the script's ("" the script's)
	kv("line", d.Line)
	kv("from", d.From)
	kv("to", d.To)
	fmt.Fprintf(b, "%-9s = %s\n", "date", d.Date.UTC().Format(time.RFC3339))
	kv("sent", d.Issued)
	kv("colour", d.Colour)
	kv("withdrawn", d.Withdrawn)
	if d.Received && KindName(d) != ReceivedKind { // its kind says withdrawn: received kept beside it
		fmt.Fprintf(b, "%-9s = true\n", "received")
	}
	ps := make([]string, len(d.Parents))
	for i, p := range d.Parents {
		ps[i] = tomlStr(p)
	}
	fmt.Fprintf(b, "%-9s = [%s]\n", "parents", strings.Join(ps, ", "))
	kv("snapshot", d.Text)
	kv("source", d.Source)
	kv("marks", d.Marks) // a received version's own marks (revisions.go)
	kv("merged_from", d.MergedFrom)
	kv("base", d.Base) // the version a merge compared against (one of its parents)
	if m := d.Made; m != nil {
		fmt.Fprintf(b, "%-9s = { %s }\n", "made", strings.Join(madeParts(m), ", "))
	}
	tomlExtra(b, d.Extra)
}

// madeParts are the keys of an issue's made = { … }.
func madeParts(m *IssueMade) []string {
	parts := []string{"revision = " + tomlStr(m.Revision)}
	if m.SceneLock {
		parts = append(parts, "scene_lock = true")
	}
	if m.PageLock {
		parts = append(parts, "page_lock = true")
	}
	if m.PagesBefore != "" {
		parts = append(parts, "pages_before = "+tomlStr(m.PagesBefore))
	}
	return parts
}

// tomlKey is a table key: bare if it can be.
func tomlKey(k string) string {
	if k != "" && strings.Trim(k, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789_-") == "" {
		return k
	}
	return tomlStr(k)
}

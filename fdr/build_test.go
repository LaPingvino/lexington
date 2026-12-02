package fdr

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"strings"
)

// The tests build their .fdr files themselves, as Final Draft 7 lays
// them out (docs/fdr-format.md), with text of their own: no file of Final
// Draft's or of a writer's is in the repository.

// long and short are a number of a record's body; zero and zeros are the
// short forms Final Draft writes for zeros.
func long(n int64) []byte  { return number(0x02, n) }
func short(n int64) []byte { return number(0x01, n) }

func number(kind byte, n int64) []byte {
	if n < 0 {
		return []byte(fmt.Sprintf("%c-%X", kind, -n))
	}
	return []byte(fmt.Sprintf("%c%X", kind, n))
}

func zeros(n int) []byte { return []byte{0xC2, byte(n)} }

// str is a counted string of a record's body.
func str(s []byte) []byte { return append([]byte(fmt.Sprintf("\x00%X,", len(s))), s...) }

// rec is a record: its type, its number, its body (03 is put at its end).
func rec(typ string, x int, parts ...[]byte) []byte {
	body := append(bytes.Join(parts, nil), 0x03)
	return append([]byte(fmt.Sprintf("%s%08X%08X", typ, len(body), x)), body...)
}

// para is a paragraph of a test document: its element type (a paragraph
// style's, negative as Final Draft writes them), its alignment, its runs.
type para struct {
	element, align int
	runs           []run
}

// run is a run of text: its text in the file's bytes and its style.
type run struct {
	text                     string
	bold, italic, under, cap bool
	note                     []byte // a plain script note's text: the run is its anchor
	dual                     [2][]para
}

// savedOn is the computer the documents say saved them (savedOnMac,
// savedOnWindows; 0, neither, as the tests have it but TestSavedOn).
var savedOn int64

// doc is a text document of the paragraphs, as Final Draft writes one:
// its text in records of at most chunk bytes, the character and
// paragraph runs and styles, its objects.
func doc(ps []para, chunk int) []byte {
	var text []byte
	var charRuns, paraRuns [][2]int64
	var chars [][]int64
	var paras [][]int64
	var objects [][]byte
	objectID := int64(0x1CF2100)
	for i, p := range ps {
		ps := make([]int64, paraStride)
		ps[paraAlign], ps[paraElement] = int64(p.align), int64(-p.element)
		paras = append(paras, ps)
		paraRuns = append(paraRuns, [2]int64{int64(len(text)), int64(len(paras) - 1)})
		for _, r := range p.runs {
			cs := make([]int64, charStride)
			cs[charElement] = int64(-p.element)
			cs[charBold], cs[charItalic], cs[charUnderline], cs[charCaps] = on(r.bold), on(r.italic), on(r.under), on(r.cap)
			t := r.text
			if r.note != nil || r.dual[0] != nil {
				objectID += 8
				cs[charObject] = objectID
				t = "[]"
				objects = append(objects, object(objectID, r))
			}
			chars = append(chars, cs)
			charRuns = append(charRuns, [2]int64{int64(len(text)), int64(len(chars) - 1)})
			text = append(text, t...)
		}
		if i < len(ps)-1 {
			text = append(text, '\r')
		}
	}
	end := int64(len(text) + 2)
	charRuns = append(charRuns, [2]int64{end, 0})
	paraRuns = append(paraRuns, [2]int64{end, 0})

	out := []byte("FFFF0000000600020001\x0177AA\x03")
	out = append(out, rec("0000", 0, long(0x20001), long(savedOn), zeros(2))...)
	for at := 0; at < len(text) || at == 0; at += chunk {
		part := text[at:min(at+chunk, len(text))]
		out = append(out, rec("0002", at, str(part))...)
		if len(text) == 0 {
			break
		}
	}
	out = append(out, rec("0004", len(charRuns), spanBody(charRuns)...)...)
	out = append(out, rec("0005", len(paraRuns), spanBody(paraRuns)...)...)
	out = append(out, rec("0006", len(chars), styleBody(chars, true)...)...)
	out = append(out, rec("0007", len(paras), styleBody(paras, false)...)...)
	out = append(out, rec("0128", 1, long(3), []byte{0x82})...)
	for _, o := range objects {
		out = append(out, o...)
	}
	return append(out, "FFFE0000000600020001\x0177AA\x03"...)
}

func on(b bool) int64 {
	if b {
		return -1
	}
	return 0
}

func spanBody(ss [][2]int64) [][]byte {
	var out [][]byte
	for _, s := range ss {
		out = append(out, long(s[0]), short(s[1]))
	}
	return out
}

// styleBody writes the styles' numbers, zeros as Final Draft does (80 + kind
// for one, C0 + kind and a count for several), a 0006 with its number
// before them.
func styleBody(rows [][]int64, lead bool) [][]byte {
	var out [][]byte
	if lead {
		out = append(out, short(int64(len(rows))))
	}
	for _, row := range rows {
		for i := 0; i < len(row); {
			if row[i] != 0 {
				out = append(out, long(row[i]))
				i++
				continue
			}
			j := i
			for j < len(row) && row[j] == 0 {
				j++
			}
			if j-i == 1 {
				out = append(out, []byte{0x81})
			} else {
				out = append(out, zeros(j-i))
			}
			i = j
		}
	}
	return out
}

// object is the 0014 record of a run's script note or dual dialogue.
func object(id int64, r run) []byte {
	head := [][]byte{long(id), long(5), long(0xC), long(0), zeros(3), long(0x40), long(0),
		long(id + 4), long(0), {0xC1, 4}}
	if r.note != nil {
		data := make([]byte, 20, 20+len(r.note))
		binary.BigEndian.PutUint32(data[0:], uint32(16+len(r.note)))
		binary.BigEndian.PutUint32(data[4:], 7)
		binary.BigEndian.PutUint32(data[16:], uint32(len(r.note)))
		data = append(data, r.note...)
		head = append(head, str(make([]byte, 0x2C)), str(make([]byte, 0xE)), str(data))
		return rec("0014", 0, head...)
	}
	body := bytes.Join(head, nil)
	for _, col := range r.dual {
		body = append(body, []byte("\x00\x00\x004")...)
		body = append(body, doc(col, 1<<12)...)
	}
	return rec("0014", 0, body)
}

// block is a block of the file: eight FF bytes, its length, it.
func block(b []byte) []byte {
	out := bytes.Repeat([]byte{0xFF}, 8)
	out = binary.BigEndian.AppendUint32(out, uint32(len(b)))
	return append(out, b...)
}

// elemBlock is an eLEM table of the element types after the built-in
// ones.
func elemBlock(names map[int]string) []byte {
	var entries []byte
	for id := 1; id < 64; id++ {
		name, ok := names[id]
		if !ok {
			continue
		}
		e := binary.BigEndian.AppendUint32(nil, uint32(len(name)))
		e = append(e, name...)
		e = append(e, block([]byte("\x00\x00\x00\x13Courier Final Draft"))...)
		ids := binary.BigEndian.AppendUint32(nil, uint32(id))
		ids = binary.BigEndian.AppendUint32(ids, uint32(id))
		e = append(e, block(append(ids, 0, 1))...)
		entries = append(entries, block(e)...)
	}
	out := []byte{0xFF, 0xFF, 0xFF, 0xFF} // the last table: no next one
	out = append(out, "eLEM"...)
	out = binary.BigEndian.AppendUint32(out, uint32(len(entries)+4))
	out = binary.BigEndian.AppendUint32(out, uint32(len(names)))
	return append(out, entries...)
}

// file is an .fdr of a script, its title page (nil: none) and element
// types (General through Transition are always there).
func file(script, title []para, names map[int]string) []byte {
	all := map[int]string{1: "General", 2: "Scene Heading", 3: "Action", 4: "Character",
		5: "Parenthetical", 6: "Dialogue", 7: "Transition"}
	for k, v := range names {
		all[k] = v
	}
	out := append([]byte{0xFD, 0xFD, 0xFD, 0xFD}, 0, 0, 0x44, 0x4F)
	header := []byte("\x00\x00\x00\x11Final Draft, Inc.\x00\x00\x00\x0bFinal Draft\x00\x00\x00\x00\x00\x01")
	out = append(out, block(header)...)
	main := doc(script, 40)
	main = append(main, block(doc([]para{{element: 1, runs: []run{{text: "[]."}}}}, 40))...)
	main = append(main, block(elemBlock(all))...)
	out = append(out, block(main)...)
	if title != nil {
		out = append(out, block(doc(title, 40))...)
	}
	out = append(out, block(make([]byte, 22))...)
	binary.BigEndian.PutUint32(out[4:], uint32(bytes.LastIndex(out, []byte("eLEM"))-4)) // where the tables start
	return out
}

// inMac and inWin are text in the Mac's and Windows' codepages.
func inMac(s string) string { return encode(s, true) }
func inWin(s string) string { return encode(s, false) }

func encode(s string, mac bool) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r < 0x80:
			b.WriteRune(r)
		case mac:
			b.WriteByte(map[rune]byte{'“': 0xD2, '”': 0xD3, '’': 0xD5, '—': 0xD1, '…': 0xC9, 'é': 0x8E, 'ü': 0x9F,
				'ó': 0x97, 'ñ': 0x96, 'í': 0x92}[r])
		default:
			b.WriteByte(map[rune]byte{'“': 0x93, '”': 0x94, '’': 0x92, '—': 0x97, '…': 0x85,
				'é': 0xE9, 'ü': 0xFC, 'ß': 0xDF, 'ö': 0xF6, 'ä': 0xE4, 'Ó': 0xD3, 'É': 0xC9}[r])
		}
	}
	return b.String()
}

package pdf

import (
	"bytes"
	"compress/lzw"
	"testing"
)

// lzwEncode is PDF's LZW encoder, for the tests: codes most significant
// bit first, a clear code first, the width growing earlyChange codes
// early (1, PDF's default) and the table cleared when full.
func lzwEncode(data []byte, earlyChange int) []byte {
	var out []byte
	var acc uint64
	var nacc uint
	width := uint(9)
	put := func(code int) {
		acc = acc<<width | uint64(code)
		nacc += width
		for nacc >= 8 {
			out = append(out, byte(acc>>(nacc-8)))
			nacc -= 8
		}
	}
	table := map[string]int{}
	reset := func() {
		table = map[string]int{}
		for i := 0; i < 256; i++ {
			table[string([]byte{byte(i)})] = i
		}
	}
	reset()
	next := 258
	put(256)
	w := ""
	for _, c := range data {
		wc := w + string([]byte{c})
		if _, ok := table[wc]; ok {
			w = wc
			continue
		}
		put(table[w])
		table[wc] = next
		next++
		if next+earlyChange > 1<<width && width < 12 { // one ahead of the decoder, which adds a code a step later
			width++
		}
		if next >= 4096-1 {
			put(256)
			reset()
			next, width = 258, 9
		}
		w = string([]byte{c})
	}
	if w != "" {
		put(table[w])
	}
	put(257)
	if nacc > 0 {
		out = append(out, byte(acc<<(8-nacc)))
	}
	return out
}

func TestLZWDecode(t *testing.T) {
	// long enough for 10-, 11- and 12-bit codes and a clear
	text := bytes.Repeat([]byte("BT /F1 12 Tf (TOBEORNOTTOBEORTOBEORNOT) Tj ET\n"), 400)
	for _, early := range []int{1, 0} {
		got, err := lzwDecode(lzwEncode(text, early), early)
		if err != nil || !bytes.Equal(got, text) {
			t.Errorf("early change %d: %v, %d bytes back of %d", early, err, len(got), len(text))
		}
	}
	// Go's own LZW (MSB, no early change, without the leading clear code)
	var buf bytes.Buffer
	w := lzw.NewWriter(&buf, lzw.MSB, 8)
	if _, err := w.Write(text); err != nil {
		t.Fatal(err)
	}
	w.Close()
	if got, err := lzwDecode(buf.Bytes(), 0); err != nil || !bytes.Equal(got, text) {
		t.Errorf("Go's LZW: %v, %d bytes back of %d", err, len(got), len(text))
	}
}

func TestASCIIHexAndRunLength(t *testing.T) {
	if got, err := asciiHexDecode([]byte("48 65 6c\n6C 6f 2>trailing")); err != nil || string(got) != "Hello " {
		t.Errorf("ASCIIHex: %q %v", got, err)
	}
	if got, err := runLengthDecode([]byte{2, 'a', 'b', 'c', 254, 'x', 128, 'z'}); err != nil || string(got) != "abcxxx" {
		t.Errorf("RunLength: %q %v", got, err)
	}
}

// PNG predictors of every row type undone over one column of one byte
// per pixel, as a PDF's Columns 3 stream has them.
func TestUnpredictPNG(t *testing.T) {
	rows := [][]byte{{10, 20, 30}, {11, 22, 33}, {5, 5, 5}, {200, 100, 50}, {1, 2, 3}}
	var data []byte
	prior := make([]byte, 3)
	for k, row := range rows {
		enc := make([]byte, 3)
		for i := range row {
			var a, c byte
			if i > 0 {
				a, c = row[i-1], prior[i-1]
			}
			b := prior[i]
			switch k {
			case 0:
				enc[i] = row[i]
			case 1:
				enc[i] = row[i] - a
			case 2:
				enc[i] = row[i] - b
			case 3:
				enc[i] = row[i] - byte((int(a)+int(b))/2)
			case 4:
				enc[i] = row[i] - paeth(a, b, c)
			}
		}
		data = append(data, byte(k))
		data = append(data, enc...)
		prior = row
	}
	param := Value{data: dict{"Predictor": int64(12), "Columns": int64(3)}}
	got, err := unpredict(data, param)
	var want []byte
	for _, r := range rows {
		want = append(want, r...)
	}
	if err != nil || !bytes.Equal(got, want) {
		t.Errorf("PNG predictors: %v %v, want %v", got, err, want)
	}
}

// TeX's fonts by name: the encoding a PDF leaves to them.
func TestTeXEncoding(t *testing.T) {
	for name, want := range map[string][2]rune{
		"CMR10":         {11, 'ﬀ'},
		"IEFDMD+CMSY10": {15, '•'},
		"CMTI8":         {'$', '£'},
		"CMTT10":        {'\\', '\\'},
		"CMMI7":         {11, 'α'},
		"CMBX12":        {92, '“'},
	} {
		e := texEncoding(name)
		if e == nil || e[want[0]] != want[1] {
			t.Errorf("%s: code %d not %q", name, want[0], want[1])
		}
	}
	for _, name := range []string{"Courier", "TimesNewRomanPSMT", "CMEX10", "ABCDEF+Helvetica"} {
		if texEncoding(name) != nil {
			t.Errorf("%s read as a TeX font", name)
		}
	}
	if unligature('ﬃ') != "ffi" || unligature('a') != "a" {
		t.Error("unligature")
	}
}

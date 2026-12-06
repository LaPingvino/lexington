package pdf

import (
	"bytes"
	"encoding/hex"
	"fmt"
	"io"
)

// The stream filters besides Flate and ASCII85 (PDF 32000-1:2008, §7.4):
// LZW (older PDFs, Acrobat Distiller 2–4 and the like), ASCIIHex and
// RunLength, and the predictors Flate and LZW data may carry (§7.4.4.4).
// Each decodes the whole stream at once: content streams are small, and
// a predictor works row by row over all of it anyway.

// lzwDecode decodes PDF's LZW (§7.4.4): codes read most significant bit
// first, 9 to 12 bits wide, 256 clearing the table and 257 ending the
// data. With earlyChange (the default, 1) the code width grows one code
// early, as PDF's encoders write it; 0 grows it at the code itself.
func lzwDecode(data []byte, earlyChange int) ([]byte, error) {
	const (
		clear = 256
		eod   = 257
	)
	var (
		out   []byte
		table [][]byte
		prev  []byte
		width uint = 9
	)
	reset := func() {
		table = table[:0]
		for i := 0; i < 256; i++ {
			table = append(table, []byte{byte(i)})
		}
		table = append(table, nil, nil) // clear and eod
		width, prev = 9, nil
	}
	reset()
	bits := &msbBits{data: data}
	for {
		code, ok := bits.read(width)
		if !ok || code == eod {
			return out, nil // a stream may end without its eod
		}
		if code == clear {
			reset()
			continue
		}
		entry, err := lzwEntry(table, prev, code)
		if err != nil {
			return out, err
		}
		out = append(out, entry...)
		if prev != nil && len(table) < 4096 {
			table = append(table, append(append([]byte{}, prev...), entry[0]))
		}
		prev = entry
		if len(table)+earlyChange >= 1<<width && width < 12 {
			width++
		}
	}
}

// lzwEntry is what an LZW code stands for: its table's entry, or the one
// being made now (the previous entry and its own first byte).
func lzwEntry(table [][]byte, prev []byte, code int) ([]byte, error) {
	switch {
	case code < len(table) && table[code] != nil:
		return table[code], nil
	case code == len(table) && prev != nil:
		return append(append([]byte{}, prev...), prev[0]), nil
	}
	return nil, fmt.Errorf("malformed LZW data: code %d with %d in the table", code, len(table))
}

// msbBits reads codes of any width from data, most significant bit first.
type msbBits struct {
	data []byte
	pos  uint
}

func (b *msbBits) read(width uint) (int, bool) {
	if b.pos+width > uint(len(b.data))*8 {
		return 0, false
	}
	code := 0
	for i := uint(0); i < width; i++ {
		p := b.pos + i
		code = code<<1 | int((b.data[p/8]>>(7-p%8))&1)
	}
	b.pos += width
	return code, true
}

// asciiHexDecode decodes ASCIIHexDecode: hex digits, white space
// ignored, > ending the data; an odd last digit is followed by a 0.
func asciiHexDecode(data []byte) ([]byte, error) {
	digits := make([]byte, 0, len(data))
	for _, c := range data {
		switch c {
		case '>':
			goto done
		case ' ', '\t', '\r', '\n', '\f', 0:
		default:
			digits = append(digits, c)
		}
	}
done:
	if len(digits)%2 == 1 {
		digits = append(digits, '0')
	}
	out := make([]byte, len(digits)/2)
	_, err := hex.Decode(out, digits)
	return out, err
}

// runLengthDecode decodes RunLengthDecode: a length byte n, then n+1
// bytes as they are (n < 128) or one byte 257-n times (n > 128); 128 ends.
func runLengthDecode(data []byte) ([]byte, error) {
	var out []byte
	for i := 0; i < len(data); {
		n := int(data[i])
		i++
		switch {
		case n == 128:
			return out, nil
		case n < 128:
			if i+n+1 > len(data) {
				return out, fmt.Errorf("malformed RunLength data")
			}
			out = append(out, data[i:i+n+1]...)
			i += n + 1
		default:
			if i >= len(data) {
				return out, fmt.Errorf("malformed RunLength data")
			}
			out = append(out, bytes.Repeat(data[i:i+1], 257-n)...)
			i++
		}
	}
	return out, nil
}

// unpredict undoes a Flate or LZW stream's predictor (DecodeParms'
// Predictor, Colors, BitsPerComponent, Columns): 2 is TIFF's, 10 to 15
// PNG's, where each row says its own filter.
func unpredict(data []byte, param Value) ([]byte, error) {
	pred := param.Key("Predictor").Int64()
	if pred <= 1 {
		return data, nil
	}
	colors := intOr(param.Key("Colors"), 1)
	bpc := intOr(param.Key("BitsPerComponent"), 8)
	columns := intOr(param.Key("Columns"), 1)
	bpp := (colors*bpc + 7) / 8 // bytes per pixel, at least 1
	row := (colors*bpc*columns + 7) / 8
	switch {
	case pred == 2:
		if bpc != 8 {
			return data, fmt.Errorf("unsupported TIFF predictor with %d bits per component", bpc)
		}
		return unTIFF(data, row, bpp), nil
	case pred >= 10 && pred <= 15:
		return unPNG(data, row, bpp)
	}
	return data, fmt.Errorf("unsupported predictor %d", pred)
}

// unTIFF undoes TIFF's predictor 2: each byte the difference from the
// pixel before it in its row.
func unTIFF(data []byte, row, bpp int) []byte {
	for r := 0; r+row <= len(data); r += row {
		for i := bpp; i < row; i++ {
			data[r+i] += data[r+i-bpp]
		}
	}
	return data
}

// unPNG undoes PNG's predictors: each row a filter byte (none, sub, up,
// average, Paeth) and the row.
func unPNG(data []byte, row, bpp int) ([]byte, error) {
	out := make([]byte, 0, len(data))
	prior := make([]byte, row)
	for r := 0; r+1+row <= len(data); r += 1 + row {
		kind, cur := data[r], data[r+1:r+1+row]
		if kind > 4 {
			return out, fmt.Errorf("malformed PNG predictor row type %d", kind)
		}
		for i := range cur {
			var a, c byte
			if i >= bpp {
				a, c = cur[i-bpp], prior[i-bpp]
			}
			cur[i] += pngPredict(kind, a, prior[i], c)
		}
		out = append(out, cur...)
		copy(prior, cur)
	}
	return out, nil
}

// pngPredict is what a PNG row filter adds to a byte, from the bytes left
// (a), above (b) and above left (c) of it.
func pngPredict(kind, a, b, c byte) byte {
	switch kind {
	case 1:
		return a
	case 2:
		return b
	case 3:
		return byte((int(a) + int(b)) / 2)
	case 4:
		return paeth(a, b, c)
	}
	return 0
}

func paeth(a, b, c byte) byte {
	p := int(a) + int(b) - int(c)
	pa, pb, pc := abs(p-int(a)), abs(p-int(b)), abs(p-int(c))
	switch {
	case pa <= pb && pa <= pc:
		return a
	case pb <= pc:
		return b
	}
	return c
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

// intOr is v's integer, or def where v is not one.
func intOr(v Value, def int) int {
	if v.Kind() == Integer {
		return int(v.Int64())
	}
	return def
}

// decoded reads all of rd through decode, panicking on an error as the
// reader's other filters do (the page reading recovers and reports it).
func decoded(rd io.Reader, decode func([]byte) ([]byte, error)) io.Reader {
	data, err := io.ReadAll(rd)
	if err != nil {
		panic(err)
	}
	out, err := decode(data)
	if err != nil {
		panic(err)
	}
	return bytes.NewReader(out)
}

package ocrwasm

import (
	"bytes"
	"context"
	"encoding/binary"
	"image"
	"image/png"
	"os"
	"strings"
	"testing"
	"time"
)

// The built-in Tesseract reads a page of a script.
func TestHOCR(t *testing.T) {
	f, err := os.Open("testdata/page.png")
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(f)
	f.Close()
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	o := New()
	defer o.Close(ctx)
	start := time.Now()
	hocr, err := o.HOCR(ctx, img)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("one page in %v", time.Since(start))
	for _, want := range []string{"ocrx_word", "KITCHEN", "biscuit"} {
		if !strings.Contains(hocr, want) {
			t.Errorf("no %q in the hOCR", want)
		}
	}
	text, err := o.Text(ctx, img)
	if err != nil || !strings.Contains(text, "Just one left") {
		t.Errorf("text %q, %v", text, err)
	}
}

// A PNG told its resolution still decodes, with a pHYs chunk of it
// after its header.
func TestWithResolution(t *testing.T) {
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewGray(image.Rect(0, 0, 4, 4))); err != nil {
		t.Fatal(err)
	}
	data := withResolution(b.Bytes(), 150)
	if _, err := png.Decode(bytes.NewReader(data)); err != nil {
		t.Fatalf("does not decode: %v", err)
	}
	i := bytes.Index(data, []byte("pHYs"))
	if i != 37 || binary.BigEndian.Uint32(data[i+4:]) != 5906 || data[i+12] != 1 {
		t.Errorf("pHYs at %d: % x", i, data[i:i+13])
	}
}

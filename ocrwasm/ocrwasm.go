// Package ocrwasm is OCR without anything to install: Tesseract compiled
// to WebAssembly (github.com/danlock/gogosseract, run by wazero), with
// the English model of tessdata_fast built in. It is slower than an
// installed tesseract, so programs use it when there is none: Lexington's
// pdfin for scanned scripts, Recuerdo for word lists in pictures.
//
// Only the programs that import it carry wazero and the model: Lexington's
// command line does (a PDF without a text layer is read with it when no
// tesseract is installed); pdfin itself does not.
package ocrwasm

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/binary"
	"fmt"
	"hash/crc32"
	"image"
	"image/png"
	"io"
	"math"
	"sync"

	"github.com/danlock/gogosseract"
)

// The English model of github.com/tesseract-ocr/tessdata_fast (Apache 2.0).
//
//go:embed eng.traineddata
var english []byte

// OCR is a WebAssembly Tesseract. Its methods may be called from several
// goroutines; it reads one image at a time.
type OCR struct {
	// Language is the model's language, "eng" for the built-in one;
	// TrainingData its .traineddata (nil: the built-in English one).
	Language     string
	TrainingData []byte

	mu   sync.Mutex
	tess *gogosseract.Tesseract
}

// New is the built-in English OCR.
func New() *OCR { return &OCR{} }

func (o *OCR) start(ctx context.Context) error {
	if o.tess != nil {
		return nil
	}
	lang, data := o.Language, o.TrainingData
	if data == nil {
		lang, data = "eng", english
	}
	cfg := gogosseract.Config{Language: lang, TrainingData: bytes.NewReader(data)}
	cfg.Stdout, cfg.Stderr = io.Discard, io.Discard // Tesseract's chatter
	tess, err := gogosseract.New(ctx, cfg)
	if err != nil {
		return fmt.Errorf("starting the OCR: %v", err)
	}
	o.tess = tess
	return nil
}

func (o *OCR) load(ctx context.Context, img image.Image, dpi float64) error {
	if err := o.start(ctx); err != nil {
		return err
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		return err
	}
	data := b.Bytes()
	if dpi > 0 {
		data = withResolution(data, dpi)
	}
	return o.tess.LoadImage(ctx, bytes.NewReader(data), gogosseract.LoadImageOptions{})
}

// HOCR is the image's text as hOCR: each word with its box.
func (o *OCR) HOCR(ctx context.Context, img image.Image) (string, error) {
	return o.HOCRAt(ctx, img, 0)
}

// HOCRAt is HOCR of an image of dpi pixels per inch (0: not known).
// Tesseract guesses the resolution of an image without one from its
// letters, and a guess too high takes small words for specks: a scene
// number alone in the margin.
func (o *OCR) HOCRAt(ctx context.Context, img image.Image, dpi float64) (string, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if err := o.load(ctx, img, dpi); err != nil {
		return "", err
	}
	return o.tess.GetHOCR(ctx, nil)
}

// withResolution is a PNG with its resolution (a pHYs chunk, which
// Go's encoder does not write) after its header.
func withResolution(data []byte, dpi float64) []byte {
	const ihdrEnd = 8 + 4 + 4 + 13 + 4 // the signature, then IHDR's length, type, data and CRC
	if len(data) < ihdrEnd || string(data[12:16]) != "IHDR" {
		return data
	}
	ppm := uint32(math.Round(dpi / 0.0254)) // pixels per metre
	chunk := make([]byte, 4+4+9+4)
	binary.BigEndian.PutUint32(chunk, 9)
	copy(chunk[4:], "pHYs")
	binary.BigEndian.PutUint32(chunk[8:], ppm)
	binary.BigEndian.PutUint32(chunk[12:], ppm)
	chunk[16] = 1 // the unit: the metre
	binary.BigEndian.PutUint32(chunk[17:], crc32.ChecksumIEEE(chunk[4:17]))
	out := make([]byte, 0, len(data)+len(chunk))
	out = append(out, data[:ihdrEnd]...)
	out = append(out, chunk...)
	return append(out, data[ihdrEnd:]...)
}

// Text is the image's text.
func (o *OCR) Text(ctx context.Context, img image.Image) (string, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if err := o.load(ctx, img, 0); err != nil {
		return "", err
	}
	return o.tess.GetText(ctx, nil)
}

// Close frees the WebAssembly Tesseract.
func (o *OCR) Close(ctx context.Context) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.tess == nil {
		return nil
	}
	err := o.tess.Close(ctx)
	o.tess = nil
	return err
}

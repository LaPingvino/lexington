package cli

import (
	"context"
	"image"
	"log"
	"sync"

	"github.com/LaPingvino/inquire/pdfread"
)

// announcedOCR is an OCR that says on its first page that a page without
// a text layer is being read with it (which takes a while), or with
// -ocr redo that the scanned pages are.
type announcedOCR struct {
	pdfread.OCR
	redo bool
	once sync.Once
}

func (a *announcedOCR) announce() {
	a.once.Do(func() {
		if a.redo {
			log.Printf("reading the scanned pages with OCR…")
		} else {
			log.Printf("no text layer: reading with OCR…")
		}
	})
}

func (a *announcedOCR) HOCR(ctx context.Context, img image.Image) (string, error) {
	a.announce()
	return a.OCR.HOCR(ctx, img)
}

// HOCRAt passes the scan's resolution on, if the OCR takes it.
func (a *announcedOCR) HOCRAt(ctx context.Context, img image.Image, dpi float64) (string, error) {
	a.announce()
	if r, ok := a.OCR.(pdfread.ResolutionOCR); ok {
		return r.HOCRAt(ctx, img, dpi)
	}
	return a.OCR.HOCR(ctx, img)
}

package pdf

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/draw"
	_ "image/gif" // the formats AddImage reads
	_ "image/jpeg"
	"math"

	xdraw "golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

// Pictures in a PDF: AddImage reads a picture into the PDF (PNG, JPEG,
// GIF or WebP), so a bad file is an error of its own, never the
// document's (whose errors stick to the whole PDF). DrawImage places it. A Recorder records the picture (Image) and
// keeps it decoded in the Drawing's Images, which the Rasterizer paints.

// ErrImage is a picture AddImage cannot read.
var ErrImage = errors.New("not a picture PDF can show (PNG, JPEG, GIF or WebP)")

// ImageSize is a picture's size in pixels, read from its header.
func ImageSize(data []byte) (w, h int, err error) {
	c, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return 0, 0, ErrImage
	}
	return c.Width, c.Height, nil
}

// AddImage reads the picture data into d under name (once: a name added
// already is kept), and gives its size in pixels. A JPEG goes into the
// PDF as it is; any other picture (PNG, GIF, WebP) as its pixels.
func AddImage(d Drawer, name string, data []byte) (w, h int, err error) {
	img, format, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return 0, 0, ErrImage
	}
	b := img.Bounds()
	if format != "jpeg" || !jpegFits(img) {
		data = nil
	}
	d.RegisterImage(name, img, data)
	return b.Dx(), b.Dy(), nil
}

// jpegFits: the PDF takes the JPEG as it is (grey, RGB or CMYK).
func jpegFits(img image.Image) bool {
	switch img.(type) {
	case *image.Gray, *image.YCbCr, *image.CMYK:
		return true
	}
	return false
}

// DrawImage places the picture added as name in the rectangle x, y, w, h
// (in the document's unit) on the page.
func DrawImage(d Drawer, name string, x, y, w, h float64) {
	d.PlaceImage(name, x, y, w, h)
}

// image paints a picture, scaled into its rectangle.
func (r *Rasterizer) image(img *image.RGBA, m Image, scale float64) {
	src := r.d.Images[m.Name]
	if src == nil {
		return
	}
	// its edges on whole pixels, as a PDF viewer paints it
	rect := image.Rect(int(math.Floor(m.X*scale)), int(math.Floor(m.Y*scale)),
		int(math.Ceil((m.X+m.W)*scale)), int(math.Ceil((m.Y+m.H)*scale)))
	if rect.Empty() {
		return
	}
	var opts *xdraw.Options
	if a := m.Alpha; a > 0 && a < 1 {
		opts = &xdraw.Options{DstMask: image.NewUniform(color.Alpha{A: uint8(a * 255)})}
	}
	// as Poppler paints it: smoothly, but in blocks when made more than
	// four times as large
	var scaler xdraw.Scaler = xdraw.BiLinear
	if rect.Dx() < src.Bounds().Dx() {
		scaler = xdraw.CatmullRom
	} else if rect.Dx() > 4*src.Bounds().Dx() {
		scaler = xdraw.NearestNeighbor
	}
	scaler.Scale(img, rect, src, src.Bounds(), draw.Over, opts)
}

// mergeImages is a drawing's pictures with o's (a drawing made again from
// a page has those it drew only).
func mergeImages(a, b map[string]image.Image) map[string]image.Image {
	if len(b) == 0 {
		return a
	}
	if len(a) == 0 {
		return b
	}
	out := make(map[string]image.Image, len(a)+len(b))
	for k, v := range a {
		out[k] = v
	}
	for k, v := range b {
		out[k] = v
	}
	return out
}

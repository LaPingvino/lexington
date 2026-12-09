// SPDX-License-Identifier: MIT OR GPL-3.0-or-later

package pdfw

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"strconv"
)

// Image is a picture in a document, drawn by Page.DrawImage as often as
// wanted (it is stored once).
type Image struct {
	// W and H are its size in pixels.
	W, H int

	res    string
	obj    int
	cs     string // DeviceGray, DeviceRGB, DeviceCMYK
	bits   int
	data   []byte
	dct    bool // data is the JPEG itself
	decode string
	alpha  []byte // the soft mask's samples (8 bits), nil if opaque
}

// ErrImage is a picture that is neither PNG nor JPEG.
var ErrImage = errors.New("pdfw: not a PNG or JPEG picture")

// AddImageData adds a PNG or JPEG picture.
func (d *Document) AddImageData(data []byte) (*Image, error) {
	switch {
	case bytes.HasPrefix(data, []byte("\xff\xd8")):
		cfg, err := jpeg.DecodeConfig(bytes.NewReader(data))
		if err != nil {
			return nil, fmt.Errorf("%w: %v", ErrImage, err)
		}
		im := &Image{W: cfg.Width, H: cfg.Height, bits: 8, data: data, dct: true}
		switch cfg.ColorModel {
		case color.GrayModel:
			im.cs = "DeviceGray"
		case color.CMYKModel:
			im.cs, im.decode = "DeviceCMYK", "[1 0 1 0 1 0 1 0]"
		default:
			im.cs = "DeviceRGB"
		}
		return d.addImage(im), nil
	case bytes.HasPrefix(data, []byte("\x89PNG")):
		img, err := png.Decode(bytes.NewReader(data))
		if err != nil {
			return nil, fmt.Errorf("%w: %v", ErrImage, err)
		}
		return d.AddImage(img), nil
	}
	return nil, ErrImage
}

// AddImage adds a picture: grey or RGB, 8 bits a channel, its alpha as a
// soft mask.
func (d *Document) AddImage(img image.Image) *Image {
	b := img.Bounds()
	im := &Image{W: b.Dx(), H: b.Dy(), bits: 8}
	gray := false
	switch img.ColorModel() {
	case color.GrayModel, color.Gray16Model:
		gray = true
	}
	n := 3
	im.cs = "DeviceRGB"
	if gray {
		n, im.cs = 1, "DeviceGray"
	}
	im.data = make([]byte, 0, im.W*im.H*n)
	alpha := make([]byte, 0, im.W*im.H)
	opaque := true
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			c, _ := color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA) //nolint:errcheck // NRGBAModel gives an NRGBA
			if gray {
				im.data = append(im.data, c.R)
			} else {
				im.data = append(im.data, c.R, c.G, c.B)
			}
			alpha = append(alpha, c.A)
			if c.A != 255 {
				opaque = false
			}
		}
	}
	if !opaque {
		im.alpha = alpha
	}
	return d.addImage(im)
}

func (d *Document) addImage(im *Image) *Image {
	im.res = "I" + strconv.Itoa(len(d.images)+1)
	d.images = append(d.images, im)
	return im
}

func (im *Image) write(w *writer) {
	dict := fmt.Sprintf("/Type /XObject /Subtype /Image /Width %d /Height %d /ColorSpace /%s /BitsPerComponent %d ",
		im.W, im.H, im.cs, im.bits)
	if im.decode != "" {
		dict += "/Decode " + im.decode + " "
	}
	if im.alpha != nil {
		mask := w.alloc()
		maskDict := fmt.Sprintf("/Type /XObject /Subtype /Image /Width %d /Height %d "+
			"/ColorSpace /DeviceGray /BitsPerComponent 8 ",
			im.W, im.H)
		w.stream(mask, maskDict, im.alpha, false)
		dict += "/SMask " + ref(mask) + " "
	}
	if im.dct {
		w.stream(im.obj, "/Filter /DCTDecode "+dict, im.data, true)
		return
	}
	w.stream(im.obj, dict, im.data, false)
}

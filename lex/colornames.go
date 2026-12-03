package lex

import (
	"fmt"
	"math"
)

// colorNames are plain names of colours, to name a colour found in an
// imported script (a PDF's coloured text): what a reader would call it,
// each at a colour typical of the name (a dark red as word processors
// offer it, a brown that is not red).
var colorNames = []struct {
	name string
	rgb  [3]uint8
}{
	{"Red", [3]uint8{255, 0, 0}}, {"Dark Red", [3]uint8{160, 48, 46}}, {"Orange", [3]uint8{255, 140, 0}},
	{"Gold", [3]uint8{255, 215, 0}}, {"Yellow", [3]uint8{255, 255, 0}}, {"Olive", [3]uint8{128, 128, 0}},
	{"Lime", [3]uint8{0, 255, 0}}, {"Light Green", [3]uint8{144, 238, 144}}, {"Green", [3]uint8{0, 128, 0}},
	{"Dark Green", [3]uint8{0, 80, 0}}, {"Teal", [3]uint8{0, 128, 128}}, {"Cyan", [3]uint8{0, 255, 255}},
	{"Light Blue", [3]uint8{135, 206, 235}}, {"Blue", [3]uint8{0, 0, 255}}, {"Dark Blue", [3]uint8{0, 0, 139}},
	{"Purple", [3]uint8{128, 0, 128}}, {"Violet", [3]uint8{148, 0, 211}}, {"Magenta", [3]uint8{255, 0, 255}},
	{"Pink", [3]uint8{255, 160, 200}}, {"Brown", [3]uint8{139, 90, 43}}, {"Gray", [3]uint8{128, 128, 128}},
}

// ColorName is the plain name of the colour nearest to rgb as the eye
// sees it (CIELAB), when one is near enough (a distance of 20); else
// the colour as #rrggbb, ok false.
func ColorName(rgb [3]uint8) (name string, ok bool) {
	lab := labOf(rgb)
	best, dist := "", math.Inf(1)
	for _, c := range colorNames {
		if d := labDistance(lab, labOf(c.rgb)); d < dist {
			best, dist = c.name, d
		}
	}
	if dist <= 20 {
		return best, true
	}
	return fmt.Sprintf("#%02x%02x%02x", rgb[0], rgb[1], rgb[2]), false
}

// Dark tells whether rgb is black or near it (a dark gray, a very dark
// colour), which reads as no colour at all.
func Dark(rgb [3]uint8) bool {
	lab := labOf(rgb)
	return lab[0] < 20 || lab[0] < 30 && math.Hypot(lab[1], lab[2]) < 10
}

// Gray tells whether rgb is a gray: a colour without hue, which in a
// script is the ink's default shade (a gray printer's black), not a
// colour of the writer's.
func Gray(rgb [3]uint8) bool {
	lab := labOf(rgb)
	return math.Hypot(lab[1], lab[2]) < 8
}

// labOf is an sRGB colour in CIELAB (D65).
func labOf(rgb [3]uint8) [3]float64 {
	lin := func(c uint8) float64 {
		v := float64(c) / 255
		if v <= 0.04045 {
			return v / 12.92
		}
		return math.Pow((v+0.055)/1.055, 2.4)
	}
	r, g, b := lin(rgb[0]), lin(rgb[1]), lin(rgb[2])
	x := (0.4124*r + 0.3576*g + 0.1805*b) / 0.95047
	y := 0.2126*r + 0.7152*g + 0.0722*b
	z := (0.0193*r + 0.1192*g + 0.9505*b) / 1.08883
	f := func(t float64) float64 {
		if t > 216.0/24389 {
			return math.Cbrt(t)
		}
		return (24389.0/27*t + 16) / 116
	}
	fx, fy, fz := f(x), f(y), f(z)
	return [3]float64{116*fy - 16, 500 * (fx - fy), 200 * (fy - fz)}
}

func labDistance(a, b [3]float64) float64 {
	return math.Sqrt((a[0]-b[0])*(a[0]-b[0]) + (a[1]-b[1])*(a[1]-b[1]) + (a[2]-b[2])*(a[2]-b[2]))
}

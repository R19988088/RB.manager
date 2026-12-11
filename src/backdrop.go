package main

// The window backdrop is composed once per resize into an opaque image: GDI+ alpha blending
// on a reused back buffer accumulates between paints, so the base layer must be fully opaque.

import (
	"image"
	"math"
)

func buildBackdrop(w, h int) image.Image {
	if w < 16 {
		w = 16
	}
	if h < 16 {
		h = 16
	}
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	fw, fh := float64(w), float64(h)

	type glow struct {
		cx, cy, r float64
		cr, cg, cb float64
		a         float64
	}
	glows := []glow{
		{0.17 * fw, -0.12 * fh, 0.82 * fw, 110, 210, 255, 0.42},
		{-0.05 * fw, 0.62 * fh, 0.60 * fw, 40, 120, 200, 0.22},
		{1.05 * fw, 1.02 * fh, 0.95 * fw, 255, 60, 150, 0.34},
		{0.62 * fw, 1.10 * fh, 0.70 * fw, 120, 70, 255, 0.20},
	}

	clamp := func(v float64) byte {
		if v < 0 {
			return 0
		}
		if v > 255 {
			return 255
		}
		return byte(v)
	}

	for y := 0; y < h; y++ {
		vy := float64(y) / fh
		br := 6.0 + 2.0*vy
		bg := 8.0 + 2.0*vy
		bb := 14.0 + 4.0*vy
		for x := 0; x < w; x++ {
			r, g, b := br, bg, bb
			for _, gl := range glows {
				dx := float64(x) - gl.cx
				dy := float64(y) - gl.cy
				d := math.Sqrt(dx*dx+dy*dy) / gl.r
				if d >= 1 {
					continue
				}
				t := 1 - d
				k := gl.a * t * t * t
				r += (gl.cr - r) * k
				g += (gl.cg - g) * k
				b += (gl.cb - b) * k
			}
			i := img.PixOffset(x, y)
			img.Pix[i] = clamp(r)
			img.Pix[i+1] = clamp(g)
			img.Pix[i+2] = clamp(b)
			img.Pix[i+3] = 255
		}
	}
	return img
}

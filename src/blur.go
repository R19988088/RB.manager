package main

import "image"

// blurImage downsamples and box blurs, which is all the hero backdrop needs: GDI+ scales the
// small result back up with bicubic filtering, so the result reads as a soft glow.
func blurImage(img image.Image, radius int) image.Image {
	if img == nil {
		return nil
	}
	b := img.Bounds()
	w0, h0 := b.Dx(), b.Dy()
	if w0 <= 0 || h0 <= 0 {
		return img
	}
	tw := 56
	th := int(float64(tw) * float64(h0) / float64(w0))
	if th < 8 {
		th = 8
	}
	small := image.NewNRGBA(image.Rect(0, 0, tw, th))
	for y := 0; y < th; y++ {
		y0 := b.Min.Y + y*h0/th
		y1 := b.Min.Y + (y+1)*h0/th
		if y1 <= y0 {
			y1 = y0 + 1
		}
		for x := 0; x < tw; x++ {
			x0 := b.Min.X + x*w0/tw
			x1 := b.Min.X + (x+1)*w0/tw
			if x1 <= x0 {
				x1 = x0 + 1
			}
			var r, g, bl, a, n int
			for yy := y0; yy < y1; yy += 2 {
				for xx := x0; xx < x1; xx += 2 {
					cr, cg, cb, ca := img.At(xx, yy).RGBA()
					r += int(cr >> 8)
					g += int(cg >> 8)
					bl += int(cb >> 8)
					a += int(ca >> 8)
					n++
				}
			}
			if n == 0 {
				n = 1
			}
			i := small.PixOffset(x, y)
			small.Pix[i] = byte(r / n)
			small.Pix[i+1] = byte(g / n)
			small.Pix[i+2] = byte(bl / n)
			small.Pix[i+3] = byte(a / n)
		}
	}
	if radius < 1 {
		radius = 1
	}
	for pass := 0; pass < 3; pass++ {
		boxBlurSmall(small, radius)
	}
	return small
}

func boxBlurSmall(img *image.NRGBA, r int) {
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	tmp := make([]byte, len(img.Pix))
	copy(tmp, img.Pix)
	clamp := func(v, lo, hi int) int {
		if v < lo {
			return lo
		}
		if v > hi {
			return hi
		}
		return v
	}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			var rr, gg, bb, aa, n int
			for dx := -r; dx <= r; dx++ {
				xx := clamp(x+dx, 0, w-1)
				i := (y*w + xx) * 4
				rr += int(tmp[i])
				gg += int(tmp[i+1])
				bb += int(tmp[i+2])
				aa += int(tmp[i+3])
				n++
			}
			i := (y*w + x) * 4
			img.Pix[i] = byte(rr / n)
			img.Pix[i+1] = byte(gg / n)
			img.Pix[i+2] = byte(bb / n)
			img.Pix[i+3] = byte(aa / n)
		}
	}
	copy(tmp, img.Pix)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			var rr, gg, bb, aa, n int
			for dy := -r; dy <= r; dy++ {
				yy := clamp(y+dy, 0, h-1)
				i := (yy*w + x) * 4
				rr += int(tmp[i])
				gg += int(tmp[i+1])
				bb += int(tmp[i+2])
				aa += int(tmp[i+3])
				n++
			}
			i := (y*w + x) * 4
			img.Pix[i] = byte(rr / n)
			img.Pix[i+1] = byte(gg / n)
			img.Pix[i+2] = byte(bb / n)
			img.Pix[i+3] = byte(aa / n)
		}
	}
}

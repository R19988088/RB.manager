package main

/*
#cgo CXXFLAGS: -std=c++17
#cgo LDFLAGS: -lgdiplus -lgdi32 -lole32
#include <stdlib.h>
#include "gdip.h"
*/
import "C"

// GDI+ drawing helpers. Everything is laid out in device independent pixels and scaled here.

import (
	"image"
	"image/draw"
	"syscall"
	"unsafe"
)

func initGdiplus() { C.gd_startup() }

// rct is a rectangle in DIPs.
type rct struct{ X, Y, W, H float64 }

func (r rct) right() float64  { return r.X + r.W }
func (r rct) bottom() float64 { return r.Y + r.H }
func (r rct) inset(d float64) rct {
	return rct{r.X + d, r.Y + d, r.W - 2*d, r.H - 2*d}
}
func (r rct) contains(x, y float64) bool {
	return x >= r.X && x <= r.X+r.W && y >= r.Y && y <= r.Y+r.H
}

func argb(r, g, b, a int) uint32 {
	return uint32(a&0xFF)<<24 | uint32(r&0xFF)<<16 | uint32(g&0xFF)<<8 | uint32(b&0xFF)
}

func rgb(r, g, b int) uint32 { return argb(r, g, b, 255) }

func withAlpha(c uint32, a int) uint32 {
	return (c & 0x00FFFFFF) | uint32(a&0xFF)<<24
}

type gfx struct {
	g     uintptr
	hdc   uintptr
	scale float64
}

// squareArt trims the transparent padding some RB artworks carry and centre-crops the
// result to a square, so the cover frame is always filled edge to edge.
func squareArt(src image.Image) image.Image {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 4 || h < 4 {
		return src
	}
	minX, minY, maxX, maxY := w, h, -1, -1
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			_, _, _, a := src.At(b.Min.X+x, b.Min.Y+y).RGBA()
			if a > 0x0800 {
				if x < minX {
					minX = x
				}
				if x > maxX {
					maxX = x
				}
				if y < minY {
					minY = y
				}
				if y > maxY {
					maxY = y
				}
			}
		}
	}
	if maxX < minX || maxY < minY {
		return src
	}
	side := maxX - minX + 1
	if sh := maxY - minY + 1; sh < side {
		side = sh
	}
	cx := (minX + maxX) / 2
	cy := (minY + maxY) / 2
	x0 := cx - side/2
	y0 := cy - side/2
	if x0 < 0 {
		x0 = 0
	}
	if y0 < 0 {
		y0 = 0
	}
	if x0+side > w {
		x0 = w - side
	}
	if y0+side > h {
		y0 = h - side
	}
	sub, ok := src.(interface {
		SubImage(image.Rectangle) image.Image
	})
	if !ok {
		return src
	}
	return sub.SubImage(image.Rect(b.Min.X+x0, b.Min.Y+y0, b.Min.X+x0+side, b.Min.Y+y0+side))
}

func newGfx(hdc uintptr, scale float64) *gfx {
	g := uintptr(C.gd_graphics(unsafe.Pointer(hdc)))
	return &gfx{g: g, hdc: hdc, scale: scale}
}

func (g *gfx) free() {
	if g.g != 0 {
		C.gd_free_graphics(unsafe.Pointer(g.g))
		g.g = 0
	}
}

func (g *gfx) f(v float64) C.float { return C.float(v * g.scale) }

var brushCache = map[uint32]uintptr{}

func (g *gfx) solid(c uint32) uintptr {
	if b, ok := brushCache[c]; ok {
		return b
	}
	b := uintptr(C.gd_solid(C.uint(c)))
	brushCache[c] = b
	return b
}

func (g *gfx) fill(r rct, c uint32) {
	if r.W <= 0 || r.H <= 0 {
		return
	}
	C.gd_fill_rect(unsafe.Pointer(g.g), unsafe.Pointer(g.solid(c)), g.f(r.X), g.f(r.Y), g.f(r.W), g.f(r.H))
}

func (g *gfx) fillRound(r rct, rad float64, c uint32) {
	if r.W <= 0 || r.H <= 0 {
		return
	}
	C.gd_fill_round(unsafe.Pointer(g.g), unsafe.Pointer(g.solid(c)), g.f(r.X), g.f(r.Y), g.f(r.W), g.f(r.H), g.f(rad))
}

func (g *gfx) fillRoundGrad(r rct, rad float64, c1, c2 uint32, vertical bool) {
	if r.W <= 0 || r.H <= 0 {
		return
	}
	v := 0
	if vertical {
		v = 1
	}
	b := C.gd_linear(g.f(r.X), g.f(r.Y), g.f(r.W), g.f(r.H), C.uint(c1), C.uint(c2), C.int(v))
	if b == nil {
		return
	}
	C.gd_fill_round(unsafe.Pointer(g.g), b, g.f(r.X), g.f(r.Y), g.f(r.W), g.f(r.H), g.f(rad))
	C.gd_free_brush(b)
}

func (g *gfx) strokeRound(r rct, rad float64, c uint32, width float64) {
	pen := C.gd_pen(C.uint(c), g.f(width))
	C.gd_stroke_round(unsafe.Pointer(g.g), pen, g.f(r.X), g.f(r.Y), g.f(r.W), g.f(r.H), g.f(rad))
	C.gd_free_pen(pen)
}

func (g *gfx) fillCircle(cx, cy, rr float64, c uint32) {
	C.gd_fill_circle(unsafe.Pointer(g.g), unsafe.Pointer(g.solid(c)), g.f(cx), g.f(cy), g.f(rr))
}

func (g *gfx) fillTriangle(x1, y1, x2, y2, x3, y3 float64, c uint32) {
	C.gd_fill_triangle(unsafe.Pointer(g.g), unsafe.Pointer(g.solid(c)),
		g.f(x1), g.f(y1), g.f(x2), g.f(y2), g.f(x3), g.f(y3))
}

func (g *gfx) line(x1, y1, x2, y2 float64, c uint32, width float64) {
	pen := C.gd_pen(C.uint(c), g.f(width))
	C.gd_draw_line(unsafe.Pointer(g.g), pen, g.f(x1), g.f(y1), g.f(x2), g.f(y2))
	C.gd_free_pen(pen)
}

func (g *gfx) clear(c uint32) { C.gd_clear(unsafe.Pointer(g.g), C.uint(c)) }

func (g *gfx) clipRound(r rct, rad float64) {
	C.gd_clip_round(unsafe.Pointer(g.g), g.f(r.X), g.f(r.Y), g.f(r.W), g.f(r.H), g.f(rad))
}

func (g *gfx) resetClip() { C.gd_reset_clip(unsafe.Pointer(g.g)) }

// ---- images ----

type gdipImage struct {
	h    uintptr
	W, H int
}

func newGdipImage(img image.Image) *gdipImage {
	if img == nil {
		return nil
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 {
		return nil
	}
	nrgba := image.NewNRGBA(image.Rect(0, 0, w, h))
	draw.Draw(nrgba, nrgba.Bounds(), img, b.Min, draw.Src)
	buf := make([]byte, w*h*4)
	for i := 0; i < w*h; i++ {
		buf[i*4] = nrgba.Pix[i*4+2]
		buf[i*4+1] = nrgba.Pix[i*4+1]
		buf[i*4+2] = nrgba.Pix[i*4]
		buf[i*4+3] = nrgba.Pix[i*4+3]
	}
	himg := C.gd_image((*C.uchar)(unsafe.Pointer(&buf[0])), C.int(w), C.int(h))
	if himg == nil {
		return nil
	}
	return &gdipImage{h: uintptr(himg), W: w, H: h}
}

func (im *gdipImage) free() {
	if im != nil && im.h != 0 {
		C.gd_free_image(unsafe.Pointer(im.h))
		im.h = 0
	}
}

// drawImageFast is for the big, already-blurred backdrop: bilinear is plenty.
func (g *gfx) drawImageFast(im *gdipImage, r rct) {
	if im == nil || im.h == 0 {
		return
	}
	C.gd_draw_image_fast(unsafe.Pointer(g.g), unsafe.Pointer(im.h), g.f(r.X), g.f(r.Y), g.f(r.W), g.f(r.H))
}

func (g *gfx) drawImage(im *gdipImage, r rct, rad float64) {
	if im == nil || im.h == 0 {
		return
	}
	if rad > 0 {
		g.clipRound(r, rad)
	}
	C.gd_draw_image(unsafe.Pointer(g.g), unsafe.Pointer(im.h), g.f(r.X), g.f(r.Y), g.f(r.W), g.f(r.H))
	if rad > 0 {
		g.resetClip()
	}
}

// ---- text ----

type fontKey struct {
	size float64
	bold bool
}

var (
	fontCache = map[fontKey]uintptr{}
)

func (g *gfx) font(size float64, bold bool) uintptr {
	key := fontKey{size: size, bold: bold}
	if f, ok := fontCache[key]; ok {
		return f
	}
	name := "Microsoft YaHei UI"
	b := 0
	if bold {
		b = 1
	}
	u := syscall.StringToUTF16(name)
	f := uintptr(C.gd_font((*C.wchar_t)(unsafe.Pointer(&u[0])), g.f(size), C.int(b)))
	fontCache[key] = f
	return f
}

func (g *gfx) text(s string, r rct, size float64, bold bool, c uint32, align, valign int) {
	if s == "" || g.g == 0 {
		return
	}
	u, err := syscall.UTF16FromString(s)
	if err != nil {
		return
	}
	C.gd_text(unsafe.Pointer(g.g), unsafe.Pointer(g.font(size, bold)), unsafe.Pointer(g.solid(c)),
		(*C.wchar_t)(unsafe.Pointer(&u[0])), g.f(r.X), g.f(r.Y), g.f(r.W), g.f(r.H),
		C.int(align), C.int(valign))
}

func (g *gfx) measure(s string, size float64, bold bool) (float64, float64) {
	if s == "" || g.g == 0 {
		return 0, 0
	}
	u, err := syscall.UTF16FromString(s)
	if err != nil {
		return 0, 0
	}
	var w, h C.float
	C.gd_measure(unsafe.Pointer(g.g), unsafe.Pointer(g.font(size, bold)),
		(*C.wchar_t)(unsafe.Pointer(&u[0])), &w, &h)
	return float64(w) / g.scale, float64(h) / g.scale
}

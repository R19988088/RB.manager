package main

// Apple's "CgBI" PNG variant (the one iOS ships): the IDAT stream is raw deflate with no zlib
// wrapper, and the pixels are premultiplied BGRA. Browsers and most decoders refuse it, so it is
// rewritten as a standard PNG before use.

import (
	"bytes"
	"compress/flate"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
)

var pngSignature = []byte{0x89, 'P', 'N', 'G', 0x0D, 0x0A, 0x1A, 0x0A}

type pngChunk struct {
	typ  string
	data []byte
}

func readPNGChunks(data []byte) ([]pngChunk, error) {
	if len(data) < 8 || !bytes.Equal(data[:8], pngSignature) {
		return nil, fmt.Errorf("不是 PNG")
	}
	var out []pngChunk
	off := 8
	for off+8 <= len(data) {
		n := int(binary.BigEndian.Uint32(data[off : off+4]))
		typ := string(data[off+4 : off+8])
		start := off + 8
		end := start + n
		if end > len(data) {
			return nil, fmt.Errorf("PNG 数据截断")
		}
		out = append(out, pngChunk{typ: typ, data: data[start:end]})
		off = end + 4 // CRC
		if typ == "IEND" {
			break
		}
	}
	return out, nil
}

func isCgBI(data []byte) bool {
	if len(data) < 16 || !bytes.Equal(data[:8], pngSignature) {
		return false
	}
	return string(data[12:16]) == "CgBI"
}

// decodeImage decodes a package image, converting Apple's CgBI form when needed.
func decodeImage(raw []byte) (image.Image, error) {
	if isCgBI(raw) {
		conv, err := cgbiToPNG(raw)
		if err != nil {
			return nil, err
		}
		raw = conv
	}
	img, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		// Fall back to the standard decoder explicitly: image.Decode needs the format registered,
		// which png does through its init, but a wrapped reader is cheap insurance.
		img, err = png.Decode(bytes.NewReader(raw))
		if err != nil {
			return nil, err
		}
	}
	return img, nil
}

func cgbiToPNG(data []byte) ([]byte, error) {
	chunks, err := readPNGChunks(data)
	if err != nil {
		return nil, err
	}
	var ihdr []byte
	var idat []byte
	for _, c := range chunks {
		switch c.typ {
		case "IHDR":
			ihdr = c.data
		case "IDAT":
			idat = append(idat, c.data...)
		}
	}
	if len(ihdr) != 13 {
		return nil, fmt.Errorf("CgBI: IHDR 缺失")
	}
	w := int(binary.BigEndian.Uint32(ihdr[0:4]))
	h := int(binary.BigEndian.Uint32(ihdr[4:8]))
	depth := int(ihdr[8])
	colorType := int(ihdr[9])
	interlace := int(ihdr[12])
	if depth != 8 || colorType != 6 || interlace != 0 {
		return nil, fmt.Errorf("CgBI: 暂不支持 depth=%d color=%d interlace=%d", depth, colorType, interlace)
	}
	if w <= 0 || h <= 0 || w > 8192 || h > 8192 {
		return nil, fmt.Errorf("CgBI: 尺寸异常 %dx%d", w, h)
	}
	fr := flate.NewReader(bytes.NewReader(idat))
	raw, err := io.ReadAll(fr)
	_ = fr.Close()
	if err != nil {
		return nil, fmt.Errorf("CgBI: 解压失败: %w", err)
	}
	stride := 1 + w*4
	if len(raw) < stride*h {
		return nil, fmt.Errorf("CgBI: 像素数据不足")
	}

	// Unfilter in place, standard PNG filters with a four byte pixel.
	bpp := 4
	for y := 0; y < h; y++ {
		row := y * stride
		ft := raw[row]
		for i := 0; i < w*4; i++ {
			x := row + 1 + i
			var left, up, ul byte
			if i >= bpp {
				left = raw[x-bpp]
			}
			if y > 0 {
				up = raw[x-stride]
				if i >= bpp {
					ul = raw[x-stride-bpp]
				}
			}
			switch ft {
			case 0:
			case 1:
				raw[x] += left
			case 2:
				raw[x] += up
			case 3:
				raw[x] += byte((int(left) + int(up)) / 2)
			case 4:
				raw[x] += paeth(left, up, ul)
			default:
				return nil, fmt.Errorf("CgBI: 未知过滤器 %d", ft)
			}
		}
	}

	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		src := y*stride + 1
		dst := y * img.Stride
		for x := 0; x < w; x++ {
			b := raw[src]
			g := raw[src+1]
			r := raw[src+2]
			a := raw[src+3]
			if a > 0 && a < 255 {
				// Undo the premultiplication Apple applies.
				b = byte(minInt(255, int(b)*255/int(a)))
				g = byte(minInt(255, int(g)*255/int(a)))
				r = byte(minInt(255, int(r)*255/int(a)))
			}
			img.Pix[dst] = r
			img.Pix[dst+1] = g
			img.Pix[dst+2] = b
			img.Pix[dst+3] = a
			src += 4
			dst += 4
		}
	}
	var out bytes.Buffer
	if err := png.Encode(&out, img); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

func paeth(a, b, c byte) byte {
	p := int(a) + int(b) - int(c)
	pa, pb, pc := absInt(p-int(a)), absInt(p-int(b)), absInt(p-int(c))
	if pa <= pb && pa <= pc {
		return a
	}
	if pb <= pc {
		return b
	}
	return c
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

var _ = color.RGBA{}

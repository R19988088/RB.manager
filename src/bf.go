package main

// BFCodec: the Blowfish variant Konami's BEMANI mobile titles use for their data files.
//
// It is Blowfish with exactly one deviation from the textbook cipher: the F function combines
// the S-box outputs as (S0[a] + S1[b]) ^ (S2[c] + S3[d]), where standard Blowfish computes
// ((S0[a] + S1[b]) ^ S2[c]) + S3[d]. The round structure, the key schedule and the initial
// tables are standard.
//
// The wire format is CBC with a fixed IV, no padding scheme: the plaintext is zero filled to a
// multiple of eight bytes, and an eight byte trailer of two big endian lengths (original,
// padded) is appended in the clear.

import (
	"crypto/md5"
	"encoding/binary"
	"errors"
	"fmt"
)

const bfBlockSize = 8

type blowfish struct {
	p [18]uint32
	s [4][256]uint32
}

func newBlowfish(key []byte) *blowfish {
	if len(key) == 0 {
		panic("blowfish: empty key")
	}
	b := &blowfish{}
	copy(b.p[:], bfInit[0:18])
	for i := 0; i < 4; i++ {
		copy(b.s[i][:], bfInit[18+i*256:18+(i+1)*256])
	}
	pos := 0
	for i := 0; i < 18; i++ {
		var w uint32
		for k := 0; k < 4; k++ {
			w = w<<8 | uint32(key[pos%len(key)])
			pos++
		}
		b.p[i] ^= w
	}
	var l, r uint32
	for i := 0; i < 18; i += 2 {
		l, r = b.encryptBlock(l, r)
		b.p[i], b.p[i+1] = l, r
	}
	for box := 0; box < 4; box++ {
		for i := 0; i < 256; i += 2 {
			l, r = b.encryptBlock(l, r)
			b.s[box][i], b.s[box][i+1] = l, r
		}
	}
	return b
}

// f is the one place this cipher departs from Blowfish.
func (b *blowfish) f(x uint32) uint32 {
	return (b.s[0][byte(x>>24)] + b.s[1][byte(x>>16)]) ^ (b.s[2][byte(x>>8)] + b.s[3][byte(x)])
}

func (b *blowfish) encryptBlock(l, r uint32) (uint32, uint32) {
	for i := 0; i < 16; i += 2 {
		l ^= b.p[i]
		r ^= b.f(l)
		r ^= b.p[i+1]
		l ^= b.f(r)
	}
	l ^= b.p[16]
	r ^= b.p[17]
	return r, l
}

func (b *blowfish) decryptBlock(l, r uint32) (uint32, uint32) {
	for i := 16; i > 1; i -= 2 {
		l ^= b.p[i+1]
		r ^= b.f(l)
		r ^= b.p[i]
		l ^= b.f(r)
	}
	l ^= b.p[1]
	r ^= b.p[0]
	return r, l
}

var bfDefaultIV = [8]byte{0xE3, 0x66, 0x31, 0xDA, 0x2C, 0x85, 0xA0, 0x64}

var (
	rbKeyPassphrases = []string{
		"Konami ReflecBeat For iOS.",
		"Konami ReflecBeatplus.",
	}
	rbKeys [][]byte
)

func init() {
	for _, p := range rbKeyPassphrases {
		sum := md5.Sum([]byte(p))
		rbKeys = append(rbKeys, sum[:])
	}
}

func rbKey(i int) []byte { return rbKeys[i] }

// bfDecipher reverses the game's wire format.
func bfDecipher(key, data []byte) ([]byte, error) {
	if len(data) < bfBlockSize {
		return nil, fmt.Errorf("bfcodec: %d bytes is too short for the trailer", len(data))
	}
	body := len(data) - 8
	orig := binary.BigEndian.Uint32(data[body : body+4])
	padded := binary.BigEndian.Uint32(data[len(data)-4:])
	if int(padded) != body || body != int((orig+7)&^7) {
		return nil, fmt.Errorf("bfcodec: bad length trailer (original %d, padded %d, body %d)", orig, padded, body)
	}
	c := newBlowfish(key)
	out := make([]byte, body)
	var chainL, chainR uint32
	chainL = binary.BigEndian.Uint32(bfDefaultIV[0:4])
	chainR = binary.BigEndian.Uint32(bfDefaultIV[4:8])
	for off := 0; off < body; off += bfBlockSize {
		cl := binary.BigEndian.Uint32(data[off : off+4])
		cr := binary.BigEndian.Uint32(data[off+4 : off+8])
		l, r := c.decryptBlock(cl, cr)
		binary.BigEndian.PutUint32(out[off:off+4], l^chainL)
		binary.BigEndian.PutUint32(out[off+4:off+8], r^chainR)
		chainL, chainR = cl, cr
	}
	return out[:orig], nil
}

// bfEncipher produces the game's wire format.
func bfEncipher(key, data []byte) []byte {
	padded := (len(data) + 7) &^ 7
	buf := make([]byte, padded)
	copy(buf, data)
	c := newBlowfish(key)
	out := make([]byte, 0, padded+8)
	var chainL, chainR uint32
	chainL = binary.BigEndian.Uint32(bfDefaultIV[0:4])
	chainR = binary.BigEndian.Uint32(bfDefaultIV[4:8])
	var blk [8]byte
	for off := 0; off < padded; off += bfBlockSize {
		l := binary.BigEndian.Uint32(buf[off:off+4]) ^ chainL
		r := binary.BigEndian.Uint32(buf[off+4:off+8]) ^ chainR
		cl, cr := c.encryptBlock(l, r)
		binary.BigEndian.PutUint32(blk[0:4], cl)
		binary.BigEndian.PutUint32(blk[4:8], cr)
		out = append(out, blk[:]...)
		chainL, chainR = cl, cr
	}
	var tail [8]byte
	binary.BigEndian.PutUint32(tail[0:4], uint32(len(data)))
	binary.BigEndian.PutUint32(tail[4:8], uint32(padded))
	return append(out, tail[:]...)
}

var errBadPackage = errors.New("包格式无法识别")

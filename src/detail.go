package main

// Per-song detail loading. Everything a song needs (plist, cover, chart, audio file)
// is read through ONE zip open, and the result is memoised so clicking back and
// forth in the library costs no disk work.

import (
	"image"
	"os"
	"path/filepath"
	"sync/atomic"
	"time"
)

type detail struct {
	info    Info
	plist   *Plist
	art     image.Image
	hasBak  bool
	enc     string // 明文 / 加密 · 口令
	charts  [3]*chartData
	audio   string // extracted m4a path, "" when the pack has none
	audioMs int
	err     string
}

type detailMsg struct {
	gen  int32
	key  string
	d    *detail
	diff int
}

const detailCacheMax = 80

func (a *App) cacheGet(key string) *detail {
	if a.detailCache == nil {
		return nil
	}
	d := a.detailCache[key]
	return d
}

func (a *App) cachePut(key string, d *detail) {
	if a.detailCache == nil {
		a.detailCache = map[string]*detail{}
	}
	if _, ok := a.detailCache[key]; !ok {
		a.detailOrder = append(a.detailOrder, key)
	}
	a.detailCache[key] = d
	for len(a.detailOrder) > detailCacheMax {
		old := a.detailOrder[0]
		a.detailOrder = a.detailOrder[1:]
		if old != a.selKey {
			delete(a.detailCache, old)
		}
	}
}

// loadDetail pulls (or builds) the detail record for a song. Cheap when cached.
func (a *App) loadDetail(s Song, gen int32, diff int) {
	go func() {
		// A short settle window: clicking down a list only loads the song you stop on.
		a.mu.Lock()
		have := a.detailCache[s.Key] != nil
		a.mu.Unlock()
		if !have {
			time.Sleep(60 * time.Millisecond)
			if atomic.LoadInt32(&a.detailGen) != gen {
				return
			}
		}
		d := a.cacheGet(s.Key)
		if d == nil {
			t0 := time.Now()
			d = a.buildDetail(s)
			uilog("detail %s built in %v key=%s %s", s.Key, time.Since(t0), d.enc, decStatsLine())
			a.mu.Lock()
			a.cachePut(s.Key, d)
			a.mu.Unlock()
		}
		a.detailCh <- detailMsg{gen: gen, key: s.Key, d: d, diff: diff}
		a.post(wmAppLoaded)
	}()
}

// loadChartOnly fills in one difficulty that was not part of the first read.
func (a *App) loadChartOnly(s Song, gen int32, diff int) {
	go func() {
		name := diffNames[diff]
		ref := pkgRef{Path: s.Path, Inner: s.Inner, Size: s.Size, Mod: s.Mod}
		o, err := openPackage(ref)
		if err != nil {
			return
		}
		raw, err := o.read(name)
		o.Close()
		if err != nil {
			return
		}
		cd, err := parseChart(raw)
		if err != nil {
			return
		}
		a.mu.Lock()
		if d := a.detailCache[s.Key]; d != nil {
			d.charts[diff] = cd
		}
		d := a.cacheGet(s.Key)
		a.mu.Unlock()
		a.detailCh <- detailMsg{gen: gen, key: s.Key, d: d, diff: diff}
		a.post(wmAppLoaded)
	}()
}

func (a *App) buildDetail(s Song) *detail {
	t00 := time.Now()
	d := &detail{}
	ref := pkgRef{Path: s.Path, Inner: s.Inner, Size: s.Size, Mod: s.Mod}
	o, err := openPackage(ref)
	if err != nil {
		d.err = err.Error()
		return d
	}
	defer o.Close()
	tOpen := time.Since(t00)

	if pl, _, err := o.info(); err == nil && pl != nil {
		d.plist = pl
		d.info = infoFromPlist(pl)
	} else {
		d.info = Info{ID: s.ID, Title: s.Title, Artist: s.Artist, Basic: s.Basic, Medium: s.Medium, Hard: s.Hard}
	}
	d.hasBak = o.has("info.bak")
	d.enc = encLabel(o.keyIdx)
	tInfo := time.Since(t00)

	for _, name := range []string{"artwork2x", "artwork"} {
		raw, err := o.read(name)
		if err != nil {
			continue
		}
		if img, err := decodeImage(raw); err == nil {
			d.art = squareArt(img)
			break
		}
	}
	tArt := time.Since(t00)

	// One difficulty comes along for free; the other two wait for a click.
	diff := a.diff
	for i := 0; i < 3; i++ {
		if i != diff {
			continue
		}
		if raw, err := o.read(diffNames[i]); err == nil {
			if cd, err := parseChart(raw); err == nil {
				d.charts[i] = cd
			}
		}
	}
	tChart := time.Since(t00)

	if path, err := extractAudioFrom(o, ref, "bgm"); err == nil {
		d.audio = path
		d.audioMs = m4aDurationMs(path)
	} else if path, err := extractAudioFrom(o, ref, "pre"); err == nil {
		d.audio = path
		d.audioMs = m4aDurationMs(path)
	}
	uilog("  parts open=%v info=%v art=%v chart=%v audio=%v",
		tOpen.Round(time.Microsecond), (tInfo - tOpen).Round(time.Microsecond),
		(tArt - tInfo).Round(time.Microsecond), (tChart - tArt).Round(time.Microsecond),
		(time.Since(t00) - tChart).Round(time.Microsecond))
	return d
}

var diffNames = [3]string{"note_bas", "note_med", "note_har"}

// m4aDurationMs reads the length straight out of the mp4 header, so the clock is
// correct before any audio device is opened.
func m4aDurationMs(path string) int {
	if path == "" {
		return 0
	}
	data, err := readFileHead(path, 1<<20)
	if err != nil {
		return 0
	}
	moov := findAtom(data, "moov", 0, len(data))
	if moov < 0 {
		return 0
	}
	mvhd := findAtom(data, "mvhd", moov, len(data))
	if mvhd < 0 || mvhd+20 > len(data) {
		return 0
	}
	ver := data[mvhd]
	var timescale, duration uint64
	if ver == 1 {
		if mvhd+32 > len(data) {
			return 0
		}
		timescale = uint64(be32(data[mvhd+20:]))
		duration = be64(data[mvhd+24:])
	} else {
		timescale = uint64(be32(data[mvhd+12:]))
		duration = uint64(be32(data[mvhd+16:]))
	}
	if timescale == 0 {
		return 0
	}
	return int(duration * 1000 / timescale)
}

// findAtom returns the offset of an atom's payload inside [from,to).
func findAtom(b []byte, name string, from, to int) int {
	for i := from; i+8 <= to && i+8 <= len(b); {
		size := int(be32(b[i:]))
		if size < 8 || i+size > len(b) {
			return -1
		}
		if string(b[i+4:i+8]) == name {
			return i + 8
		}
		i += size
	}
	return -1
}

func readFileHead(path string, n int64) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	buf := make([]byte, n)
	got, err := f.Read(buf)
	if err != nil && got == 0 {
		return nil, err
	}
	return buf[:got], nil
}

func be32(b []byte) uint32 {
	return uint32(b[0])<<24 | uint32(b[1])<<16 | uint32(b[2])<<8 | uint32(b[3])
}

func be64(b []byte) uint64 {
	return uint64(be32(b))<<32 | uint64(be32(b[4:]))
}

func baseName(p string) string { return filepath.Base(p) }

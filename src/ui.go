package main

import (
	"fmt"
	"image"
	"math"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
	"unsafe"
)

type layout struct {
	topBar     rct
	lib        rct
	libHeader  rct
	search     rct
	sortBtn    rct
	list       rct
	scrollTrack rct
	hero       rct
	cover      rct
	chart      rct
	editor     rct
	btnFolder  rct
	btnFile    rct
	btnPlay    rct
	timeBox    rct
	bar        rct
	barHit     rct
	diff       [3]rct
	diffCard   [3]rct
	btnSave    rct
	btnRestore rct
	fields     map[string]rct
	fieldLabel map[string]string
}

// ac builds a colour in CSS order: red, green, blue, alpha.
func ac(r, g, b, a int) uint32 { return argb(r, g, b, a) }

var (
	colBg      = ac(5, 7, 12, 255)
	colPanel   = ac(255, 255, 255, 11)
	colStroke  = ac(255, 255, 255, 22)
	colText    = ac(233, 239, 255, 255)
	colMuted   = ac(140, 150, 178, 255)
	colDim     = ac(96, 105, 132, 255)
	colCyan    = ac(79, 227, 255, 255)
	colPink    = ac(255, 79, 163, 255)
	colViolet  = ac(130, 92, 255, 255)
	colGreen   = ac(123, 228, 149, 255)
	colAmber   = ac(255, 198, 92, 255)
	colRose    = ac(255, 92, 138, 255)
	colFieldBg = ac(8, 12, 20, 255)
	white      = func(a int) uint32 { return ac(255, 255, 255, a) }
)

func timeNow() time.Time { return time.Now() }

func diffHit(L layout, x, y float64) int {
	for i := 0; i < 3; i++ {
		if L.diff[i].contains(x, y) {
			return i
		}
	}
	return -1
}

func diffCardHit(L layout, x, y float64) int {
	for i := 0; i < 3; i++ {
		if L.diffCard[i].contains(x, y) {
			return i
		}
	}
	return -1
}

func (a *App) computeLayout() {
	w, h := a.cw, a.ch
	pad := 18.0
	top := 64.0
	L := &a.layout
	L.fields = map[string]rct{}
	L.fieldLabel = map[string]string{}

	L.topBar = rct{0, 0, w, top}
	L.btnFile = rct{w - pad - 92, 16, 92, 32}
	L.btnFolder = rct{L.btnFile.X - 8 - 108, 16, 108, 32}

	libW, edW := 336.0, 436.0
	if w < 1400 {
		libW, edW = 304, 404
	}
	if w < 1180 {
		libW, edW = 272, 372
	}
	L.lib = rct{pad, top + 12, libW, h - top - 12 - pad}
	L.libHeader = rct{L.lib.X + 18, L.lib.Y + 14, L.lib.W - 36, 22}
	L.sortBtn = rct{L.lib.right() - 92, L.lib.Y + 11, 74, 26}
	L.search = rct{L.lib.X + 18, L.lib.Y + 48, L.lib.W - 36, 34}
	L.list = rct{L.lib.X + 8, L.lib.Y + 92, L.lib.W - 16, L.lib.H - 92 - 10}
	L.scrollTrack = rct{L.list.right() - 8, L.list.Y + 2, 10, L.list.H - 4}

	mx := pad + libW + 16
	L.editor = rct{w - pad - edW, top + 12, edW, h - top - 12 - pad}
	mw := L.editor.X - 16 - mx
	if mw < 340 {
		mw = 340
	}
	L.hero = rct{mx, top + 12, mw, 224}
	L.cover = rct{L.hero.X + 18, L.hero.Y + 18, 168, 168}
	L.chart = rct{mx, L.hero.bottom() + 12, mw, h - (L.hero.bottom() + 12) - pad}

	// Transport lives in the hero's top-right corner: round button, clock and seek line.
	hh := L.hero
	L.btnPlay = rct{hh.right() - 20 - 52, hh.Y + 18, 52, 52}
	L.timeBox = rct{hh.right() - 20 - 128, hh.Y + 80, 128, 20}
	L.bar = rct{hh.right() - 20 - 128, hh.Y + 104, 128, 5}
	L.barHit = rct{L.bar.X, L.bar.Y - 10, L.bar.W, L.bar.H + 20}

	c := L.chart
	for i := 0; i < 3; i++ {
		L.diff[i] = rct{c.right() - 20 - float64(3-i)*58, c.Y + 12, 54, 26}
	}
	// The three level cards in the hero double as difficulty tabs.
	for i := 0; i < 3; i++ {
		L.diffCard[i] = rct{L.cover.right() + 22 + float64(i)*110, L.hero.bottom() - 62, 102, 52}
	}

	e := L.editor
	fx := e.X + 20
	fw := e.W - 40
	L.btnSave = rct{fx, e.bottom() - 60, fw, 44}
	L.btnRestore = rct{fx + fw - 148, L.btnSave.Y - 30, 148, 22}
	startY := e.Y + 66
	area := L.btnRestore.Y - 12 - startY
	rows := 8.0
	rowH := area / rows
	if rowH > 72 {
		rowH = 72
	}
	boxH := 46.0
	mk := func(key, label string, x, w, y float64) {
		L.fieldLabel[key] = label
		L.fields[key] = rct{x + 1, y + 21, w - 2, boxH}
	}
	y := startY
	for _, f := range []struct{ key, label string }{
		{"MusicName", "曲名"},
		{"MusicNameHira", "曲名假名"},
		{"MusicNameRoman", "曲名罗马音"},
		{"ArtistName", "艺术家"},
		{"ArtistNameHira", "艺术家假名"},
		{"ArtistNameRoman", "艺术家罗马音"},
	} {
		mk(f.key, f.label, fx, fw, y)
		y += rowH
	}
	half := (fw - 10) / 2
	mk("BpmMin", "BPM 下限", fx, half, y)
	mk("BpmMax", "BPM 上限", fx+half+10, half, y)
	y += rowH
	third := (fw - 20) / 3
	mk("Basic", "BASIC", fx, third, y)
	mk("Medium", "MEDIUM", fx+third+10, third, y)
	mk("Hard", "HARD", fx+(third+10)*2, third, y)
}

func (a *App) syncEdits() {
	a.suppress = true
	defer func() { a.suppress = false }()
	vals := map[string]string{
		"MusicName":       a.info.Title,
		"MusicNameHira":   a.info.Kana,
		"MusicNameRoman":  a.info.Roman,
		"ArtistName":      a.info.Artist,
		"ArtistNameHira":  a.info.ArtistKana,
		"ArtistNameRoman": a.info.ArtistRoman,
		"BpmMin":          itoa(a.info.BpmMin),
		"BpmMax":          itoa(a.info.BpmMax),
		"Basic":           itoa(a.info.Basic),
		"Medium":          itoa(a.info.Medium),
		"Hard":            itoa(a.info.Hard),
	}
	for _, f := range a.edits {
		a.setEditText(f, vals[f.key])
	}
	if a.search != nil {
		a.setEditText(a.search, a.searchText)
	}
	a.showEdits(true)
}

func (a *App) readEdits() Info {
	in := a.info
	for _, f := range a.edits {
		s := strings.TrimSpace(a.editText(f))
		switch f.key {
		case "MusicName":
			in.Title = s
		case "MusicNameHira":
			in.Kana = s
		case "MusicNameRoman":
			in.Roman = s
		case "ArtistName":
			in.Artist = s
		case "ArtistNameHira":
			in.ArtistKana = s
		case "ArtistNameRoman":
			in.ArtistRoman = s
		case "BpmMin":
			in.BpmMin = atoiClamp(s, 1, 999)
		case "BpmMax":
			in.BpmMax = atoiClamp(s, 1, 999)
		case "Basic":
			in.Basic = atoiClamp(s, 0, 20)
		case "Medium":
			in.Medium = atoiClamp(s, 0, 20)
		case "Hard":
			in.Hard = atoiClamp(s, 0, 20)
		}
	}
	return in
}

func itoa(v int) string { return strconv.Itoa(v) }

func atoiClamp(s string, lo, hi int) int {
	v, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil {
		return lo
	}
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// ---- drawing ----

// draw paints the cached scene: everything that only changes when the selection,
// the layout or the edit buffer changes.
func (a *App) draw(g *gfx, w, h float64) {
	g.clear(colBg)
	a.drawBackdrop(g, w, h)
	a.drawTop(g, w, h)
	a.drawLibraryChrome(g)
	if a.selKey != "" {
		a.drawHero(g)
		a.drawChartCard(g)
		a.drawEditor(g)
	} else {
		a.drawEmpty(g)
	}
}

// drawLive paints what has to follow the mouse, the scroll position or the audio clock.
func (a *App) drawLive(g *gfx, w, h float64) {
	a.drawLibraryRows(g)
	if a.selKey != "" {
		a.drawTransport(g)
	}
	a.drawStatus(g, w, h)
}

func (a *App) drawBackdrop(g *gfx, w, h float64) {
	key := fmt.Sprintf("%.0fx%.0f/%.2f", w, h, a.scale)
	if backdropBuf.bmp == 0 || a.backdropBufKey != key {
		if backdropBuf.bmp != 0 {
			pSelectObject.Call(backdropBuf.dc, backdropBuf.old)
			pDeleteObject.Call(backdropBuf.bmp)
			pDeleteDC.Call(backdropBuf.dc)
			backdropBuf = paintBuf{}
		}
		bw, bh := int(w*a.scale), int(h*a.scale)
		if bw < 8 || bh < 8 {
			return
		}
		dc, _, _ := pCreateCompatibleDC.Call(g.hdc)
		bmp, _, _ := pCreateCompatibleBitmap.Call(g.hdc, uintptr(bw), uintptr(bh))
		if dc == 0 || bmp == 0 {
			return
		}
		old, _, _ := pSelectObject.Call(dc, bmp)
		backdropBuf = paintBuf{dc: dc, bmp: bmp, old: old, w: bw, h: bh}
		if bg := newGfx(dc, a.scale); bg.g != 0 {
			a.renderBackdrop(bg, w, h)
			bg.free()
		}
		a.backdropBufKey = key
	}
	if backdropBuf.bmp == 0 {
		g.clear(colBg)
		return
	}
	// GDI blit of the pre-scaled backdrop is orders of magnitude cheaper than letting
	// GDI+ resample and alpha-blend four million pixels on every scene rebuild.
	pBitBlt.Call(g.hdc, 0, 0, uintptr(backdropBuf.w), uintptr(backdropBuf.h),
		backdropBuf.dc, 0, 0, srcCopy)
	g.line(0, 64, w, 64, white(14), 1)
}

func (a *App) renderBackdrop(g *gfx, w, h float64) {
	key := fmt.Sprintf("%.0fx%.0f", w, h)
	if a.backdropKey != key || a.backdrop == nil {
		if a.backdrop != nil {
			a.backdrop.free()
			a.backdrop = nil
		}
		lw, lh := int(w/4), int(h/4)
		if lw < 16 {
			lw = 16
		}
		if lh < 16 {
			lh = 16
		}
		a.backdrop = newGdipImage(buildBackdrop(lw, lh))
		a.backdropKey = key
	}
	g.clear(colBg)
	if a.backdrop != nil {
		g.drawImageFast(a.backdrop, rct{0, 0, w, h})
	}
}

func (a *App) drawTop(g *gfx, w, h float64) {
	lr := rct{20, 18, 30, 30}
	g.fillRoundGrad(lr, 9, colCyan, colViolet, false)
	g.fillCircle(35, 33, 4.5, ac(5, 8, 14, 255))
	g.fillCircle(35, 33, 2.2, ac(245, 250, 255, 255))

	g.text("动感弹珠", rct{60, 14, 260, 22}, 15, true, colText, 0, 1)
	g.text("铺面管理器 · RB PACK STUDIO", rct{60, 35, 320, 16}, 9.5, false, colDim, 0, 1)

	a.mu.Lock()
	total, bad := 0, 0
	packs := map[string]bool{}
	for _, s := range a.songs {
		if s.Err != "" {
			bad++
			continue
		}
		total++
		if s.Inner == "" {
			packs[filepath.Dir(s.Path)] = true
		} else {
			packs[s.Path] = true
		}
	}
	a.mu.Unlock()
	stats := fmt.Sprintf("%d 首 · %d 个来源", total, len(packs))
	if bad > 0 {
		stats += fmt.Sprintf(" · %d 个无法读取", bad)
	}
	g.text(stats, rct{a.layout.btnFolder.X - 12 - 220, 18, 220, 28}, 10.5, false, colDim, 2, 1)

	a.button(g, a.layout.btnFolder, "打开文件夹", true)
	a.button(g, a.layout.btnFile, "打开文件", false)
}

func (a *App) button(g *gfx, r rct, label string, primary bool) {
	hot := a.hoverID == label
	if primary {
		bg := ac(79, 227, 255, 22)
		if hot {
			bg = ac(79, 227, 255, 34)
		}
		g.fillRound(r, 10, bg)
		g.strokeRound(r, 10, ac(120, 230, 255, 120), 1)
		g.text(label, r, 11, true, colCyan, 1, 1)
		return
	}
	if hot {
		g.fillRound(r, 10, white(12))
	}
	g.strokeRound(r, 10, colStroke, 1)
	g.text(label, r, 11, false, colText, 1, 1)
}

func (a *App) drawLibraryChrome(g *gfx) {
	L := a.layout
	g.fillRound(L.lib, 18, colPanel)
	g.strokeRound(L.lib, 18, colStroke, 1)

	g.text("曲库", rct{L.lib.X + 18, L.lib.Y + 12, 80, 22}, 12.5, true, colText, 0, 1)
	g.text(fmt.Sprintf("%d 首", len(a.filtered)), rct{L.lib.X + 62, L.lib.Y + 14, 100, 18}, 10, false, colDim, 0, 1)

	sortNames := []string{"ID 排序", "曲名排序", "BPM 排序", "难度排序"}
	g.text(sortNames[a.sortMode%4], rct{L.sortBtn.X, L.sortBtn.Y, L.sortBtn.W - 12, L.sortBtn.H}, 9.5, false, colMuted, 2, 1)
	g.text("↕", rct{L.sortBtn.right() - 12, L.sortBtn.Y, 12, L.sortBtn.H}, 10, false, colDim, 1, 1)

	g.fillRound(L.search, 10, colFieldBg)
	g.strokeRound(L.search, 10, colStroke, 1)

	phase, done, tot, run, serr := a.scan.snapshot()
	if run {
		g.text(fmt.Sprintf("%s %d/%d", phase, done, tot), rct{L.lib.X + 18, L.search.bottom() + 4, 240, 16}, 9, false, colCyan, 0, 1)
		if tot > 0 {
			frac := float64(done) / float64(tot)
			bar := rct{L.search.right() - 90, L.search.bottom() + 10, 90, 3}
			g.fillRound(bar, 2, white(14))
			g.fillRound(rct{bar.X, bar.Y, bar.W * frac, bar.H}, 2, colCyan)
		}
	} else if serr != "" {
		g.text(serr, rct{L.lib.X + 18, L.search.bottom() + 4, L.lib.W - 36, 16}, 9, false, colRose, 0, 1)
	}

	g.clipRound(L.list, 10)
	defer g.resetClip()
}

// drawLibraryRows paints the song rows and the scroll thumb on top of the cached panel.
func (a *App) drawLibraryRows(g *gfx) {
	L := a.layout
	g.clipRound(L.list, 10)
	defer g.resetClip()

	rowH := 64.0
	a.mu.Lock()
	songsAll := append([]Song(nil), a.songs...)
	a.mu.Unlock()
	if len(a.filtered) == 0 || len(songsAll) == 0 {
		a.drawLibraryEmpty(g)
		return
	}
	a.ensureThumbsVisible()

	startIdx := int(math.Floor(a.scroll / rowH))
	endIdx := int(math.Ceil((a.scroll + L.list.H) / rowH))
	if startIdx < 0 {
		startIdx = 0
	}
	if endIdx > len(a.filtered) {
		endIdx = len(a.filtered)
	}
	for vi := startIdx; vi < endIdx; vi++ {
		song := songsAll[a.filtered[vi]]
		y := L.list.Y + float64(vi)*rowH - a.scroll
		r := rct{L.list.X + 6, y + 3, L.list.W - 12, rowH - 6}
		if vi == a.sel {
			g.fillRound(r, 12, ac(79, 227, 255, 26))
			g.strokeRound(r, 12, ac(120, 220, 255, 80), 1)
			g.fillRound(rct{r.X, r.Y + 14, 3, r.H - 28}, 2, colCyan)
		} else if vi == a.hoverRow {
			g.fillRound(r, 12, white(8))
		}
		tr := rct{r.X + 12, r.Y + 10, 44, 44}
		a.mu.Lock()
		thumb, hasThumb := a.thumbs[song.Key]
		a.mu.Unlock()
		if hasThumb && thumb != nil {
			g.drawImageFast(thumb, tr)
		} else {
			hue := float64(song.ID % 360)
			g.fillRoundGrad(tr, 8, hsv(hue, 0.5, 0.6), hsv(math.Mod(hue+50, 360), 0.55, 0.3), false)
			g.text(firstRune(song.Title), tr, 15, true, white(220), 1, 1)
		}
		g.text(song.Title, rct{r.X + 68, r.Y + 9, r.W - 68 - 96, 20}, 12, true, colText, 0, 1)
		g.text(song.Artist, rct{r.X + 68, r.Y + 29, r.W - 68 - 96, 16}, 9.5, false, colMuted, 0, 1)
		lv := fmt.Sprintf("%d  %d  %d", song.Basic, song.Medium, song.Hard)
		g.text(lv, rct{r.right() - 84, r.Y + 9, 72, 16}, 9.5, true, colDim, 2, 1)
		g.text(fmt.Sprintf("#%d", song.ID), rct{r.right() - 88, r.Y + 29, 76, 14}, 8.5, false, colDim, 2, 1)
	}

	if _, thumb, ok := a.scrollbar(); ok {
		track := a.layout.scrollTrack
		g.fillRound(rct{track.X + 3, track.Y, 4, track.H}, 2, white(10))
		c := ac(160, 200, 255, 110)
		if a.pressID == "scroll" || a.hoverID == "scroll" {
			c = ac(160, 210, 255, 190)
		}
		g.fillRound(thumb, 2, c)
	}
}

// scrollbar reports the track and the thumb for the current scroll offset.
func (a *App) scrollbar() (rct, rct, bool) {
	tr := a.layout.scrollTrack
	listH := a.layout.list.H
	contentH := float64(len(a.filtered)) * 64
	if contentH <= listH+1 || listH <= 8 {
		return tr, rct{}, false
	}
	kh := tr.H * (listH / contentH)
	if kh < 40 {
		kh = 40
	}
	maxScroll := contentH - listH
	ky := tr.Y
	if maxScroll > 0 {
		ky += (tr.H - kh) * (a.scroll / maxScroll)
	}
	return tr, rct{tr.X + 3, ky, 4, kh}, true
}

// scrollToThumbY maps a pointer position on the track to a scroll offset, so the
// list can be dragged as well as wheeled.
func (a *App) scrollToThumbY(y float64) {
	tr, th, ok := a.scrollbar()
	if !ok {
		return
	}
	maxScroll := float64(len(a.filtered))*64 - a.layout.list.H
	span := tr.H - th.H
	if maxScroll <= 0 || span <= 0 {
		return
	}
	f := (y - tr.Y - th.H/2) / span
	if f < 0 {
		f = 0
	}
	if f > 1 {
		f = 1
	}
	a.scrollTarget = f * maxScroll
	a.scroll = a.scrollTarget
	a.invalidateRect(a.layout.list)
}

func (a *App) drawLibraryEmpty(g *gfx) {
	L := a.layout
	r := rct{L.list.X + 12, L.list.Y + 24, L.list.W - 24, 190}
	g.fillRound(r, 14, ac(40, 90, 140, 10))
	g.strokeRound(r, 14, ac(90, 140, 200, 60), 1)
	g.text("拖入文件夹 / .rb / .zip", rct{r.X, r.Y + 52, r.W, 22}, 12, true, colMuted, 1, 1)
	g.text("支持整包 .zip，逐个解析包内曲目", rct{r.X, r.Y + 78, r.W, 18}, 9.5, false, colDim, 1, 1)
	g.text("或点击右上角「打开文件夹」", rct{r.X, r.Y + 100, r.W, 18}, 9.5, false, colDim, 1, 1)
}

func (a *App) drawEmpty(g *gfx) {
	L := a.layout
	r := rct{L.hero.X, L.hero.Y, L.hero.W, L.editor.bottom() - L.hero.Y}
	g.fillRound(r, 18, colPanel)
	g.strokeRound(r, 18, colStroke, 1)
	cx := r.X + r.W/2
	cy := r.Y + r.H/2 - 60
	g.fillCircle(cx, cy, 54, ac(79, 227, 255, 12))
	g.fillCircle(cx, cy, 34, ac(79, 227, 255, 20))
	g.fillCircle(cx, cy, 16, ac(79, 227, 255, 40))
	g.text("选择一个曲目开始", rct{r.X, r.Y + r.H/2 + 10, r.W, 24}, 16, true, colText, 1, 1)
	g.text("左侧曲库会自动列出所有 .rb 曲包", rct{r.X, r.Y + r.H/2 + 40, r.W, 18}, 10, false, colDim, 1, 1)
}

func (a *App) drawHero(g *gfx) {
	L := a.layout
	h := L.hero
	g.fillRound(h, 18, colPanel)
	g.strokeRound(h, 18, colStroke, 1)

	a.mu.Lock()
	blur := a.coverBlur
	cover := a.cover
	a.mu.Unlock()
	if blur != nil {
		g.clipRound(h, 18)
		g.drawImageFast(blur, rct{h.X, h.Y - 60, h.W, h.H + 120})
		g.fill(rct{h.X, h.Y, h.W, h.H}, ac(5, 7, 12, 216))
		g.resetClip()
	}

	c := L.cover
	if cover != nil {
		g.drawImage(cover, c, 14)
		g.strokeRound(c, 14, white(40), 1)
	} else {
		g.fillRoundGrad(c, 14, ac(30, 60, 100, 255), ac(60, 20, 60, 255), false)
		g.strokeRound(c, 14, colStroke, 1)
		g.text("ARTWORK", c, 10, false, white(90), 1, 1)
	}

	x := c.right() + 22
	tw := L.timeBox.X - 16 - x
	if tw < 140 {
		tw = 140
	}
	titleSize := 22.0
	for _, sz := range []float64{22, 20, 18, 16.5} {
		titleSize = sz
		if wpx, _ := g.measure(a.info.Title, sz, true); wpx <= tw {
			break
		}
	}
	y := h.Y + 22
	g.text(a.info.Title, rct{x, y, tw, 34}, titleSize, true, colText, 0, 1)
	y += 34
	if a.info.Kana != "" {
		g.text(a.info.Kana, rct{x, y, tw, 18}, 11.5, false, colMuted, 0, 1)
		y += 18
	}
	if a.info.Roman != "" {
		g.text(a.info.Roman, rct{x, y, tw, 15}, 9.5, false, colDim, 0, 1)
		y += 15
	}
	y += 4
	g.text(a.info.Artist, rct{x, y, tw, 20}, 13, true, ac(210, 224, 255, 255), 0, 1)
	y += 19
	if a.info.ArtistKana != "" {
		g.text(a.info.ArtistKana, rct{x, y, tw, 14}, 9, false, colDim, 0, 1)
		y += 13
	}

	cx := x
	song, _ := a.currentSong()
	pillY := h.Y + 132
	for _, ch := range []struct {
		text string
		col  uint32
	}{
		{fmt.Sprintf("BPM %d", a.info.BpmMax), colCyan},
		{fmt.Sprintf("#%d", a.info.ID), colViolet},
	} {
		wpx, _ := g.measure(ch.text, 9.5, true)
		r := rct{cx, pillY, wpx + 30, 22}
		g.fillRound(r, 11, withAlpha(ch.col, 26))
		g.strokeRound(r, 11, withAlpha(ch.col, 70), 1)
		g.text(ch.text, r, 9.5, true, ch.col, 1, 1)
		cx += r.W + 10
	}
	cx += 6
	if song.Pack != "" {
		txt := song.Pack
		if len([]rune(txt)) > 20 {
			txt = string([]rune(txt)[:20]) + "…"
		}
		g.text(txt, rct{cx, pillY, h.right() - cx - 18, 22}, 9, false, colDim, 0, 1)
	}

	levels := []struct {
		name string
		lv   int
		col  uint32
	}{{"BASIC", a.info.Basic, colGreen}, {"MEDIUM", a.info.Medium, colAmber}, {"HARD", a.info.Hard, colRose}}
	for i, d := range levels {
		r := L.diffCard[i]
		on := i == a.diff
		bg := white(8)
		if on {
			bg = withAlpha(d.col, 22)
		}
		g.fillRound(r, 11, bg)
		if on {
			g.strokeRound(r, 11, withAlpha(d.col, 150), 1)
		} else {
			g.strokeRound(r, 11, withAlpha(d.col, 52), 1)
		}
		g.fillRound(rct{r.X + 10, r.Y + 10, 3, r.H - 20}, 2, d.col)
		g.text(d.name, rct{r.X + 22, r.Y + 5, 74, 14}, 8.5, true, withAlpha(d.col, 220), 0, 1)
		g.text(itoa(d.lv), rct{r.X + 20, r.Y + 17, 76, 30}, 20, true, colText, 0, 1)
	}
}

// drawTransport paints the round play/pause button, the clock and the seek line
// that sit in the hero card's top-right corner.
func (a *App) drawTransport(g *gfx) {
	L := a.layout
	b := L.btnPlay
	cx := b.X + b.W/2
	cy := b.Y + b.H/2

	hot := a.hoverID == "播放"
	ring := ac(120, 230, 255, 120)
	fill := ac(79, 227, 255, 26)
	if hot {
		ring = ac(150, 240, 255, 190)
		fill = ac(79, 227, 255, 46)
	}
	g.fillCircle(cx, cy, b.W/2, fill)
	g.strokeRound(b, b.W/2, ring, 1.4)

	switch {
	case a.audioPlaying:
		g.fillRound(rct{cx - 8, cy - 9, 5, 18}, 2.5, colCyan)
		g.fillRound(rct{cx + 3, cy - 9, 5, 18}, 2.5, colCyan)
	case a.audioPending():
		// Small clock while the file is being decrypted.
		g.strokeRound(rct{cx - 9, cy - 9, 18, 18}, 9, withAlpha(colCyan, 200), 1.6)
		g.line(cx, cy, cx, cy-5.5, withAlpha(colCyan, 200), 1.6)
		g.line(cx, cy, cx+4.5, cy+1.5, withAlpha(colCyan, 200), 1.6)
	default:
		g.fillTriangle(cx-7, cy-10, cx-7, cy+10, cx+12, cy, colCyan)
	}

	cur, total := fmtDur(a.audioPos), "--:--"
	if a.audioLen > 0 {
		total = fmtDur(a.audioLen)
	}
	clock := colText
	if a.audioErr != "" {
		clock = withAlpha(colRose, 220)
	}
	g.text(cur+" / "+total, rct{L.timeBox.X, L.timeBox.Y + 3, L.timeBox.W, 20}, 11, true, clock, 2, 1)

	bar := L.bar
	g.fillRound(bar, 3, white(20))
	frac := 0.0
	if a.audioLen > 0 {
		frac = float64(a.audioPos) / float64(a.audioLen)
	}
	if frac > 1 {
		frac = 1
	}
	if frac > 0 {
		g.fillRoundGrad(rct{bar.X, bar.Y, bar.W * frac, bar.H}, 3, colCyan, colPink, false)
		g.fillCircle(bar.X+bar.W*frac, bar.Y+bar.H/2, 4.5, colText)
	}
}

func (a *App) drawChartCard(g *gfx) {
	L := a.layout
	c := L.chart
	g.fillRound(c, 18, colPanel)
	g.strokeRound(c, 18, colStroke, 1)
	g.text("铺面预览", rct{c.X + 20, c.Y + 10, 120, 26}, 12, true, colText, 0, 1)

	diffs := []struct {
		name string
		col  uint32
	}{{"BAS", colGreen}, {"MED", colAmber}, {"HAR", colRose}}
	for i, d := range diffs {
		r := L.diff[i]
		if a.diff == i {
			g.fillRound(r, 8, withAlpha(d.col, 26))
			g.strokeRound(r, 8, withAlpha(d.col, 90), 1)
			g.text(d.name, r, 9, true, d.col, 1, 1)
		} else {
			g.text(d.name, r, 9, false, colDim, 1, 1)
		}
	}

	a.mu.Lock()
	cd := a.chart
	a.mu.Unlock()

	area := rct{c.X + 16, c.Y + 44, c.W - 32, c.H - 58}
	if cd == nil || len(cd.Notes) == 0 {
		g.text("暂无铺面数据", area, 10, false, colDim, 1, 1)
		return
	}
	var p1, p2 int
	for _, n := range cd.Notes {
		if n.Side == 0 {
			p1++
		} else {
			p2++
		}
	}
	g.text(fmt.Sprintf("%d notes · P1 %d / P2 %d · %s", len(cd.Notes), p1, p2, fmtDur(int(cd.EndTime))),
		rct{c.X + 96, c.Y + 12, c.W - 96 - 200, 20}, 8.5, false, colDim, 0, 1)

	g.clipRound(area, 10)
	g.fillRound(area, 10, ac(4, 6, 12, 140))
	half := (area.W - 12) / 2
	panels := [2]rct{{area.X, area.Y, half, area.H}, {area.X + half + 12, area.Y, half, area.H}}
	g.line(area.X+half+6, area.Y+8, area.X+half+6, area.bottom()-8, white(18), 1)
	end := float64(cd.EndTime)
	if end <= 0 {
		end = 1
	}
	for pi, pr := range panels {
		for i := 0; i <= 7; i++ {
			x := pr.X + float64(i)*pr.W/7
			g.line(x, pr.Y+4, x, pr.bottom()-4, white(8), 1)
		}
		for i := 0; i < 4; i++ {
			y := pr.Y + float64(i)*pr.H/4
			g.line(pr.X, y, pr.right(), y, white(6), 1)
		}
		col := colPink
		if pi == 1 {
			col = colCyan
		}
		limit := 3600
		for _, n := range cd.Notes {
			if (n.Side == 0) != (pi == 0) {
				continue
			}
			if limit <= 0 {
				break
			}
			limit--
			yy := pr.bottom() - float64(n.Hit)/end*pr.H
			if yy < pr.Y || yy > pr.bottom() {
				continue
			}
			lane := n.Lane
			if lane < 0 || lane > 6 {
				continue
			}
			x := pr.X + (float64(lane)+0.5)*pr.W/7
			c2 := col
			if n.Alt {
				c2 = colGreen
			}
			if n.Type == 1 && n.HoldLen > 0 {
				hh := float64(n.HoldLen) / end * pr.H
				g.line(x, yy, x, yy-hh, withAlpha(c2, 150), 2)
			}
			g.fillCircle(x, yy, 1.8, withAlpha(c2, 220))
		}
	}
	g.resetClip()
}

func (a *App) drawEditor(g *gfx) {
	L := a.layout
	e := L.editor
	g.fillRound(e, 18, colPanel)
	g.strokeRound(e, 18, colStroke, 1)

	g.text("歌曲信息", rct{e.X + 20, e.Y + 12, 180, 26}, 15, true, colText, 0, 1)
	badge := rct{e.right() - 118, e.Y + 14, 98, 24}
	if a.hasBak {
		g.fillRound(badge, 12, ac(123, 228, 149, 18))
		g.text("● info.bak", badge, 10, true, colGreen, 1, 1)
	} else {
		g.fillRound(badge, 12, white(8))
		g.text("无备份", badge, 10, true, ac(255, 255, 255, 80), 1, 1)
	}

	focus, _, _ := pGetFocus.Call()
	for _, f := range a.edits {
		r, ok := L.fields[f.key]
		if !ok {
			continue
		}
		label := L.fieldLabel[f.key]
		g.text(label, rct{r.X + 3, r.Y - 19, r.W, 18}, 11.5, false, colMuted, 0, 1)
		box := rct{r.X - 1, r.Y - 1, r.W + 2, r.H + 2}
		g.fillRound(box, 10, colFieldBg)
		if focus == f.hwnd {
			g.strokeRound(box, 10, ac(79, 227, 255, 160), 1)
		} else {
			g.strokeRound(box, 10, colStroke, 1)
		}
	}

	linkCol := colDim
	if !a.hasBak {
		linkCol = ac(255, 255, 255, 46)
	}
	// Hairline that closes the field block before the footer row.
	divY := L.btnRestore.Y - 48
	g.fill(rct{e.X + 20, divY, e.W - 40, 1}, white(12))
	g.text("从 info.bak 还原", L.btnRestore, 10.5, false, linkCol, 2, 1)

	if song, ok := a.currentSong(); ok && song.Path != "" {
		name := filepath.Base(song.Path)
		if song.Inner != "" {
			name += " / " + song.Inner
		}
		footY := L.btnRestore.Y - 27
		footW := e.W - 40
		// The encryption state sits on the right edge so a long file name can never cover it.
		encW := 0.0
		if a.enc != "" {
			encW = 100
			g.text(a.enc, rct{e.right() - 20 - encW, footY, encW, 20}, 9.5, false, colDim, 2, 1)
		}
		g.text(fmt.Sprintf("%s · %s", name, humanSize(song.Size)),
			rct{e.X + 20, footY, footW - encW - 10, 20}, 9.5, false, colDim, 0, 1)
	}

	save := L.btnSave
	if a.dirty {
		g.fillRoundGrad(save, 12, colCyan, colViolet, false)
		g.text("保存并覆盖源文件", save, 13, true, ac(3, 10, 18, 255), 1, 1)
	} else {
		g.fillRound(save, 12, white(10))
		g.strokeRound(save, 12, colStroke, 1)
		g.text("保存并覆盖源文件", save, 13, false, colMuted, 1, 1)
	}
}

func (a *App) drawStatus(g *gfx, w, h float64) {
	if a.status == "" {
		return
	}
	s := a.status
	tw, _ := g.measure(s, 10.5, false)
	r := rct{(w - tw - 44) / 2, h - 54, tw + 44, 34}
	c := ac(60, 200, 130, 46)
	tc := colGreen
	if a.statusBad {
		c = ac(220, 70, 110, 46)
		tc = colRose
	}
	g.fillRound(r, 17, ac(8, 12, 18, 235))
	g.strokeRound(r, 17, c, 1)
	g.text(s, r, 10.5, false, tc, 1, 1)
}

// ---- helpers ----

func fmtDur(ms int) string {
	if ms < 0 {
		ms = 0
	}
	s := ms / 1000
	return fmt.Sprintf("%02d:%02d", s/60, s%60)
}

func firstRune(s string) string {
	for _, r := range s {
		return string(r)
	}
	return "?"
}

func humanSize(n int64) string {
	switch {
	case n >= 1<<30:
		return fmt.Sprintf("%.1f GB", float64(n)/(1<<30))
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.0f KB", float64(n)/(1<<10))
	}
	return fmt.Sprintf("%d B", n)
}

func hsv(h, s, v float64) uint32 {
	h = math.Mod(h, 360)
	c := v * s
	x := c * (1 - math.Abs(math.Mod(h/60, 2)-1))
	m := v - c
	var r, g, b float64
	switch {
	case h < 60:
		r, g, b = c, x, 0
	case h < 120:
		r, g, b = x, c, 0
	case h < 180:
		r, g, b = 0, c, x
	case h < 240:
		r, g, b = 0, x, c
	case h < 300:
		r, g, b = x, 0, c
	default:
		r, g, b = c, 0, x
	}
	return ac(int((r+m)*255), int((g+m)*255), int((b+m)*255), 255)
}

// ---- interaction ----

// setDiff switches the chart preview between BAS / MED / HAR.
func (a *App) setDiff(d int) {
	if d < 0 || d > 2 || d == a.diff {
		return
	}
	a.diff = d
	uilog("diff -> %d", d)
	s, ok := a.currentSong()
	if !ok {
		return
	}
	if cached := a.cacheGet(s.Key); cached != nil {
		if cached.charts[d] != nil {
			a.mu.Lock()
			a.chart = cached.charts[d]
			a.chartKey = fmt.Sprintf("%s|%d", s.Key, d)
			a.mu.Unlock()
			a.invalidate()
			return
		}
	}
	a.mu.Lock()
	a.chart = nil
	a.chartKey = ""
	a.mu.Unlock()
	a.invalidate()
	gen := atomic.LoadInt32(&a.detailGen)
	a.loadChartOnly(s, gen, d)
}

func (a *App) onMouseMove(x, y float64) {
	if a.pressID == "seek" {
		frac := (x - a.layout.bar.X) / a.layout.bar.W
		a.audioSeekFrac(frac)
		a.invalidateRect(a.layout.hero)
		return
	}
	if a.pressID == "scroll" {
		a.scrollToThumbY(y)
		return
	}
	id := ""
	switch {
	case a.layout.btnFolder.contains(x, y):
		id = "打开文件夹"
	case a.layout.btnFile.contains(x, y):
		id = "打开文件"
	case a.layout.btnPlay.contains(x, y):
		id = "播放"
	case a.layout.timeBox.contains(x, y):
		id = "播放"
	case diffHit(a.layout, x, y) >= 0:
		id = "难度"
	case diffCardHit(a.layout, x, y) >= 0:
		id = "难度"
	case a.layout.scrollTrack.contains(x, y):
		id = "scroll"
	}
	row := -1
	if a.layout.list.contains(x, y) {
		idx := int((y - a.layout.list.Y + a.scroll) / 64)
		if idx >= 0 && idx < len(a.filtered) {
			row = idx
		}
	}
	if id != a.hoverID || row != a.hoverRow {
		a.hoverID = id
		a.hoverRow = row
		a.invalidateLive()
	}
}

func (a *App) onMouseDown(x, y float64) {
	a.pressID = ""
	switch {
	case a.layout.btnFolder.contains(x, y):
		a.pressID = "folder"
	case a.layout.btnFile.contains(x, y):
		a.pressID = "file"
	case a.layout.btnPlay.contains(x, y):
		a.pressID = "play"
	case a.layout.barHit.contains(x, y):
		a.pressID = "seek"
		a.seeking = true
		a.audioSeekFrac((x - a.layout.bar.X) / a.layout.bar.W)
	case diffHit(a.layout, x, y) >= 0:
		a.pressID = "diff"
		a.setDiff(diffHit(a.layout, x, y))
	case diffCardHit(a.layout, x, y) >= 0:
		a.pressID = "diff"
		a.setDiff(diffCardHit(a.layout, x, y))
	case a.layout.btnSave.contains(x, y):
		a.pressID = "save"
	case a.layout.sortBtn.contains(x, y):
		a.pressID = "sort"
	case a.layout.btnRestore.contains(x, y):
		a.pressID = "restore"
	case a.layout.scrollTrack.contains(x, y):
		if _, _, ok := a.scrollbar(); ok {
			a.pressID = "scroll"
			a.scrollToThumbY(y)
		}
	case a.layout.list.contains(x, y):
		idx := int((y - a.layout.list.Y + a.scroll) / 64)
		if idx >= 0 && idx < len(a.filtered) && idx != a.sel {
			a.sel = idx
			a.loadSelection(false)
			a.invalidate()
			a.pressID = "list"
		}
	}
}

func (a *App) onMouseUp(x, y float64) {
	switch a.pressID {
	case "folder":
		if a.layout.btnFolder.contains(x, y) {
			a.openFolderDialog()
		}
	case "file":
		if a.layout.btnFile.contains(x, y) {
			a.openFileDialog()
		}
	case "play":
		if a.layout.btnPlay.contains(x, y) || a.layout.timeBox.contains(x, y) {
			a.audioToggle()
		}
	case "save":
		if a.layout.btnSave.contains(x, y) {
			a.save()
		}
	case "restore":
		if a.layout.btnRestore.contains(x, y) {
			a.restore()
		}
	case "sort":
		if a.layout.sortBtn.contains(x, y) {
			a.sortMode = (a.sortMode + 1) % 4
			a.applyFilter()
			a.invalidate()
		}
	case "diff":
		// Handled on press so the preview changes immediately.
	case "seek":
		a.seeking = false
		a.applySeek()
	}
	a.pressID = ""
}

func (a *App) onWheel(x, y float64, delta int) {	if !a.layout.list.contains(x, y) {
		return
	}
	contentH := float64(len(a.filtered)) * 64
	maxScroll := contentH - a.layout.list.H
	if maxScroll < 0 {
		maxScroll = 0
	}
	a.scrollTarget -= float64(delta) / 120 * 90
	if a.scrollTarget < 0 {
		a.scrollTarget = 0
	}
	if a.scrollTarget > maxScroll {
		a.scrollTarget = maxScroll
	}
	a.invalidateRect(a.layout.list)
}

func (a *App) onKey(vk int) {
	switch vk {
	case vkSpace:
		a.audioToggle()
		a.invalidate()
	case vkUp:
		if a.sel > 0 {
			a.sel--
			a.ensureVisible(a.sel)
			a.loadSelection(false)
			a.invalidate()
		}
	case vkDown:
		if a.sel < len(a.filtered)-1 {
			a.sel++
			a.ensureVisible(a.sel)
			a.loadSelection(false)
			a.invalidate()
		}
	case vkEscape:
		a.setStatus("", false)
		a.invalidate()
	}
}

func (a *App) ensureVisible(idx int) {
	y := float64(idx) * 64
	if y < a.scrollTarget {
		a.scrollTarget = y
	}
	if y+64 > a.scrollTarget+a.layout.list.H {
		a.scrollTarget = y + 64 - a.layout.list.H
	}
}

func (a *App) onDrop(hdrop uintptr) {
	count, _, _ := pDragQueryFileW.Call(hdrop, ^uintptr(0), 0, 0)
	var paths []string
	for i := 0; i < int(count); i++ {
		buf := make([]uint16, 1024)
		pDragQueryFileW.Call(hdrop, uintptr(i), uintptr(unsafe.Pointer(&buf[0])), 1024)
		paths = append(paths, utf16ToString(buf))
	}
	pDragFinish.Call(hdrop)
	if len(paths) > 0 {
		a.openPaths(paths)
	}
}

func (a *App) openFolderDialog() {
	display := make([]uint16, 260)
	bi := browseInfoW{
		hwndOwner:      a.hwnd,
		lpszTitle:      utf16Ptr("选择铺面文件夹（可包含 .rb 与 .zip）"),
		ulFlags:        biReturnOnlyDirs | biNewDialogStyle | biEditBox,
		pszDisplayName: &display[0],
	}
	pidl, _, _ := pSHBrowseForFolderW.Call(uintptr(unsafe.Pointer(&bi)))
	if pidl == 0 {
		return
	}
	buf := make([]uint16, 1024)
	ok, _, _ := pSHGetPathFromIDListW.Call(pidl, uintptr(unsafe.Pointer(&buf[0])))
	pCoTaskMemFree.Call(pidl)
	if ok != 0 {
		if path := utf16ToString(buf); path != "" {
			a.openPaths([]string{path})
		}
	}
}

type openFileNameW struct {
	StructSize        uint32
	Owner             uintptr
	Instance          uintptr
	Filter            *uint16
	CustomFilter      *uint16
	MaxCustFilter     uint32
	FilterIndex       uint32
	File              *uint16
	MaxFile           uint32
	FileTitle         *uint16
	MaxFileTitle      uint32
	InitialDir        *uint16
	Title             *uint16
	Flags             uint32
	FileOffset        uint16
	FileExtension     uint16
	DefExt            *uint16
	CustData          uintptr
	Hook              uintptr
	TemplateName      *uint16
	ReservedPtr       uintptr
	ReservedInt       uint32
	FlagsEx           uint32
}

func (a *App) openFileDialog() {
	buf := make([]uint16, 2048)
	f := openFileNameW{
		Owner:       a.hwnd,
		Filter:      utf16Ptr("曲包 (*.rb;*.zip)\x00*.rb;*.zip\x00所有文件 (*.*)\x00*.*\x00\x00"),
		File:        &buf[0],
		MaxFile:     uint32(len(buf)),
		Title:       utf16Ptr("打开 .rb 曲包或 .zip 整合包"),
		Flags:       0x00001000 | 0x00080000,
		StructSize:  uint32(unsafe.Sizeof(openFileNameW{})),
		FilterIndex: 1,
	}
	r, _, _ := comdlg32.NewProc("GetOpenFileNameW").Call(uintptr(unsafe.Pointer(&f)))
	if r != 0 {
		a.openPaths([]string{utf16ToString(buf)})
	}
}

// ---- editor actions ----

func (a *App) save() {
	s, ok := a.currentSong()
	if !ok {
		return
	}
	info := a.readEdits()
	if strings.TrimSpace(info.Title) == "" {
		a.setStatus("曲名不能为空", true)
		a.invalidate()
		return
	}
	if info.BpmMin <= 0 || info.BpmMax <= 0 {
		a.setStatus("BPM 必须大于 0", true)
		a.invalidate()
		return
	}
	if info.BpmMax < info.BpmMin {
		info.BpmMax = info.BpmMin
	}
	key := s.Key
	ref := pkgRef{Path: s.Path, Inner: s.Inner, Size: s.Size, Mod: s.Mod}
	a.setStatus("正在写入曲包…", false)
	a.invalidate()
	go func() {
		a.mu.Lock()
		pl := a.plist
		a.mu.Unlock()
		if pl == nil {
			o, err := openPackage(ref)
			if err != nil {
				a.setStatus("写入失败: "+err.Error(), true)
				a.post(wmApp + 5)
				return
			}
			p, _, err := o.info()
			o.Close()
			if err != nil {
				a.setStatus("写入失败: "+err.Error(), true)
				a.post(wmApp + 5)
				return
			}
			pl = p
		}
		info.applyTo(pl)
		stamp := backupStamp()
		if _, err := savePackageInfo(ref, pl.Bytes(), stamp); err != nil {
			a.setStatus("写入失败: "+err.Error(), true)
			a.post(wmApp + 5)
			return
		}
		a.mu.Lock()
		if a.selKey == key {
			a.info = info
			a.plist = pl
			a.dirty = false
			a.hasBak = true
		}
		for i := range a.songs {
			if a.songs[i].Key == key {
				a.songs[i].Title = info.Title
				a.songs[i].Kana = info.Kana
				a.songs[i].Roman = info.Roman
				a.songs[i].Artist = info.Artist
				a.songs[i].ArtistKana = info.ArtistKana
				a.songs[i].ArtistRoman = info.ArtistRoman
				a.songs[i].BPM = info.BpmMin
				a.songs[i].BPMMax = info.BpmMax
				a.songs[i].Basic = info.Basic
				a.songs[i].Medium = info.Medium
				a.songs[i].Hard = info.Hard
			}
		}
		a.mu.Unlock()
		a.setStatus("已保存 · 包内备份 info.bak + backup/info_"+stamp+".bak", false)
		a.post(wmApp + 3)
	}()
}

func (a *App) restore() {
	s, ok := a.currentSong()
	if !ok {
		return
	}
	if !a.hasBak {
		a.setStatus("这个曲包里还没有 info.bak 备份", true)
		a.invalidate()
		return
	}
	ref := pkgRef{Path: s.Path, Inner: s.Inner, Size: s.Size, Mod: s.Mod}
	a.setStatus("正在读取 info.bak…", false)
	a.invalidate()
	go func() {
		o, err := openPackage(ref)
		if err != nil {
			a.setStatus("还原失败: "+err.Error(), true)
			a.post(wmApp+5)
			return
		}
		raw, err := o.raw("info.bak")
		if err == nil && o.keyIdx >= 0 {
			raw, err = bfDecipher(o.key, raw)
		}
		o.Close()
		if err != nil {
			a.setStatus("还原失败: 备份不存在或无法解密", true)
			a.post(wmApp+5)
			return
		}
		pl, err := parsePlist(raw)
		if err != nil {
			a.setStatus("还原失败: 备份内容无法解析", true)
			a.post(wmApp+5)
			return
		}
		prev := infoFromPlist(pl)
		key := s.Key
		a.mu.Lock()
		if a.selKey == key {
			a.info = prev
			a.plist = pl
			a.dirty = false
		}
		a.mu.Unlock()
		a.setStatus("已从 info.bak 载入，点保存写回曲包", false)
		a.post(wmApp + 3)
	}()
}

// ---- thumbnails ----

var thumbCh = make(chan Song, 128)
var thumbOnce bool
var thumbMu = make(chan struct{}, 1)

func (a *App) ensureThumbsVisible() {
	if !thumbOnce {
		thumbOnce = true
		thumbMu <- struct{}{}
		go func() {
			for s := range thumbCh {
				a.mu.Lock()
				_, exists := a.thumbs[s.Key]
				a.mu.Unlock()
				if exists {
					continue
				}
				ref := pkgRef{Path: s.Path, Inner: s.Inner, Size: s.Size, Mod: s.Mod}
				o, err := openPackage(ref)
				if err != nil {
					continue
				}
				raw, err := o.read("artwork")
				o.Close()
				if err != nil {
					continue
				}
				img, err := decodeImage(raw)
				if err != nil {
					continue
				}
				im := newGdipImage(boxResize(img, 88, 88))
				if im == nil {
					continue
				}
				a.mu.Lock()
				if _, ok := a.thumbs[s.Key]; !ok {
					a.thumbs[s.Key] = im
				} else {
					im.free()
				}
				a.mu.Unlock()
				a.post(wmAppProgress)
			}
		}()
	}
	start := int(a.scroll / 64)
	end := start + int(a.layout.list.H/64) + 2
	a.mu.Lock()
	songs := append([]Song(nil), a.songs...)
	a.mu.Unlock()
	if end > len(a.filtered) {
		end = len(a.filtered)
	}
	for i := start; i < end; i++ {
		if i < 0 || i >= len(a.filtered) {
			continue
		}
		s := songs[a.filtered[i]]
		a.mu.Lock()
		_, ok := a.thumbs[s.Key]
		a.mu.Unlock()
		if ok {
			continue
		}
		select {
		case thumbCh <- s:
		default:
		}
	}
}

func boxResize(img image.Image, w, h int) image.Image {
	b := img.Bounds()
	sw, sh := b.Dx(), b.Dy()
	if sw <= 0 || sh <= 0 {
		return img
	}
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		sy0 := b.Min.Y + y*sh/h
		sy1 := b.Min.Y + (y+1)*sh/h
		if sy1 <= sy0 {
			sy1 = sy0 + 1
		}
		for x := 0; x < w; x++ {
			sx0 := b.Min.X + x*sw/w
			sx1 := b.Min.X + (x+1)*sw/w
			if sx1 <= sx0 {
				sx1 = sx0 + 1
			}
			var r, g, bl, al, n int
			for yy := sy0; yy < sy1; yy++ {
				for xx := sx0; xx < sx1; xx++ {
					cr, cg, cb, ca := img.At(xx, yy).RGBA()
					r += int(cr >> 8)
					g += int(cg >> 8)
					bl += int(cb >> 8)
					al += int(ca >> 8)
					n++
				}
			}
			if n == 0 {
				n = 1
			}
			i := out.PixOffset(x, y)
			out.Pix[i] = byte(r / n)
			out.Pix[i+1] = byte(g / n)
			out.Pix[i+2] = byte(bl / n)
			out.Pix[i+3] = byte(al / n)
		}
	}
	return out
}

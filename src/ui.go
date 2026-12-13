package main

import (
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
	"unsafe"
)

type layout struct {
	topBar        rct
	lib           rct
	libHeader     rct
	search        rct
	sortBtn       rct
	btnSource     rct
	btnSync       rct
	list          rct
	scrollTrack   rct
	hero          rct
	cover         rct
	chart         rct
	scoreCard     rct
	editor        rct
	btnFolder     rct
	btnFile       rct
	btnLocal      rct
	btnPhone      rct
	btnPlay       rct
	timeBox       rct
	bar           rct
	barHit        rct
	diff          [3]rct
	diffCard      [3]rct
	btnSave       rct
	btnRestore    rct
	btnPhoneSave  rct
	btnPhoneGroup rct

	folderBar     rct
	folderUp      rct
	folderMenuBtn rct
	folderNew     rct
	folderSync    rct
	folderMenu    rct

	phonePanel         rct
	phoneRefresh       rct
	phoneWifi          rct
	phoneWifiBtn       rct
	phonePairAddr      rct
	phonePairCode      rct
	phonePairBtn       rct
	phoneDisconnectBtn rct
	newFolderPanel     rct
	newFolderEdit      rct
	newFolderOK        rct
	newFolderCancel    rct
	catRail            rct
	catAdd             rct
	catSync            rct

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
	L.btnPhone = rct{L.btnFolder.X - 8 - 104, 16, 104, 32}
	L.btnLocal = rct{L.btnPhone.X - 8 - 96, 16, 96, 32}
	uilog("layout w=%.0f h=%.0f phoneBtn=%.0f..%.0f y=%.0f..%.0f", w, h, L.btnPhone.X, L.btnPhone.right(), L.btnPhone.Y, L.btnPhone.bottom())

	libW, edW := 336.0, 380.0
	if w < 1400 {
		libW, edW = 304, 352
	}
	if w < 1180 {
		libW, edW = 272, 326
	}
	if a.phoneMode {
		// Phone mode has no editable field panel: song info moves into the
		// large centre card, so the old right-hand column is not reserved.
		edW = 0
		// The phone list now takes just over half the window. The detail card
		// used to eat two thirds of the width and left the song rows cramped.
		if a.phoneListReady() && w*0.535 > libW {
			libW = w * 0.535
		}
	}
	L.lib = rct{pad, top + 12, libW, h - top - 12 - pad}
	L.libHeader = rct{L.lib.X + 18, L.lib.Y + 14, L.lib.W - 36, 22}
	L.sortBtn = rct{L.lib.right() - 92, L.lib.Y + 11, 74, 26}
	L.btnSource = rct{L.sortBtn.X - 6 - 54, L.lib.Y + 11, 54, 26}
	if a.phoneMode && a.phoneListReady() {
		L.btnSync = rct{L.btnSource.X - 6 - 66, L.lib.Y + 11, 66, 26}
	} else {
		L.btnSync = rct{}
	}
	L.search = rct{L.lib.X + 18, L.lib.Y + 48, L.lib.W - 36, 34}

	listY := L.lib.Y + 92.0
	if a.phoneMode && a.phoneListReady() {
		// The folder bar is gone in phone mode: the category rail already
		// switches libraries, so the song list starts level with the rail.
		listY = L.lib.Y + 88
	}
	catW := 0.0
	if a.phoneMode && a.phoneListReady() {
		catW = 252
		L.catRail = rct{L.lib.X + 8, L.lib.Y + 88, catW, L.lib.bottom() - (L.lib.Y + 88) - 8}
		L.catAdd = rct{L.catRail.right() - 24, L.catRail.Y + 6, 20, 20}
		L.catSync = rct{L.catRail.right() - 48, L.catRail.Y + 6, 20, 20}
		L.list = rct{L.catRail.right() + 8, listY, L.lib.right() - 8 - (L.catRail.right() + 8), L.lib.bottom() - listY - 10}
	} else {
		L.catRail = rct{}
		L.catAdd = rct{}
		L.catSync = rct{}
		L.list = rct{L.lib.X + 8, listY, L.lib.W - 16, L.lib.bottom() - listY - 10}
	}
	L.scrollTrack = rct{L.list.right() - 8, L.list.Y + 2, 10, L.list.H - 4}

	if a.phoneMode {
		L.folderBar = rct{}
		L.folderUp = rct{}
		L.folderNew = rct{}
		L.folderSync = rct{}
		L.folderMenuBtn = rct{}
	} else {
		L.folderBar = rct{L.list.X, L.lib.Y + 88, L.list.W, 30}
		L.folderUp = rct{L.folderBar.X, L.folderBar.Y, 26, 30}
		L.folderNew = rct{L.folderBar.right() - 26, L.folderBar.Y, 26, 30}
		L.folderSync = rct{L.folderNew.X - 4 - 26, L.folderBar.Y, 26, 30}
		L.folderMenuBtn = rct{L.folderSync.X - 4 - 26, L.folderBar.Y, 26, 30}
	}

	L.phonePanel = rct{L.list.X + 12, L.list.Y + 4, L.list.W - 24, L.list.H - 8}
	pp := L.phonePanel
	L.phoneDisconnectBtn = rct{pp.right() - 86, pp.Y + 12, 70, 26}
	L.phoneRefresh = rct{pp.X + 16, pp.Y + 112, 118, 32}
	L.phoneWifi = rct{pp.X + 16, pp.Y + 232, pp.W - 32 - 96, 34}
	L.phoneWifiBtn = rct{pp.right() - 16 - 84, pp.Y + 232, 84, 34}
	L.phonePairAddr = rct{pp.X + 16, pp.Y + 294, pp.W - 40 - 98, 34}
	L.phonePairCode = rct{pp.right() - 16 - 90, pp.Y + 294, 90, 34}
	L.phonePairBtn = rct{pp.X + 16, pp.Y + 336, 96, 32}

	L.newFolderPanel = rct{L.list.X + 22, L.list.Y + 60, L.list.W - 44, 158}
	L.newFolderEdit = rct{L.newFolderPanel.X + 18, L.newFolderPanel.Y + 54, L.newFolderPanel.W - 36, 36}
	L.newFolderCancel = rct{L.newFolderPanel.X + 18, L.newFolderPanel.bottom() - 52, 76, 32}
	L.newFolderOK = rct{L.newFolderPanel.right() - 18 - 76, L.newFolderPanel.bottom() - 52, 76, 32}

	mx := pad + libW + 16
	L.editor = rct{w - pad - edW, top + 12, edW, h - top - 12 - pad}
	mw := L.editor.X - 16 - mx
	if mw < 340 {
		mw = 340
	}
	heroH := 224.0
	if a.phoneMode {
		// The cover is 168 high; 18px padding above and below is enough. The
		// old 224 left a visible empty strip under the BPM row.
		heroH = 204
	}
	L.hero = rct{mx, top + 12, mw, heroH}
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

	if a.phoneMode {
		// Phone mode gets two stacked cards: metadata on top, scores in their
		// own panel below. The divider that used to run through one tall card
		// made the score block look like part of the editor.
		full := L.chart
		infoH := math.Max(316, math.Min(320, full.H*0.56))
		L.chart = rct{full.X, full.Y, full.W, infoH}
		scoreH := full.H - infoH - 12
		L.scoreCard = rct{full.X, full.bottom() - scoreH, full.W, scoreH}
	} else {
		L.scoreCard = rct{}
	}

	if a.phoneMode {
		// The phone panel owns the centre card. Put the four metadata rows'
		// native edit boxes exactly where drawPhoneInfo paints their labels.
		_, _, _, _, rects := phoneInfoGeometry(L.chart)
		for _, r := range phoneInfoEditRows {
			L.fields[r.key] = rects[r.key]
			L.fieldLabel[r.key] = r.label
		}
		_, _, topY, _, _ := phoneInfoGeometry(L.chart)
		L.btnPhoneGroup = rct{L.chart.X + 24 + 96, topY + 5*31 + 4, math.Min(330, L.chart.W-172), 30}

		// Playback sits directly under the artist, aligned with the text column;
		// the save button stays at the bottom of the 歌曲信息 card.
		py := L.hero.Y + 112
		L.btnPlay = rct{L.cover.right() + 22, py, 38, 38}
		L.timeBox = rct{L.btnPlay.right() + 10, py + 3, 76, 17}
		L.bar = rct{L.btnPlay.right() + 98, py + 16, math.Max(80, L.hero.right()-20-(L.btnPlay.right()+98)), 5}
		L.barHit = rct{L.bar.X, L.bar.Y - 10, L.bar.W, L.bar.H + 20}
		L.btnPhoneSave = rct{L.chart.right() - 154, L.chart.bottom() - 56, 130, 34}
	} else {
		L.btnPhoneSave = rct{}
	}
}

func (a *App) syncEdits() {
	a.suppress = true
	defer func() { a.suppress = false }()
	// A directory pack's manifest may arrive a moment after the row is
	// selected. Fill the panel from the row so the four fields never stay
	// blank just because a.info was seeded before the manifest was read.
	if s, ok := a.currentSong(); ok && s.DirPack {
		if a.info.Title == "" {
			a.info.Title = s.Title
		}
		if a.info.Kana == "" {
			a.info.Kana = s.Kana
		}
		if a.info.Roman == "" {
			a.info.Roman = s.Roman
		}
		if a.info.Artist == "" {
			a.info.Artist = s.Artist
		}
		if a.info.ArtistKana == "" {
			a.info.ArtistKana = s.ArtistKana
		}
		if a.info.ArtistRoman == "" {
			a.info.ArtistRoman = s.ArtistRoman
		}
	}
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
	// The phone panel's edit rows only exist for directory packs; position
	// them now that the selection and its fields are known.
	a.syncEditRects()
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
		if a.phoneMode {
			// The phone panel is read-only; its info card replaces the chart
			// preview and the separate right-hand editor. Scores get their own
			// card underneath instead of sharing the metadata panel.
			a.drawPhoneInfo(g)
			a.drawPhoneScores(g)
			a.drawGroupMenu(g)
		} else {
			a.drawChartCard(g)
			a.drawEditor(g)
		}
	} else {
		a.drawEmpty(g)
	}
}

// drawLive paints what has to follow the mouse, the scroll position or the audio clock.
func (a *App) drawLive(g *gfx, w, h float64) {
	a.drawCategoryRail(g)
	a.drawLibraryRows(g)
	if a.phoneMode && a.folderMenuOpen {
		a.drawFolderMenu(g)
	}
	if a.newFolderMode {
		a.drawNewFolderOverlay(g)
	}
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
	if a.phoneMode {
		connected, _, installed, _, model, _, _ := a.phoneSnapshot()
		switch {
		case connected:
			if model == "" {
				model = "手机"
			}
			stats = fmt.Sprintf("手机 · %d 首 · %s", total, model)
		case a.phoneListReady():
			stats = fmt.Sprintf("本地曲库 · %d 首 · 未连接", total)
		case installed:
			stats = "手机 · 已连接 · 0 首"
		default:
			stats = "手机 · 未连接"
		}
	}
	if bad > 0 {
		stats += fmt.Sprintf(" · %d 个无法读取", bad)
	}
	g.text(stats, rct{a.layout.btnLocal.X - 12 - 230, 18, 230, 28}, 10.5, false, colDim, 2, 1)

	a.buttonToggle(g, a.layout.btnLocal, "电脑曲库", !a.phoneMode)
	a.buttonToggle(g, a.layout.btnPhone, "手机曲库", a.phoneMode)
	if a.phoneMode && a.phoneConnected() {
		g.fillCircle(a.layout.btnPhone.X+10, a.layout.btnPhone.Y+16, 3, colGreen)
	}
	a.button(g, a.layout.btnFolder, "打开文件夹", true)
	a.button(g, a.layout.btnFile, "打开文件", false)
}

// drawSyncButton is the one control that writes the local switches back to the
// phone. The dot says there are changes the phone has not seen yet.
func (a *App) drawSyncButton(g *gfx) {
	r := a.layout.btnSync
	if r.W <= 0 {
		return
	}
	connected := a.phoneConnected()
	pending := a.libraryPending()
	if pending > 0 {
		g.fillRound(r, 10, ac(79, 227, 255, 22))
		g.strokeRound(r, 10, ac(120, 230, 255, 120), 1)
	} else {
		g.strokeRound(r, 10, colStroke, 1)
	}
	col := colMuted
	if pending > 0 {
		col = colCyan
	}
	if !connected {
		col = colDim
	}
	g.text("同步", r, 10, pending > 0, col, 1, 1)
	if pending > 0 {
		g.fillCircle(r.right()-9, r.Y+7, 3, colCyan)
	}
}

// buttonToggle paints the two library-source buttons; the active one is filled.
func (a *App) buttonToggle(g *gfx, r rct, label string, active bool) {
	hot := a.hoverID == label
	if active {
		g.fillRound(r, 10, ac(79, 227, 255, 26))
		g.strokeRound(r, 10, ac(120, 230, 255, 140), 1)
		g.text(label, r, 10.5, true, colCyan, 1, 1)
		return
	}
	if hot {
		g.fillRound(r, 10, white(12))
	}
	g.strokeRound(r, 10, colStroke, 1)
	g.text(label, r, 10.5, false, colMuted, 1, 1)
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

	title := "曲库"
	if a.phoneMode {
		title = "手机曲库"
	}
	g.text(title, rct{L.lib.X + 18, L.lib.Y + 12, 80, 22}, 12.5, true, colText, 0, 1)
	tw, _ := g.measure(title, 12.5, true)
	g.text(fmt.Sprintf("%d 首", len(a.filtered)), rct{L.lib.X + 18 + tw + 8, L.lib.Y + 14, 100, 18}, 10, false, colDim, 0, 1)

	sortNames := []string{"ID 排序", "曲名排序", "BPM 排序", "难度排序"}
	g.text(sortNames[a.sortMode%4], rct{L.sortBtn.X, L.sortBtn.Y, L.sortBtn.W - 12, L.sortBtn.H}, 9.5, false, colMuted, 2, 1)
	g.text("↕", rct{L.sortBtn.right() - 12, L.sortBtn.Y, 12, L.sortBtn.H}, 10, false, colDim, 1, 1)

	src := "手机"
	if a.phoneMode {
		src = "电脑"
	}
	a.smallButton(g, L.btnSource, src, false)
	if !a.phoneMode && a.phoneConnected() {
		g.fillCircle(L.btnSource.X+9, L.btnSource.Y+13, 2.5, colGreen)
	}
	if a.phoneMode {
		a.drawSyncButton(g)
	}

	searchOn := a.searchVisible()
	if searchOn {
		g.fillRound(L.search, 10, colFieldBg)
		g.strokeRound(L.search, 10, colStroke, 1)
	}

	phase, done, tot, run, serr := a.scan.snapshot()
	if a.phoneMode {
		connected, _, _, _, _, _, _ := a.phoneSnapshot()
		if connected {
			a.drawCategoryRail(g)
		}
	} else if run {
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

type categoryRow struct {
	ID    string
	Name  string
	Count int
	Seal  bool
}

func (a *App) categoryRows() []categoryRow {
	cats := a.phoneCategories()
	total := a.phoneTreeCount()
	assigned := 0
	for _, cid := range cats.Assign {
		if cid != "" {
			assigned++
		}
	}
	extra, unkeyedMatched := a.phoneUnkeyedGroupCounts(cats)
	uncat := total - assigned - unkeyedMatched
	if uncat < 0 {
		uncat = 0
	}
	rows := []categoryRow{{ID: "", Name: "全部曲目", Count: total}, {ID: categoryUncat, Name: "未归类", Count: uncat}}
	for _, c := range cats.Categories {
		rows = append(rows, categoryRow{ID: c.ID, Name: c.Name, Count: cats.count(c.ID) + extra[c.ID], Seal: !c.Visible})
	}
	return rows
}

func (a *App) categoryRowRect(i int) rct {
	r := a.layout.catRail
	return rct{r.X + 6, r.Y + 34 + float64(i)*30, r.W - 12, 28}
}

func (a *App) categoryRowAt(x, y float64) (int, categoryRow, bool) {
	if a.layout.catRail.W <= 0 {
		return 0, categoryRow{}, false
	}
	rows := a.categoryRows()
	for i, row := range rows {
		if a.categoryRowRect(i).contains(x, y) {
			return i, row, true
		}
	}
	return 0, categoryRow{}, false
}

func (a *App) categoryEyeRect(i int) rct {
	r := a.categoryRowRect(i)
	return rct{r.right() - 42, r.Y + 6, 18, 16}
}

func (a *App) categoryDelRect(i int) rct {
	r := a.categoryRowRect(i)
	return rct{r.right() - 21, r.Y + 5, 18, 18}
}

func (a *App) drawCategoryRail(g *gfx) {
	L := a.layout
	if L.catRail.W <= 0 {
		return
	}
	g.fillRound(L.catRail, 12, white(8))
	g.strokeRound(L.catRail, 12, colStroke, 1)
	g.text("分类", rct{L.catRail.X + 10, L.catRail.Y + 6, 60, 20}, 10.5, true, colText, 0, 1)
	g.text("↻", L.catSync, 14, false, colMuted, 1, 1)
	g.text("＋", L.catAdd, 15, false, colCyan, 1, 1)
	if a.hoverID == "catSync" {
		g.fillRound(L.catSync, 7, white(12))
	}
	if a.hoverID == "catAdd" {
		g.fillRound(L.catAdd, 7, white(12))
	}
	sel := a.phoneCategorySel()
	rows := a.categoryRows()
	for i, row := range rows {
		r := a.categoryRowRect(i)
		on := row.ID == sel
		if on {
			g.fillRound(r, 8, ac(79, 227, 255, 20))
		} else if a.hoverID == "cat:"+row.ID {
			g.fillRound(r, 8, white(10))
		}
		if a.dragActive && a.dragCat == row.ID {
			g.fillRound(r, 8, ac(79, 227, 255, 35))
			g.strokeRound(r, 8, colCyan, 1)
		}
		col := colMuted
		if on {
			col = colText
		}
		// Two fixed columns: the count is right-aligned to a shared seam, the
		// pack name starts at the same x on every row. A single formatted
		// string let one- and three-digit counts shift the name.
		countR := rct{r.X + 6, r.Y, 44, r.H}
		nameR := rct{r.X + 56, r.Y, r.W - 56 - 30, r.H}
		g.text(fmt.Sprintf("%d", row.Count), countR, 10, on, col, 2, 1)
		g.text(ellipsisText(row.Name, g, nameR.W, 10, on), nameR, 10, on, col, 0, 1)
		if row.ID == "" || row.ID == categoryUncat {
			continue
		}
		eye := a.categoryEyeRect(i)
		if a.hoverID == "catEye:"+row.ID {
			g.fillRound(eye, 6, white(12))
		}
		glyph := "◉"
		if row.Seal {
			glyph = "○"
		}
		g.text(glyph, eye, 12, false, boolColor(!row.Seal, colGreen, colDim), 1, 1)
	}
}

func (a *App) drawFolderBar(g *gfx) {
	L := a.layout
	b := L.folderBar
	g.fillRound(b, 9, colFieldBg)
	g.strokeRound(b, 9, colStroke, 1)

	if a.phoneMode && !a.phoneConnected() {
		// Offline the bar explains itself instead of offering folder actions
		// that need the cable.
		local := a.localLibraryCount()
		msg := "未连接手机 · 正在看本地曲库"
		if local > 0 {
			msg = fmt.Sprintf("未连接手机 · 本地曲库 %d 首 · 点「手机曲库」重连", local)
		}
		g.text(ellipsisText(msg, g, b.W-24, 9.5, true), rct{b.X + 12, b.Y, b.W - 24, b.H}, 9.5, true, colMuted, 0, 1)
		return
	}

	up := L.folderUp
	upOn := a.phoneHasParent()
	g.text("‹", up, 16, false, boolColor(upOn, colText, colDim), 1, 1)
	if a.hoverID == "folderUp" && upOn {
		g.fillRound(up, 8, white(10))
	}
	menu := L.folderMenuBtn
	newB := L.folderNew
	syncB := L.folderSync
	g.text("▾", menu, 13, false, colMuted, 1, 1)
	g.text("↻", syncB, 14, false, colMuted, 1, 1)
	g.text("＋", newB, 15, false, colCyan, 1, 1)
	if a.hoverID == "folderMenu" {
		g.fillRound(menu, 8, white(10))
	}
	if a.hoverID == "folderSync" {
		g.fillRound(syncB, 8, white(10))
	}
	if a.hoverID == "folderNew" {
		g.fillRound(newB, 8, white(10))
	}

	name := "全部曲目"
	if n := a.phoneCurrentNode(); n != nil && n.Rel != "" {
		name = n.Rel
	}
	x := up.right() + 4
	w := menu.X - 6 - x
	if w > 10 {
		g.text(ellipsisText(name, g, w-8, 9.5, true), rct{x + 4, b.Y, w - 8, b.H}, 9.5, true, colText, 0, 1)
	}
}

func boolColor(ok bool, yes, no uint32) uint32 {
	if ok {
		return yes
	}
	return no
}

// drawLibraryRows paints the song rows and the scroll thumb on top of the cached panel.
func (a *App) drawLibraryRows(g *gfx) {
	L := a.layout
	g.clipRound(L.list, 10)
	defer g.resetClip()

	if a.phoneMode && !a.phoneListReady() {
		a.drawPhoneConnect(g)
		return
	}

	rowH := 64.0
	a.mu.Lock()
	songsAll := append([]Song(nil), a.songs...)
	a.mu.Unlock()
	if len(a.filtered) == 0 || len(songsAll) == 0 {
		if a.phoneMode {
			a.drawPhoneFolderEmpty(g)
		} else {
			a.drawLibraryEmpty(g)
		}
		return
	}
	if a.phoneMode {
		a.ensurePhoneMetaVisible()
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
	selLo, selHi := a.selectionRange()
	for vi := startIdx; vi < endIdx; vi++ {
		song := songsAll[a.filtered[vi]]
		y := L.list.Y + float64(vi)*rowH - a.scroll
		r := rct{L.list.X + 6, y + 3, L.list.W - 12, rowH - 6}
		if vi >= selLo && vi <= selHi {
			g.fillRound(r, 12, ac(79, 227, 255, 26))
			if vi == a.sel {
				g.strokeRound(r, 12, ac(120, 220, 255, 80), 1)
			}
			g.fillRound(rct{r.X, r.Y + 14, 3, r.H - 28}, 2, colCyan)
		} else if vi == a.hoverRow {
			g.fillRound(r, 12, white(8))
		}
		scores, hasScore := a.phoneScoreFor(song.ID)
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
		hidden := false
		songOn := true
		if a.phoneMode {
			var shown bool
			songOn, shown = a.rowSwitches(song)
			hidden = !shown
		}
		if hidden {
			// A hidden song stays readable but steps back: the switch, not the
			// list, decides what the game shows.
			g.fillRound(tr, 8, ac(9, 11, 15, 130))
		}
		titleColor := colText
		if hidden {
			titleColor = colMuted
		}
		g.text(ellipsisText(song.Title, g, r.W-68-148, 11, true), rct{r.X + 68, r.Y + 8, r.W - 68 - 148, 20}, 11, true, titleColor, 0, 1)
		g.text(ellipsisText(song.Artist, g, r.W-68-148, 10.5, false), rct{r.X + 68, r.Y + 29, r.W - 68 - 148, 16}, 10.5, false, colMuted, 0, 1)
		if a.phoneMode {
			// Right rail: one line per difficulty, with the grade the game
			// recorded. The old left-hand score gutter is gone, so the jacket
			// and title can use that space.
			rx := r.right() - 144
			rw := 84.0
			lv := [3]int{song.Basic, song.Medium, song.Hard}
			for d := 0; d < 3; d++ {
				yy := r.Y + 6 + float64(d)*18
				g.text(fmt.Sprintf("%s %d", scoreDiffs[d][:1], lv[d]), rct{rx, yy, 52, 16}, 10.5, true, colDim, 0, 1)
				grade := "—"
				gc := colDim
				if hasScore && scores.Have[d] {
					grade = gradeFor(scores.AR[d], scores.Rank[d])
					if grade == "" {
						grade = fmtScore(scores.Score[d])
					} else {
						gc = gradeColor(grade)
					}
				}
				g.text(ellipsisText(grade, g, rw-54, 10.5, true), rct{rx + 54, yy, rw - 54, 16}, 10.5, true, gc, 2, 1)
			}
		} else {
			lv := fmt.Sprintf("%d  %d  %d", song.Basic, song.Medium, song.Hard)
			g.text(lv, rct{r.right() - 140, r.Y + 9, 104, 16}, 9.5, true, colDim, 2, 1)
		}
		// The per-song switch: one circle per row, next to the levels. It shows
		// the song switch itself; a hidden category dims the row separately.
		if a.phoneMode {
			er := a.songEyeRect(r)
			hot := a.hoverID == "songEye:"+song.Key
			if hot {
				g.fillRound(er, 6, white(14))
			}
			icon := "○"
			col := colAmber
			if songOn {
				icon = "◉"
				col = colDim
				if hot {
					col = colMuted
				}
			}
			g.text(icon, er, 11, true, col, 1, 1)

			// Favorite sits beside the switch. The star reads the same list the
			// game writes (favorite_song_ids), not a manager-local flag.
			fr := a.songStarRect(r)
			fav := a.phoneFavorite(song)
			fhot := a.hoverID == "songStar:"+song.Key
			if fhot {
				g.fillRound(fr, 6, white(14))
			}
			fglyph, fcol := "☆", colDim
			if fav {
				fglyph, fcol = "★", ac(255, 196, 92, 255)
			}
			if fhot {
				fcol = ac(255, 214, 130, 255)
			}
			g.text(fglyph, fr, 11.5, true, fcol, 1, 1)
		}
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

// songEyeRect is the per-song switch at the right end of a row.
func (a *App) songEyeRect(r rct) rct {
	return rct{r.right() - 28, r.Y + r.H/2 - 10, 20, 20}
}

// songStarRect is the per-song favorite toggle, just left of the switch.
func (a *App) songStarRect(r rct) rct {
	return rct{r.right() - 54, r.Y + r.H/2 - 10, 20, 20}
}

// rowRectAt maps a pointer position to the row index and its rect.
func (a *App) rowRectAt(x, y float64) (int, rct, bool) {
	L := a.layout
	if !L.list.contains(x, y) {
		return 0, rct{}, false
	}
	rowH := 64.0
	idx := int(math.Floor((y - L.list.Y + a.scroll) / rowH))
	a.mu.Lock()
	n := len(a.filtered)
	a.mu.Unlock()
	if idx < 0 || idx >= n {
		return 0, rct{}, false
	}
	ry := L.list.Y + float64(idx)*rowH - a.scroll
	return idx, rct{L.list.X + 6, ry + 3, L.list.W - 12, rowH - 6}, true
}

// songForRow returns the row model behind a visible index.
func (a *App) songForRow(idx int) (Song, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if idx < 0 || idx >= len(a.filtered) {
		return Song{}, false
	}
	i := a.filtered[idx]
	if i < 0 || i >= len(a.songs) {
		return Song{}, false
	}
	return a.songs[i], true
}

// songEyeHit reports the per-song switch under the pointer.
func (a *App) songEyeHit(x, y float64) (Song, bool) {
	if !a.phoneMode {
		return Song{}, false
	}
	idx, r, ok := a.rowRectAt(x, y)
	if !ok {
		return Song{}, false
	}
	if !a.songEyeRect(r).contains(x, y) {
		return Song{}, false
	}
	return a.songForRow(idx)
}

// songEyeHitAt reports whether the pointer is on a row switch.
func (a *App) songEyeHitAt(x, y float64) bool {
	_, ok := a.songEyeHit(x, y)
	return ok
}

// songStarHit reports the favorite star under the pointer.
func (a *App) songStarHit(x, y float64) (Song, bool) {
	if !a.phoneMode {
		return Song{}, false
	}
	idx, r, ok := a.rowRectAt(x, y)
	if !ok {
		return Song{}, false
	}
	if !a.songStarRect(r).contains(x, y) {
		return Song{}, false
	}
	return a.songForRow(idx)
}

func (a *App) songStarHitAt(x, y float64) bool {
	_, ok := a.songStarHit(x, y)
	return ok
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

func (a *App) drawPhoneFolderEmpty(g *gfx) {
	L := a.layout
	r := rct{L.list.X + 12, L.list.Y + 24, L.list.W - 24, 170}
	g.fillRound(r, 14, ac(40, 90, 140, 10))
	g.strokeRound(r, 14, ac(90, 140, 200, 60), 1)
	g.text("这个文件夹里没有 .rb 曲包", rct{r.X, r.Y + 44, r.W, 22}, 11.5, true, colMuted, 1, 1)
	g.text("把 .rb 曲包直接拖到这里，", rct{r.X, r.Y + 72, r.W, 18}, 9.5, false, colDim, 1, 1)
	g.text("或用「＋」新建文件夹 /「‹」回到上层", rct{r.X, r.Y + 92, r.W, 18}, 9.5, false, colDim, 1, 1)
}

func (a *App) smallButton(g *gfx, r rct, label string, primary bool) {
	hot := a.hoverID == label
	if primary {
		bg := ac(79, 227, 255, 24)
		if hot {
			bg = ac(79, 227, 255, 38)
		}
		g.fillRound(r, 9, bg)
		g.strokeRound(r, 9, ac(120, 230, 255, 110), 1)
		g.text(label, r, 10, true, colCyan, 1, 1)
		return
	}
	if hot {
		g.fillRound(r, 9, white(12))
	}
	g.strokeRound(r, 9, colStroke, 1)
	g.text(label, r, 10, false, colMuted, 1, 1)
}

func (a *App) drawPhoneConnect(g *gfx) {
	L := a.layout
	pp := L.phonePanel
	g.fillRound(pp, 14, ac(30, 60, 100, 16))
	g.strokeRound(pp, 14, ac(90, 140, 200, 50), 1)

	connected, busy, installed, status, model, _, _ := a.phoneSnapshot()
	uiBusy, uiStatus, uiFetched, uiMode := a.phoneUIStatus()
	_ = uiFetched
	_ = uiMode
	_ = model
	dotCol := colDim
	if busy || uiBusy {
		dotCol = colAmber
	} else if connected {
		dotCol = colGreen
	} else if a.phone.lastErr != "" {
		dotCol = colRose
	}
	g.fillCircle(pp.X+24, pp.Y+27, 4, dotCol)
	g.text("连接手机", rct{pp.X + 38, pp.Y + 14, pp.W - 52, 26}, 14, true, colText, 0, 1)

	if status == "" {
		status = "用 USB 连接手机，或填写无线调试地址"
	}
	if uiBusy && uiStatus != "" {
		status = uiStatus
	}
	g.text("① USB 调试", rct{pp.X + 16, pp.Y + 54, pp.W - 32, 18}, 10, true, colMuted, 0, 1)
	statusColor := colMuted
	if busy || uiBusy {
		statusColor = colAmber
	} else if connected {
		statusColor = colGreen
	} else if a.phone.lastErr != "" {
		statusColor = colRose
	}
	g.text(ellipsisText(status, g, pp.W-32, 9.5, false), rct{pp.X + 16, pp.Y + 74, pp.W - 32, 34}, 9.5, false, statusColor, 0, 1)
	if !installed && connected {
		g.text("未检测到 "+rbPackage, rct{pp.X + 16, pp.Y + 94, pp.W - 32, 16}, 9, false, colRose, 0, 1)
	}
	a.smallButton(g, L.phoneRefresh, "刷新 USB 设备", true)

	g.fill(rct{pp.X + 16, pp.Y + 160, pp.W - 32, 1}, white(14))

	g.text("② 无线调试", rct{pp.X + 16, pp.Y + 176, pp.W - 32, 18}, 10, true, colMuted, 0, 1)
	g.text("手机与电脑连接同一 Wi-Fi，配对后填调试端口", rct{pp.X + 16, pp.Y + 194, pp.W - 32, 16}, 8.5, false, colDim, 0, 1)
	g.text("连接地址（IP:端口）", rct{pp.X + 16, pp.Y + 214, pp.W - 32, 14}, 8.5, false, colDim, 0, 1)
	a.smallButton(g, L.phoneWifiBtn, "连接", false)

	g.text("配对地址 / 6 位配对码（Android 11+）", rct{pp.X + 16, pp.Y + 276, pp.W - 32, 14}, 8.5, false, colDim, 0, 1)
	a.smallButton(g, L.phonePairBtn, "配对", false)

	tip := "先打开手机的「开发者选项 → USB 调试」；\n插上数据线后，手机上会弹出授权框，点「允许」。\n无线调试：在手机的「无线调试」页点「使用配对码配对」，\n把配对地址和配对码填到上面；配对后再点连接。"
	y := pp.Y + 382
	for _, line := range strings.Split(tip, "\n") {
		g.text(line, rct{pp.X + 16, y, pp.W - 32, 16}, 8.5, false, colDim, 0, 1)
		y += 17
	}

	if installed {
		y := pp.bottom() - 54
		g.text("游戏数据目录（系统保护）", rct{pp.X + 16, y, pp.W - 32, 14}, 7.5, false, colDim, 0, 1)
		g.text("/data/user/0/"+rbPackage+"/files", rct{pp.X + 16, y + 13, pp.W - 32, 14}, 7.5, false, colMuted, 0, 1)
		g.text("曲库 packs.idx / imported · 成绩 history.idx", rct{pp.X + 16, y + 26, pp.W - 32, 14}, 7.5, false, colDim, 0, 1)
	}
}

func (a *App) folderMenuRect() rct {
	L := a.layout
	dirs := a.phoneDirs()
	n := len(dirs) + 1
	if n > 9 {
		n = 9
	}
	h := 8 + float64(n)*32
	if len(dirs) > 8 {
		h += 18
	}
	return rct{L.folderBar.X, L.folderBar.bottom() + 4, L.folderBar.W, h}
}

func (a *App) drawFolderMenu(g *gfx) {
	r := a.folderMenuRect()
	g.fillRound(r, 12, ac(10, 15, 24, 248))
	g.strokeRound(r, 12, ac(90, 140, 200, 70), 1)
	g.clipRound(r, 12)
	defer g.resetClip()

	dirs := a.phoneDirs()
	type item struct {
		name string
		rel  string
		n    int
	}
	items := []item{{name: "全部曲目", rel: "", n: 0}}
	if n := a.phoneCurrentNode(); n != nil {
		items[0].n = n.Count
	}
	for _, d := range dirs {
		items = append(items, item{name: d.Name, rel: d.Rel, n: d.Count})
	}
	maxRows := 9
	for i, it := range items {
		if i >= maxRows {
			break
		}
		row := rct{r.X + 6, r.Y + 4 + float64(i)*32, r.W - 12, 30}
		if a.hoverID == "folder:"+it.rel {
			g.fillRound(row, 8, white(10))
		}
		cur := false
		if n := a.phoneCurrentNode(); n != nil && n.Rel == it.rel {
			cur = true
		}
		col := colText
		if cur {
			col = colCyan
		}
		g.text("▸", rct{row.X + 8, row.Y, 14, row.H}, 10, false, colDim, 0, 1)
		g.text(ellipsisText(it.name, g, row.W-90, 9.5, cur), rct{row.X + 24, row.Y, row.W - 90, row.H}, 9.5, cur, col, 0, 1)
		g.text(fmt.Sprintf("%d", it.n), rct{row.right() - 52, row.Y, 44, row.H}, 8.5, false, colDim, 2, 1)
	}
	if len(items) > maxRows {
		g.text(fmt.Sprintf("还有 %d 个文件夹…", len(items)-maxRows), rct{r.X + 18, r.bottom() - 20, r.W - 36, 16}, 8.5, false, colDim, 0, 1)
	}
}

func (a *App) drawNewFolderOverlay(g *gfx) {
	L := a.layout
	g.fillRound(rct{L.list.X, L.list.Y, L.list.W, L.list.H}, 12, ac(3, 5, 10, 170))
	pp := L.newFolderPanel
	g.fillRound(pp, 16, ac(14, 21, 33, 252))
	g.strokeRound(pp, 16, ac(120, 230, 255, 100), 1)
	title := "新建文件夹"
	if a.newCategoryMode {
		title = "新建分类"
	}
	g.text(title, rct{pp.X + 18, pp.Y + 14, pp.W - 36, 26}, 13.5, true, colText, 0, 1)
	cur := "全部曲目"
	if a.newCategoryMode {
		cur = "虚拟分类（不会移动曲包）"
	} else if n := a.phoneCurrentNode(); n != nil && n.Rel != "" {
		cur = n.Rel
	}
	g.text("位置："+cur, rct{pp.X + 18, pp.Y + 36, pp.W - 36, 16}, 8.5, false, colDim, 0, 1)
	g.fillRound(rct{L.newFolderEdit.X - 1, L.newFolderEdit.Y - 1, L.newFolderEdit.W + 2, L.newFolderEdit.H + 2}, 10, colFieldBg)
	g.strokeRound(rct{L.newFolderEdit.X - 1, L.newFolderEdit.Y - 1, L.newFolderEdit.W + 2, L.newFolderEdit.H + 2}, 10, ac(79, 227, 255, 100), 1)
	a.smallButton(g, L.newFolderCancel, "取消", false)
	a.smallButton(g, L.newFolderOK, "创建", true)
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
	title, sub := "选择一个曲目开始", "左侧曲库会自动列出所有 .rb 曲包"
	if a.phoneMode {
		connected, _, installed, _, _, _, _ := a.phoneSnapshot()
		if !connected {
			if installed {
				title, sub = "手机已连接，但没有找到曲库", "确认游戏的曲库目录，或把 .rb 曲包放进手机"
			} else {
				title, sub = "先连接手机", "在左侧用 USB 或无线调试连接，然后读取歌曲成绩"
			}
		} else {
			title, sub = "这个文件夹里没有曲目", "换个文件夹，或把 .rb 曲包放进手机曲库"
		}
	}
	g.text(title, rct{r.X, r.Y + r.H/2 + 10, r.W, 24}, 16, true, colText, 1, 1)
	g.text(sub, rct{r.X, r.Y + r.H/2 + 40, r.W, 18}, 10, false, colDim, 1, 1)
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
	if a.phoneMode {
		// Phone mode moves the transport to the bottom of the hero, so the
		// title may use the full remaining width.
		tw = h.right() - 20 - x
	}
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
	if a.phoneMode {
		// The transport now sits above the badges; lower the badge row so the
		// two never overlap.
		pillY = h.Y + 164
	}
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
		if a.phoneMode {
			// Phone mode shows the same three levels in every list row; the
			// hero cards repeated them (and often showed 0 because the pack
			// has no numeric difficulty), so they are omitted here.
			break
		}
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

// phoneInfoEditRows are the fields the phone panel lets the user type into.
// They reuse the local editor's EDIT controls, so the text is native (IME,
// selection and clipboard all work).
var phoneInfoEditRows = []struct{ key, label string }{
	{"MusicName", "歌名"},
	{"MusicNameHira", "曲名假名"},
	{"MusicNameRoman", "曲名罗马音"},
	{"ArtistName", "艺术家"},
	{"ArtistNameHira", "艺术家假名"},
}

func phoneInfoEditKey(key string) bool {
	for _, r := range phoneInfoEditRows {
		if r.key == key {
			return true
		}
	}
	return false
}

// phoneInfoGeometry mirrors drawPhoneInfo: it returns the panel's field column
// and the exact rectangles of the editable rows.
func phoneInfoGeometry(e rct) (x, w, topY, fieldW float64, rects map[string]rct) {
	x = e.X + 24
	w = e.W - 48
	// The manifest path moved to the header, so the editable rows start a
	// little lower. Fields use the full card width: the old 52% split left a
	// dead column on the right and made the values look small.
	topY = e.Y + 66
	fieldW = w
	const rowStep = 31.0
	rects = map[string]rct{}
	for i, r := range phoneInfoEditRows {
		rects[r.key] = rct{x + 96, topY + float64(i)*rowStep - 1, fieldW - 100, 26}
	}
	return
}

func (a *App) phoneInfoEditable() bool {
	s, ok := a.currentSong()
	if !ok {
		return false
	}
	// Directory packs carry a manifest.json; loose .rb packs carry the same
	// fields in their embedded info plist. Both can be edited on the phone.
	return s.DirPack || s.Remote != ""
}

func (a *App) groupMenuRows() []categoryRow {
	rows := []categoryRow{{ID: categoryUncat, Name: "未归类"}}
	cats := a.phoneCategories()
	for _, c := range cats.Categories {
		rows = append(rows, categoryRow{ID: c.ID, Name: c.Name})
	}
	return rows
}

func (a *App) groupMenuItemRect(i int) rct {
	gr := a.layout.btnPhoneGroup
	rows := a.groupMenuRows()
	h := float64(len(rows))*28 + 8
	y := gr.bottom() + 4
	if y+h > a.ch-8 {
		y = gr.Y - h - 4
	}
	return rct{gr.X, y + 4 + float64(i)*28, gr.W, 28}
}

func (a *App) drawGroupMenu(g *gfx) {
	if !a.groupMenuOpen {
		return
	}
	rows := a.groupMenuRows()
	if len(rows) == 0 {
		return
	}
	gr := a.layout.btnPhoneGroup
	h := float64(len(rows))*28 + 8
	y := gr.bottom() + 4
	if y+h > a.ch-8 {
		y = gr.Y - h - 4
	}
	panel := rct{gr.X, y, gr.W, h}
	g.fillRound(panel, 10, ac(18, 22, 30, 250))
	g.strokeRound(panel, 10, ac(79, 227, 255, 90), 1)
	cur := ""
	if s, ok := a.currentSong(); ok {
		cur = a.phoneGroupName(s)
	}
	for i, row := range rows {
		r := a.groupMenuItemRect(i)
		if row.Name == cur {
			g.fillRound(r, 7, ac(79, 227, 255, 22))
		} else if a.hoverID == fmt.Sprintf("groupItem:%d", i) {
			g.fillRound(r, 7, white(10))
		}
		g.text(ellipsisText(row.Name, g, r.W-24, 10.5, false), rct{r.X + 12, r.Y, r.W - 24, r.H}, 10.5, false, colText, 0, 1)
	}
}

func (a *App) drawPhoneInfo(g *gfx) {
	L := a.layout
	e := L.chart
	g.fillRound(e, 18, colPanel)
	g.strokeRound(e, 18, colStroke, 1)

	g.text("歌曲信息", rct{e.X + 22, e.Y + 14, 180, 26}, 15, true, colText, 0, 1)
	song, ok := a.currentSong()
	if ok && a.phoneInfoEditable() {
		btn := a.layout.btnPhoneSave
		g.fillRound(btn, 8, ac(79, 227, 255, 18))
		g.strokeRound(btn, 8, ac(79, 227, 255, 90), 1)
		g.text("保存元数据", btn, 10, true, colCyan, 1, 1)
	} else {
		badge := rct{e.right() - 144, e.Y + 16, 122, 24}
		g.fillRound(badge, 12, ac(79, 227, 255, 16))
		g.text("手机曲库 · 分类", badge, 9.5, true, colCyan, 1, 1)
	}

	if !ok {
		for _, f := range a.edits {
			if phoneInfoEditKey(f.key) {
				a.showEdit(f, false)
			}
		}
		g.text("在左侧选择一个曲包", rct{e.X + 24, e.Y + 80, e.W - 48, 24}, 12, false, colMuted, 1, 1)
		return
	}
	info := a.info
	x, w, topY, fieldW, fieldRects := phoneInfoGeometry(e)

	// The manifest path belongs at the top of the card, not tucked in the
	// footer where it was cut off by the window edge.
	pathLine := song.Remote
	if pathLine == "" {
		pathLine = song.Key
	}
	g.text(ellipsisText(pathLine, g, w, 8.5, false), rct{x, e.Y + 42, w, 16}, 8.5, false, colDim, 0, 1)

	row := func(fx, fw float64, yy float64, label, value string) {
		g.text(label, rct{fx, yy, 92, 20}, 9.5, false, colDim, 0, 1)
		v := value
		if v == "" {
			v = "—"
		}
		g.text(ellipsisText(v, g, fw-100, 10.5, false), rct{fx + 96, yy, fw - 100, 20}, 10.5, false, colText, 0, 1)
	}

	vals := []string{info.Title, info.Kana, info.Roman, info.Artist, info.ArtistKana}
	fy := topY
	for i, f := range phoneInfoEditRows {
		if a.phoneInfoEditable() {
			g.text(f.label, rct{x, fy + 2, 92, 20}, 9.5, false, colDim, 0, 1)
			// The native EDIT control paints the value; this frame only gives
			// it a visible field outline against the panel background.
			box := fieldRects[f.key]
			g.fillRound(rct{box.X - 4, box.Y - 2, box.W + 8, box.H + 4}, 7, colFieldBg)
			g.strokeRound(rct{box.X - 4, box.Y - 2, box.W + 8, box.H + 4}, 7, colStroke, 1)
		} else {
			row(x, fieldW, fy, f.label, vals[i])
		}
		fy += 31
	}

	// 分组 is a control, not a text box: click cycles through the local
	// categories (and 未归类). The actual phone write happens on 同步.
	group := a.phoneGroupName(song)
	gy := topY + 5*31 + 4
	g.text("分组", rct{x, gy + 4, 92, 20}, 9.5, false, colDim, 0, 1)
	gr := a.layout.btnPhoneGroup
	g.fillRound(gr, 8, colFieldBg)
	g.strokeRound(gr, 8, colStroke, 1)
	g.text(ellipsisText(group, g, gr.W-34, 10.5, false), rct{gr.X + 12, gr.Y, gr.W - 34, gr.H}, 10.5, false, colText, 0, 1)
	g.text("▾", rct{gr.right() - 24, gr.Y, 18, gr.H}, 10, false, colMuted, 1, 1)
}

// drawPhoneScores paints the separate score card under the metadata panel.
func (a *App) drawPhoneScores(g *gfx) {
	e := a.layout.scoreCard
	if e.W <= 0 || e.H <= 0 {
		return
	}
	g.fillRound(e, 18, colPanel)
	g.strokeRound(e, 18, colStroke, 1)
	song, ok := a.currentSong()
	if !ok {
		return
	}

	x := e.X + 24
	w := e.W - 48
	source, serr, sbusy := a.phoneScoreStatus()
	g.text("成绩", rct{x, e.Y + 12, 90, 22}, 13.5, true, colText, 0, 1)
	right := ""
	switch {
	case sbusy:
		right = "读取中…"
	case serr != "":
		right = "读取失败"
	case source != "":
		right = source
	}
	if right != "" {
		g.text(ellipsisText(right, g, w-96, 8.5, false), rct{x + 92, e.Y + 18, w - 92, 16}, 8.5, false, colDim, 2, 1)
	}

	sy := e.Y + 42
	scores, hasScore := a.phoneScoreFor(song.ID)
	rowH := (e.bottom() - 12 - sy) / 3
	if rowH > 66 {
		rowH = 66
	}
	for d := 0; d < 3; d++ {
		a.drawPhoneScoreRow(g, rct{x, sy, w, rowH - 6}, d, scores, hasScore && scores.Have[d])
		sy += rowH
	}
	noteY := sy + 1
	if noteY < e.bottom()-18 {
		if serr != "" {
			g.text(ellipsisText(serr, g, w, 8.5, false), rct{x, noteY, w, 16}, 8.5, false, colRose, 0, 1)
		} else if hasScore && scores.LastPlay > 0 {
			g.text("最后游玩 "+fmtPlayDate(scores.LastPlay), rct{x, noteY, w, 16}, 8.5, false, colDim, 0, 1)
		}
	}
}

func (a *App) drawPhoneScoreRow(g *gfx, r rct, d int, s ScoreSet, has bool) {
	colors := [3]uint32{colGreen, colAmber, colRose}
	g.fillRound(r, 10, ac(255, 255, 255, 5))
	g.text(scoreDiffs[d], rct{r.X + 10, r.Y, 58, r.H}, 9.5, true, colors[d], 0, 1)
	if !has {
		g.text("—", rct{r.X + 62, r.Y, 80, r.H}, 16, true, colDim, 0, 1)
		g.text("未游玩", rct{r.right() - 76, r.Y, 66, r.H}, 9, false, colDim, 2, 1)
		return
	}
	sc := fmtScore(s.Score[d])
	g.text(sc, rct{r.X + 62, r.Y, 150, r.H}, 17, true, colText, 0, 1)
	grade := gradeFor(s.AR[d], s.Rank[d])
	ar := fmtAR(s.AR[d])
	if grade != "" {
		badge := rct{r.right() - 118, r.Y + 8, 58, 20}
		g.fillRound(badge, 10, ac(255, 255, 255, 8))
		g.strokeRound(badge, 10, gradeColor(grade), 1)
		g.text(grade, badge, 8.5, true, gradeColor(grade), 1, 1)
	}
	if ar != "" {
		g.text(ar, rct{r.right() - 56, r.Y + 4, 50, 16}, 8.5, false, colMuted, 2, 1)
	}
	fc := ""
	if s.FC[d] {
		fc = "FC"
	}
	plays := ""
	if s.Plays[d] > 0 {
		plays = fmt.Sprintf("%d 次", s.Plays[d])
	}
	if fc != "" || plays != "" {
		line := strings.TrimSpace(fc + "  " + plays)
		g.text(line, rct{r.right() - 120, r.Y + 32, 110, 14}, 8, false, colDim, 2, 1)
	}
}

func (a *App) drawEditor(g *gfx) {
	if a.phoneMode {
		a.drawPhoneInfo(g)
		a.drawPhoneScores(g)
		return
	}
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

func ellipsisText(s string, g *gfx, maxW, size float64, bold bool) string {
	if maxW <= 6 {
		return ""
	}
	if w, _ := g.measure(s, size, bold); w <= maxW {
		return s
	}
	r := []rune(s)
	for len(r) > 0 {
		r = r[:len(r)-1]
		t := string(r) + "…"
		if w, _ := g.measure(t, size, bold); w <= maxW {
			return t
		}
	}
	return "…"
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
	if a.pressID == "list" && a.dragKey != "" && a.phoneMode {
		if !a.dragActive {
			dx, dy := x-a.dragStartX, y-a.dragStartY
			if dx*dx+dy*dy > 36 {
				a.dragActive = true
			}
		}
		if a.dragActive {
			a.dragCat = ""
			if a.layout.catRail.contains(x, y) {
				if _, row, ok := a.categoryRowAt(x, y); ok {
					a.dragCat = row.ID
				}
			}
			a.invalidateRect(a.layout.catRail)
			return
		}
	}
	id := ""
	row := -1
	if a.newFolderMode {
		switch {
		case a.layout.newFolderOK.contains(x, y):
			id = "创建"
		case a.layout.newFolderCancel.contains(x, y):
			id = "取消"
		}
	} else if a.groupMenuOpen {
		for i := range a.groupMenuRows() {
			if a.groupMenuItemRect(i).contains(x, y) {
				id = fmt.Sprintf("groupItem:%d", i)
				break
			}
		}
	} else if a.folderMenuOpen {
		r := a.folderMenuRect()
		if r.contains(x, y) {
			idx := int((y - r.Y - 4) / 32)
			dirs := a.phoneDirs()
			if idx >= 0 && idx <= len(dirs) {
				rel := ""
				if idx > 0 {
					rel = dirs[idx-1].Rel
				}
				id = "folder:" + rel
			}
		}
	} else {
		switch {
		case a.phoneMode && a.phoneListReady() && a.layout.catRail.contains(x, y):
			if a.layout.catAdd.contains(x, y) {
				id = "catAdd"
			} else if a.layout.catSync.contains(x, y) {
				id = "catSync"
			} else if i, row, ok := a.categoryRowAt(x, y); ok {
				if row.ID != "" && row.ID != categoryUncat && a.categoryEyeRect(i).contains(x, y) {
					id = "catEye:" + row.ID
				} else {
					id = "cat:" + row.ID
				}
			}
		case a.layout.btnLocal.contains(x, y):
			id = "电脑曲库"
		case a.layout.btnPhone.contains(x, y):
			id = "手机曲库"
		case a.layout.btnSource.contains(x, y):
			if a.phoneMode {
				id = "电脑"
			} else {
				id = "手机"
			}
		case a.phoneMode && a.layout.btnSync.W > 0 && a.layout.btnSync.contains(x, y):
			id = "同步"
		case a.layout.btnFolder.contains(x, y):
			id = "打开文件夹"
		case a.layout.btnFile.contains(x, y):
			id = "打开文件"
		case a.layout.btnPlay.contains(x, y):
			id = "播放"
		case a.layout.timeBox.contains(x, y):
			id = "播放"
		case a.phoneMode && !a.phoneConnected() && a.layout.phoneRefresh.contains(x, y):
			id = "刷新 USB 设备"
		case a.phoneMode && !a.phoneConnected() && a.layout.phoneWifiBtn.contains(x, y):
			id = "连接"
		case a.phoneMode && !a.phoneConnected() && a.layout.phonePairBtn.contains(x, y):
			id = "配对"
		case a.phoneMode && a.phoneConnected() && a.layout.folderUp.contains(x, y):
			id = "folderUp"
		case a.phoneMode && a.phoneConnected() && a.layout.folderMenuBtn.contains(x, y):
			id = "folderMenu"
		case a.phoneMode && a.phoneConnected() && a.layout.folderSync.contains(x, y):
			id = "folderSync"
		case a.phoneMode && a.phoneConnected() && a.layout.folderNew.contains(x, y):
			id = "folderNew"
		case diffHit(a.layout, x, y) >= 0:
			id = "难度"
		case diffCardHit(a.layout, x, y) >= 0:
			id = "难度"
		case a.layout.scrollTrack.contains(x, y):
			id = "scroll"
		}
		if a.layout.list.contains(x, y) && !(a.phoneMode && !a.phoneListReady()) {
			idx := int((y - a.layout.list.Y + a.scroll) / 64)
			if idx >= 0 && idx < len(a.filtered) {
				row = idx
			}
			if song, ok := a.songEyeHit(x, y); ok {
				id = "songEye:" + song.Key
				row = idx
			}
			if song, ok := a.songStarHit(x, y); ok {
				id = "songStar:" + song.Key
				row = idx
			}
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
	// Clicking the custom-drawn list/category rail must take keyboard focus
	// away from the search EDIT control, otherwise Ctrl+A selects search text
	// instead of the song list. Do it after the click is handled so activation
	// has already completed.
	defer func() {
		if !a.layout.search.contains(x, y) {
			pSetFocus.Call(a.hwnd)
		}
	}()
	if a.newFolderMode {
		switch {
		case a.layout.newFolderOK.contains(x, y):
			a.pressID = "newFolderOK"
		case a.layout.newFolderCancel.contains(x, y):
			a.pressID = "newFolderCancel"
		}
		return
	}
	if a.groupMenuOpen {
		for i := range a.groupMenuRows() {
			if a.groupMenuItemRect(i).contains(x, y) {
				a.pressID = fmt.Sprintf("groupPick:%d", i)
				return
			}
		}
		if !a.layout.btnPhoneGroup.contains(x, y) {
			a.groupMenuOpen = false
			a.invalidate()
			return
		}
	}
	if a.folderMenuOpen {
		r := a.folderMenuRect()
		if r.contains(x, y) {
			idx := int((y - r.Y - 4) / 32)
			dirs := a.phoneDirs()
			if idx >= 0 && idx <= len(dirs) {
				rel := ""
				if idx > 0 {
					rel = dirs[idx-1].Rel
				}
				a.pressID = "folderMenuItem:" + rel
			}
		} else {
			a.folderMenuOpen = false
			a.invalidateLive()
		}
		return
	}
	if a.phoneMode && a.phoneListReady() && a.layout.catRail.contains(x, y) {
		if a.layout.catAdd.contains(x, y) {
			a.pressID = "catAdd"
			return
		}
		if a.layout.catSync.contains(x, y) {
			a.pressID = "catSync"
			return
		}
		if i, row, ok := a.categoryRowAt(x, y); ok {
			if row.ID != "" && row.ID != categoryUncat {
				if a.categoryEyeRect(i).contains(x, y) {
					a.pressID = "catEye:" + row.ID
					return
				}
			}
			a.pressID = "cat:" + row.ID
			return
		}
	}
	switch {
	case a.phoneMode && a.layout.btnSync.W > 0 && a.layout.btnSync.contains(x, y):
		a.pressID = "sync"
	case a.phoneMode && a.songStarHitAt(x, y):
		if song, ok := a.songStarHit(x, y); ok {
			a.pressID = "songStar:" + song.Key
			a.dragKey = ""
		}
	case a.phoneMode && a.songEyeHitAt(x, y):
		if song, ok := a.songEyeHit(x, y); ok {
			a.pressID = "songEye:" + song.Key
			a.dragKey = ""
		}
	case a.layout.btnLocal.contains(x, y):
		a.pressID = "local"
	case a.layout.btnPhone.contains(x, y):
		a.pressID = "phone"
	case a.layout.btnSource.contains(x, y):
		a.pressID = "source"
	case a.layout.btnFolder.contains(x, y):
		a.pressID = "folder"
	case a.layout.btnFile.contains(x, y):
		a.pressID = "file"
	case a.layout.btnPlay.contains(x, y):
		a.pressID = "play"
	case a.phoneMode && a.phoneInfoEditable() && a.layout.btnPhoneSave.contains(x, y):
		a.pressID = "phoneSave"
	case a.phoneMode && a.layout.btnPhoneGroup.contains(x, y):
		a.pressID = "phoneGroup"
	case a.phoneMode && !a.phoneConnected() && a.layout.phoneRefresh.contains(x, y):
		a.pressID = "phoneRefresh"
	case a.phoneMode && !a.phoneConnected() && a.layout.phoneWifiBtn.contains(x, y):
		a.pressID = "phoneWifi"
	case a.phoneMode && !a.phoneConnected() && a.layout.phonePairBtn.contains(x, y):
		a.pressID = "phonePair"
	case a.phoneMode && a.phoneConnected() && a.layout.folderUp.contains(x, y):
		a.pressID = "folderUp"
	case a.phoneMode && a.phoneConnected() && a.layout.folderMenuBtn.contains(x, y):
		a.pressID = "folderMenu"
	case a.phoneMode && a.phoneConnected() && a.layout.folderSync.contains(x, y):
		a.pressID = "folderSync"
	case a.phoneMode && a.phoneConnected() && a.layout.folderNew.contains(x, y):
		a.pressID = "folderNew"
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
	case !a.phoneMode && a.layout.btnSave.contains(x, y):
		a.pressID = "save"
	case a.layout.sortBtn.contains(x, y):
		a.pressID = "sort"
	case !a.phoneMode && a.layout.btnRestore.contains(x, y):
		a.pressID = "restore"
	case a.layout.scrollTrack.contains(x, y):
		if _, _, ok := a.scrollbar(); ok {
			a.pressID = "scroll"
			a.scrollToThumbY(y)
		}
	case a.layout.list.contains(x, y) && !(a.phoneMode && !a.phoneListReady()):
		idx := int((y - a.layout.list.Y + a.scroll) / 64)
		if idx >= 0 && idx < len(a.filtered) {
			keepRange := false
			if !shiftDown() && a.selAnchor >= 0 && a.selAnchor < len(a.filtered) {
				// Pressing inside an existing Shift range starts a drag of the
				// whole selection. Do not collapse to the row under the cursor,
				// or only that one song would move.
				lo, hi := a.selectionRange()
				keepRange = hi > lo && idx >= lo && idx <= hi
			}
			if shiftDown() && a.selAnchor >= 0 && a.selAnchor < len(a.filtered) {
				// Keep the first click as the anchor; the row under the
				// cursor becomes the other end of the range.
				a.sel = idx
			} else if !keepRange {
				a.selAnchor = idx
				a.sel = idx
			}
			if !keepRange {
				a.loadSelection(false)
			}
			a.invalidate()
			a.pressID = "list"
			a.mu.Lock()
			if si := a.filtered[idx]; si >= 0 && si < len(a.songs) {
				a.dragKey = a.songs[si].Key
			}
			a.mu.Unlock()
			a.dragKeys = a.selectedSongKeys()
			if len(a.dragKeys) == 0 && a.dragKey != "" {
				a.dragKeys = []string{a.dragKey}
			}
			a.dragStartX, a.dragStartY = x, y
			a.dragActive = false
			a.dragCat = ""
		}
	}
}

func (a *App) onMouseUp(x, y float64) {
	if !a.layout.search.contains(x, y) {
		pSetFocus.Call(a.hwnd)
	}
	keys := append([]string(nil), a.dragKeys...)
	if len(keys) == 0 && a.dragKey != "" {
		keys = []string{a.dragKey}
	}
	cat := a.dragCat
	active := a.dragActive
	defer func() {
		a.dragKey = ""
		a.dragKeys = nil
		a.dragActive = false
		a.dragCat = ""
	}()
	if a.pressID == "list" {
		if active && cat != "" && len(keys) > 0 {
			a.phoneAssignSongs(keys, cat)
		}
		return
	}
	switch {
	case strings.HasPrefix(a.pressID, "songStar:"):
		key := strings.TrimPrefix(a.pressID, "songStar:")
		if song, ok := a.phoneSongByKey(key); ok {
			a.togglePhoneFavorite(song)
		}
	case strings.HasPrefix(a.pressID, "songEye:"):
		key := strings.TrimPrefix(a.pressID, "songEye:")
		if song, ok := a.phoneSongByKey(key); ok {
			a.setSongVisible(song.Remote, song.DirPack, !a.songVisibleNow(song))
		}
	case a.pressID == "sync":
		if a.layout.btnSync.contains(x, y) {
			a.syncLibraryToPhone()
		}
	case a.pressID == "catSync":
		if a.layout.catSync.contains(x, y) {
			a.phoneImportGameGroups()
		}
	case a.pressID == "catAdd":
		if a.layout.catAdd.contains(x, y) {
			a.openNewCategoryDialog()
		}
	case strings.HasPrefix(a.pressID, "catEye:"):
		id := strings.TrimPrefix(a.pressID, "catEye:")
		cats := a.phoneCategories()
		if cat := cats.byID(id); cat != nil {
			a.phoneSetCategoryVisible(id, !cat.Visible)
		}
	case strings.HasPrefix(a.pressID, "cat:"):
		id := strings.TrimPrefix(a.pressID, "cat:")
		if _, row, ok := a.categoryRowAt(x, y); ok && row.ID == id {
			a.phoneSelectCategory(id)
		}
	case strings.HasPrefix(a.pressID, "folderMenuItem:"):
		rel := strings.TrimPrefix(a.pressID, "folderMenuItem:")
		if a.folderMenuOpen {
			a.folderMenuOpen = false
			a.phoneEnterFolder(rel)
		}
	case a.pressID == "local":
		if a.layout.btnLocal.contains(x, y) {
			a.setPhoneMode(false)
		}
	case a.pressID == "phone":
		if a.layout.btnPhone.contains(x, y) {
			a.setPhoneMode(true)
		}
	case a.pressID == "source":
		if a.layout.btnSource.contains(x, y) {
			a.setPhoneMode(!a.phoneMode)
		}
	case a.pressID == "phoneRefresh":
		if a.layout.phoneRefresh.contains(x, y) {
			a.phoneRefreshDevices()
		}
	case a.pressID == "phoneWifi":
		if a.layout.phoneWifiBtn.contains(x, y) && a.phoneWifi != nil {
			a.phoneWirelessConnect(a.editText(a.phoneWifi))
		}
	case a.pressID == "phonePair":
		if a.layout.phonePairBtn.contains(x, y) {
			addr, code := "", ""
			if a.phonePairAddr != nil {
				addr = a.editText(a.phonePairAddr)
			}
			if a.phonePairCode != nil {
				code = a.editText(a.phonePairCode)
			}
			a.phoneWirelessPair(addr, code)
		}
	case a.pressID == "folderUp":
		if a.layout.folderUp.contains(x, y) {
			a.phoneGoUp()
		}
	case a.pressID == "folderMenu":
		if a.layout.folderMenuBtn.contains(x, y) {
			a.folderMenuOpen = !a.folderMenuOpen
			a.invalidateLive()
		}
	case a.pressID == "folderNew":
		if a.layout.folderNew.contains(x, y) {
			a.openNewFolderDialog()
		}
	case a.pressID == "folderSync":
		if a.layout.folderSync.contains(x, y) {
			a.startPhoneUIScan()
		}
	case a.pressID == "newFolderOK":
		if a.layout.newFolderOK.contains(x, y) && a.phoneConnected() {
			name := ""
			if a.folderName != nil {
				name = a.editText(a.folderName)
			}
			a.newFolderMode = false
			wasCategory := a.newCategoryMode
			a.newCategoryMode = false
			a.showEdit(a.folderName, false)
			if wasCategory {
				a.phoneCreateCategory(name)
			} else {
				a.phoneCreateFolder(name)
			}
			a.syncEditRects()
			a.invalidate()
		}
	case a.pressID == "newFolderCancel":
		if a.layout.newFolderCancel.contains(x, y) {
			a.cancelNewFolderDialog()
		}
	case a.pressID == "folder":
		if a.layout.btnFolder.contains(x, y) {
			a.openFolderDialog()
		}
	case a.pressID == "file":
		if a.layout.btnFile.contains(x, y) {
			a.openFileDialog()
		}
	case a.pressID == "play":
		if a.layout.btnPlay.contains(x, y) || a.layout.timeBox.contains(x, y) {
			a.audioToggle()
		}
	case a.pressID == "phoneSave":
		if a.phoneInfoEditable() && a.layout.btnPhoneSave.contains(x, y) {
			a.phoneSaveMeta()
		}
	case a.pressID == "phoneGroup":
		if a.layout.btnPhoneGroup.contains(x, y) {
			a.groupMenuOpen = !a.groupMenuOpen
			a.invalidate()
		}
	case strings.HasPrefix(a.pressID, "groupPick:"):
		var idx int
		if _, err := fmt.Sscanf(strings.TrimPrefix(a.pressID, "groupPick:"), "%d", &idx); err == nil {
			rows := a.groupMenuRows()
			if idx >= 0 && idx < len(rows) {
				if s, ok := a.currentSong(); ok {
					cat := rows[idx].ID
					if cat == categoryUncat {
						cat = ""
					}
					a.phoneAssignSong(s.Key, cat)
				}
			}
		}
		a.groupMenuOpen = false
		a.invalidate()
	case a.pressID == "save":
		if a.layout.btnSave.contains(x, y) {
			a.save()
		}
	case a.pressID == "restore":
		if a.layout.btnRestore.contains(x, y) {
			a.restore()
		}
	case a.pressID == "sort":
		if a.layout.sortBtn.contains(x, y) {
			a.sortMode = (a.sortMode + 1) % 4
			a.applyFilter()
			a.invalidate()
		}
	case a.pressID == "diff":
		// Handled on press so the preview changes immediately.
	case a.pressID == "seek":
		a.seeking = false
		a.applySeek()
	}
	a.pressID = ""
}

func (a *App) rebuildLayout() {
	a.computeLayout()
	a.syncEditRects()
	a.refreshEditVisibility()
	a.invalidate()
}

func (a *App) setPhoneMode(on bool) {
	if a.phoneMode == on {
		if on && !a.phoneConnected() {
			a.phoneRefreshDevices()
		}
		return
	}
	if !a.phoneMode {
		a.mu.Lock()
		a.localSongs = append([]Song(nil), a.songs...)
		a.mu.Unlock()
	}
	a.phoneMode = on
	a.folderMenuOpen = false
	a.groupMenuOpen = false
	a.newFolderMode = false
	a.phoneLayout = a.phoneListReady()
	a.refreshEditFonts()
	a.sel = 0
	a.selKey = ""
	a.scroll = 0
	a.scrollTarget = 0

	if on {
		a.computeLayout()
		if a.phoneConnected() {
			a.phoneEnterFolder(a.phoneCur())
		} else if a.localLibraryCount() > 0 {
			// No cable, but the local copy is here: show it right away.
			a.showLocalLibrary()
		} else {
			a.mu.Lock()
			a.songs = nil
			a.mu.Unlock()
			a.applyFilter()
		}
	} else {
		a.mu.Lock()
		a.songs = append([]Song(nil), a.localSongs...)
		a.mu.Unlock()
		a.applyFilter()
	}
	a.rebuildLayout()
	if on && !a.phoneConnected() {
		a.phoneRefreshDevices()
	}
}

func (a *App) openNewFolderDialog() {
	a.folderMenuOpen = false
	a.newFolderMode = true
	if a.folderName != nil {
		a.setEditText(a.folderName, "")
	}
	a.syncEditRects()
	a.refreshEditVisibility()
	if a.folderName != nil {
		pSetFocus.Call(a.folderName.hwnd)
	}
	a.invalidate()
}

func (a *App) openNewCategoryDialog() {
	a.newCategoryMode = true
	a.openNewFolderDialog()
}

func (a *App) cancelNewFolderDialog() {
	a.newFolderMode = false
	a.newCategoryMode = false
	a.showEdit(a.folderName, false)
	a.syncEditRects()
	a.invalidate()
}

func (a *App) onWheel(x, y float64, delta int) {
	if !a.layout.list.contains(x, y) {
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

func (a *App) selectAllSongs() {
	if len(a.filtered) == 0 {
		return
	}
	a.selAnchor = 0
	a.sel = len(a.filtered) - 1
	a.ensureVisible(a.sel)
	a.loadSelection(false)
	a.invalidate()
	a.setStatus(fmt.Sprintf("已全选 %d 首歌曲", len(a.filtered)), false)
}

func (a *App) onKey(vk int) {
	switch vk {
	case vkSpace:
		a.audioToggle()
		a.invalidate()
	case vkUp:
		if a.sel > 0 {
			a.sel--
			a.selAnchor = a.sel
			a.ensureVisible(a.sel)
			a.loadSelection(false)
			a.invalidate()
		}
	case vkDown:
		if a.sel < len(a.filtered)-1 {
			a.sel++
			a.selAnchor = a.sel
			a.ensureVisible(a.sel)
			a.loadSelection(false)
			a.invalidate()
		}
	case vkEscape:
		if a.newFolderMode {
			a.cancelNewFolderDialog()
			return
		}
		if a.folderMenuOpen {
			a.folderMenuOpen = false
			a.invalidateLive()
			return
		}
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
	if len(paths) == 0 {
		return
	}
	// Remember which category the cursor was over. The import itself runs in
	// the same background scan as "open file"; once the songs are parsed they
	// are assigned to this category (empty means 全部曲目, no assignment).
	a.dropCat = ""
	a.dropAppend = a.phoneMode
	var x, y float64
	if a.phoneMode {
		var pt point
		pGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
		pScreenToClient.Call(a.hwnd, uintptr(unsafe.Pointer(&pt)))
		x, y = float64(pt.X)/a.scale, float64(pt.Y)/a.scale
	}
	// In the phone browser a drop is a copy to the phone, never a local
	// library import: a full import would leave phone mode and the phone copy
	// would stay unassigned. Dropping on a category copies and assigns.
	if a.phoneMode && a.phoneConnected() && !a.folderMenuOpen && !a.newFolderMode {
		if a.layout.catRail.W > 0 && a.layout.catRail.contains(x, y) {
			if _, row, ok := a.categoryRowAt(x, y); ok && row.ID != "" {
				a.dropAppend = false
				if row.ID == categoryUncat {
					a.phoneUploadPaths(paths)
				} else {
					a.phoneUploadPathsToCategory(paths, row.ID)
				}
				return
			}
		}
		if a.layout.list.contains(x, y) {
			a.dropAppend = false
			a.phoneUploadPaths(paths)
			return
		}
	}
	a.openPaths(paths)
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
	StructSize    uint32
	Owner         uintptr
	Instance      uintptr
	Filter        *uint16
	CustomFilter  *uint16
	MaxCustFilter uint32
	FilterIndex   uint32
	File          *uint16
	MaxFile       uint32
	FileTitle     *uint16
	MaxFileTitle  uint32
	InitialDir    *uint16
	Title         *uint16
	Flags         uint32
	FileOffset    uint16
	FileExtension uint16
	DefExt        *uint16
	CustData      uintptr
	Hook          uintptr
	TemplateName  *uint16
	ReservedPtr   uintptr
	ReservedInt   uint32
	FlagsEx       uint32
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
	if a.phoneMode {
		a.setStatus("手机曲库是只读的：切回「电脑曲库」再编辑", true)
		return
	}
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
			a.post(wmApp + 5)
			return
		}
		raw, err := o.raw("info.bak")
		if err == nil && o.keyIdx >= 0 {
			raw, err = bfDecipher(o.key, raw)
		}
		o.Close()
		if err != nil {
			a.setStatus("还原失败: 备份不存在或无法解密", true)
			a.post(wmApp + 5)
			return
		}
		pl, err := parsePlist(raw)
		if err != nil {
			a.setStatus("还原失败: 备份内容无法解析", true)
			a.post(wmApp + 5)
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
				var raw []byte
				var err error
				if s.DirPack {
					if s.CoverPath == "" {
						continue
					}
					raw, err = os.ReadFile(s.CoverPath)
					if err != nil {
						continue
					}
				} else {
					ref := pkgRef{Path: s.Path, Inner: s.Inner, Size: s.Size, Mod: s.Mod}
					o, err := openPackage(ref)
					if err != nil {
						continue
					}
					raw, err = o.read("artwork")
					o.Close()
					if err != nil {
						continue
					}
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
		if s.Phone {
			if st, err := os.Stat(s.Path); err != nil || st.Size() == 0 {
				continue
			}
		}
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

package main

// The window, the message loop, and the native edit controls.

import (
	"runtime"
	"syscall"
	"time"
	"unsafe"
)

const (
	wmAppProgress = uint32(wmApp + 1)
	wmAppLibrary  = uint32(wmApp + 2)
	wmAppDetail   = uint32(wmApp + 3)
	wmAppChart    = uint32(wmApp + 4)
	wmAppAudio    = uint32(wmApp + 5)
	wmAppAudioIn  = uint32(wmApp + 6)
	wmAppLoaded   = uint32(wmApp + 7)
	wmAppPhone    = uint32(wmApp + 8)
)

const className = "RBManagerWnd"

var globalApp *App

func runUI(initial []string) {
	runtime.LockOSThread()
	logInit()
	pSetProcessDPIAware.Call(^uintptr(3)) // DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2 (-4)
	initGdiplus()
	a := newApp()
	a.initialPaths = initial
	globalApp = a
	a.createWindow()
	// The phone shelf is the default view; it also restores the local copy
	// when the cable is not connected. When a folder was passed on the command
	// line, stay on the PC library so the background import lands in view.
	if len(initial) == 0 {
		a.setPhoneMode(true)
	}
	a.messageLoop()
}

func (a *App) createWindow() {
	hInst, _, _ := kernel32.NewProc("GetModuleHandleW").Call(0)
	wc := wndClassExW{
		style:         csHRedraw | csVRedraw,
		lpfnWndProc:   syscall.NewCallback(wndProc),
		hInstance:     hInst,
		lpszClassName: utf16Ptr(className),
	}
	wc.cbSize = uint32(unsafe.Sizeof(wc))
	wc.hCursor, _, _ = pLoadCursorW.Call(0, idcArrow)
	wc.hIcon, _, _ = pLoadIconW.Call(0, idiApplication)
	wc.hIconSm = wc.hIcon
	pRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))

	style := uintptr(wsOverlappedWindow | wsClipChildren)

	// Size in device pixels for the monitor's DPI, then clamp to the work area.
	dpi, _, _ := pGetDpiForSystem.Call()
	if dpi < 96 {
		dpi = 96
	}
	scale := float64(dpi) / 96
	ww, wh := int(1500*scale), int(920*scale)
	var wa rect32
	workW, workH := 0, 0
	if ok, _, _ := pSystemParametersInfoW.Call(spiGetWorkArea, 0, uintptr(unsafe.Pointer(&wa)), 0); ok != 0 {
		workW, workH = int(wa.Right-wa.Left), int(wa.Bottom-wa.Top)
	}
	if workW <= 0 || workH <= 0 {
		cx, _, _ := pGetSystemMetrics.Call(0) // SM_CXSCREEN
		cy, _, _ := pGetSystemMetrics.Call(1) // SM_CYSCREEN
		workW, workH = int(cx), int(cy)
		wa = rect32{0, 0, int32(workW), int32(workH)}
	}
	if workW > 80 && ww > workW-40 {
		ww = workW - 40
	}
	if workH > 80 && wh > workH-40 {
		wh = workH - 40
	}
	if ww < 900 {
		ww = 900
	}
	if wh < 600 {
		wh = 600
	}
	px := int(wa.Left) + (int(wa.Right-wa.Left)-ww)/2
	py := int(wa.Top) + (int(wa.Bottom-wa.Top)-wh)/2
	if px < 0 {
		px = 60
	}
	if py < 0 {
		py = 40
	}

	hwnd, _, _ := pCreateWindowExW.Call(0,
		uintptr(unsafe.Pointer(utf16Ptr(className))),
		uintptr(unsafe.Pointer(utf16Ptr("动感弹珠 · 铺面管理器"))),
		style, uintptr(px), uintptr(py), uintptr(ww), uintptr(wh), 0, 0, hInst, 0)
	if hwnd == 0 {
		return
	}
	a.hwnd = hwnd

	one := int32(1)
	pDwmSetWindowAttribute.Call(hwnd, dwmwaUseDarkMode, uintptr(unsafe.Pointer(&one)), 4)
	round := int32(dwmcpRound)
	pDwmSetWindowAttribute.Call(hwnd, dwmwaWindowCorner, uintptr(unsafe.Pointer(&round)), 4)

	a.scale = 1
	if dpi, _, _ := pGetDpiForWindow.Call(hwnd); dpi != 0 {
		a.scale = float64(dpi) / 96
	}
	// The window above was sized with the system DPI, which can disagree with the
	// monitor the window landed on; correct the client area once the real DPI is known.
	a.resizeToDesign(hwnd, style)
	uilog("window scale=%.3f", a.scale)
	pDragAcceptFiles.Call(hwnd, 1)
	pShowWindow.Call(hwnd, swShow)
	pUpdateWindow.Call(hwnd)
	pSetTimer.Call(hwnd, 1, 33, 0)
}

// resizeToDesign gives the window a 1500x920 logical client area at the DPI it
// actually lives on, then centres it inside the work area.
func (a *App) resizeToDesign(hwnd, style uintptr) {
	rc := rect32{0, 0, int32(1500 * a.scale), int32(920 * a.scale)}
	pAdjustWindowRect.Call(uintptr(unsafe.Pointer(&rc)), style, 0)
	ww := int(rc.Right - rc.Left)
	wh := int(rc.Bottom - rc.Top)
	mon, _, _ := pMonitorFromWindow.Call(hwnd, 2) // MONITOR_DEFAULTTONEAREST
	mi := monitorInfo{}
	mi.cbSize = uint32(unsafe.Sizeof(mi))
	workW, workH, wx, wy := 0, 0, 0, 0
	if ok, _, _ := pGetMonitorInfoW.Call(mon, uintptr(unsafe.Pointer(&mi))); ok != 0 {
		workW = int(mi.rcWork.Right - mi.rcWork.Left)
		workH = int(mi.rcWork.Bottom - mi.rcWork.Top)
		wx, wy = int(mi.rcWork.Left), int(mi.rcWork.Top)
	}
	uilog("design %dx%d work=%dx%d@%d,%d", ww, wh, workW, workH, wx, wy)
	if workW > 800 && ww > workW-60 {
		ww = workW - 60
	}
	if workH > 600 && wh > workH-60 {
		wh = workH - 60
	}
	px, py := 0, 0
	if workW > 0 {
		px = wx + (workW-ww)/2
		py = wy + (workH-wh)/2
	}
	r1, r2, _ := pSetWindowPos.Call(hwnd, 0, uintptr(px), uintptr(py), uintptr(ww), uintptr(wh), swpNoZOrder)
	uilog("setwindowpos -> %d err=%d (%dx%d at %d,%d)", r1, r2, ww, wh, px, py)
}

func (a *App) messageLoop() {
	var m msgT
	for {
		r, _, _ := pGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		pTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		pDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}
}

func wndProc(hwnd, msg, wp, lp uintptr) uintptr {
	a := globalApp
	if a == nil {
		r, _, _ := pDefWindowProcW.Call(hwnd, msg, wp, lp)
		return r
	}
	switch uint32(msg) {
	case wmCreate:
		a.hwnd = hwnd
		a.createEdits()
		a.refreshSize()
		if len(a.initialPaths) > 0 {
			paths := a.initialPaths
			a.initialPaths = nil
			go a.openPaths(paths)
		}
		return 0
	case wmSize:
		a.refreshSize()
		return 0
	case wmPaint:
		a.paintWindow(hwnd)
		return 0
	case wmEraseBkgnd:
		return 1
	case wmDestroy:
		pKillTimer.Call(hwnd, 1)
		pPostQuitMessage.Call(0)
		return 0
	case wmClose:
		pDestroyWindow.Call(hwnd)
		return 0
	case wmTimer:
		a.onTimer()
		return 0
	case wmMouseMove:
		a.onMouseMove(float64(getX(lp))/a.scale, float64(getY(lp))/a.scale)
		return 0
	case wmLButtonDown:
		a.onMouseDown(float64(getX(lp))/a.scale, float64(getY(lp))/a.scale)
		return 0
	case wmLButtonUp:
		a.onMouseUp(float64(getX(lp))/a.scale, float64(getY(lp))/a.scale)
		return 0
	case wmMouseWheel:
		// Wheel messages carry SCREEN coordinates, unlike the button messages above.
		var pt struct{ X, Y int32 }
		pt.X = int32(getX(lp))
		pt.Y = int32(getY(lp))
		pScreenToClient.Call(hwnd, uintptr(unsafe.Pointer(&pt)))
		delta := int(int16((wp >> 16) & 0xFFFF))
		a.onWheel(float64(pt.X)/a.scale, float64(pt.Y)/a.scale, delta)
		return 0
	case wmKeyDown:
		if wp == vkA && ctrlDown() {
			a.selectAllSongs()
			return 0
		}
		if wp == vkS && ctrlDown() {
			a.save()
			return 0
		}
		if wp == vkO && ctrlDown() {
			a.openFolderDialog()
			return 0
		}
		a.onKey(int(wp))
		return 0
	case wmCommand:
		a.onCommand(wp, lp)
		return 0
	case wmCtlColorEdit:
		return a.ctlColor(wp, lp)
	case wmDropFiles:
		a.onDrop(wp)
		return 0
	case wmAppProgress:
		// Thumbnails land one by one; they are painted on top of the cached scene.
		a.invalidateLive()
		return 0
	case wmAppLibrary:
		a.computeLayout()
		a.syncEditRects()
		a.refreshEditVisibility()
		a.applyFilter()
		a.invalidate()
		return 0
	case wmAppDetail, wmAppChart, wmAppAudio, wmAppAudioIn, wmAppLoaded:
		a.invalidate()
		return 0
	case wmAppPhone:
		a.applyPhoneUpdate()
		return 0
	}
	r, _, _ := pDefWindowProcW.Call(hwnd, msg, wp, lp)
	return r
}

func (a *App) refreshSize() {
	var rc rect32
	pGetClientRect.Call(a.hwnd, uintptr(unsafe.Pointer(&rc)))
	a.cw = float64(rc.Right-rc.Left) / a.scale
	a.ch = float64(rc.Bottom-rc.Top) / a.scale
	uilog("resize client=%dx%d logical=%.0fx%.0f", rc.Right-rc.Left, rc.Bottom-rc.Top, a.cw, a.ch)
	a.freeBackBuffer()
	a.computeLayout()
	a.syncEditRects()
	a.refreshEditFonts()
	a.invalidate()
}

func (a *App) invalidate() {
	a.sceneDirty = true
	if a.hwnd != 0 {
		pInvalidateRect.Call(a.hwnd, 0, 0)
	}
}

// invalidateLive repaints without dropping the cached scene; use it for hover,
// scrolling and the audio clock.
func (a *App) invalidateLive() {
	if a.hwnd != 0 {
		pInvalidateRect.Call(a.hwnd, 0, 0)
	}
}

func (a *App) invalidateRect(r rct) {
	if a.hwnd == 0 {
		return
	}
	var rr rect32
	rr.Left = int32(r.X * a.scale)
	rr.Top = int32(r.Y * a.scale)
	rr.Right = int32(r.right() * a.scale)
	rr.Bottom = int32(r.bottom() * a.scale)
	pInvalidateRect.Call(a.hwnd, uintptr(unsafe.Pointer(&rr)), 0)
}

// ---- painting ----

type paintBuf struct {
	dc   uintptr
	bmp  uintptr
	old  uintptr
	w, h int
}

var paintBufCache paintBuf
var sceneBuf paintBuf
var backdropBuf paintBuf

func (a *App) freeBackBuffer() {
	if paintBufCache.bmp != 0 {
		pSelectObject.Call(paintBufCache.dc, paintBufCache.old)
		pDeleteObject.Call(paintBufCache.bmp)
		pDeleteDC.Call(paintBufCache.dc)
		paintBufCache = paintBuf{}
	}
	if sceneBuf.bmp != 0 {
		pSelectObject.Call(sceneBuf.dc, sceneBuf.old)
		pDeleteObject.Call(sceneBuf.bmp)
		pDeleteDC.Call(sceneBuf.dc)
		sceneBuf = paintBuf{}
	}
	a.sceneDirty = true
}

// paintWindow composites two layers: a cached scene (panels, hero, chart, editor) and
// the live parts (song rows, transport, toast). Scrolling or the audio clock then costs
// one blit plus a handful of draw calls instead of re-rasterising the whole window.
func (a *App) paintWindow(hwnd uintptr) {
	var ps paintStruct
	hdc, _, _ := pBeginPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
	var rc rect32
	pGetClientRect.Call(hwnd, uintptr(unsafe.Pointer(&rc)))
	w, h := int(rc.Right-rc.Left), int(rc.Bottom-rc.Top)
	if w <= 0 || h <= 0 {
		pEndPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		return
	}
	if paintBufCache.bmp == 0 || paintBufCache.w != w || paintBufCache.h != h {
		a.freeBackBuffer()
		dc, _, _ := pCreateCompatibleDC.Call(hdc)
		bmp, _, _ := pCreateCompatibleBitmap.Call(hdc, uintptr(w), uintptr(h))
		old, _, _ := pSelectObject.Call(dc, bmp)
		paintBufCache = paintBuf{dc: dc, bmp: bmp, old: old, w: w, h: h}
	}
	if sceneBuf.bmp == 0 || sceneBuf.w != w || sceneBuf.h != h {
		if sceneBuf.bmp != 0 {
			pSelectObject.Call(sceneBuf.dc, sceneBuf.old)
			pDeleteObject.Call(sceneBuf.bmp)
			pDeleteDC.Call(sceneBuf.dc)
			sceneBuf = paintBuf{}
		}
		dc, _, _ := pCreateCompatibleDC.Call(hdc)
		bmp, _, _ := pCreateCompatibleBitmap.Call(hdc, uintptr(w), uintptr(h))
		old, _, _ := pSelectObject.Call(dc, bmp)
		sceneBuf = paintBuf{dc: dc, bmp: bmp, old: old, w: w, h: h}
		a.sceneDirty = true
	}
	if a.sceneDirty {
		if g := newGfx(sceneBuf.dc, a.scale); g.g != 0 {
			a.draw(g, a.cw, a.ch)
			g.free()
		}
		a.sceneDirty = false
	}
	pBitBlt.Call(paintBufCache.dc, 0, 0, uintptr(w), uintptr(h), sceneBuf.dc, 0, 0, srcCopy)
	if g := newGfx(paintBufCache.dc, a.scale); g.g != 0 {
		a.drawLive(g, a.cw, a.ch)
		g.free()
	}
	pBitBlt.Call(hdc, 0, 0, uintptr(w), uintptr(h), paintBufCache.dc, 0, 0, srcCopy)
	pEndPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
}

// ---- edit controls ----

func (a *App) newEdit(id int, num bool, multiline bool) *editField {
	style := uintptr(wsChild | wsVisible | esAutoHScroll | esLeft)
	if num {
		style |= esNumber
	}
	h, _, _ := pCreateWindowExW.Call(0, uintptr(unsafe.Pointer(utf16Ptr("EDIT"))), 0, style,
		0, 0, 10, 10, a.hwnd, uintptr(id), 0, 0)
	if h == 0 {
		return nil
	}
	f := &editField{hwnd: h, num: num}
	a.applyEditFont(f)
	return f
}

// applyEditFont gives an EDIT control a font sized for the current DPI. It has to be
// redone whenever the window scale changes, otherwise the stock (96 dpi) font sticks
// out as visibly too small.
func (a *App) applyEditFont(f *editField) {
	if f == nil || f.hwnd == 0 {
		return
	}
	fh := int32(-int(18.0 * a.scale))
	if a.phoneMode && phoneInfoEditKey(f.key) {
		// Phone metadata fields use the hero artist size as the single
		// standard, so every value reads at the same weight/size.
		fh = int32(-int(13.0 * a.scale))
	}
	if f.key == "__phone_wifi" {
		fh = int32(-int(15.0 * a.scale))
	}
	if f.key == "__phone_pair_addr" || f.key == "__phone_pair_code" {
		fh = int32(-int(13.0 * a.scale))
	}
	if fh > -14 {
		fh = -14
	}
	font, _, _ := pCreateFontW.Call(uintptr(fh), 0, 0, 0, 400, 0, 0, 0, 1, 0, 0, 5, 0,
		uintptr(unsafe.Pointer(utf16Ptr("Microsoft YaHei UI"))))
	if font == 0 {
		uilog("createfont failed fh=%d", fh)
		return
	}
	pSendMessageW.Call(f.hwnd, 0x30, font, 1) // WM_SETFONT
	f.font = font
}

// refreshEditFonts rebuilds the shared EDIT font at the current scale. The first paint
// happens before the real DPI is known, so this runs again once the window is measured.
func (a *App) refreshEditFonts() {
	all := make([]*editField, 0, len(a.edits)+5)
	if a.search != nil {
		all = append(all, a.search)
	}
	if a.phoneWifi != nil {
		all = append(all, a.phoneWifi)
	}
	if a.phonePairAddr != nil {
		all = append(all, a.phonePairAddr)
	}
	if a.phonePairCode != nil {
		all = append(all, a.phonePairCode)
	}
	if a.folderName != nil {
		all = append(all, a.folderName)
	}
	all = append(all, a.edits...)
	for _, f := range all {
		if f == nil || f.hwnd == 0 {
			continue
		}
		old := f.font
		a.applyEditFont(f)
		if old != 0 && old != f.font {
			pDeleteObject.Call(old)
		}
	}
	uilog("edit fonts scale=%.2f fh=%d", a.scale, -int(18.0*a.scale))
}

func (a *App) createEdits() {
	a.editBrush, _, _ = pCreateSolidBrush.Call(uintptr(0x00141008)) // COLORREF of #081014
	a.editBrushFocus, _, _ = pCreateSolidBrush.Call(uintptr(0x0018120C))
	a.search = a.newEdit(900, false, false)
	if a.search != nil {
		a.search.key = "__search"
		pSendMessageW.Call(a.search.hwnd, 0x1501, 0, uintptr(unsafe.Pointer(utf16Ptr("搜索曲名 / 艺术家 / ID")))) // EM_SETCUEBANNER
	}
	a.phoneWifi = a.newEdit(910, false, false)
	if a.phoneWifi != nil {
		a.phoneWifi.key = "__phone_wifi"
		pSendMessageW.Call(a.phoneWifi.hwnd, 0x1501, 0, uintptr(unsafe.Pointer(utf16Ptr("手机 IP:端口"))))
	}
	a.phonePairAddr = a.newEdit(911, false, false)
	if a.phonePairAddr != nil {
		a.phonePairAddr.key = "__phone_pair_addr"
		pSendMessageW.Call(a.phonePairAddr.hwnd, 0x1501, 0, uintptr(unsafe.Pointer(utf16Ptr("配对 IP:端口"))))
	}
	a.phonePairCode = a.newEdit(912, true, false)
	if a.phonePairCode != nil {
		a.phonePairCode.key = "__phone_pair_code"
		pSendMessageW.Call(a.phonePairCode.hwnd, 0x1501, 0, uintptr(unsafe.Pointer(utf16Ptr("6 位配对码"))))
	}
	a.folderName = a.newEdit(913, false, false)
	if a.folderName != nil {
		a.folderName.key = "__folder_name"
		pSendMessageW.Call(a.folderName.hwnd, 0x1501, 0, uintptr(unsafe.Pointer(utf16Ptr("新文件夹名"))))
	}
	defs := []struct {
		key string
		num bool
	}{
		{"MusicName", false},
		{"MusicNameHira", false},
		{"MusicNameRoman", false},
		{"ArtistName", false},
		{"ArtistNameHira", false},
		{"ArtistNameRoman", false},
		{"BpmMin", true},
		{"BpmMax", true},
		{"Basic", true},
		{"Medium", true},
		{"Hard", true},
	}
	for i, d := range defs {
		f := a.newEdit(1000+i, d.num, false)
		if f == nil {
			continue
		}
		f.key = d.key
		a.edits = append(a.edits, f)
	}
}

func colorref(c uint32) uintptr {
	r := (c >> 16) & 0xFF
	g := (c >> 8) & 0xFF
	b := c & 0xFF
	return uintptr(b<<16 | g<<8 | r)
}

func (a *App) ctlColor(hdc, hwnd uintptr) uintptr {
	pSetBkMode.Call(hdc, 2)
	pSetTextColor.Call(hdc, colorref(0xE8EEFF))
	if focus, _, _ := pGetFocus.Call(); focus == hwnd {
		pSetBkColor.Call(hdc, colorref(0x0C1218))
		if a.editBrushFocus != 0 {
			return a.editBrushFocus
		}
	}
	pSetBkColor.Call(hdc, colorref(0x081014))
	if a.editBrush != 0 {
		return a.editBrush
	}
	return 0
}

func insetRect(r rct, dx, dy float64) rct {
	return rct{r.X + dx, r.Y + dy, r.W - 2*dx, r.H - 2*dy}
}

func (a *App) phoneConnected() bool {
	a.phone.mu.Lock()
	defer a.phone.mu.Unlock()
	return a.phone.connected
}

func (a *App) searchVisible() bool {
	return !(a.phoneMode && !a.phoneListReady())
}

func (a *App) showEdit(f *editField, on bool) {
	if f == nil || f.hwnd == 0 {
		return
	}
	v := uintptr(0)
	if on {
		v = 5
	}
	pShowWindow.Call(f.hwnd, v)
}

func (a *App) refreshEditVisibility() {
	a.showEdit(a.search, a.searchVisible())
	local := !a.phoneMode && a.selKey != ""
	phoneMeta := a.phoneMode && a.selKey != "" && a.phoneInfoEditable()
	for _, f := range a.edits {
		a.showEdit(f, local || (phoneMeta && phoneInfoEditKey(f.key)))
	}
	panel := a.phoneMode && !a.phoneListReady()
	a.showEdit(a.phoneWifi, panel)
	a.showEdit(a.phonePairAddr, panel)
	a.showEdit(a.phonePairCode, panel)
	a.showEdit(a.folderName, a.newFolderMode)
}

func (a *App) syncEditRects() {
	if a.search != nil {
		if a.searchVisible() {
			a.setEditRect(a.search, insetRect(rct{a.layout.search.X - 1, a.layout.search.Y - 1, a.layout.search.W + 2, a.layout.search.H + 2}, 11, 7))
		} else {
			a.showEdit(a.search, false)
		}
	}
	local := !a.phoneMode && a.selKey != ""
	phoneMeta := a.phoneMode && a.selKey != "" && a.phoneInfoEditable()
	for _, f := range a.edits {
		r, ok := a.layout.fields[f.key]
		if !ok {
			a.showEdit(f, false)
			continue
		}
		if local {
			a.setEditRect(f, insetRect(r, 12, 11))
			continue
		}
		if phoneMeta && phoneInfoEditKey(f.key) {
			// A single-line EDIT centres its line box, but the glyphs sit above
			// that centre (no descender). Nudge the whole control down so the
			// visible text is optically centred in the painted frame.
			rr := rct{r.X, r.Y + 3, r.W, r.H}
			a.setEditRect(f, rr)
			continue
		}
		a.showEdit(f, false)
	}
	panel := a.phoneMode && !a.phoneListReady()
	if panel {
		a.setEditRect(a.phoneWifi, insetRect(a.layout.phoneWifi, 10, 7))
		a.setEditRect(a.phonePairAddr, insetRect(a.layout.phonePairAddr, 10, 7))
		a.setEditRect(a.phonePairCode, insetRect(a.layout.phonePairCode, 8, 7))
	} else {
		a.showEdit(a.phoneWifi, false)
		a.showEdit(a.phonePairAddr, false)
		a.showEdit(a.phonePairCode, false)
	}
	if a.newFolderMode {
		a.setEditRect(a.folderName, insetRect(a.layout.newFolderEdit, 10, 8))
	} else {
		a.showEdit(a.folderName, false)
	}
	a.refreshEditVisibility()
}

func (a *App) setEditRect(f *editField, r rct) {
	f.rect = r
	x := int(r.X * a.scale)
	y := int(r.Y * a.scale)
	w := int(r.W * a.scale)
	h := int(r.H * a.scale)
	pSetWindowPos.Call(f.hwnd, 0, uintptr(x), uintptr(y), uintptr(w), uintptr(h), swpNoZOrder|swpNoActivate)
}

func (a *App) showEdits(on bool) {
	if on {
		a.refreshEditVisibility()
		return
	}
	for _, f := range a.edits {
		a.showEdit(f, false)
	}
	a.showEdit(a.search, false)
	a.showEdit(a.phoneWifi, false)
	a.showEdit(a.phonePairAddr, false)
	a.showEdit(a.phonePairCode, false)
	a.showEdit(a.folderName, false)
}

func (a *App) editText(f *editField) string {
	if f == nil {
		return ""
	}
	buf := make([]uint16, 512)
	n, _, _ := pGetWindowTextW.Call(f.hwnd, uintptr(unsafe.Pointer(&buf[0])), 512)
	if n == 0 {
		return ""
	}
	return syscall.UTF16ToString(buf[:n])
}

func (a *App) setEditText(f *editField, s string) {
	if f == nil {
		return
	}
	pSetWindowTextW.Call(f.hwnd, uintptr(unsafe.Pointer(utf16Ptr(s))))
}

func (a *App) onCommand(wp, lp uintptr) {
	id := loword(wp)
	code := hiword(wp)
	if code == enChange {
		if !a.suppress {
			if a.search != nil && id == 900 {
				a.searchText = a.editText(a.search)
				// Filtering rebuilds the cached scene, so wait for the typing to settle.
				a.filterDue = time.Now()
				return
			}
			if id >= 910 && id <= 913 {
				return
			}
			a.dirty = true
		}
		return
	}
	if code == enSetFocus || code == enKillFocus {
		a.invalidate()
	}
}

func (a *App) onTimer() {
drain:
	for {
		select {
		case m := <-a.pendingCover:
			a.installCover(m)
		default:
			break drain
		}
	}
	for {
		select {
		case dm := <-a.detailCh:
			if dm.d != nil && dm.key == a.selKey {
				a.applyDetail(dm.key, dm.d, a.diff)
			}
		default:
			goto afterDetail
		}
	}
afterDetail:
	if !a.filterDue.IsZero() && time.Since(a.filterDue) > 140*time.Millisecond {
		a.filterDue = time.Time{}
		a.applyFilter()
		a.invalidate()
	}
	changed := a.tickAudio()
	if a.scroll != a.scrollTarget {
		diff := a.scrollTarget - a.scroll
		a.scroll += diff * 0.35
		if absF(diff) < 0.4 {
			a.scroll = a.scrollTarget
		}
		a.invalidateRect(a.layout.list)
	}
	if changed {
		a.invalidateRect(a.layout.hero)
	}
	if a.status != "" && timeNow().After(a.statusUntil) {
		a.status = ""
		a.invalidate()
	}
}

func absF(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}

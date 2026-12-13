package main

// Thin Win32 bindings: just the calls this app makes.

import (
	"syscall"
	"unsafe"
)

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	gdi32    = syscall.NewLazyDLL("gdi32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	shell32  = syscall.NewLazyDLL("shell32.dll")
	dwmapi   = syscall.NewLazyDLL("dwmapi.dll")
	winmm    = syscall.NewLazyDLL("winmm.dll")
	comdlg32 = syscall.NewLazyDLL("comdlg32.dll")
	ole32    = syscall.NewLazyDLL("ole32.dll")
)

func unsafePointer(p *uint16) unsafe.Pointer { return unsafe.Pointer(p) }
func unsafeSizeof(v interface{}) uintptr     { return unsafe.Sizeof(v) }
func utf16ToString(buf []uint16) string      { return syscall.UTF16ToString(buf) }

func ctrlDown() bool {
	s, _, _ := pGetKeyState.Call(vkCtrl)
	return uint16(s)&0x8000 != 0
}

func shiftDown() bool {
	s, _, _ := pGetKeyState.Call(vkShift)
	return uint16(s)&0x8000 != 0
}

var (
	pRegisterClassExW             = user32.NewProc("RegisterClassExW")
	pCreateWindowExW              = user32.NewProc("CreateWindowExW")
	pDefWindowProcW               = user32.NewProc("DefWindowProcW")
	pDestroyWindow                = user32.NewProc("DestroyWindow")
	pPostQuitMessage              = user32.NewProc("PostQuitMessage")
	pGetMessageW                  = user32.NewProc("GetMessageW")
	pTranslateMessage             = user32.NewProc("TranslateMessage")
	pDispatchMessageW             = user32.NewProc("DispatchMessageW")
	pShowWindow                   = user32.NewProc("ShowWindow")
	pUpdateWindow                 = user32.NewProc("UpdateWindow")
	pSetWindowTextW               = user32.NewProc("SetWindowTextW")
	pGetWindowTextW               = user32.NewProc("GetWindowTextW")
	pGetClientRect                = user32.NewProc("GetClientRect")
	pInvalidateRect               = user32.NewProc("InvalidateRect")
	pBeginPaint                   = user32.NewProc("BeginPaint")
	pEndPaint                     = user32.NewProc("EndPaint")
	pSetTimer                     = user32.NewProc("SetTimer")
	pKillTimer                    = user32.NewProc("KillTimer")
	pPostMessageW                 = user32.NewProc("PostMessageW")
	pSendMessageW                 = user32.NewProc("SendMessageW")
	pSetFocus                     = user32.NewProc("SetFocus")
	pGetFocus                     = user32.NewProc("GetFocus")
	pDragAcceptFiles              = shell32.NewProc("DragAcceptFiles")
	pDragQueryFileW               = shell32.NewProc("DragQueryFileW")
	pDragFinish                   = shell32.NewProc("DragFinish")
	pLoadCursorW                  = user32.NewProc("LoadCursorW")
	pLoadIconW                    = user32.NewProc("LoadIconW")
	pSetProcessDPIAware           = user32.NewProc("SetProcessDpiAwarenessContext")
	pGetDpiForWindow              = user32.NewProc("GetDpiForWindow")
	pGetDpiForSystem              = user32.NewProc("GetDpiForSystem")
	pAdjustWindowRectEx           = user32.NewProc("AdjustWindowRectEx")
	pSetWindowPos                 = user32.NewProc("SetWindowPos")
	pAdjustWindowRect             = user32.NewProc("AdjustWindowRect")
	pMonitorFromWindow            = user32.NewProc("MonitorFromWindow")
	pGetMonitorInfoW              = user32.NewProc("GetMonitorInfoW")
	pShowWindowAsync              = user32.NewProc("ShowWindow")
	pGetSystemMetrics             = user32.NewProc("GetSystemMetrics")
	pCreatePopupMenu              = user32.NewProc("CreatePopupMenu")
	pDestroyMenu                  = user32.NewProc("DestroyMenu")
	pSetCursor                    = user32.NewProc("SetCursor")
	pScreenToClient               = user32.NewProc("ScreenToClient")
	pGetCursorPos                 = user32.NewProc("GetCursorPos")
	pClientToScreen               = user32.NewProc("ClientToScreen")
	pSetCapture                   = user32.NewProc("SetCapture")
	pReleaseCapture               = user32.NewProc("ReleaseCapture")
	pGetKeyState                  = user32.NewProc("GetKeyState")
	pIsWindowVisible              = user32.NewProc("IsWindowVisible")
	pRedrawWindow                 = user32.NewProc("RedrawWindow")
	pGetDC                        = user32.NewProc("GetDC")
	pReleaseDC                    = user32.NewProc("ReleaseDC")
	pSystemParametersInfoW        = user32.NewProc("SystemParametersInfoW")
	pSetThreadDpiAwarenessContext = user32.NewProc("SetThreadDpiAwarenessContext")
)

var (
	pCreateCompatibleDC     = gdi32.NewProc("CreateCompatibleDC")
	pCreateCompatibleBitmap = gdi32.NewProc("CreateCompatibleBitmap")
	pSelectObject           = gdi32.NewProc("SelectObject")
	pBitBlt                 = gdi32.NewProc("BitBlt")
	pDeleteObject           = gdi32.NewProc("DeleteObject")
	pDeleteDC               = gdi32.NewProc("DeleteDC")
	pSetBkMode              = gdi32.NewProc("SetBkMode")
	pSetTextColor           = gdi32.NewProc("SetTextColor")
	pSetBkColor             = gdi32.NewProc("SetBkColor")
	pCreateSolidBrush       = gdi32.NewProc("CreateSolidBrush")
	pCreateFontW            = gdi32.NewProc("CreateFontW")
	pGetStockObject         = gdi32.NewProc("GetStockObject")
)

var (
	pDwmSetWindowAttribute = dwmapi.NewProc("DwmSetWindowAttribute")
	pSHBrowseForFolderW    = shell32.NewProc("SHBrowseForFolderW")
	pSHGetPathFromIDListW  = shell32.NewProc("SHGetPathFromIDListW")
	pCoTaskMemFree         = ole32.NewProc("CoTaskMemFree")
	pCoInitializeEx        = ole32.NewProc("CoInitializeEx")
	pMciSendStringW        = winmm.NewProc("mciSendStringW")
	pMciGetErrorStringW    = winmm.NewProc("mciGetErrorStringW")
)

const (
	wsOverlappedWindow = 0x00CF0000
	wsVisible          = 0x10000000
	wsChild            = 0x40000000
	wsClipChildren     = 0x02000000
	wsClipSiblings     = 0x04000000
	wsTabStop          = 0x00010000
	esLeft             = 0x0000
	esAutoHScroll      = 0x0080
	esNumber           = 0x2000
	csHRedraw          = 0x0002
	csVRedraw          = 0x0001
	csDropShadow       = 0x00020000
	swShow             = 5
	swpNoZOrder        = 0x0004
	swpNoActivate      = 0x0010
	swpNoRedraw        = 0x0008
	dwmwaUseDarkMode   = 20
	dwmwaWindowCorner  = 33
	dwmcpRound         = 2
	colorWindowText    = 8
	transparent        = 1
	srcCopy            = 0x00CC0020
	idcArrow           = 32512
	idiApplication     = 32512
	spiGetWorkArea     = 0x0030

	vkS     = 0x53
	vkO     = 0x4F
	vkA     = 0x41
	vkCtrl  = 0x11
	vkShift = 0x10

	wmDestroy        = 0x0002
	wmCreate         = 0x0001
	wmSize           = 0x0005
	wmActivate       = 0x0006
	wmSetFocus       = 0x0007
	wmKillFocus      = 0x0008
	wmPaint          = 0x000F
	wmClose          = 0x0010
	wmEraseBkgnd     = 0x0014
	wmGetMinMaxInfo  = 0x0024
	wmTimer          = 0x0113
	wmCommand        = 0x0111
	wmCtlColorEdit   = 0x0133
	wmKeyDown        = 0x0100
	wmKeyUp          = 0x0101
	wmChar           = 0x0102
	wmMouseMove      = 0x0200
	wmLButtonDown    = 0x0201
	wmLButtonUp      = 0x0202
	wmMouseWheel     = 0x020A
	wmDropFiles      = 0x0233
	wmDpiChanged     = 0x02E0
	wmMouseLeave     = 0x02A3
	wmApp            = 0x8000
	wmSetCursor      = 0x0020
	enChange         = 0x0300
	enSetFocus       = 0x0100
	enKillFocus      = 0x0200
	biReturnOnlyDirs = 0x0001
	biNewDialogStyle = 0x0040
	biEditBox        = 0x0010
	vkEscape         = 0x1B
	vkReturn         = 0x0D
	vkSpace          = 0x20
	vkUp             = 0x26
	vkDown           = 0x28
	vkLeft           = 0x25
	vkRight          = 0x27
)

type point struct{ X, Y int32 }

type rect32 struct{ Left, Top, Right, Bottom int32 }

type monitorInfo struct {
	cbSize    uint32
	rcMonitor rect32
	rcWork    rect32
	dwFlags   uint32
}

type msgT struct {
	hwnd     uintptr
	message  uint32
	wParam   uintptr
	lParam   uintptr
	time     uint32
	pt       point
	lPrivate uint32
}

type wndClassExW struct {
	cbSize        uint32
	style         uint32
	lpfnWndProc   uintptr
	cbClsExtra    int32
	cbWndExtra    int32
	hInstance     uintptr
	hIcon         uintptr
	hCursor       uintptr
	hbrBackground uintptr
	lpszMenuName  *uint16
	lpszClassName *uint16
	hIconSm       uintptr
}

type paintStruct struct {
	hdc         uintptr
	fErase      int32
	rcPaint     rect32
	fRestore    int32
	fIncUpdate  int32
	rgbReserved [32]byte
}

type minMaxInfo struct {
	ptReserved     point
	ptMaxSize      point
	ptMaxPosition  point
	ptMinTrackSize point
	ptMaxTrackSize point
}

type browseInfoW struct {
	hwndOwner      uintptr
	pidlRoot       uintptr
	pszDisplayName *uint16
	lpszTitle      *uint16
	ulFlags        uint32
	lpfn           uintptr
	lParam         uintptr
	iImage         int32
}

func utf16Ptr(s string) *uint16 {
	p, err := syscall.UTF16PtrFromString(s)
	if err != nil {
		p, _ = syscall.UTF16PtrFromString("")
	}
	return p
}

func loword(v uintptr) int { return int(v & 0xFFFF) }
func hiword(v uintptr) int { return int((v >> 16) & 0xFFFF) }

func makeLParam(x, y int) uintptr {
	return uintptr(uint32(x)&0xFFFF) | uintptr(uint32(y)&0xFFFF)<<16
}

func getX(l uintptr) int { return int(int16(l & 0xFFFF)) }
func getY(l uintptr) int { return int(int16((l >> 16) & 0xFFFF)) }

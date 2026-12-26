//go:build windows

package platform

import (
	"sync"
	"syscall"
	"unsafe"

	"github.com/DeepenLau/HamClip/internal/domain"
	"golang.org/x/sys/windows"
)

const mdtEffectiveDPI = 0

type winPoint struct {
	X int32
	Y int32
}

type winRect struct {
	Left   int32
	Top    int32
	Right  int32
	Bottom int32
}

type guiThreadInfo struct {
	cbSize        uint32
	flags         uint32
	hwndActive    uintptr
	hwndFocus     uintptr
	hwndCapture   uintptr
	hwndMenuOwner uintptr
	hwndMoveSize  uintptr
	hwndCaret     uintptr
	rcCaret       winRect
}

type monitorInfo struct {
	cbSize    uint32
	rcMonitor winRect
	rcWork    winRect
	dwFlags   uint32
}

var (
	shcoreDLL               = windows.NewLazySystemDLL("shcore.dll")
	procGetGUIThreadInfo    = user32DLL.NewProc("GetGUIThreadInfo")
	procClientToScreen      = user32DLL.NewProc("ClientToScreen")
	procEnumDisplayMonitors = user32DLL.NewProc("EnumDisplayMonitors")
	procGetMonitorInfoW     = user32DLL.NewProc("GetMonitorInfoW")
	procGetDpiForSystem     = user32DLL.NewProc("GetDpiForSystem")
	procGetDpiForMonitor    = shcoreDLL.NewProc("GetDpiForMonitor")

	winEnumMonMu   sync.Mutex
	winEnumMonCB   uintptr
	winEnumMonSink func(uintptr)
)

func (windowsSystem) FocusedCaretBounds() (domain.Rect, bool) {
	hwnd, _, _ := procGetForegroundWindow.Call()
	if hwnd == 0 {
		return domain.Rect{}, false
	}
	tid, _, _ := procGetWindowThreadProcessID.Call(hwnd, 0)
	if tid == 0 {
		return domain.Rect{}, false
	}

	var info guiThreadInfo
	info.cbSize = uint32(unsafe.Sizeof(info))
	ok, _, _ := procGetGUIThreadInfo.Call(tid, uintptr(unsafe.Pointer(&info)))
	if ok == 0 || info.hwndCaret == 0 {
		return domain.Rect{}, false
	}

	rc := info.rcCaret
	if rc.Bottom <= rc.Top {
		return domain.Rect{}, false
	}

	tl := winPoint{X: rc.Left, Y: rc.Top}
	br := winPoint{X: rc.Right, Y: rc.Bottom}
	r1, _, _ := procClientToScreen.Call(info.hwndCaret, uintptr(unsafe.Pointer(&tl)))
	r2, _, _ := procClientToScreen.Call(info.hwndCaret, uintptr(unsafe.Pointer(&br)))
	if r1 == 0 || r2 == 0 {
		return domain.Rect{}, false
	}

	pxRect := domain.Rect{
		X:      int(tl.X),
		Y:      int(tl.Y),
		Width:  max(0, int(br.X-tl.X)),
		Height: int(br.Y - tl.Y),
	}
	dipRect := winPixelRectToDIP(pxRect, enumWinDisplays(), systemDPI())
	if !domain.IsValidCaretRect(dipRect) {
		return domain.Rect{}, false
	}
	return dipRect, true
}

func enumWinDisplays() []winDisplayPixels {
	winEnumMonMu.Lock()
	defer winEnumMonMu.Unlock()

	if winEnumMonCB == 0 {
		winEnumMonCB = syscall.NewCallback(func(mon, _, _, _ uintptr) uintptr {
			if winEnumMonSink != nil {
				winEnumMonSink(mon)
			}
			return 1
		})
	}

	var out []winDisplayPixels
	winEnumMonSink = func(mon uintptr) {
		var mi monitorInfo
		mi.cbSize = uint32(unsafe.Sizeof(mi))
		if r, _, _ := procGetMonitorInfoW.Call(mon, uintptr(unsafe.Pointer(&mi))); r == 0 {
			return
		}
		dpi := monitorDPI(mon)
		out = append(out, winDisplayPixels{
			Bounds: domain.Rect{
				X:      int(mi.rcMonitor.Left),
				Y:      int(mi.rcMonitor.Top),
				Width:  int(mi.rcMonitor.Right - mi.rcMonitor.Left),
				Height: int(mi.rcMonitor.Bottom - mi.rcMonitor.Top),
			},
			DPI: dpi,
		})
	}
	procEnumDisplayMonitors.Call(0, 0, winEnumMonCB, 0)
	winEnumMonSink = nil
	return out
}

func monitorDPI(mon uintptr) int {
	if err := procGetDpiForMonitor.Find(); err == nil {
		var x, y uint32
		if hr, _, _ := procGetDpiForMonitor.Call(mon, mdtEffectiveDPI, uintptr(unsafe.Pointer(&x)), uintptr(unsafe.Pointer(&y))); hr == 0 && x > 0 {
			return int(x)
		}
	}
	return systemDPI()
}

func systemDPI() int {
	if err := procGetDpiForSystem.Find(); err == nil {
		if dpi, _, _ := procGetDpiForSystem.Call(); dpi > 0 {
			return int(dpi)
		}
	}
	return 96
}

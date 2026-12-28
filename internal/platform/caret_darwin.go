//go:build darwin && !appstore

package platform

import (
	"fmt"
	"math"
	"sync"
	"unsafe"

	"github.com/DeepenLau/HamClip/internal/domain"
	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

const (
	cfStringEncodingUTF8 uint32 = 0x08000100

	axErrorSuccess      int32 = 0
	axValueTypeCGRect   int32 = 3
	axValueTypeCFRange  int32 = 4
	axCaretTimeoutSec float32 = 0.08
)

type cgPoint struct {
	X float64
	Y float64
}

type cgSize struct {
	Width  float64
	Height float64
}

type cgRect struct {
	Origin cgPoint
	Size   cgSize
}

type cfRange struct {
	Location int64
	Length   int64
}

var (
	darwinCaretOnce sync.Once
	darwinCaretErr  error

	axCreateSystemWide                  func() uintptr
	axCreateApplication                 func(pid int32) uintptr
	axSetMessagingTimeout               func(element uintptr, timeoutInSeconds float32) int32
	axCopyAttributeValue                func(element uintptr, attribute uintptr, value *uintptr) int32
	axCopyParameterizedAttributeValue   func(element uintptr, attribute uintptr, parameter uintptr, result *uintptr) int32
	axValueGetTypeID                    func() uintptr
	axValueGetType                      func(value uintptr) int32
	axValueGetValue                     func(value uintptr, theType int32, valuePtr unsafe.Pointer) bool
	axValueCreate                       func(theType int32, valuePtr unsafe.Pointer) uintptr
	cfGetTypeID                         func(cf uintptr) uintptr
	cfStringGetTypeID                   func() uintptr
	cfStringCreateWithCString           func(alloc uintptr, cStr string, encoding uint32) uintptr
	cfStringGetCString                  func(str uintptr, buf *byte, bufSize int64, encoding uint32) bool
	cfReleaseCaret                      func(cf uintptr)

	axAttrFocusedUIElement        uintptr
	axAttrRole                    uintptr
	axAttrSelectedTextRange       uintptr
	axAttrBoundsForRange          uintptr
	axAttrSelectedTextMarkerRange uintptr
	axAttrBoundsForMarkerRange    uintptr

	selProcessIdentifier objc.SEL
)

func initDarwinCaret() error {
	darwinCaretOnce.Do(func() {
		if err := initDarwinFrontApp(); err != nil {
			darwinCaretErr = err
			return
		}
		appServices, err := purego.Dlopen(darwinApplicationServicesPath, purego.RTLD_LAZY|purego.RTLD_GLOBAL)
		if err != nil {
			darwinCaretErr = fmt.Errorf("platform: load ApplicationServices: %w", err)
			return
		}
		coreFoundation, err := purego.Dlopen(darwinCoreFoundationPath, purego.RTLD_LAZY|purego.RTLD_GLOBAL)
		if err != nil {
			darwinCaretErr = fmt.Errorf("platform: load CoreFoundation: %w", err)
			return
		}

		purego.RegisterLibFunc(&axCreateSystemWide, appServices, "AXUIElementCreateSystemWide")
		purego.RegisterLibFunc(&axCreateApplication, appServices, "AXUIElementCreateApplication")
		purego.RegisterLibFunc(&axSetMessagingTimeout, appServices, "AXUIElementSetMessagingTimeout")
		purego.RegisterLibFunc(&axCopyAttributeValue, appServices, "AXUIElementCopyAttributeValue")
		purego.RegisterLibFunc(&axCopyParameterizedAttributeValue, appServices, "AXUIElementCopyParameterizedAttributeValue")
		purego.RegisterLibFunc(&axValueGetTypeID, appServices, "AXValueGetTypeID")
		purego.RegisterLibFunc(&axValueGetType, appServices, "AXValueGetType")
		purego.RegisterLibFunc(&axValueGetValue, appServices, "AXValueGetValue")
		purego.RegisterLibFunc(&axValueCreate, appServices, "AXValueCreate")
		purego.RegisterLibFunc(&cfGetTypeID, coreFoundation, "CFGetTypeID")
		purego.RegisterLibFunc(&cfStringGetTypeID, coreFoundation, "CFStringGetTypeID")
		purego.RegisterLibFunc(&cfStringCreateWithCString, coreFoundation, "CFStringCreateWithCString")
		purego.RegisterLibFunc(&cfStringGetCString, coreFoundation, "CFStringGetCString")
		purego.RegisterLibFunc(&cfReleaseCaret, coreFoundation, "CFRelease")

		axAttrFocusedUIElement = cfStringCreateWithCString(0, "AXFocusedUIElement", cfStringEncodingUTF8)
		axAttrRole = cfStringCreateWithCString(0, "AXRole", cfStringEncodingUTF8)
		axAttrSelectedTextRange = cfStringCreateWithCString(0, "AXSelectedTextRange", cfStringEncodingUTF8)
		axAttrBoundsForRange = cfStringCreateWithCString(0, "AXBoundsForRange", cfStringEncodingUTF8)
		axAttrSelectedTextMarkerRange = cfStringCreateWithCString(0, "AXSelectedTextMarkerRange", cfStringEncodingUTF8)
		axAttrBoundsForMarkerRange = cfStringCreateWithCString(0, "AXBoundsForTextMarkerRange", cfStringEncodingUTF8)

		selProcessIdentifier = objc.RegisterName("processIdentifier")
	})
	return darwinCaretErr
}

// FocusedCaretBounds queries macOS Accessibility for the frontmost app's text
// caret bounds in top-left global display coordinates (matching mygo.Screen).
//
// It skips Accessibility queries entirely when paste access is not granted so
// it never enters HamClip into the Accessibility list before the user is asked.
func (s darwinSystem) FocusedCaretBounds() (domain.Rect, bool) {
	if !s.CanPaste() {
		return domain.Rect{}, false
	}
	if err := initDarwinCaret(); err != nil {
		return domain.Rect{}, false
	}

	focused := darwinFocusedAXElement()
	if focused == 0 {
		return domain.Rect{}, false
	}
	defer cfReleaseCaret(focused)
	axSetMessagingTimeout(focused, axCaretTimeoutSec)

	if rect, ok := caretRectFromSelectedRange(focused); ok {
		return rect, true
	}
	if rect, ok := caretRectFromTextMarkerRange(focused); ok {
		return rect, true
	}
	return domain.Rect{}, false
}

func darwinFocusedAXElement() uintptr {
	if sys := axCreateSystemWide(); sys != 0 {
		axSetMessagingTimeout(sys, axCaretTimeoutSec)
		var focused uintptr
		errCode := axCopyAttributeValue(sys, axAttrFocusedUIElement, &focused)
		cfReleaseCaret(sys)
		if errCode == axErrorSuccess && focused != 0 {
			return focused
		}
	}

	pid := darwinFrontmostPID()
	if pid <= 0 {
		return 0
	}
	appElem := axCreateApplication(pid)
	if appElem == 0 {
		return 0
	}
	defer cfReleaseCaret(appElem)
	axSetMessagingTimeout(appElem, axCaretTimeoutSec)

	var focused uintptr
	if axCopyAttributeValue(appElem, axAttrFocusedUIElement, &focused) == axErrorSuccess && focused != 0 {
		return focused
	}
	return 0
}

func darwinFrontmostPID() (pid int32) {
	withDarwinAutoreleasePool(func() {
		wsClass := objc.GetClass("NSWorkspace")
		if wsClass == 0 {
			return
		}
		ws := objc.ID(wsClass).Send(selSharedWorkspace)
		if ws == 0 {
			return
		}
		front := ws.Send(selFrontmostApplication)
		if front == 0 {
			return
		}
		pid = int32(front.Send(selProcessIdentifier))
	})
	return pid
}

func caretRectFromSelectedRange(elem uintptr) (domain.Rect, bool) {
	var rangeVal uintptr
	if axCopyAttributeValue(elem, axAttrSelectedTextRange, &rangeVal) != axErrorSuccess || rangeVal == 0 {
		return domain.Rect{}, false
	}
	defer cfReleaseCaret(rangeVal)

	hasRange := false
	var sel cfRange
	if cfGetTypeID(rangeVal) == axValueGetTypeID() && axValueGetType(rangeVal) == axValueTypeCFRange {
		hasRange = axValueGetValue(rangeVal, axValueTypeCFRange, unsafe.Pointer(&sel))
	}

	raw, rawOK := boundsForAXRange(elem, rangeVal)
	if rawOK && (!hasRange || sel.Length > 0 || isPointCaretRect(raw)) {
		return raw, true
	}

	// Many text views (including Chromium/Electron/WebKit) return a zero or
	// whole-box rect for a zero-length range; probing the preceding character
	// recovers the exact caret edge.
	if hasRange && sel.Length == 0 && sel.Location > 0 {
		prev := cfRange{Location: sel.Location - 1, Length: 1}
		if prevVal := axValueCreate(axValueTypeCFRange, unsafe.Pointer(&prev)); prevVal != 0 {
			defer cfReleaseCaret(prevVal)
			if prevRect, ok := boundsForAXRange(elem, prevVal); ok && prevRect.Width <= 80 && prevRect.Height <= 72 {
				return domain.Rect{
					X:      prevRect.X + prevRect.Width,
					Y:      prevRect.Y,
					Width:  1,
					Height: prevRect.Height,
				}, true
			}
		}
	}

	// Empty text input whose AXBoundsForRange returns the field frame: caret
	// sits at the field's leading edge.
	if rawOK && hasRange && sel.Length == 0 && sel.Location == 0 {
		if raw.Height <= 56 {
			return domain.Rect{
				X:      raw.X,
				Y:      raw.Y,
				Width:  1,
				Height: raw.Height,
			}, true
		}
		if raw.Height <= domain.MaxCaretHeight && axElementIsTextInput(elem) {
			return domain.Rect{
				X:      raw.X + 8,
				Y:      raw.Y + 8,
				Width:  1,
				Height: 20,
			}, true
		}
	}

	return domain.Rect{}, false
}

func axElementIsTextInput(elem uintptr) bool {
	var roleVal uintptr
	if axCopyAttributeValue(elem, axAttrRole, &roleVal) != axErrorSuccess || roleVal == 0 {
		return false
	}
	defer cfReleaseCaret(roleVal)
	if cfGetTypeID(roleVal) != cfStringGetTypeID() {
		return false
	}
	var buf [64]byte
	if !cfStringGetCString(roleVal, &buf[0], int64(len(buf)), cfStringEncodingUTF8) {
		return false
	}
	n := 0
	for n < len(buf) && buf[n] != 0 {
		n++
	}
	switch string(buf[:n]) {
	case "AXTextField", "AXTextArea", "AXSearchField", "AXComboBox":
		return true
	default:
		return false
	}
}

func isPointCaretRect(r domain.Rect) bool {
	return r.Width <= 24 && r.Height >= 4 && r.Height <= 72
}

func boundsForAXRange(elem, rangeVal uintptr) (domain.Rect, bool) {
	var boundsVal uintptr
	if axCopyParameterizedAttributeValue(elem, axAttrBoundsForRange, rangeVal, &boundsVal) != axErrorSuccess || boundsVal == 0 {
		return domain.Rect{}, false
	}
	defer cfReleaseCaret(boundsVal)
	return axValueToDomainRect(boundsVal)
}

func caretRectFromTextMarkerRange(elem uintptr) (domain.Rect, bool) {
	var markerRange uintptr
	if axCopyAttributeValue(elem, axAttrSelectedTextMarkerRange, &markerRange) != axErrorSuccess || markerRange == 0 {
		return domain.Rect{}, false
	}
	defer cfReleaseCaret(markerRange)

	var boundsVal uintptr
	if axCopyParameterizedAttributeValue(elem, axAttrBoundsForMarkerRange, markerRange, &boundsVal) != axErrorSuccess || boundsVal == 0 {
		return domain.Rect{}, false
	}
	defer cfReleaseCaret(boundsVal)
	rect, ok := axValueToDomainRect(boundsVal)
	if !ok {
		return domain.Rect{}, false
	}
	// Reject whole-container rects returned by webviews that do not report an
	// actual insertion point.
	if rect.Width > 80 && rect.Height > 72 {
		return domain.Rect{}, false
	}
	return rect, true
}

func axValueToDomainRect(val uintptr) (domain.Rect, bool) {
	if val == 0 || cfGetTypeID(val) != axValueGetTypeID() || axValueGetType(val) != axValueTypeCGRect {
		return domain.Rect{}, false
	}
	var raw cgRect
	if !axValueGetValue(val, axValueTypeCGRect, unsafe.Pointer(&raw)) {
		return domain.Rect{}, false
	}
	if math.IsNaN(raw.Origin.X) || math.IsInf(raw.Origin.X, 0) ||
		math.IsNaN(raw.Origin.Y) || math.IsInf(raw.Origin.Y, 0) ||
		math.IsNaN(raw.Size.Width) || math.IsInf(raw.Size.Width, 0) ||
		math.IsNaN(raw.Size.Height) || math.IsInf(raw.Size.Height, 0) {
		return domain.Rect{}, false
	}
	rect := domain.Rect{
		X:      int(math.Round(raw.Origin.X)),
		Y:      int(math.Round(raw.Origin.Y)),
		Width:  int(math.Round(raw.Size.Width)),
		Height: int(math.Round(raw.Size.Height)),
	}
	if !domain.IsValidCaretRect(rect) {
		return domain.Rect{}, false
	}
	return rect, true
}

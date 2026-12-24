//go:build darwin

package platform

import (
	"fmt"
	"sync"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

type nsPoint struct{ X, Y float64 }

type nsSize struct{ Width, Height float64 }

type nsRect struct {
	Origin nsPoint
	Size   nsSize
}

var adjustMenusOnce = sync.OnceValue(func() error {
	if err := initDarwinFrontApp(); err != nil {
		return err
	}
	lib, err := purego.Dlopen(darwinLibObjCPath, purego.RTLD_LAZY|purego.RTLD_GLOBAL)
	if err != nil {
		return fmt.Errorf("platform: load libobjc: %w", err)
	}
	var getMethod func(class objc.Class, sel objc.SEL) uintptr
	var setImplementation func(method uintptr, imp objc.IMP) uintptr
	purego.RegisterLibFunc(&getMethod, lib, "class_getInstanceMethod")
	purego.RegisterLibFunc(&setImplementation, lib, "method_setImplementation")

	method := getMethod(objc.GetClass("NSMenu"), objc.RegisterName("popUpMenuPositioningItem:atLocation:inView:"))
	if method == 0 {
		return ErrUnsupported
	}
	// The point travels as its two coordinates, which take the same
	// registers as the struct on arm64 and amd64.
	var popUp func(menu objc.ID, sel objc.SEL, item objc.ID, x, y float64, view objc.ID) bool
	previous := setImplementation(method, objc.NewIMP(func(menu objc.ID, sel objc.SEL, item objc.ID, x, y float64, view objc.ID) bool {
		showPlainKeysOnly(menu)
		if item == 0 {
			y = fitMenuY(menu, x, y, view)
		}
		return popUp(menu, sel, item, x, y, view)
	}))
	purego.RegisterFunc(&popUp, previous)
	return nil
})

// AdjustMenus makes popup menus fit and keeps Return and Space for the
// highlighted item. AppKit cuts a menu short that does not fit below the
// pointer and makes it scroll, and the panel sits at the bottom of the
// screen, where that is every card's menu. MyGo offers no say in this, so it
// wraps the AppKit method that MyGo calls. Call it on the main thread before
// menus are shown.
func AdjustMenus() error { return adjustMenusOnce() }

// showPlainKeysOnly turns the shortcuts Return and Space of a menu's items
// into signs that look the same and that no key types. AppKit would give
// those keys to their items even while another one is highlighted, and
// Return also to an item that asks for Shift with it.
func showPlainKeysOnly(menu objc.ID) {
	// An open menu takes ↩ for Return, but not ⏎, which it draws the same.
	signs := map[string]string{"\r": "⏎", " ": "␣"}
	items := menu.Send(objc.RegisterName("itemArray"))
	for i := range objc.Send[uint](items, objc.RegisterName("count")) {
		item := items.Send(objc.RegisterName("objectAtIndex:"), i)
		key := nsStringToGo(item.Send(objc.RegisterName("keyEquivalent")))
		if sign, ok := signs[key]; ok {
			item.Send(objc.RegisterName("setKeyEquivalent:"), goToNSString(sign))
		}
	}
}

func fitMenuY(menu objc.ID, x, y float64, view objc.ID) float64 {
	at := nsPoint{x, y}
	flipped := false
	if view != 0 {
		window := view.Send(objc.RegisterName("window"))
		if window == 0 {
			return y
		}
		flipped = objc.Send[bool](view, objc.RegisterName("isFlipped"))
		at = objc.Send[nsPoint](view, objc.RegisterName("convertPoint:toView:"), at, objc.ID(0))
		at = objc.Send[nsPoint](window, objc.RegisterName("convertPointToScreen:"), at)
	}
	screen, ok := visibleFrameAt(at)
	if !ok {
		return y
	}
	height := objc.Send[nsSize](menu, objc.RegisterName("size")).Height
	up := menuTopToFit(at.Y, height, screen.Origin.Y, screen.Origin.Y+screen.Size.Height) - at.Y
	if flipped {
		return y - up
	}
	return y + up
}

func visibleFrameAt(p nsPoint) (nsRect, bool) {
	screens := objc.ID(objc.GetClass("NSScreen")).Send(objc.RegisterName("screens"))
	for i := range objc.Send[uint](screens, objc.RegisterName("count")) {
		screen := screens.Send(objc.RegisterName("objectAtIndex:"), i)
		f := objc.Send[nsRect](screen, objc.RegisterName("frame"))
		if p.X >= f.Origin.X && p.X < f.Origin.X+f.Size.Width && p.Y >= f.Origin.Y && p.Y <= f.Origin.Y+f.Size.Height {
			return objc.Send[nsRect](screen, objc.RegisterName("visibleFrame")), true
		}
	}
	return nsRect{}, false
}

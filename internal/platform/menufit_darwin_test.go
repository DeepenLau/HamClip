//go:build darwin

package platform

import (
	"testing"

	"github.com/ebitengine/purego/objc"
)

func TestReturnAndSpaceStayWithTheHighlightedItem(t *testing.T) {
	if err := initDarwinFrontApp(); err != nil {
		t.Fatal(err)
	}
	withDarwinAutoreleasePool(func() {
		objc.ID(objc.GetClass("NSApplication")).Send(objc.RegisterName("sharedApplication"))
		menu := objc.ID(objc.GetClass("NSMenu")).Send(objc.RegisterName("new"))
		defer menu.Send(objc.RegisterName("release"))
		menu.Send(objc.RegisterName("setAutoenablesItems:"), false)
		const shift = 1 << 17
		for _, item := range []struct {
			key  string
			mods uint
		}{{"\r", 0}, {"\r", shift}, {" ", 0}, {"e", 0}} {
			mods := item.mods
			item := menu.Send(objc.RegisterName("addItemWithTitle:action:keyEquivalent:"), goToNSString("item"), objc.RegisterName("description"), goToNSString(item.key))
			item.Send(objc.RegisterName("setKeyEquivalentModifierMask:"), mods)
			item.Send(objc.RegisterName("setTarget:"), item)
		}
		takes := func(key string, code uint16) bool {
			const keyDown = 10
			event := objc.ID(objc.GetClass("NSEvent")).Send(
				objc.RegisterName("keyEventWithType:location:modifierFlags:timestamp:windowNumber:context:characters:charactersIgnoringModifiers:isARepeat:keyCode:"),
				uint(keyDown), nsPoint{}, uint(0), float64(0), 0, objc.ID(0), goToNSString(key), goToNSString(key), false, code,
			)
			return objc.Send[bool](menu, objc.RegisterName("performKeyEquivalent:"), event)
		}
		if !takes("\r", 36) || !takes(" ", 49) || !takes("e", 14) {
			t.Fatal("AppKit does not hand these keys to their items, so there is nothing to adjust")
		}
		showPlainKeysOnly(menu)
		if takes("\r", 36) || takes(" ", 49) {
			t.Error("Return or Space still belongs to one item of the menu")
		}
		if !takes("e", 14) {
			t.Error("another key lost its item")
		}
	})
}

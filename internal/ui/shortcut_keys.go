package ui

import (
	"runtime"
	"strconv"

	"github.com/DeepenLau/OpenPaste/internal/domain"
	mygoui "github.com/egoist/mygo/ui"
)

// panelKeys are the keys a shortcut can hold that a window hears as well as
// the operating system, by their domain.Accelerator name. The recorder takes
// no other key, so what it stores works in the panel and as a global shortcut.
var panelKeys = buildPanelKeys()

var panelKeyNames = invertPanelKeys()

func buildPanelKeys() map[string]mygoui.Key {
	keys := map[string]mygoui.Key{
		"Left": mygoui.KeyLeft, "Right": mygoui.KeyRight, "Up": mygoui.KeyUp, "Down": mygoui.KeyDown,
		"Home": mygoui.KeyHome, "End": mygoui.KeyEnd, "PageUp": mygoui.KeyPageUp, "PageDown": mygoui.KeyPageDown,
		"Enter": mygoui.KeyEnter, "Tab": mygoui.KeyTab, "Space": mygoui.KeySpace, "Escape": mygoui.KeyEscape,
		"Backspace": mygoui.KeyBackspace, "Delete": mygoui.KeyDelete, "Insert": mygoui.KeyInsert,
		"-": mygoui.KeyMinus, "=": mygoui.KeyEqual, "[": mygoui.KeyBracketLeft, "]": mygoui.KeyBracketRight,
		"\\": mygoui.KeyBackslash, ";": mygoui.KeySemicolon, "'": mygoui.KeyQuote, "`": mygoui.KeyBackquote,
		",": mygoui.KeyComma, ".": mygoui.KeyPeriod, "/": mygoui.KeySlash,
	}
	for i := range 26 {
		keys[string(rune('A'+i))] = mygoui.KeyA + mygoui.Key(i)
	}
	for i := range 10 {
		keys[strconv.Itoa(i)] = mygoui.Key0 + mygoui.Key(i)
	}
	for i := range 12 {
		keys["F"+strconv.Itoa(i+1)] = mygoui.KeyF1 + mygoui.Key(i)
	}
	return keys
}

func invertPanelKeys() map[mygoui.Key]string {
	names := make(map[mygoui.Key]string, len(panelKeys))
	for name, key := range panelKeys {
		names[key] = name
	}
	return names
}

var panelModifiers = []struct {
	accel domain.AcceleratorMods
	ui    mygoui.Modifiers
}{
	{domain.AccelSuper, mygoui.Super},
	{domain.AccelCtrl, mygoui.Ctrl},
	{domain.AccelAlt, mygoui.Alt},
	{domain.AccelShift, mygoui.Shift},
}

// parsePanelShortcut turns a stored shortcut into the modifiers and key
// the panel listens for.
func parsePanelShortcut(raw string, fallbackMod mygoui.Modifiers, fallbackKey mygoui.Key) (mygoui.Modifiers, mygoui.Key) {
	acc, err := domain.ParseAccelerator(raw, runtime.GOOS)
	if err != nil {
		return fallbackMod, fallbackKey
	}
	key, ok := panelKeys[acc.Key]
	if !ok {
		return fallbackMod, fallbackKey
	}
	var mods mygoui.Modifiers
	for _, m := range panelModifiers {
		if acc.Mods&m.accel != 0 {
			mods |= m.ui
		}
	}
	return mods, key
}

// acceleratorFromInput reads a key press as a shortcut. It prefers the key
// the layout types and falls back to the key's position, which names the key
// when Shift or Option make it type something else.
func acceleratorFromInput(ev mygoui.InputEvent) (domain.Accelerator, bool) {
	name, ok := panelKeyNames[ev.Key]
	if !ok {
		name, ok = panelKeyNames[ev.PhysicalKey]
	}
	if !ok {
		return domain.Accelerator{}, false
	}
	acc := domain.Accelerator{Key: name}
	for _, m := range panelModifiers {
		if ev.Mods&m.ui != 0 {
			acc.Mods |= m.accel
		}
	}
	return acc, true
}

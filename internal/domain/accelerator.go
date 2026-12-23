package domain

import (
	"errors"
	"strconv"
	"strings"
)

var ErrInvalidAccelerator = errors.New("invalid accelerator")

type AcceleratorMods uint8

const (
	// AccelSuper is Command on macOS and the Windows key elsewhere.
	AccelSuper AcceleratorMods = 1 << iota
	AccelCtrl
	AccelAlt
	AccelShift
)

// Accelerator is a parsed keyboard shortcut. Two spellings of one shortcut
// parse to equal values, so compare them with ==.
type Accelerator struct {
	Mods AcceleratorMods
	// Key is an upper-case letter, a digit, one of -=[]\;',./` or a name of
	// acceleratorKeyNames, F1 to F24 or Num0 to Num9.
	Key string
}

const acceleratorPunctuation = "-=[]\\;',./`"

var acceleratorKeyNames = map[string]string{
	"space": "Space", "tab": "Tab", "enter": "Enter", "return": "Enter",
	"backspace": "Backspace", "delete": "Delete", "del": "Delete",
	"insert": "Insert", "ins": "Insert", "escape": "Escape", "esc": "Escape",
	"up": "Up", "down": "Down", "left": "Left", "right": "Right",
	"home": "Home", "end": "End", "pageup": "PageUp", "pagedown": "PageDown",
	"capslock": "CapsLock", "numlock": "NumLock", "scrolllock": "ScrollLock",
	"printscreen": "PrintScreen",
	"volumeup":    "VolumeUp", "volumedown": "VolumeDown", "volumemute": "VolumeMute",
	"medianexttrack": "MediaNextTrack", "mediaprevioustrack": "MediaPreviousTrack",
	"mediastop": "MediaStop", "mediaplaypause": "MediaPlayPause",
	"numdec": "NumDec", "numadd": "NumAdd", "numsub": "NumSub", "nummult": "NumMult", "numdiv": "NumDiv",
}

// ParseAccelerator reads every spelling a settings file may hold, such as
// "CmdOrCtrl+Left" or "Cmd+Ctrl+V", as the operating system goos takes it.
func ParseAccelerator(raw, goos string) (Accelerator, error) {
	trimmed := strings.TrimSpace(raw)
	parts := strings.Split(trimmed, "+")
	if trimmed == "+" || strings.HasSuffix(trimmed, "++") {
		parts = append(parts[:len(parts)-2], "plus")
	}

	var a Accelerator
	for _, part := range parts[:len(parts)-1] {
		mod, ok := acceleratorMod(strings.ToLower(strings.TrimSpace(part)), goos)
		if !ok {
			return Accelerator{}, ErrInvalidAccelerator
		}
		a.Mods |= mod
	}
	key := strings.ToLower(strings.TrimSpace(parts[len(parts)-1]))
	if key == "plus" {
		// "+" is the = key; macOS shortcuts only take it with Shift.
		if goos == "darwin" {
			a.Mods |= AccelShift
		}
		key = "="
	}
	name, ok := acceleratorKey(key)
	if !ok {
		return Accelerator{}, ErrInvalidAccelerator
	}
	a.Key = name
	return a, nil
}

func acceleratorMod(name, goos string) (AcceleratorMods, bool) {
	switch name {
	case "cmd", "command", "super", "meta", "win":
		return AccelSuper, true
	case "ctrl", "control":
		return AccelCtrl, true
	case "cmdorctrl", "commandorcontrol":
		return PrimaryAcceleratorMod(goos), true
	case "alt", "option", "altgr":
		return AccelAlt, true
	case "shift":
		return AccelShift, true
	}
	return 0, false
}

// PrimaryAcceleratorMod is what "CmdOrCtrl" stands for.
func PrimaryAcceleratorMod(goos string) AcceleratorMods {
	if goos == "darwin" {
		return AccelSuper
	}
	return AccelCtrl
}

func acceleratorKey(name string) (string, bool) {
	if len(name) == 1 {
		ch := name[0]
		if ch >= 'a' && ch <= 'z' || ch >= '0' && ch <= '9' || strings.IndexByte(acceleratorPunctuation, ch) >= 0 {
			return strings.ToUpper(name), true
		}
		return "", false
	}
	if known, ok := acceleratorKeyNames[name]; ok {
		return known, true
	}
	if digits, ok := strings.CutPrefix(name, "num"); ok && len(digits) == 1 && digits[0] >= '0' && digits[0] <= '9' {
		return "Num" + digits, true
	}
	if digits, ok := strings.CutPrefix(name, "f"); ok {
		if n, err := strconv.Atoi(digits); err == nil && n >= 1 && n <= 24 && strconv.Itoa(n) == digits {
			return "F" + digits, true
		}
	}
	return "", false
}

// String is the canonical spelling, the one to store.
func (a Accelerator) String() string {
	var parts []string
	for _, m := range []struct {
		mod  AcceleratorMods
		name string
	}{{AccelSuper, "Cmd"}, {AccelCtrl, "Ctrl"}, {AccelAlt, "Alt"}, {AccelShift, "Shift"}} {
		if a.Mods&m.mod != 0 {
			parts = append(parts, m.name)
		}
	}
	return strings.Join(append(parts, a.Key), "+")
}

// Keycaps returns what is printed on the keys to press, modifiers first, in
// the order goos writes them.
func (a Accelerator) Keycaps(goos string) []string {
	mac := goos == "darwin"
	var caps []string
	for _, m := range []struct {
		mod        AcceleratorMods
		mac, other string
	}{{AccelCtrl, "⌃", "Ctrl"}, {AccelAlt, "⌥", "Alt"}, {AccelShift, "⇧", "Shift"}, {AccelSuper, "⌘", "Win"}} {
		if a.Mods&m.mod == 0 {
			continue
		}
		if mac {
			caps = append(caps, m.mac)
		} else {
			caps = append(caps, m.other)
		}
	}
	key := a.Key
	if printed, ok := keycapNames[key]; ok {
		key = printed
	}
	if printed, ok := macKeycapNames[a.Key]; ok && mac {
		key = printed
	}
	if key == "" {
		return caps
	}
	return append(caps, key)
}

var (
	keycapNames    = map[string]string{"Left": "←", "Right": "→", "Up": "↑", "Down": "↓", "PageUp": "PgUp", "PageDown": "PgDn", "Escape": "Esc"}
	macKeycapNames = map[string]string{"Enter": "↩", "Tab": "⇥", "Backspace": "⌫", "Delete": "⌦"}
)

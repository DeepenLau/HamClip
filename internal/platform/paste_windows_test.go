//go:build windows

package platform

import (
	"runtime"
	"testing"
	"unsafe"
)

func TestWindowsKeyboardInputLayout(t *testing.T) {
	var in keyboardInput
	switch runtime.GOARCH {
	case "amd64", "arm64":
		if got := unsafe.Sizeof(in); got != 40 {
			t.Fatalf("sizeof(keyboardInput) = %d, want 40 on %s", got, runtime.GOARCH)
		}
		if got := unsafe.Offsetof(in.ki); got != 8 {
			t.Fatalf("offsetof(keyboardInput.ki) = %d, want 8 on %s", got, runtime.GOARCH)
		}
		if got := unsafe.Offsetof(in.ki.dwExtraInfo); got != 16 {
			t.Fatalf("offsetof(keybdInput.dwExtraInfo) = %d, want 16 on %s", got, runtime.GOARCH)
		}
	case "386", "arm":
		if got := unsafe.Sizeof(in); got != 28 {
			t.Fatalf("sizeof(keyboardInput) = %d, want 28 on %s", got, runtime.GOARCH)
		}
		if got := unsafe.Offsetof(in.ki); got != 4 {
			t.Fatalf("offsetof(keyboardInput.ki) = %d, want 4 on %s", got, runtime.GOARCH)
		}
	}
}

func TestWindowsHasAccessibilityAlwaysTrue(t *testing.T) {
	if !NewSystem().HasAccessibility() {
		t.Fatal("HasAccessibility() = false on windows, want true")
	}
}

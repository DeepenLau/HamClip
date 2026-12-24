//go:build windows

package platform

import (
	"fmt"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	winInputKeyboard uint32 = 1
	winKeyEventKeyUp uint32 = 0x0002
	winVKControl     uint16 = 0x11
	winVKV           uint16 = 0x56
	winVKShift       uint16 = 0x10
	winVKAlt         uint16 = 0x12
	winVKLeftWin     uint16 = 0x5B
	winVKRightWin    uint16 = 0x5C

	heldKeysTimeout = time.Second
)

type keybdInput struct {
	wVk         uint16
	wScan       uint16
	dwFlags     uint32
	time        uint32
	dwExtraInfo uintptr
}

// keyboardInput matches Win32 INPUT with the KEYBDINPUT union arm, padded to
// the full union size (MOUSEINPUT: 32 bytes on 64-bit, 24 bytes on 32-bit).
// Total struct size is 40 bytes on 64-bit (amd64/arm64) and 28 bytes on 32-bit.
type keyboardInput struct {
	inputType uint32
	ki        keybdInput
	_         [8]byte
}

const expectedKeyboardInputSize = 16 + 3*unsafe.Sizeof(uintptr(0))

var _ [expectedKeyboardInputSize]byte = [unsafe.Sizeof(keyboardInput{})]byte{}

var (
	procSendInput        = user32DLL.NewProc("SendInput")
	procGetAsyncKeyState = user32DLL.NewProc("GetAsyncKeyState")
)

func keyHeld(vk uint16) bool {
	state, _, _ := procGetAsyncKeyState.Call(uintptr(vk))
	return state&0x8000 != 0
}

// WaitForHeldKeys returns once the user has let go of the keys that would
// turn an injected Ctrl+V into another shortcut, or into several of them.
func WaitForHeldKeys() {
	for deadline := time.Now().Add(heldKeysTimeout); time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
		if !keyHeld(winVKV) && !keyHeld(winVKShift) && !keyHeld(winVKAlt) && !keyHeld(winVKLeftWin) && !keyHeld(winVKRightWin) {
			return
		}
	}
}

func (windowsSystem) HasAccessibility() bool {
	return true
}

func (windowsSystem) CanPaste() bool {
	return true
}

func (windowsSystem) RequestAccessibility() bool {
	return false
}

func (windowsSystem) SendPaste() error {
	WaitForHeldKeys()
	inputs := []keyboardInput{
		{inputType: winInputKeyboard, ki: keybdInput{wVk: winVKControl}},
		{inputType: winInputKeyboard, ki: keybdInput{wVk: winVKV}},
		{inputType: winInputKeyboard, ki: keybdInput{wVk: winVKV, dwFlags: winKeyEventKeyUp}},
		{inputType: winInputKeyboard, ki: keybdInput{wVk: winVKControl, dwFlags: winKeyEventKeyUp}},
	}
	if keyHeld(winVKControl) {
		// Releasing a Ctrl the user still holds would turn the next V
		// into a letter.
		inputs = inputs[1:3]
	}

	sent, _, callErr := procSendInput.Call(
		uintptr(len(inputs)),
		uintptr(unsafe.Pointer(&inputs[0])),
		unsafe.Sizeof(inputs[0]),
	)
	if sent != uintptr(len(inputs)) {
		if callErr != nil && callErr != windows.ERROR_SUCCESS {
			return fmt.Errorf("platform: SendInput sent %d/%d events: %w", sent, len(inputs), callErr)
		}
		return fmt.Errorf("platform: SendInput sent %d/%d events", sent, len(inputs))
	}
	return nil
}

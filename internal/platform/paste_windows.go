//go:build windows

package platform

import (
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	winInputKeyboard uint32 = 1
	winKeyEventKeyUp uint32 = 0x0002
	winVKControl     uint16 = 0x11
	winVKV           uint16 = 0x56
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

var procSendInput = user32DLL.NewProc("SendInput")

func (windowsSystem) HasAccessibility() bool {
	return true
}

func (windowsSystem) SendPaste() error {
	inputs := [4]keyboardInput{
		{inputType: winInputKeyboard, ki: keybdInput{wVk: winVKControl}},
		{inputType: winInputKeyboard, ki: keybdInput{wVk: winVKV}},
		{inputType: winInputKeyboard, ki: keybdInput{wVk: winVKV, dwFlags: winKeyEventKeyUp}},
		{inputType: winInputKeyboard, ki: keybdInput{wVk: winVKControl, dwFlags: winKeyEventKeyUp}},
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

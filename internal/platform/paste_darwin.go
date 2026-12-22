//go:build darwin

package platform

import (
	"errors"
	"fmt"
	"sync"

	"github.com/ebitengine/purego"
)

const (
	darwinApplicationServicesPath = "/System/Library/Frameworks/ApplicationServices.framework/ApplicationServices"
	darwinCoreGraphicsPath        = "/System/Library/Frameworks/CoreGraphics.framework/CoreGraphics"
	darwinCoreFoundationPath      = "/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation"

	darwinKeyCodeV           uint16 = 0x09
	darwinCGFlagMaskCommand  uint64 = 1 << 20
	darwinCGAnnotatedSession uint32 = 2
)

var (
	darwinPasteOnce sync.Once
	darwinPasteErr  error

	axIsProcessTrusted         func() bool
	cgEventCreateKeyboardEvent func(source uintptr, virtualKey uint16, keyDown bool) uintptr
	cgEventSetFlags            func(event uintptr, flags uint64)
	cgEventPost                func(tap uint32, event uintptr)
	cfRelease                  func(cf uintptr)
)

func initDarwinPaste() error {
	darwinPasteOnce.Do(func() {
		appServices, err := purego.Dlopen(darwinApplicationServicesPath, purego.RTLD_LAZY|purego.RTLD_GLOBAL)
		if err != nil {
			darwinPasteErr = fmt.Errorf("platform: load ApplicationServices: %w", err)
			return
		}
		coreGraphics, err := purego.Dlopen(darwinCoreGraphicsPath, purego.RTLD_LAZY|purego.RTLD_GLOBAL)
		if err != nil {
			darwinPasteErr = fmt.Errorf("platform: load CoreGraphics: %w", err)
			return
		}
		coreFoundation, err := purego.Dlopen(darwinCoreFoundationPath, purego.RTLD_LAZY|purego.RTLD_GLOBAL)
		if err != nil {
			darwinPasteErr = fmt.Errorf("platform: load CoreFoundation: %w", err)
			return
		}

		purego.RegisterLibFunc(&axIsProcessTrusted, appServices, "AXIsProcessTrusted")
		purego.RegisterLibFunc(&cgEventCreateKeyboardEvent, coreGraphics, "CGEventCreateKeyboardEvent")
		purego.RegisterLibFunc(&cgEventSetFlags, coreGraphics, "CGEventSetFlags")
		purego.RegisterLibFunc(&cgEventPost, coreGraphics, "CGEventPost")
		purego.RegisterLibFunc(&cfRelease, coreFoundation, "CFRelease")
	})
	return darwinPasteErr
}

func (darwinSystem) HasAccessibility() bool {
	if err := initDarwinPaste(); err != nil {
		return false
	}
	return axIsProcessTrusted()
}

func (s darwinSystem) SendPaste() error {
	if err := initDarwinPaste(); err != nil {
		return err
	}
	if !s.HasAccessibility() {
		return ErrAccessibilityDenied
	}

	keyDown := cgEventCreateKeyboardEvent(0, darwinKeyCodeV, true)
	if keyDown == 0 {
		return errors.New("platform: failed to create key-down CGEvent")
	}
	defer cfRelease(keyDown)

	keyUp := cgEventCreateKeyboardEvent(0, darwinKeyCodeV, false)
	if keyUp == 0 {
		return errors.New("platform: failed to create key-up CGEvent")
	}
	defer cfRelease(keyUp)

	cgEventSetFlags(keyDown, darwinCGFlagMaskCommand)
	cgEventSetFlags(keyUp, darwinCGFlagMaskCommand)

	cgEventPost(darwinCGAnnotatedSession, keyDown)
	cgEventPost(darwinCGAnnotatedSession, keyUp)
	return nil
}

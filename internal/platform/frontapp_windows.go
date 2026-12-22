//go:build windows

package platform

import (
	"errors"
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
)

type windowsSystem struct{}

func newPlatformSystem() System {
	return windowsSystem{}
}

var (
	user32DLL                    = windows.NewLazySystemDLL("user32.dll")
	procGetForegroundWindow      = user32DLL.NewProc("GetForegroundWindow")
	procGetWindowThreadProcessID = user32DLL.NewProc("GetWindowThreadProcessId")
)

func (windowsSystem) FrontmostApp() (FrontmostAppInfo, error) {
	hwnd, _, _ := procGetForegroundWindow.Call()
	if hwnd == 0 {
		return FrontmostAppInfo{}, ErrNoFrontmostApp
	}

	var pid uint32
	procGetWindowThreadProcessID.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	if pid == 0 {
		return FrontmostAppInfo{}, ErrNoFrontmostApp
	}

	hProc, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return FrontmostAppInfo{}, fmt.Errorf("platform: open foreground process %d: %w", pid, err)
	}
	defer windows.CloseHandle(hProc)

	exePath, err := queryProcessImagePath(hProc)
	if err != nil {
		return FrontmostAppInfo{}, fmt.Errorf("platform: query process image path %d: %w", pid, err)
	}

	return buildWindowsFrontmostAppInfo(exePath)
}

func queryProcessImagePath(hProc windows.Handle) (string, error) {
	bufLen := uint32(1024)
	for {
		buf := make([]uint16, bufLen)
		size := bufLen
		err := windows.QueryFullProcessImageName(hProc, 0, &buf[0], &size)
		if err == nil {
			return windows.UTF16ToString(buf[:size]), nil
		}
		if errors.Is(err, windows.ERROR_INSUFFICIENT_BUFFER) && bufLen < 32768 {
			bufLen *= 2
			continue
		}
		return "", err
	}
}

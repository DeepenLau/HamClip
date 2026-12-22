//go:build darwin

package platform

import (
	"fmt"
	"runtime"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

const (
	darwinAppKitPath  = "/System/Library/Frameworks/AppKit.framework/AppKit"
	darwinLibObjCPath = "/usr/lib/libobjc.A.dylib"
)

type darwinSystem struct{}

func newPlatformSystem() System {
	return darwinSystem{}
}

var (
	darwinFrontAppOnce sync.Once
	darwinFrontAppErr  error

	selSharedWorkspace      objc.SEL
	selFrontmostApplication objc.SEL
	selBundleIdentifier     objc.SEL
	selLocalizedName        objc.SEL
	selBundleURL            objc.SEL
	selExecutableURL        objc.SEL
	selURLPath              objc.SEL
	selUTF8String           objc.SEL

	darwinSendUTF8String func(obj objc.ID, sel objc.SEL) unsafe.Pointer
	darwinPoolPush       uintptr
	darwinPoolPop        uintptr
)

func initDarwinFrontApp() error {
	darwinFrontAppOnce.Do(func() {
		if _, err := purego.Dlopen(darwinAppKitPath, purego.RTLD_LAZY|purego.RTLD_GLOBAL); err != nil {
			darwinFrontAppErr = fmt.Errorf("platform: load AppKit: %w", err)
			return
		}
		libObjC, err := purego.Dlopen(darwinLibObjCPath, purego.RTLD_LAZY|purego.RTLD_GLOBAL)
		if err != nil {
			darwinFrontAppErr = fmt.Errorf("platform: load libobjc: %w", err)
			return
		}
		msgSend, err := purego.Dlsym(libObjC, "objc_msgSend")
		if err != nil {
			darwinFrontAppErr = fmt.Errorf("platform: resolve objc_msgSend: %w", err)
			return
		}
		purego.RegisterFunc(&darwinSendUTF8String, msgSend)

		darwinPoolPush, _ = purego.Dlsym(libObjC, "objc_autoreleasePoolPush")
		darwinPoolPop, _ = purego.Dlsym(libObjC, "objc_autoreleasePoolPop")

		selSharedWorkspace = objc.RegisterName("sharedWorkspace")
		selFrontmostApplication = objc.RegisterName("frontmostApplication")
		selBundleIdentifier = objc.RegisterName("bundleIdentifier")
		selLocalizedName = objc.RegisterName("localizedName")
		selBundleURL = objc.RegisterName("bundleURL")
		selExecutableURL = objc.RegisterName("executableURL")
		selURLPath = objc.RegisterName("path")
		selUTF8String = objc.RegisterName("UTF8String")
	})
	return darwinFrontAppErr
}

func (darwinSystem) FrontmostApp() (FrontmostAppInfo, error) {
	if err := initDarwinFrontApp(); err != nil {
		return FrontmostAppInfo{}, err
	}

	var info FrontmostAppInfo
	var infoErr error
	withDarwinAutoreleasePool(func() {
		wsClass := objc.GetClass("NSWorkspace")
		if wsClass == 0 {
			infoErr = ErrNoFrontmostApp
			return
		}
		ws := objc.ID(wsClass).Send(selSharedWorkspace)
		if ws == 0 {
			infoErr = ErrNoFrontmostApp
			return
		}
		app := ws.Send(selFrontmostApplication)
		if app == 0 {
			infoErr = ErrNoFrontmostApp
			return
		}

		bundleID := nsStringToGo(app.Send(selBundleIdentifier))
		localizedName := nsStringToGo(app.Send(selLocalizedName))
		appPath := nsURLPathToGo(app.Send(selBundleURL))
		if appPath == "" {
			appPath = nsURLPathToGo(app.Send(selExecutableURL))
		}

		info, infoErr = buildDarwinFrontmostAppInfo(bundleID, localizedName, appPath)
	})
	return info, infoErr
}

func withDarwinAutoreleasePool(fn func()) {
	if darwinPoolPush == 0 || darwinPoolPop == 0 {
		fn()
		return
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	pool, _, _ := purego.SyscallN(darwinPoolPush)
	defer purego.SyscallN(darwinPoolPop, pool)
	fn()
}

func nsURLPathToGo(urlID objc.ID) string {
	if urlID == 0 {
		return ""
	}
	return nsStringToGo(urlID.Send(selURLPath))
}

func nsStringToGo(strID objc.ID) string {
	if strID == 0 {
		return ""
	}
	ptr := darwinSendUTF8String(strID, selUTF8String)
	if ptr == nil {
		return ""
	}
	n := 0
	for *(*byte)(unsafe.Add(ptr, n)) != 0 {
		n++
	}
	return string(unsafe.Slice((*byte)(ptr), n))
}

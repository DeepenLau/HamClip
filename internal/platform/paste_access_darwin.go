//go:build darwin

package platform

import (
	"sync"
	"sync/atomic"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

const (
	darwinIOKitPath = "/System/Library/Frameworks/IOKit.framework/IOKit"

	hidRequestPostEvent uint32 = 0
	hidAccessGranted    uint32 = 0
	hidAccessUnknown    uint32 = 2
)

// darwinPasteAccess answers whether OpenPaste may press ⌘V in other apps.
//
// It asks for sending keys only, which is less than Accessibility and is open
// to sandboxed apps. The answer about that stays what it was when the app
// started, though, while AXIsProcessTrusted follows the switch in System
// Settings. That one must wait until the user was asked: the call alone enters
// the app for Accessibility, and macOS then never shows its prompt.
//
// Since macOS 27.3 the user can allow single apps. Keys sent to any other app
// are dropped without an error, so there the target decides.
type darwinPasteAccess struct {
	// keys is the state of the permission to send keys to every app.
	keys func() uint32
	// askKeys has macOS ask for it, if it has not before.
	askKeys func() bool
	// live is AXIsProcessTrusted.
	live func() bool
	// wasLive is set once live said yes, so that a later no counts.
	wasLive atomic.Bool
	// trusted is nil before macOS 27.3.
	trusted func(target string, prompt bool) bool
	// frontApp is the bundle identifier of the app in front.
	frontApp func() string
}

// everyApp is the target that stands for all apps.
const everyApp = ""

func (p *darwinPasteAccess) allowedEverywhere() bool {
	keys := p.keys()
	var now bool
	switch {
	case p.trusted != nil:
		now = p.trusted(everyApp, false)
	case keys != hidAccessUnknown:
		now = p.live()
	}
	if now {
		p.wasLive.Store(true)
		return true
	}
	return keys == hidAccessGranted && !p.wasLive.Load()
}

func (p *darwinPasteAccess) allowedInFront() bool {
	if p.allowedEverywhere() {
		return true
	}
	if p.trusted == nil {
		return false
	}
	target := p.frontApp()
	return target != "" && p.trusted(target, false)
}

func (p *darwinPasteAccess) request() (prompted bool) {
	unasked := p.keys() == hidAccessUnknown
	p.askKeys()
	if p.trusted == nil {
		return unasked
	}
	// macOS 27.3 has no prompt for sending keys. It has one for an app the
	// user allowed as "Ask First", and nothing tells whether it came up.
	if target := p.frontApp(); target != "" {
		p.trusted(target, true)
	}
	return false
}

var loadDarwinPasteAccess = sync.OnceValues(func() (*darwinPasteAccess, error) {
	if err := initDarwinFrontApp(); err != nil {
		return nil, err
	}
	ioKit, err := purego.Dlopen(darwinIOKitPath, purego.RTLD_LAZY|purego.RTLD_GLOBAL)
	if err != nil {
		return nil, err
	}
	appServices, err := purego.Dlopen(darwinApplicationServicesPath, purego.RTLD_LAZY|purego.RTLD_GLOBAL)
	if err != nil {
		return nil, err
	}
	var checkAccess func(request uint32) uint32
	var requestAccess func(request uint32) bool
	var isProcessTrusted func() bool
	purego.RegisterLibFunc(&isProcessTrusted, appServices, "AXIsProcessTrusted")
	purego.RegisterLibFunc(&checkAccess, ioKit, "IOHIDCheckAccess")
	purego.RegisterLibFunc(&requestAccess, ioKit, "IOHIDRequestAccess")
	return &darwinPasteAccess{
		keys:     func() uint32 { return checkAccess(hidRequestPostEvent) },
		askKeys:  func() bool { return requestAccess(hidRequestPostEvent) },
		live:     isProcessTrusted,
		trusted:  loadDarwinAppTrust(appServices),
		frontApp: darwinFrontBundleID,
	}, nil
})

// loadDarwinAppTrust returns the check for single apps, or nil on a system
// without it.
func loadDarwinAppTrust(appServices uintptr) func(target string, prompt bool) bool {
	constant := func(name string) objc.ID {
		address, err := purego.Dlsym(appServices, name)
		if err != nil || address == 0 {
			return 0
		}
		return **(**objc.ID)(unsafe.Pointer(&address))
	}
	targetKey := constant("kAXTrustedCheckOptionTargetBundleIdentifier")
	allApps := constant("kAXTrustedCheckTargetAllApplications")
	promptKey := constant("kAXTrustedCheckOptionPrompt")
	if targetKey == 0 || allApps == 0 || promptKey == 0 {
		return nil
	}
	var trustedWithOptions func(options objc.ID) bool
	purego.RegisterLibFunc(&trustedWithOptions, appServices, "AXIsProcessTrustedWithOptions")
	return func(target string, prompt bool) (trusted bool) {
		withDarwinAutoreleasePool(func() {
			app := allApps
			if target != everyApp {
				app = goToNSString(target)
			}
			options := objc.ID(objc.GetClass("NSMutableDictionary")).Send(objc.RegisterName("dictionary"))
			set := objc.RegisterName("setObject:forKey:")
			options.Send(set, app, targetKey)
			options.Send(set, objc.ID(objc.GetClass("NSNumber")).Send(objc.RegisterName("numberWithBool:"), prompt), promptKey)
			trusted = trustedWithOptions(options)
		})
		return trusted
	}
}

func darwinFrontBundleID() (id string) {
	withDarwinAutoreleasePool(func() {
		workspace := objc.ID(objc.GetClass("NSWorkspace")).Send(selSharedWorkspace)
		if front := workspace.Send(selFrontmostApplication); front != 0 {
			id = nsStringToGo(front.Send(selBundleIdentifier))
		}
	})
	return id
}

func (darwinSystem) HasAccessibility() bool {
	access, err := loadDarwinPasteAccess()
	return err == nil && access.allowedEverywhere()
}

func (darwinSystem) CanPaste() bool {
	access, err := loadDarwinPasteAccess()
	return err == nil && access.allowedInFront()
}

func (darwinSystem) RequestAccessibility() bool {
	access, err := loadDarwinPasteAccess()
	return err == nil && access.request()
}

// ChoosesPasteTargets reports whether this macOS lets the user allow pasting
// into single apps, and leaves it to them to add OpenPaste to the list.
func ChoosesPasteTargets() bool {
	access, err := loadDarwinPasteAccess()
	return err == nil && access.trusted != nil
}

//go:build darwin

package platform

import (
	"fmt"
	"path/filepath"
	"sync"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

const (
	darwinSecurityPath = "/System/Library/Frameworks/Security.framework/Security"

	// darwinAppGroupEntitlement names the security application group the app
	// is signed with. Its container is readable only by this team's signed
	// apps, which is what keeps the clipboard history private.
	darwinAppGroupEntitlement = "com.apple.security.application-groups"

	// darwinDataDirName is the app's name before HamClip. Installed copies
	// have their history there, so it stays.
	darwinDataDirName = "OpenPaste"
)

var (
	darwinSecTaskOnce sync.Once
	darwinSecTaskErr  error

	secTaskCreateFromSelf          func(allocator uintptr) uintptr
	secTaskCopyValueForEntitlement func(task, entitlement uintptr, outErr *uintptr) uintptr
	cfReleaseEntitlement           func(cf uintptr)
)

func initDarwinSecTask() error {
	darwinSecTaskOnce.Do(func() {
		security, err := purego.Dlopen(darwinSecurityPath, purego.RTLD_LAZY|purego.RTLD_GLOBAL)
		if err != nil {
			darwinSecTaskErr = fmt.Errorf("platform: load Security: %w", err)
			return
		}
		coreFoundation, err := purego.Dlopen(darwinCoreFoundationPath, purego.RTLD_LAZY|purego.RTLD_GLOBAL)
		if err != nil {
			darwinSecTaskErr = fmt.Errorf("platform: load CoreFoundation: %w", err)
			return
		}
		purego.RegisterLibFunc(&secTaskCreateFromSelf, security, "SecTaskCreateFromSelf")
		purego.RegisterLibFunc(&secTaskCopyValueForEntitlement, security, "SecTaskCopyValueForEntitlement")
		purego.RegisterLibFunc(&cfReleaseEntitlement, coreFoundation, "CFRelease")
	})
	return darwinSecTaskErr
}

func protectedDataDir() (string, error) {
	if err := initDarwinFrontApp(); err != nil {
		return "", err
	}
	if err := initDarwinSecTask(); err != nil {
		return "", err
	}

	var dir string
	var dirErr error
	withDarwinAutoreleasePool(func() {
		group := darwinAppGroup()
		if group == "" {
			return
		}
		container := objc.ID(objc.GetClass("NSFileManager")).
			Send(objc.RegisterName("defaultManager")).
			Send(objc.RegisterName("containerURLForSecurityApplicationGroupIdentifier:"), goToNSString(group))
		base := nsURLPathToGo(container)
		if base == "" {
			dirErr = fmt.Errorf("platform: no container for application group %q", group)
			return
		}
		dir = filepath.Join(base, "Library", "Application Support", darwinDataDirName)
	})
	return dir, dirErr
}

// darwinAppGroup reads the first application group out of the running
// process's own signature, which is the only place the group is written down.
// An unsigned or development build carries none.
func darwinAppGroup() string {
	task := secTaskCreateFromSelf(0)
	if task == 0 {
		return ""
	}
	defer cfReleaseEntitlement(task)

	value := secTaskCopyValueForEntitlement(task, uintptr(goToNSString(darwinAppGroupEntitlement)), nil)
	if value == 0 {
		return ""
	}
	defer cfReleaseEntitlement(value)

	groups := objc.ID(value)
	if !objc.Send[bool](groups, objc.RegisterName("isKindOfClass:"), objc.ID(objc.GetClass("NSArray"))) {
		return ""
	}
	if objc.Send[uint](groups, objc.RegisterName("count")) == 0 {
		return ""
	}
	return nsStringToGo(groups.Send(objc.RegisterName("objectAtIndex:"), uint(0)))
}

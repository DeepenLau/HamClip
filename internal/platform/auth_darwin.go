//go:build darwin

package platform

import (
	"context"
	"fmt"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

const (
	darwinLocalAuthenticationPath = "/System/Library/Frameworks/LocalAuthentication.framework/LocalAuthentication"

	// laDeviceOwnerAuthentication accepts Touch ID, Apple Watch or the
	// login password.
	laDeviceOwnerAuthentication = 2
)

var loadLocalAuthentication = sync.OnceValue(func() error {
	if err := initDarwinFrontApp(); err != nil {
		return err
	}
	if _, err := purego.Dlopen(darwinLocalAuthenticationPath, purego.RTLD_LAZY|purego.RTLD_GLOBAL); err != nil {
		return fmt.Errorf("%w: load LocalAuthentication: %w", ErrUnsupported, err)
	}
	return nil
})

// Authenticate asks the system to make sure that the user is at the
// computer. The reason completes the sentence "OpenPaste is trying to …".
// It returns ErrUnsupported when the system has no way to tell, such as an
// account without a password, and takes its dialog away when ctx ends.
func Authenticate(ctx context.Context, reason string) error {
	if err := loadLocalAuthentication(); err != nil {
		return err
	}
	la := objc.ID(objc.GetClass("LAContext")).Send(objc.RegisterName("new"))
	defer la.Send(objc.RegisterName("release"))
	if !objc.Send[bool](la, objc.RegisterName("canEvaluatePolicy:error:"), laDeviceOwnerAuthentication, unsafe.Pointer(nil)) {
		return ErrUnsupported
	}

	answered := make(chan bool, 1)
	reply := objc.NewBlock(func(_ objc.Block, ok bool, _ objc.ID) { answered <- ok })
	defer reply.Release()
	withDarwinAutoreleasePool(func() {
		la.Send(objc.RegisterName("evaluatePolicy:localizedReason:reply:"), laDeviceOwnerAuthentication, goToNSString(reason), reply)
	})

	select {
	case ok := <-answered:
		if !ok {
			return ErrAuthRefused
		}
		return nil
	case <-ctx.Done():
		la.Send(objc.RegisterName("invalidate"))
		<-answered
		return ctx.Err()
	}
}

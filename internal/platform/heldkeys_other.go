//go:build !windows

package platform

// WaitForHeldKeys has nothing to wait for here: the injected paste says which
// modifiers it has.
func WaitForHeldKeys() {}

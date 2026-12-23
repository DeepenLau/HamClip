//go:build !darwin

package platform

// protectedDataDir has nothing to offer: Windows has no folder the system
// keeps other apps out of.
func protectedDataDir() (string, error) { return "", nil }

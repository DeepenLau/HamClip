//go:build !darwin

package platform

// ChoosesPasteTargets is about macOS 27.3 and later.
func ChoosesPasteTargets() bool { return false }

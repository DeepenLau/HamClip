//go:build !darwin

package platform

// AdjustMenus has nothing to do: Windows moves popup menus to fit, and their
// shortcuts are only text.
func AdjustMenus() error { return nil }

//go:build !darwin

package platform

// KeepMenusOnScreen has nothing to do: Windows moves popup menus to fit.
func KeepMenusOnScreen() error { return nil }

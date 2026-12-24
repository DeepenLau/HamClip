//go:build !darwin

package platform

// ServeShortcuts has nothing to serve: only macOS has the Shortcuts app.
func ServeShortcuts(func(request []byte) []byte) error { return nil }

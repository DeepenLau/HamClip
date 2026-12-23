package platform

// ProtectedDataDir returns the data directory the system keeps other apps
// out of, or "" when this build has none: unsigned and development builds on
// macOS, and every other system. The caller then stays with its usual folder.
func ProtectedDataDir() (string, error) {
	return protectedDataDir()
}

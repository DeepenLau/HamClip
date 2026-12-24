//go:build !darwin

package platform

func fileBookmarksNeeded() bool { return false }

func createFileBookmark(string) ([]byte, error) { return nil, ErrUnsupported }

func openFileBookmark([]byte) (func(), []byte, error) { return nil, nil, ErrUnsupported }

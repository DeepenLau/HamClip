//go:build darwin

package platform

import (
	"os"
	"path/filepath"
	"testing"
)

// The test binary is not sandboxed, where bookmarks work without the
// entitlement a sandboxed app needs for them.
func TestFileBookmarkOpensItsFile(t *testing.T) {
	if (FileBookmarks{}).Needed() {
		t.Fatal("the test binary is not sandboxed")
	}
	path := filepath.Join(t.TempDir(), "note.txt")
	if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	data, err := FileBookmarks{}.Create(path)
	if err != nil || len(data) == 0 {
		t.Fatalf("Create = %d bytes, %v", len(data), err)
	}
	release, _, err := FileBookmarks{}.Open(data)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	release()
	release()

	if _, err := (FileBookmarks{}).Create(filepath.Join(t.TempDir(), "missing")); err == nil {
		t.Fatal("a missing file has nothing to bookmark")
	}
	if _, _, err := (FileBookmarks{}).Open([]byte("junk")); err == nil {
		t.Fatal("junk is no bookmark")
	}
}

package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Files handed to another app live outside the data directory, which is this
// app's group container and closed to the app receiving them.
func TestShareExportsLiveOutsideTheDataDir(t *testing.T) {
	cacheDir := t.TempDir()
	dataDir := t.TempDir()

	shareDir := shareExportDir(cacheDir)
	if strings.HasPrefix(shareDir, dataDir+string(filepath.Separator)) {
		t.Fatalf("share exports land inside the data dir: %q", shareDir)
	}

	leftover := filepath.Join(dataDir, "share")
	keeper := filepath.Join(dataDir, "openpaste.sqlite")
	for _, dir := range []string{shareDir, leftover} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatalf("create %s: %v", dir, err)
		}
		if err := os.WriteFile(filepath.Join(dir, "note.txt"), []byte("x"), 0o600); err != nil {
			t.Fatalf("write in %s: %v", dir, err)
		}
	}
	if err := os.WriteFile(keeper, []byte("db"), 0o600); err != nil {
		t.Fatalf("write database: %v", err)
	}

	clearShareExports(shareDir, dataDir)

	for _, dir := range []string{shareDir, leftover} {
		if _, err := os.Stat(dir); !os.IsNotExist(err) {
			t.Fatalf("%s survived the startup cleanup: %v", dir, err)
		}
	}
	if _, err := os.Stat(keeper); err != nil {
		t.Fatalf("startup cleanup touched the database: %v", err)
	}
}

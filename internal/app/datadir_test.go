package app

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/DeepenLau/OpenPaste/internal/storage"
)

func makeDataDir(t *testing.T, dir string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(dir, "blobs", "ab"), 0o700); err != nil {
		t.Fatalf("create blobs dir: %v", err)
	}
	writeFile(t, filepath.Join(dir, storage.DBFileName), "db")
	writeFile(t, filepath.Join(dir, "blobs", "ab", "abcdef"), "blob")
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(data)
}

func TestMoveDataDirMovesEverythingAndRunsTwice(t *testing.T) {
	root := t.TempDir()
	from := filepath.Join(root, "old")
	to := filepath.Join(root, "container", "Application Support", "OpenPaste")
	makeDataDir(t, from)

	for range 2 {
		if err := MoveDataDir(from, to); err != nil {
			t.Fatalf("MoveDataDir failed: %v", err)
		}
	}

	if readFile(t, filepath.Join(to, storage.DBFileName)) != "db" {
		t.Fatal("database did not arrive in the target")
	}
	if readFile(t, filepath.Join(to, "blobs", "ab", "abcdef")) != "blob" {
		t.Fatal("blobs did not arrive in the target")
	}
	if _, err := os.Stat(from); !os.IsNotExist(err) {
		t.Fatalf("source still exists: %v", err)
	}
}

func TestMoveDataDirKeepsBothWhenTargetIsInUse(t *testing.T) {
	root := t.TempDir()
	from := filepath.Join(root, "old")
	to := filepath.Join(root, "new")
	makeDataDir(t, from)
	makeDataDir(t, to)
	writeFile(t, filepath.Join(to, storage.DBFileName), "target db")

	if err := MoveDataDir(from, to); err != nil {
		t.Fatalf("MoveDataDir failed: %v", err)
	}

	if got := readFile(t, filepath.Join(to, storage.DBFileName)); got != "target db" {
		t.Fatalf("target database was overwritten: %q", got)
	}
	if got := readFile(t, filepath.Join(from, storage.DBFileName)); got != "db" {
		t.Fatalf("source database was touched: %q", got)
	}
}

func TestMoveDataDirReplacesEmptyTargetDir(t *testing.T) {
	root := t.TempDir()
	from := filepath.Join(root, "old")
	to := filepath.Join(root, "new")
	makeDataDir(t, from)
	if err := os.MkdirAll(to, 0o700); err != nil {
		t.Fatalf("create target: %v", err)
	}

	if err := MoveDataDir(from, to); err != nil {
		t.Fatalf("MoveDataDir failed: %v", err)
	}
	if readFile(t, filepath.Join(to, storage.DBFileName)) != "db" {
		t.Fatal("database did not arrive in the target")
	}
}

func TestMoveDataDirDoesNothingWithoutSource(t *testing.T) {
	root := t.TempDir()
	from := filepath.Join(root, "old")
	to := filepath.Join(root, "new")

	if err := MoveDataDir(from, to); err != nil {
		t.Fatalf("MoveDataDir failed: %v", err)
	}
	if _, err := os.Stat(to); !os.IsNotExist(err) {
		t.Fatalf("target was created: %v", err)
	}
}

func TestMoveDataDirRefusesNonEmptyTargetWithoutDatabase(t *testing.T) {
	root := t.TempDir()
	from := filepath.Join(root, "old")
	to := filepath.Join(root, "new")
	makeDataDir(t, from)
	if err := os.MkdirAll(to, 0o700); err != nil {
		t.Fatalf("create target: %v", err)
	}
	writeFile(t, filepath.Join(to, "something-else"), "stranger")

	if err := MoveDataDir(from, to); err == nil {
		t.Fatal("MoveDataDir accepted a target that holds other files")
	}
	if got := readFile(t, filepath.Join(from, storage.DBFileName)); got != "db" {
		t.Fatalf("source database was touched: %q", got)
	}
	if got := readFile(t, filepath.Join(to, "something-else")); got != "stranger" {
		t.Fatalf("target content was touched: %q", got)
	}
}

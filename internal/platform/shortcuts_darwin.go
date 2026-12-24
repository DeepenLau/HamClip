//go:build darwin

package platform

import (
	"fmt"
	"os"
	"path/filepath"
	"unsafe"

	"github.com/ebitengine/purego"
)

// ServeShortcuts lets the actions in the Shortcuts app call handle, on
// threads of the system. A build without the library that declares them has
// none, which is not an error.
func ServeShortcuts(handle func(request []byte) []byte) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	path := filepath.Join(filepath.Dir(exe), "..", "Frameworks", "OpenPasteShortcuts.dylib")
	if _, err := os.Stat(path); err != nil {
		return nil
	}
	lib, err := purego.Dlopen(path, purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		return fmt.Errorf("platform: load shortcuts: %w", err)
	}
	libSystem, err := purego.Dlopen("/usr/lib/libSystem.B.dylib", purego.RTLD_LAZY)
	if err != nil {
		return fmt.Errorf("platform: load libSystem: %w", err)
	}
	var setHandler func(uintptr)
	purego.RegisterLibFunc(&setHandler, lib, "openpaste_set_shortcuts_handler")
	// The library frees the answer, so malloc has to make it.
	var strdup func(*byte) uintptr
	purego.RegisterLibFunc(&strdup, libSystem, "strdup")
	setHandler(purego.NewCallback(func(request *byte) uintptr {
		answer := append(handle(cBytes(request)), 0)
		return strdup(&answer[0])
	}))
	return nil
}

func cBytes(p *byte) []byte {
	n := 0
	for *(*byte)(unsafe.Add(unsafe.Pointer(p), n)) != 0 {
		n++
	}
	return append([]byte(nil), unsafe.Slice(p, n)...)
}

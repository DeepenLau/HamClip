//go:build e2e && darwin

package main

import (
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/DeepenLau/OpenPaste/internal/platform"
)

// The sandboxed test app starts with OPENPASTE_SPIKE_SETTINGS as its settings,
// so that it never takes the shortcuts of an installed OpenPaste.
func init() {
	settings := os.Getenv("OPENPASTE_SPIKE_SETTINGS")
	if settings == "" {
		return
	}
	dir, err := platform.ProtectedDataDir()
	if override := os.Getenv("OPENPASTE_DATA_DIR"); override != "" {
		dir, err = override, nil
	}
	home, _ := os.UserHomeDir()
	log.Printf("spike: tmp=%s home=%s data=%s err=%v accessibility=%v", os.TempDir(), home, dir, err, platform.NewSystem().HasAccessibility())
	if err != nil || dir == "" {
		log.Fatal("spike: no protected data folder")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		log.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "settings.json"), []byte(settings), 0o600); err != nil {
		log.Fatal(err)
	}
	if saved, err := os.ReadFile(filepath.Join(dir, "settings.json")); err == nil {
		log.Printf("spike: settings written, %d bytes", len(saved))
	}
	go func() {
		for !platform.NewSystem().HasAccessibility() {
			time.Sleep(time.Second)
		}
		log.Print("spike: accessibility granted")
	}()
	if file := os.Getenv("OPENPASTE_SPIKE_READ"); file != "" {
		_, err := os.ReadFile(file)
		log.Printf("spike: read a file at launch: %v", err)
		go func() {
			for err != nil {
				time.Sleep(200 * time.Millisecond)
				_, err = os.ReadFile(file)
			}
			log.Print("spike: the file is readable")
		}()
	}
}

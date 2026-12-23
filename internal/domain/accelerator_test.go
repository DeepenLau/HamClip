package domain

import (
	"slices"
	"testing"
)

func TestParseAcceleratorSpellings(t *testing.T) {
	tests := []struct {
		raw, goos string
		want      Accelerator
	}{
		{"CmdOrCtrl+Left", "darwin", Accelerator{AccelSuper, "Left"}},
		{"CmdOrCtrl+Left", "windows", Accelerator{AccelCtrl, "Left"}},
		{"CommandOrControl+Shift+z", "windows", Accelerator{AccelCtrl | AccelShift, "Z"}},
		{"Cmd+Ctrl+V", "darwin", Accelerator{AccelSuper | AccelCtrl, "V"}},
		{" option + command + i ", "darwin", Accelerator{AccelAlt | AccelSuper, "I"}},
		{"Win+Shift+1", "windows", Accelerator{AccelSuper | AccelShift, "1"}},
		{"F5", "darwin", Accelerator{0, "F5"}},
		{"Ctrl+f24", "windows", Accelerator{AccelCtrl, "F24"}},
		{"Cmd+[", "darwin", Accelerator{AccelSuper, "["}},
		{"Shift+Return", "darwin", Accelerator{AccelShift, "Enter"}},
		{"Ctrl+Esc", "windows", Accelerator{AccelCtrl, "Escape"}},
		{"Ctrl+Num5", "windows", Accelerator{AccelCtrl, "Num5"}},
		{"Cmd++", "darwin", Accelerator{AccelSuper | AccelShift, "="}},
		{"Ctrl+Plus", "windows", Accelerator{AccelCtrl, "="}},
		{"MediaPlayPause", "darwin", Accelerator{0, "MediaPlayPause"}},
	}
	for _, tt := range tests {
		got, err := ParseAccelerator(tt.raw, tt.goos)
		if err != nil || got != tt.want {
			t.Errorf("ParseAccelerator(%q, %s) = %+v, %v; want %+v", tt.raw, tt.goos, got, err, tt.want)
			continue
		}
		again, err := ParseAccelerator(got.String(), tt.goos)
		if err != nil || again != got {
			t.Errorf("%q is stored as %q, which reads back as %+v, %v", tt.raw, got.String(), again, err)
		}
	}
	for _, raw := range []string{"", "  ", "Cmd+", "Hyper+A", "Cmd+A+B", "Cmd+F25", "Cmd+F05", "Cmd+Foo", "Cmd++A", "Cmd+é", "Shift"} {
		if got, err := ParseAccelerator(raw, "darwin"); err == nil {
			t.Errorf("ParseAccelerator(%q) = %+v, want an error", raw, got)
		}
	}
}

func TestAcceleratorEqualityIgnoresSpelling(t *testing.T) {
	parse := func(raw, goos string) Accelerator {
		t.Helper()
		a, err := ParseAccelerator(raw, goos)
		if err != nil {
			t.Fatalf("ParseAccelerator(%q): %v", raw, err)
		}
		return a
	}
	if parse("CmdOrCtrl+Shift+v", "darwin") != parse("Shift+Command+V", "darwin") {
		t.Error("the same shortcut spelled two ways differs on macOS")
	}
	if parse("CmdOrCtrl+V", "windows") != parse("Control+v", "windows") {
		t.Error("the same shortcut spelled two ways differs on Windows")
	}
	if parse("CmdOrCtrl+V", "windows") == parse("Cmd+V", "windows") {
		t.Error("Ctrl+V and Win+V are equal on Windows")
	}
}

func TestAcceleratorKeycaps(t *testing.T) {
	tests := []struct {
		raw, goos string
		want      []string
	}{
		{"Cmd+Ctrl+V", "darwin", []string{"⌃", "⌘", "V"}},
		{"Cmd+Shift+Alt+Ctrl+Left", "darwin", []string{"⌃", "⌥", "⇧", "⌘", "←"}},
		{"Shift+Enter", "darwin", []string{"⇧", "↩"}},
		{"Super+Shift+Alt+Ctrl+Right", "windows", []string{"Ctrl", "Alt", "Shift", "Win", "→"}},
		{"Shift+Enter", "windows", []string{"Shift", "Enter"}},
		{"F5", "windows", []string{"F5"}},
	}
	for _, tt := range tests {
		a, err := ParseAccelerator(tt.raw, tt.goos)
		if err != nil {
			t.Fatalf("ParseAccelerator(%q): %v", tt.raw, err)
		}
		if got := a.Keycaps(tt.goos); !slices.Equal(got, tt.want) {
			t.Errorf("%q on %s prints %v, want %v", tt.raw, tt.goos, got, tt.want)
		}
	}
	if got, want := (Accelerator{Mods: AccelCtrl | AccelSuper}).Keycaps("darwin"), []string{"⌃", "⌘"}; !slices.Equal(got, want) {
		t.Errorf("modifiers without a key print %q, want %q", got, want)
	}
}

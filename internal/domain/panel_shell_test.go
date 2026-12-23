package domain

import "testing"

func TestComputeBottomPanelBounds(t *testing.T) {
	tests := []struct {
		name          string
		workArea      Rect
		desiredHeight int
		want          Rect
	}{
		{
			name:          "normal display anchors bottom with desired height",
			workArea:      Rect{X: 0, Y: 25, Width: 1920, Height: 1055},
			desiredHeight: DefaultPanelHeight,
			want:          Rect{X: 8, Y: 732, Width: 1904, Height: 340},
		},
		{
			name:          "ultrawide external display preserves non-zero origin",
			workArea:      Rect{X: -2560, Y: 100, Width: 3440, Height: 1400},
			desiredHeight: 420,
			want:          Rect{X: -2552, Y: 1072, Width: 3424, Height: 420},
		},
		{
			name:          "desired height below minimum clamps up to minimum",
			workArea:      Rect{X: 0, Y: 0, Width: 1440, Height: 900},
			desiredHeight: 120,
			want:          Rect{X: 8, Y: 632, Width: 1424, Height: 260},
		},
		{
			name:          "desired height above 65 percent cap clamps down",
			workArea:      Rect{X: 0, Y: 0, Width: 1440, Height: 900},
			desiredHeight: 800,
			want:          Rect{X: 8, Y: 307, Width: 1424, Height: 585},
		},
		{
			name:          "tiny display shorter than minimum never exceeds work area height",
			workArea:      Rect{X: 10, Y: 20, Width: 800, Height: 200},
			desiredHeight: DefaultPanelHeight,
			want:          Rect{X: 18, Y: 20, Width: 784, Height: 192},
		},
		{
			name:          "display too small for the inset drops it",
			workArea:      Rect{X: 0, Y: 0, Width: 30, Height: 30},
			desiredHeight: DefaultPanelHeight,
			want:          Rect{X: 0, Y: 0, Width: 30, Height: 30},
		},
		{
			name:          "empty width falls back to default width",
			workArea:      Rect{X: 0, Y: 0, Width: 0, Height: 800},
			desiredHeight: DefaultPanelHeight,
			want:          Rect{X: 0, Y: 460, Width: 1280, Height: 340},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ComputeBottomPanelBounds(tt.workArea, tt.desiredHeight)
			if got != tt.want {
				t.Fatalf("ComputeBottomPanelBounds(%+v, %d) = %+v, want %+v", tt.workArea, tt.desiredHeight, got, tt.want)
			}
		})
	}
}

func TestReduceShell(t *testing.T) {
	t.Run("toggle opens hidden panel and closes visible panel", func(t *testing.T) {
		d1 := ReduceShell(ShellState{}, EventToggle)
		if d1.Action != ActionShowPanel || !d1.Next.Visible {
			t.Fatalf("first toggle = %+v, want show+visible", d1)
		}

		d2 := ReduceShell(d1.Next, EventToggle)
		if d2.Action != ActionHidePanel || d2.Next.Visible {
			t.Fatalf("second toggle = %+v, want hide+hidden", d2)
		}
	})

	t.Run("hide is no-op when already hidden", func(t *testing.T) {
		d := ReduceShell(ShellState{Visible: false}, EventHide)
		if d.Action != ActionNone || d.Next.Visible {
			t.Fatalf("hide while hidden = %+v, want ActionNone", d)
		}
	})

	t.Run("window close prevents close and hides while not quitting", func(t *testing.T) {
		d := ReduceShell(ShellState{Visible: true, Quitting: false}, EventWindowCloseRequested)
		if d.Action != ActionPreventCloseAndHide || d.Next.Visible || d.Next.Quitting {
			t.Fatalf("close while running = %+v, want prevent-close-and-hide", d)
		}
	})

	t.Run("before quit allows window close and quit canceled restores running state", func(t *testing.T) {
		q := ReduceShell(ShellState{Visible: true}, EventBeforeQuit)
		if q.Action != ActionNone || !q.Next.Quitting {
			t.Fatalf("before quit = %+v, want quitting state", q)
		}

		closeWhileQuitting := ReduceShell(q.Next, EventWindowCloseRequested)
		if closeWhileQuitting.Action != ActionAllowClose || closeWhileQuitting.Next.Visible {
			t.Fatalf("close while quitting = %+v, want allow close", closeWhileQuitting)
		}

		canceled := ReduceShell(q.Next, EventQuitCanceled)
		if canceled.Action != ActionNone || canceled.Next.Quitting {
			t.Fatalf("quit canceled = %+v, want quitting cleared", canceled)
		}

		closeAfterCancel := ReduceShell(canceled.Next, EventWindowCloseRequested)
		if closeAfterCancel.Action != ActionPreventCloseAndHide {
			t.Fatalf("close after quit cancel = %+v, want prevent-close-and-hide", closeAfterCancel)
		}
	})
}

func TestShortcutDisplayLabel(t *testing.T) {
	if got := ShortcutDisplayLabel("darwin"); got != "⌃⌘V" {
		t.Fatalf("ShortcutDisplayLabel(darwin) = %q, want %q", got, "⌃⌘V")
	}
	if got := ShortcutDisplayLabel("windows"); got != "Ctrl+Shift+V" {
		t.Fatalf("ShortcutDisplayLabel(windows) = %q, want %q", got, "Ctrl+Shift+V")
	}
}

func TestDefaultToggleShortcut(t *testing.T) {
	if got := defaultToggleShortcut("darwin"); got != "Cmd+Ctrl+V" {
		t.Fatalf("darwin = %q", got)
	}
	if got := defaultToggleShortcut("windows"); got != "CmdOrCtrl+Shift+V" {
		t.Fatalf("windows = %q", got)
	}
}

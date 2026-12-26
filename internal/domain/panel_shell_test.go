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

func TestComputeVerticalPanelBounds(t *testing.T) {
	work := Rect{X: 0, Y: 25, Width: 1440, Height: 875}
	tests := []struct {
		name     string
		workArea Rect
		anchor   Rect
		w, h     int
		want     Rect
	}{
		{
			name:     "places to the right of a text caret",
			workArea: work,
			anchor:   Rect{X: 300, Y: 200, Width: 1, Height: 20},
			w:        DefaultVerticalPanelWidth,
			h:        DefaultVerticalPanelHeight,
			want:     Rect{X: 313, Y: 192, Width: 360, Height: 500},
		},
		{
			name:     "flips to the left when caret is near right edge",
			workArea: work,
			anchor:   Rect{X: 1200, Y: 200, Width: 1, Height: 20},
			w:        DefaultVerticalPanelWidth,
			h:        DefaultVerticalPanelHeight,
			want:     Rect{X: 828, Y: 192, Width: 360, Height: 500},
		},
		{
			name:     "clamps vertically inside work area when caret is near bottom",
			workArea: work,
			anchor:   Rect{X: 300, Y: 820, Width: 2, Height: 20},
			w:        DefaultVerticalPanelWidth,
			h:        DefaultVerticalPanelHeight,
			want:     Rect{X: 314, Y: 392, Width: 360, Height: 500},
		},
		{
			name:     "mouse pointer fallback with zero size anchor",
			workArea: work,
			anchor:   Rect{X: 500, Y: 100},
			w:        DefaultVerticalPanelWidth,
			h:        DefaultVerticalPanelHeight,
			want:     Rect{X: 512, Y: 92, Width: 360, Height: 500},
		},
		{
			name:     "multi-monitor negative origin display flips left near right edge",
			workArea: Rect{X: -1920, Y: 0, Width: 1920, Height: 1040},
			anchor:   Rect{X: -200, Y: 240, Width: 1, Height: 18},
			w:        DefaultVerticalPanelWidth,
			h:        DefaultVerticalPanelHeight,
			want:     Rect{X: -572, Y: 232, Width: 360, Height: 500},
		},
		{
			name:     "anchor left of work area clamps inside left edge",
			workArea: work,
			anchor:   Rect{X: -40, Y: 10, Width: 1, Height: 18},
			w:        DefaultVerticalPanelWidth,
			h:        DefaultVerticalPanelHeight,
			want:     Rect{X: 8, Y: 33, Width: 360, Height: 500},
		},
		{
			name:     "wide selection with no side room places below",
			workArea: work,
			anchor:   Rect{X: 100, Y: 100, Width: 1200, Height: 24},
			w:        DefaultVerticalPanelWidth,
			h:        DefaultVerticalPanelHeight,
			want:     Rect{X: 100, Y: 136, Width: 360, Height: 500},
		},
		{
			name:     "small display shrinks panel to fit",
			workArea: Rect{X: 0, Y: 0, Width: 320, Height: 400},
			anchor:   Rect{X: 160, Y: 200, Width: 1, Height: 18},
			w:        DefaultVerticalPanelWidth,
			h:        DefaultVerticalPanelHeight,
			want:     Rect{X: 8, Y: 8, Width: 304, Height: 384},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ComputeVerticalPanelBounds(tt.workArea, tt.anchor, tt.w, tt.h)
			if got != tt.want {
				t.Fatalf("ComputeVerticalPanelBounds = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestVerticalPanelBoundsForEachMode(t *testing.T) {
	work := Rect{X: 0, Y: 25, Width: 1440, Height: 875}
	caret := func(x int) Rect { return Rect{X: x, Y: 200, Width: 1, Height: 20} }
	for _, tc := range []struct {
		name          string
		mode          PanelMode
		width, height int
		inline        bool
	}{
		{"cards", PanelModeVerticalCards, 360, 500, false},
		{"split", PanelModeVerticalSplit, 560, 450, true},
		{"accordion", PanelModeVerticalAccordion, 316, 472, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			spec := tc.mode.Spec()
			if !tc.mode.IsVertical() || spec.HasInlinePreview != tc.inline {
				t.Fatalf("spec = %+v", spec)
			}
			for _, place := range []struct {
				name           string
				workArea, near Rect
				want           Rect
			}{
				{"right of the caret", work, caret(300), Rect{313, 192, tc.width, tc.height}},
				{"left near the right edge", work, caret(1300), Rect{1288 - tc.width, 192, tc.width, tc.height}},
				{"shrunk to a small display", Rect{0, 0, 280, 300}, caret(100), Rect{8, 8, 264, 284}},
			} {
				if got := ComputeVerticalPanelBoundsForMode(place.workArea, place.near, tc.mode); got != place.want {
					t.Errorf("%s: %+v, want %+v", place.name, got, place.want)
				}
			}
		})
	}
	if spec := PanelModeHorizontal.Spec(); PanelModeHorizontal.IsVertical() ||
		spec.DefaultWidth != DefaultPanelWidth || spec.DefaultHeight != DefaultPanelHeight || spec.MinHeight != MinPanelHeight {
		t.Errorf("horizontal spec = %+v", spec)
	}
}

func TestCaretValidation(t *testing.T) {
	displays := []Rect{{X: 0, Y: 0, Width: 1440, Height: 900}}
	if !CaretNearDisplays(Rect{X: 200, Y: 300, Width: 0, Height: 18}, displays) {
		t.Fatal("zero-width caret with valid height on display should be valid")
	}
	if CaretNearDisplays(Rect{X: 0, Y: 0, Width: 0, Height: 18}, displays) {
		t.Fatal("degenerate (0,0,0,h) rect should be rejected")
	}
	if CaretNearDisplays(Rect{X: 200, Y: 300, Width: 1, Height: 0}, displays) {
		t.Fatal("zero-height caret should be rejected")
	}
	if CaretNearDisplays(Rect{X: 200, Y: 300, Width: 600, Height: 500}, displays) {
		t.Fatal("whole-window height should be rejected")
	}
	if CaretNearDisplays(Rect{X: 3000, Y: 300, Width: 1, Height: 18}, displays) {
		t.Fatal("off-screen caret should be rejected")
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
	if got := ShortcutDisplayLabel("darwin"); got != "⇧⌘V" {
		t.Fatalf("ShortcutDisplayLabel(darwin) = %q, want %q", got, "⇧⌘V")
	}
	if got := ShortcutDisplayLabel("windows"); got != "Ctrl+Shift+V" {
		t.Fatalf("ShortcutDisplayLabel(windows) = %q, want %q", got, "Ctrl+Shift+V")
	}
}

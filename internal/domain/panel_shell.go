package domain

import "runtime"

const (
	DefaultPanelWidth   = 1280
	DefaultPanelHeight  = 340
	MinPanelHeight      = 260
	MaxPanelHeightRatio = 0.65
	// PanelEdgeInset is the gap the floating panel keeps from the work
	// area's left, right and bottom edges.
	PanelEdgeInset = 8
)

var DefaultToggleShortcut = defaultToggleShortcut(runtime.GOOS)

// TODO(release): restore "CmdOrCtrl+Shift+V" on macOS.
func defaultToggleShortcut(goos string) string {
	if goos == "darwin" {
		return "Cmd+Ctrl+V"
	}
	return "CmdOrCtrl+Shift+V"
}

type Rect struct {
	X      int
	Y      int
	Width  int
	Height int
}

func ComputeBottomPanelBounds(workArea Rect, desiredHeight int) Rect {
	inset := PanelEdgeInset
	if workArea.Width <= 4*inset || workArea.Height <= 4*inset {
		inset = 0
	}

	width := workArea.Width - 2*inset
	if workArea.Width <= 0 {
		width = DefaultPanelWidth
	}

	height := desiredHeight
	if height < MinPanelHeight {
		height = MinPanelHeight
	}

	if workArea.Height > 0 {
		maxHeight := max(MinPanelHeight, int(float64(workArea.Height)*MaxPanelHeightRatio))
		if height > maxHeight {
			height = maxHeight
		}
		if height > workArea.Height-inset {
			height = workArea.Height - inset
		}
		return Rect{
			X:      workArea.X + inset,
			Y:      workArea.Y + workArea.Height - height - inset,
			Width:  width,
			Height: height,
		}
	}

	return Rect{
		X:      workArea.X + inset,
		Y:      workArea.Y,
		Width:  width,
		Height: height,
	}
}

type ShellState struct {
	Visible  bool
	Quitting bool
}

type ShellEvent int

const (
	EventToggle ShellEvent = iota
	EventShow
	EventHide
	EventWindowCloseRequested
	EventBeforeQuit
	EventQuitCanceled
)

type ShellAction int

const (
	ActionNone ShellAction = iota
	ActionShowPanel
	ActionHidePanel
	ActionPreventCloseAndHide
	ActionAllowClose
)

type ShellDecision struct {
	Next   ShellState
	Action ShellAction
}

func ReduceShell(state ShellState, event ShellEvent) ShellDecision {
	switch event {
	case EventToggle:
		if state.Quitting {
			return ShellDecision{Next: state, Action: ActionNone}
		}
		if state.Visible {
			state.Visible = false
			return ShellDecision{Next: state, Action: ActionHidePanel}
		}
		state.Visible = true
		return ShellDecision{Next: state, Action: ActionShowPanel}

	case EventShow:
		if state.Quitting {
			return ShellDecision{Next: state, Action: ActionNone}
		}
		state.Visible = true
		return ShellDecision{Next: state, Action: ActionShowPanel}

	case EventHide:
		if !state.Visible {
			return ShellDecision{Next: state, Action: ActionNone}
		}
		state.Visible = false
		return ShellDecision{Next: state, Action: ActionHidePanel}

	case EventWindowCloseRequested:
		state.Visible = false
		if state.Quitting {
			return ShellDecision{Next: state, Action: ActionAllowClose}
		}
		return ShellDecision{Next: state, Action: ActionPreventCloseAndHide}

	case EventBeforeQuit:
		state.Quitting = true
		return ShellDecision{Next: state, Action: ActionNone}

	case EventQuitCanceled:
		state.Quitting = false
		return ShellDecision{Next: state, Action: ActionNone}

	default:
		return ShellDecision{Next: state, Action: ActionNone}
	}
}

func ShortcutDisplayLabel(goos string) string {
	if goos == "darwin" {
		return "⌃⌘V"
	}
	return "Ctrl+Shift+V"
}

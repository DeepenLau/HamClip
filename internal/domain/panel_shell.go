package domain

const (
	DefaultPanelWidth   = 1280
	DefaultPanelHeight  = 340
	MinPanelHeight      = 260
	MaxPanelHeightRatio = 0.65
	// PanelEdgeInset is the gap the floating panel keeps from the work
	// area's left, right and bottom edges.
	PanelEdgeInset = 8

	DefaultVerticalPanelWidth  = 360
	DefaultVerticalPanelHeight = 500
	MinVerticalPanelWidth      = 320
	MinVerticalPanelHeight     = 320
	// VerticalAnchorGap keeps the vertical panel clear of the text caret or
	// pointer it opens beside.
	VerticalAnchorGap = 12
	// VerticalCaretAlignOffset nudges the vertical panel slightly above the
	// caret line so the search bar and first clips align naturally with eye
	// level.
	VerticalCaretAlignOffset = 8
	// MaxCaretHeight filters out bogus whole-window rectangles returned by
	// apps that do not expose a real caret range.
	MaxCaretHeight = 240

	DefaultToggleShortcut = "CmdOrCtrl+Shift+V"
)

// PanelMode is one of the shapes the clipboard panel takes.
type PanelMode uint8

const (
	PanelModeHorizontal PanelMode = iota
	PanelModeVerticalCards
	PanelModeVerticalSplit
	PanelModeVerticalAccordion
)

// PanelModeSpec is what sets one panel mode's window apart from another's.
type PanelModeSpec struct {
	// Vertical panels open beside the text caret; the others dock to the
	// bottom of the screen.
	Vertical      bool
	DefaultWidth  int
	DefaultHeight int
	MinWidth      int
	MinHeight     int
	// HasInlinePreview marks a mode that shows the focused clip in full
	// inside the panel.
	HasInlinePreview bool
}

var panelModeSpecs = [...]PanelModeSpec{
	PanelModeHorizontal: {
		DefaultWidth: DefaultPanelWidth, DefaultHeight: DefaultPanelHeight,
		MinWidth: DefaultPanelWidth, MinHeight: MinPanelHeight,
	},
	PanelModeVerticalCards: {
		Vertical:     true,
		DefaultWidth: DefaultVerticalPanelWidth, DefaultHeight: DefaultVerticalPanelHeight,
		MinWidth: MinVerticalPanelWidth, MinHeight: MinVerticalPanelHeight,
	},
	PanelModeVerticalSplit: {
		Vertical:     true,
		DefaultWidth: 560, DefaultHeight: 450,
		MinWidth: 460, MinHeight: 340,
		HasInlinePreview: true,
	},
	PanelModeVerticalAccordion: {
		Vertical:     true,
		DefaultWidth: 316, DefaultHeight: 472,
		MinWidth: 288, MinHeight: 320,
	},
}

func (m PanelMode) Spec() PanelModeSpec {
	return panelModeSpecs[m]
}

func (m PanelMode) IsVertical() bool {
	return m.Spec().Vertical
}

type Point struct {
	X int
	Y int
}

type Rect struct {
	X      int
	Y      int
	Width  int
	Height int
}

func (r Rect) Center() Point {
	return Point{
		X: r.X + r.Width/2,
		Y: r.Y + r.Height/2,
	}
}

// IsValidCaretRect reports whether r looks like a real text caret or active
// selection rectangle rather than a zeroed or whole-window fallback.
func IsValidCaretRect(r Rect) bool {
	if r.Width < 0 || r.Height < 4 || r.Height > MaxCaretHeight {
		return false
	}
	if r.X == 0 && r.Y == 0 && r.Width == 0 {
		return false
	}
	return true
}

// CaretNearDisplays reports whether caret lies within (or just beside) at
// least one connected display.
func CaretNearDisplays(caret Rect, displays []Rect) bool {
	if !IsValidCaretRect(caret) {
		return false
	}
	if len(displays) == 0 {
		return true
	}
	const slop = 24
	cx, cy := caret.X+caret.Width/2, caret.Y+caret.Height/2
	for _, d := range displays {
		if d.Width <= 0 || d.Height <= 0 {
			continue
		}
		if cx >= d.X-slop && cx <= d.X+d.Width+slop &&
			cy >= d.Y-slop && cy <= d.Y+d.Height+slop {
			return true
		}
	}
	return false
}

// ComputeVerticalPanelBoundsForMode places a panel of the given vertical mode
// beside anchor at the mode's default size.
func ComputeVerticalPanelBoundsForMode(workArea, anchor Rect, mode PanelMode) Rect {
	spec := mode.Spec()
	return computeVerticalBounds(workArea, anchor, spec.DefaultWidth, spec.DefaultHeight, spec)
}

// ComputeVerticalPanelBounds places a card-stream panel of the desired size
// beside anchor.
func ComputeVerticalPanelBounds(workArea Rect, anchor Rect, desiredWidth, desiredHeight int) Rect {
	return computeVerticalBounds(workArea, anchor, desiredWidth, desiredHeight, PanelModeVerticalCards.Spec())
}

// computeVerticalBounds prefers the right side of anchor so text already typed
// to the left of a caret stays visible, flips to the left when the right side
// runs out of room, and clamps within workArea. A work area smaller than the
// mode's minimum size wins over that minimum.
func computeVerticalBounds(workArea, anchor Rect, desiredWidth, desiredHeight int, spec PanelModeSpec) Rect {
	inset := PanelEdgeInset
	if workArea.Width <= 4*inset || workArea.Height <= 4*inset {
		inset = 0
	}

	width := desiredWidth
	if width <= 0 {
		width = spec.DefaultWidth
	}
	width = max(width, spec.MinWidth)

	height := desiredHeight
	if height <= 0 {
		height = spec.DefaultHeight
	}
	height = max(height, spec.MinHeight)

	if workArea.Width > 0 {
		maxW := workArea.Width - 2*inset
		if maxW > 0 && width > maxW {
			width = maxW
		}
	}
	if workArea.Height > 0 {
		maxH := workArea.Height - 2*inset
		if maxH > 0 && height > maxH {
			height = maxH
		}
	}

	anchorW := max(0, anchor.Width)
	rightX := anchor.X + anchorW + VerticalAnchorGap
	leftX := anchor.X - VerticalAnchorGap - width
	x := rightX
	y := anchor.Y - VerticalCaretAlignOffset
	preferVerticalStack := false

	if workArea.Width > 0 {
		minX := workArea.X + inset
		maxX := workArea.X + workArea.Width - inset - width
		switch {
		case maxX < minX:
			x = workArea.X + (workArea.Width-width)/2
		case rightX >= minX && rightX <= maxX:
			x = rightX
		case leftX >= minX && leftX <= maxX:
			x = leftX
		default:
			if rightX > maxX && leftX < minX {
				// Neither side has room (e.g. a very wide text selection): keep
				// horizontally inside the work area and try below/above the anchor.
				x = min(max(anchor.X, minX), maxX)
				preferVerticalStack = anchor.Height > 0
			} else {
				x = min(max(rightX, minX), maxX)
			}
		}
	}

	if workArea.Height > 0 {
		minY := workArea.Y + inset
		maxY := workArea.Y + workArea.Height - inset - height
		if maxY < minY {
			y = workArea.Y + (workArea.Height-height)/2
		} else if preferVerticalStack {
			belowY := anchor.Y + anchor.Height + VerticalAnchorGap
			aboveY := anchor.Y - VerticalAnchorGap - height
			switch {
			case belowY >= minY && belowY <= maxY:
				y = belowY
			case aboveY >= minY && aboveY <= maxY:
				y = aboveY
			default:
				y = min(max(y, minY), maxY)
			}
		} else {
			y = min(max(y, minY), maxY)
		}
	}

	return Rect{
		X:      x,
		Y:      y,
		Width:  width,
		Height: height,
	}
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
		return "⇧⌘V"
	}
	return "Ctrl+Shift+V"
}

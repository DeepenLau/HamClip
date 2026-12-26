package ui

import (
	"log"
	"math"
	"slices"

	"github.com/DeepenLau/HamClip/internal/app"
	"github.com/DeepenLau/HamClip/internal/domain"
	"github.com/DeepenLau/HamClip/internal/platform"
	"github.com/egoist/mygo"
	mygoui "github.com/egoist/mygo/ui"
)

func (a *hamClipApp) initPanel(settings app.Settings) {
	if err := platform.AdjustMenus(); err != nil {
		log.Printf("hamclip: adjust menus: %v", err)
	}

	height := settings.PanelHeight
	if height < domain.MinPanelHeight {
		height = domain.DefaultPanelHeight
	}
	a.panelHeight = height

	panel := mygo.NewWindow(mygo.WindowOptions{
		Title:        "HamClip",
		Panel:        true,
		Hidden:       true,
		Frameless:    true,
		Transparent:  true,
		Vibrancy:     mygo.VibrancyGlass,
		CornerRadius: 30,
		Width:        domain.DefaultPanelWidth,
		Height:       a.panelHeight,
		Content:      mygoui.View(a.view),
	})
	panel.SetContentProtection(!settings.ShowDuringScreenSharing)

	panel.OnClose(func(e *mygo.CloseEvent) {
		effects := a.reduceAndApply(domain.ActionWindowCloseRequested{})
		allowClose := slices.ContainsFunc(effects, func(ef domain.PanelEffect) bool {
			_, ok := ef.(domain.EffectAllowClose)
			return ok
		})
		if !allowClose {
			e.PreventDefault()
		}
	})

	panel.OnFocus(func() {
		a.panelFocused = true
	})

	panel.OnBlur(func() {
		a.panelFocused = false
		if a.resizing || a.moreMenuOpen || a.authenticating || a.state.Modal.Active() {
			return
		}
		a.dispatch(domain.ActionHide{})
	})

	a.panelMu.Lock()
	a.panel = panel
	a.panelMu.Unlock()
}

func (a *hamClipApp) currentPanelMode() domain.PanelMode {
	if a.settings == nil {
		return domain.PanelModeHorizontal
	}
	return a.settings.Get().PanelMode()
}

func (a *hamClipApp) resolveVerticalAnchor() (workArea domain.Rect, anchor domain.Rect) {
	displays := mygo.Screen.Displays()
	displayBounds := make([]domain.Rect, 0, len(displays))
	for _, d := range displays {
		displayBounds = append(displayBounds, rectFromMyGo(d.Bounds))
	}

	if a.system != nil {
		if caret, ok := a.system.FocusedCaretBounds(); ok && domain.CaretNearDisplays(caret, displayBounds) {
			center := caret.Center()
			display := mygo.Screen.DisplayNearestPoint(mygo.Point{X: center.X, Y: center.Y})
			return rectFromMyGo(display.WorkArea), caret
		}
	}

	cursor := mygo.Screen.CursorScreenPoint()
	display := mygo.Screen.DisplayNearestPoint(cursor)
	return rectFromMyGo(display.WorkArea), domain.Rect{X: cursor.X, Y: cursor.Y}
}

func (a *hamClipApp) positionPanel(mode domain.PanelMode) domain.Rect {
	if mode.IsVertical() {
		workArea, anchor := a.resolveVerticalAnchor()
		a.lastWorkArea = workArea
		bounds := domain.ComputeVerticalPanelBoundsForMode(workArea, anchor, mode)
		a.panelBounds = bounds
		a.panelWidth = bounds.Width
		return bounds
	}

	display := mygo.Screen.DisplayNearestPoint(mygo.Screen.CursorScreenPoint())
	workArea := rectFromMyGo(display.WorkArea)
	a.lastWorkArea = workArea

	bounds := domain.ComputeBottomPanelBounds(workArea, a.panelHeight)
	a.panelBounds = bounds
	a.panelHeight = bounds.Height
	a.panelWidth = bounds.Width
	return bounds
}

func (a *hamClipApp) showPanel() {
	panel := a.window()
	if panel == nil {
		return
	}

	a.pasteTarget = a.frontmostAppName()
	a.uiState.HoverLive, a.uiState.HasPointer = false, false

	bounds := a.positionPanel(a.currentPanelMode())
	panel.SetBounds(myGoRectFromDomain(bounds))
	panel.Show()
	a.panelFocused = true
}

func (a *hamClipApp) repositionVisiblePanel(mode domain.PanelMode) {
	panel := a.window()
	if panel == nil || !a.state.Visible {
		return
	}
	a.resizing = false
	a.uiState.HoverLive, a.uiState.HasPointer = false, false

	bounds := a.positionPanel(mode)
	panel.SetBounds(myGoRectFromDomain(bounds))
	panel.Invalidate()
}

// frontmostAppName names the app a paste goes to. The panel never becomes
// the active app, so it is the one in front as the panel shows.
func (a *hamClipApp) frontmostAppName() string {
	if a.system == nil {
		return ""
	}
	info, err := a.system.FrontmostApp()
	if err != nil {
		return ""
	}
	return info.DisplayName
}

func (a *hamClipApp) hidePanel() {
	a.resizing = false
	a.moreMenuOpen = false
	panel := a.window()
	if panel == nil {
		return
	}
	panel.Hide()
}

func (a *hamClipApp) beginResize() {
	a.resizing = true
	a.resizeStartHeight = a.panelHeight
	cursor := mygo.Screen.CursorScreenPoint()
	a.resizeStartCursorY = cursor.Y
	if a.lastWorkArea.Width <= 0 || a.lastWorkArea.Height <= 0 {
		display := mygo.Screen.DisplayNearestPoint(cursor)
		a.lastWorkArea = rectFromMyGo(display.WorkArea)
	}
}

func (a *hamClipApp) updateResize(localDY float32) {
	panel := a.window()
	var desired int
	if panel != nil {
		dy := mygo.Screen.CursorScreenPoint().Y - a.resizeStartCursorY
		desired = a.resizeStartHeight - dy
	} else {
		desired = a.panelHeight - int(math.Round(float64(localDY)))
	}

	bounds := domain.ComputeBottomPanelBounds(a.lastWorkArea, desired)
	if bounds.Height == a.panelHeight {
		return
	}
	a.panelBounds = bounds
	a.panelHeight = bounds.Height
	a.panelWidth = bounds.Width
	if panel != nil {
		panel.SetBounds(myGoRectFromDomain(bounds))
	}
}

func (a *hamClipApp) endResize() {
	if !a.resizing {
		return
	}
	a.resizing = false
	height := a.panelHeight
	if a.settings == nil {
		return
	}
	go func() {
		if _, err := a.settings.Update(func(s *app.Settings) {
			s.PanelHeight = height
		}); err != nil {
			log.Printf("hamclip: failed to persist panel height %d: %v", height, err)
		}
	}()
}

func rectFromMyGo(r mygo.Rectangle) domain.Rect {
	return domain.Rect{
		X:      r.X,
		Y:      r.Y,
		Width:  r.Width,
		Height: r.Height,
	}
}

func myGoRectFromDomain(r domain.Rect) mygo.Rectangle {
	return mygo.Rectangle{
		X:      r.X,
		Y:      r.Y,
		Width:  r.Width,
		Height: r.Height,
	}
}

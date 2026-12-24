package ui

import (
	"log"
	"math"
	"slices"

	"github.com/DeepenLau/OpenPaste/internal/app"
	"github.com/DeepenLau/OpenPaste/internal/domain"
	"github.com/DeepenLau/OpenPaste/internal/platform"
	"github.com/egoist/mygo"
	mygoui "github.com/egoist/mygo/ui"
)

func (a *openPasteApp) initPanel(settings app.Settings) {
	if err := platform.KeepMenusOnScreen(); err != nil {
		log.Printf("openpaste: keep menus on screen: %v", err)
	}

	height := settings.PanelHeight
	if height < domain.MinPanelHeight {
		height = domain.DefaultPanelHeight
	}
	a.panelHeight = height

	panel := mygo.NewWindow(mygo.WindowOptions{
		Title:        "OpenPaste",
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

func (a *openPasteApp) showPanel() {
	panel := a.window()
	if panel == nil {
		return
	}

	display := mygo.Screen.DisplayNearestPoint(mygo.Screen.CursorScreenPoint())
	workArea := rectFromMyGo(display.WorkArea)
	a.lastWorkArea = workArea
	a.pasteTarget = a.frontmostAppName()
	a.uiState.HoverLive, a.uiState.HasPointer = false, false

	bounds := domain.ComputeBottomPanelBounds(workArea, a.panelHeight)
	a.panelHeight = bounds.Height
	a.panelWidth = bounds.Width
	panel.SetBounds(myGoRectFromDomain(bounds))
	panel.Show()
	a.panelFocused = true
}

// frontmostAppName names the app a paste goes to. The panel never becomes
// the active app, so it is the one in front as the panel shows.
func (a *openPasteApp) frontmostAppName() string {
	if a.system == nil {
		return ""
	}
	info, err := a.system.FrontmostApp()
	if err != nil {
		return ""
	}
	return info.DisplayName
}

func (a *openPasteApp) hidePanel() {
	a.resizing = false
	a.moreMenuOpen = false
	panel := a.window()
	if panel == nil {
		return
	}
	panel.Hide()
}

func (a *openPasteApp) beginResize() {
	a.resizing = true
	a.resizeStartHeight = a.panelHeight
	cursor := mygo.Screen.CursorScreenPoint()
	a.resizeStartCursorY = cursor.Y
	if a.lastWorkArea.Width <= 0 || a.lastWorkArea.Height <= 0 {
		display := mygo.Screen.DisplayNearestPoint(cursor)
		a.lastWorkArea = rectFromMyGo(display.WorkArea)
	}
}

func (a *openPasteApp) updateResize(localDY float32) {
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
	a.panelHeight = bounds.Height
	a.panelWidth = bounds.Width
	if panel != nil {
		panel.SetBounds(myGoRectFromDomain(bounds))
	}
}

func (a *openPasteApp) endResize() {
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
			log.Printf("openpaste: failed to persist panel height %d: %v", height, err)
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

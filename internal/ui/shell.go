package ui

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"log"
	"runtime"
	"sync"

	"github.com/DeepenLau/OpenPaste/internal/domain"
	"github.com/egoist/mygo"
	mygoui "github.com/egoist/mygo/ui"
)

type shell struct {
	mu            sync.Mutex
	state         domain.ShellState
	desiredHeight int
	panel         *mygo.Window
	tray          *mygo.Tray
}

func Run() error {
	mygo.App.SetName("OpenPaste")
	if !mygo.App.RequestSingleInstanceLock() {
		return nil
	}
	mygo.App.SetActivationPolicy(mygo.ActivationPolicyAccessory)
	mygo.App.OnWindowAllClosed(func() {})

	s := &shell{desiredHeight: domain.DefaultPanelHeight}

	mygo.App.OnSecondInstance(func([]string, string) {
		s.dispatch(domain.EventShow)
	})
	mygo.App.OnBeforeQuit(func(*mygo.QuitEvent) {
		s.dispatch(domain.EventBeforeQuit)
	})
	mygo.App.OnQuitCanceled(func() {
		s.dispatch(domain.EventQuitCanceled)
	})
	mygo.App.OnWillQuit(func(*mygo.QuitEvent) {
		s.cleanup()
	})
	mygo.App.WhenReady(s.onReady)

	return mygo.App.Run()
}

func (s *shell) onReady() {
	s.panel = mygo.NewWindow(mygo.WindowOptions{
		Title:        "OpenPaste",
		Panel:        true,
		Hidden:       true,
		Frameless:    true,
		Transparent:  true,
		Vibrancy:     mygo.VibrancyGlass,
		CornerRadius: 16,
		Width:        domain.DefaultPanelWidth,
		Height:       s.desiredHeight,
		Content:      mygoui.View(s.view),
	})
	s.panel.SetContentProtection(true)

	s.panel.OnClose(func(e *mygo.CloseEvent) {
		decision := s.transition(domain.EventWindowCloseRequested)
		if decision.Action == domain.ActionPreventCloseAndHide {
			e.PreventDefault()
			s.panel.Hide()
		}
	})
	s.panel.OnBlur(func() {
		s.dispatch(domain.EventHide)
	})

	if err := mygo.GlobalShortcut.Register(domain.DefaultToggleShortcut, func() {
		s.dispatch(domain.EventToggle)
	}); err != nil {
		log.Printf("openpaste: global shortcut %q unavailable: %v", domain.DefaultToggleShortcut, err)
	}

	s.setupTray()
}

func (s *shell) setupTray() {
	menu := mygo.NewMenu([]*mygo.MenuItem{
		{
			Label:       "Show OpenPaste",
			Accelerator: domain.DefaultToggleShortcut,
			Click: func(*mygo.MenuItem, *mygo.Window) {
				s.dispatch(domain.EventShow)
			},
		},
		mygo.Separator(),
		{
			Label:   "Open at Login",
			Type:    mygo.MenuItemCheckbox,
			Checked: mygo.App.OpenAtLogin(),
			Click: func(item *mygo.MenuItem, _ *mygo.Window) {
				if err := mygo.App.SetOpenAtLogin(item.Checked); err != nil {
					log.Printf("openpaste: failed to set open at login: %v", err)
					item.SetChecked(!item.Checked)
				}
			},
		},
		mygo.Separator(),
		{Role: mygo.RoleQuit},
	})

	isMac := runtime.GOOS == "darwin"
	tray, err := mygo.NewTray(mygo.TrayOptions{
		ID:             "openpaste",
		Icon:           trayIconPNG(isMac),
		IconIsTemplate: isMac,
		ToolTip:        "OpenPaste",
		Menu:           menu,
	})
	if err != nil {
		log.Printf("openpaste: failed to create tray icon: %v", err)
		return
	}
	s.tray = tray
}

func (s *shell) cleanup() {
	mygo.GlobalShortcut.UnregisterAll()
	if s.tray != nil {
		s.tray.Destroy()
		s.tray = nil
	}
}

func (s *shell) transition(event domain.ShellEvent) domain.ShellDecision {
	s.mu.Lock()
	decision := domain.ReduceShell(s.state, event)
	s.state = decision.Next
	s.mu.Unlock()
	return decision
}

func (s *shell) dispatch(event domain.ShellEvent) {
	decision := s.transition(event)
	if s.panel == nil {
		return
	}
	switch decision.Action {
	case domain.ActionShowPanel:
		s.showPanel()
	case domain.ActionHidePanel:
		s.panel.Hide()
	}
}

func (s *shell) showPanel() {
	display := mygo.Screen.DisplayNearestPoint(mygo.Screen.CursorScreenPoint())
	bounds := domain.ComputeBottomPanelBounds(domain.Rect{
		X:      display.WorkArea.X,
		Y:      display.WorkArea.Y,
		Width:  display.WorkArea.Width,
		Height: display.WorkArea.Height,
	}, s.desiredHeight)
	s.panel.SetBounds(mygo.Rectangle{
		X:      bounds.X,
		Y:      bounds.Y,
		Width:  bounds.Width,
		Height: bounds.Height,
	})
	s.panel.Show()
}

func (s *shell) view(c *mygoui.Context) {
	if c.Shortcut(0, mygoui.KeyEscape) && !c.ShortcutRepeated() {
		s.dispatch(domain.EventHide)
	}

	theme := c.Theme()
	if c.Vibrancy() {
		c.Root().Background(mygoui.Transparent)
	}

	hint := fmt.Sprintf("%s  ·  Esc to hide", domain.ShortcutDisplayLabel(runtime.GOOS))

	mygoui.Column(c).Fill().Padding(20, 24).Gap(16).Children(func() {
		mygoui.Row(c).AlignItems(mygoui.Center).Children(func() {
			mygoui.Text(c, "OpenPaste").FontSize(16).Bold().TextColor(theme.Text)
			mygoui.Spacer(c)
			mygoui.Box(c).Padding(4, 10).Radius(8).Background(theme.Surface).Border(1, theme.Border).Children(func() {
				mygoui.Text(c, hint).FontSize(12).TextColor(theme.TextMuted)
			})
		})

		mygoui.Column(c).Grow(1).AlignItems(mygoui.Center).Justify(mygoui.Center).Gap(6).Children(func() {
			mygoui.Text(c, "Clipboard history will appear here in M1–M3").FontSize(14).TextColor(theme.TextMuted)
		})
	})
}

func trayIconPNG(monochrome bool) []byte {
	const size = 32
	img := image.NewNRGBA(image.Rect(0, 0, size, size))

	boardColor := color.NRGBA{R: 37, G: 99, B: 235, A: 255}
	clipColor := color.NRGBA{R: 30, G: 41, B: 59, A: 255}
	lineColor := color.NRGBA{R: 248, G: 250, B: 252, A: 255}
	cutout := color.NRGBA{}

	if monochrome {
		boardColor = color.NRGBA{R: 0, G: 0, B: 0, A: 255}
		clipColor = boardColor
		lineColor = cutout
	}

	fillRoundedRect(img, 6, 6, 26, 29, 3, boardColor)
	if monochrome {
		fillRoundedRect(img, 9, 9, 23, 26, 1, cutout)
		fillRect(img, 11, 14, 21, 16, boardColor)
		fillRect(img, 11, 19, 19, 21, boardColor)
	} else {
		fillRect(img, 10, 14, 22, 16, lineColor)
		fillRect(img, 10, 19, 19, 21, lineColor)
	}
	fillRoundedRect(img, 11, 3, 21, 9, 2, clipColor)
	if monochrome {
		fillRect(img, 14, 5, 18, 7, cutout)
	}

	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil
	}
	return buf.Bytes()
}

func fillRect(img *image.NRGBA, x0, y0, x1, y1 int, c color.NRGBA) {
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			img.SetNRGBA(x, y, c)
		}
	}
}

func fillRoundedRect(img *image.NRGBA, x0, y0, x1, y1, radius int, c color.NRGBA) {
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			if inRoundedRect(x, y, x0, y0, x1-1, y1-1, radius) {
				img.SetNRGBA(x, y, c)
			}
		}
	}
}

func inRoundedRect(x, y, x0, y0, x1, y1, r int) bool {
	if r <= 0 {
		return true
	}
	dx, dy := 0, 0
	if x < x0+r {
		dx = (x0 + r) - x
	} else if x > x1-r {
		dx = x - (x1 - r)
	}
	if y < y0+r {
		dy = (y0 + r) - y
	} else if y > y1-r {
		dy = y - (y1 - r)
	}
	return dx*dx+dy*dy <= r*r
}

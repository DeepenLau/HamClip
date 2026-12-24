package ui

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/DeepenLau/OpenPaste/internal/app"
	"github.com/DeepenLau/OpenPaste/internal/domain"
	"github.com/DeepenLau/OpenPaste/internal/platform"
	"github.com/DeepenLau/OpenPaste/internal/storage"
	"github.com/DeepenLau/OpenPaste/internal/ui/i18n"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/permissionflow"
	mygoui "github.com/egoist/mygo/ui"
)

const (
	startupShutdownTimeout = 5 * time.Second
	autoUpdateInitialDelay = 15 * time.Second
	autoUpdateInterval     = 24 * time.Hour
	accessibilityWait      = 10 * time.Minute
	accessibilityPoll      = 500 * time.Millisecond
	autoLoadTailThreshold  = 10
)

// AppVersion is injected at release build time via:
// -ldflags "-X github.com/DeepenLau/OpenPaste/internal/ui.AppVersion=..."
var AppVersion = "0.1.0"

type openPasteApp struct {
	dataDir      string
	shareDir     string
	store        *storage.Store
	files        *app.FileAccess
	settings     *app.SettingsStore
	system       platform.System
	linkFetcher  *app.LinkMetaFetcher
	clipboard    *app.ClipboardService
	pasteService *app.PasteService
	imageText    *app.ImageTextService
	bitmaps      *BitmapCache

	bgCtx    context.Context
	bgCancel context.CancelFunc

	panelMu       sync.RWMutex
	panel         *mygo.Window
	settingsWin   *mygo.Window
	onboardingWin *mygo.Window
	previewWin    *mygo.Window
	closed        bool

	stopClipboard        func()
	tray                 *mygo.Tray
	trayPauseItem        *mygo.MenuItem
	shortcuts            *globalShortcuts
	queue                pasteQueueState
	authenticating       bool
	relock               *time.Timer
	menuBeforeRecording  *mygo.Menu
	cleanupOnce          sync.Once

	state              domain.PanelState
	sourceApps         []domain.SourceApp
	uiState            panelUIState
	settingsState      settingsViewState
	installedApps      *installedApps
	onboardingState    onboardingViewState
	panelHeight        int
	panelWidth         int
	panelFocused       bool
	previewClosing     bool
	pasteTarget        string
	shareIcons         map[string]mygoui.MenuIcon
	focusedCardID      domain.ClipItemID
	focusedCardRect    mygoui.Rect
	appliedAnchor      mygo.Rectangle
	lastWorkArea       domain.Rect
	resizing           bool
	resizeStartCursorY int
	resizeStartHeight  int
	moreMenuOpen       bool
	hasMoreClips       bool
	loadingMoreClips   bool
	pendingUpdate      *mygo.Update

	querySeq                 atomic.Uint64
	accessibilityGuideActive atomic.Bool
}

func Run() error {
	mygo.App.SetName("OpenPaste")
	mygo.App.SetVersion(AppVersion)
	mygo.App.SetLanguages(string(i18n.LangEn), string(i18n.LangZhHans))
	// The sandbox has no room for the lock, and the store edition does not need
	// one: its Info.plist prohibits a second instance.
	if !storeEdition && !mygo.App.RequestSingleInstanceLock() {
		return nil
	}
	mygo.App.SetActivationPolicy(mygo.ActivationPolicyAccessory)
	mygo.App.OnWindowAllClosed(func() {})

	dataDir, err := resolveDataDir()
	if err != nil {
		return fmt.Errorf("openpaste: resolve data dir: %w", err)
	}
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return fmt.Errorf("openpaste: create data dir %q: %w", dataDir, err)
	}

	initCtx, initCancel := context.WithTimeout(context.Background(), startupShutdownTimeout)
	store, err := storage.Open(initCtx, dataDir)
	initCancel()
	if err != nil {
		return fmt.Errorf("openpaste: open store: %w", err)
	}

	settings, err := app.NewSettingsStore(dataDir)
	if err != nil {
		_ = store.Close()
		return fmt.Errorf("openpaste: load settings: %w", err)
	}

	shareDir := resolveShareExportDir()
	clearShareExports(shareDir, dataDir)

	bgCtx, bgCancel := context.WithCancel(context.Background())

	a := &openPasteApp{
		dataDir:     dataDir,
		shareDir:    shareDir,
		store:       store,
		settings:    settings,
		system:      platform.NewSystem(),
		bitmaps:     NewBitmapCache(DefaultBitmapCacheBytes),
		bgCtx:       bgCtx,
		bgCancel:    bgCancel,
		state:       domain.NewPanelState(),
		panelHeight: settings.Get().PanelHeight,
		queue:       pasteQueueState{pastes: make(chan []domain.QueuedClip, maxWaitingPastes)},
	}
	if runtime.GOOS == "darwin" {
		a.installedApps = &installedApps{
			list: listInstalledApps,
			icon: mygo.Shell.FileIcon,
			notify: func() {
				if win := a.settingsWindow(); win != nil {
					win.Invalidate()
				}
			},
		}
	}

	a.linkFetcher = app.NewLinkMetaFetcher(app.LinkFetcherConfig{
		Store: a.store,
		Enabled: func() bool {
			return a.settings.Get().FetchLinkPreviews
		},
		OnUpdated: func(domain.ClipItemID) {
			a.notifyStoreChanged()
		},
	})

	a.files = app.NewFileAccess(a.store, platform.FileBookmarks{})

	clipSvc, err := app.NewClipboardService(app.ClipboardServiceConfig{
		Source:      app.NewMyGoClipboard(),
		Store:       a.store,
		Settings:    a.settings,
		FrontApp:    a.system,
		IconLoader:  app.MyGoFileIconLoader,
		LinkFetcher: a.linkFetcher,
		FileAccess:  a.files,
		OnCaptured: func(res storage.UpsertClipResult) {
			a.queueCaptured(res.ID)
			a.notifyStoreChanged()
		},
	})
	if err != nil {
		a.linkFetcher.Close()
		_ = a.store.Close()
		bgCancel()
		return fmt.Errorf("openpaste: init clipboard service: %w", err)
	}
	a.clipboard = clipSvc

	pasteSvc, err := app.NewPasteService(app.PasteServiceConfig{
		Store:      a.store,
		Writer:     app.NewMyGoClipboardWriter(),
		Opener:     app.NewMyGoShellOpener(),
		Sound:      app.NewMyGoSoundPlayer(),
		System:     pasteSystem{System: a.system, app: a},
		Settings:   a.settings,
		FileAccess: a.files,
	})
	if err != nil {
		a.linkFetcher.Close()
		_ = a.store.Close()
		bgCancel()
		return fmt.Errorf("openpaste: init paste service: %w", err)
	}
	a.pasteService = pasteSvc
	a.imageText = app.NewImageTextService(a.store, platform.RecognizeText)
	shortcuts := app.NewShortcutsService(a.store, a.pasteService, a.notifyStoreChanged)
	if err := platform.ServeShortcuts(func(request []byte) []byte { return shortcuts.Handle(a.bgCtx, request) }); err != nil {
		log.Printf("openpaste: %v", err)
	}

	mygo.App.OnSecondInstance(func([]string, string) {
		a.dispatch(domain.ActionSummon{})
	})
	mygo.App.OnBeforeQuit(func(*mygo.QuitEvent) {
		a.dispatch(domain.ActionBeforeQuit{})
	})
	mygo.App.OnQuitCanceled(func() {
		a.dispatch(domain.ActionQuitCanceled{})
	})
	mygo.App.OnWillQuit(func(*mygo.QuitEvent) {
		a.cleanup()
	})
	mygo.App.WhenReady(a.onReady)

	err = mygo.App.Run()
	a.cleanup()
	return err
}

// resolveDataDir prefers the folder the system keeps other apps out of, and
// takes the history along the first time it finds one.
func resolveDataDir() (string, error) {
	if envDir := strings.TrimSpace(os.Getenv("OPENPASTE_DATA_DIR")); envDir != "" {
		return envDir, nil
	}
	legacy, err := legacyDataDir()
	if err != nil {
		return "", err
	}
	protected, err := platform.ProtectedDataDir()
	if err != nil {
		// The history may already be in there. Starting on the old folder
		// would show none and record new clips where nobody looks again.
		return "", err
	}
	if protected == "" {
		return legacy, nil
	}
	if err := app.MoveDataDir(legacy, protected); err != nil {
		// Reaching the history matters more than hiding it, and the next
		// launch tries the move again.
		log.Printf("openpaste: move data dir to %q: %v", protected, err)
		return legacy, nil
	}
	mygo.App.SetPath(mygo.PathUserData, protected)
	return protected, nil
}

// legacyDataDir is the open folder the app used before the protected one. It
// is spelled out rather than read from mygo.App.Path, which creates it again.
func legacyDataDir() (string, error) {
	config, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(config, mygo.App.Name()), nil
}

func (a *openPasteApp) onReady() {
	settings := a.settings.Get()

	a.initPanel(settings)
	a.syncLocale(settings)
	a.loadInitialState()

	a.stopClipboard = a.clipboard.Start(app.SubscribeMyGoClipboard)
	a.startBackgroundMaintenance()
	go a.runQueuedPastes()
	go a.imageText.Run(a.bgCtx)
	mygo.Power.OnSuspend(func() { a.dispatch(domain.ActionLockNow{}) })
	mygo.Power.OnLockScreen(func() { a.dispatch(domain.ActionLockNow{}) })
	a.registerGlobalShortcuts(settings)
	a.syncTray(settings)

	if !settings.OnboardingCompleted {
		a.openOnboarding(onboardingStepMacWelcome)
	}
}

func (a *openPasteApp) loadInitialState() {
	ctx, cancel := context.WithTimeout(a.bgCtx, startupShutdownTimeout)
	defer cancel()

	if pinboards, err := a.store.ListPinboards(ctx); err != nil {
		log.Printf("openpaste: list initial pinboards: %v", err)
	} else {
		a.dispatch(domain.ActionPinboardsLoaded{Pinboards: pinboards})
	}

	if sourceApps, err := a.store.ListSourceApps(ctx); err != nil {
		log.Printf("openpaste: list initial source apps: %v", err)
	} else {
		a.sourceApps = sourceApps
	}

	query := a.state.BuildSearchQuery(time.Now().UnixMilli(), maxPanelCards+1, 0)
	if items, err := a.store.SearchClips(ctx, query); err != nil {
		log.Printf("openpaste: load initial clips: %v", err)
	} else {
		page, hasMore := trimClipsPage(items)
		a.hasMoreClips = hasMore
		a.loadingMoreClips = false
		a.dispatch(domain.ActionItemsLoaded{Items: page})
	}
}

func (a *openPasteApp) currentLang() i18n.Lang {
	choice := app.LocaleAuto
	if a.settings != nil {
		choice = a.settings.Get().Locale
	}
	return i18n.Resolve(string(choice), mygo.App.Locale())
}

func (a *openPasteApp) syncLocale(settings app.Settings) {
	switch settings.Locale {
	case app.LocaleZhHans:
		mygo.App.SetLocale(string(i18n.LangZhHans))
	case app.LocaleEn:
		mygo.App.SetLocale(string(i18n.LangEn))
	default:
		mygo.App.SetLocale("")
	}
}

func (a *openPasteApp) startBackgroundMaintenance() {
	go func() {
		pruneRes, err := a.clipboard.PruneExpiredHistory(a.bgCtx)
		if err != nil {
			if a.bgCtx.Err() == nil {
				log.Printf("openpaste: startup history prune failed: %v", err)
			}
		} else if pruneRes.DeletedCount > 0 || pruneRes.RetainedInPinboards > 0 {
			a.notifyStoreChanged()
		}

		if a.bgCtx.Err() != nil {
			return
		}
		if _, err := a.store.GCOrphanBlobs(a.bgCtx); err != nil && a.bgCtx.Err() == nil {
			log.Printf("openpaste: startup orphan blob gc failed: %v", err)
		}
	}()

	startAutoUpdateLoop(a.bgCtx, autoUpdateInitialDelay, autoUpdateInterval, a.maybeRunAutoUpdateCheck)
}

func startAutoUpdateLoop(ctx context.Context, initialDelay, interval time.Duration, onTick func()) {
	if ctx == nil || onTick == nil {
		return
	}
	go func() {
		timer := time.NewTimer(initialDelay)
		defer timer.Stop()

		select {
		case <-ctx.Done():
			return
		case <-timer.C:
			onTick()
		}

		ticker := time.NewTicker(interval)
		defer ticker.Stop()

		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				onTick()
			}
		}
	}()
}

func (a *openPasteApp) maybeRunAutoUpdateCheck() {
	if a.settings == nil || !a.settings.Get().AutoCheckUpdates || !mygo.Updater.Enabled() {
		return
	}
	win := a.settingsWindow()
	if win == nil {
		win = a.window()
	}
	if win == nil {
		return
	}
	win.Update(func() {
		if a.settings == nil || !a.settings.Get().AutoCheckUpdates || !mygo.Updater.Enabled() {
			return
		}
		a.checkForUpdates()
	})
}

func (a *openPasteApp) pruneExpiredHistoryAsync() {
	if a.clipboard == nil {
		return
	}
	go func() {
		pruneRes, err := a.clipboard.PruneExpiredHistory(a.bgCtx)
		if err != nil {
			if a.bgCtx.Err() == nil {
				log.Printf("openpaste: history prune failed: %v", err)
			}
			return
		}
		if pruneRes.DeletedCount > 0 || pruneRes.RetainedInPinboards > 0 {
			a.notifyStoreChanged()
		}
	}()
}

func (a *openPasteApp) registerGlobalShortcuts(settings app.Settings) {
	a.shortcuts = newGlobalShortcuts(settings, map[shortcutSlot]func(){
		slotToggle:         func() { a.dispatch(domain.ActionToggle{}) },
		slotPause:          a.togglePaused,
		slotPasteQueue:     a.togglePasteQueue,
		slotQueuedPaste:    a.pasteNextQueued,
		slotQueuedPasteAll: a.pasteAllQueued,
	}, mygo.GlobalShortcut.Register, func(acc string) { mygo.GlobalShortcut.Unregister(acc) })
}

// applyShortcut stores acc in slot and puts it to work at once. On an error
// the slot keeps the shortcut it had.
func (a *openPasteApp) applyShortcut(slot shortcutSlot, acc string) error {
	spec, settings := shortcutSlots[slot], a.settings.Get()
	old := *spec.Field(&settings)
	if spec.Global {
		if err := a.shortcuts.replace(slot, acc); err != nil {
			return err
		}
	}
	if err := a.updateSettings(func(s *app.Settings) { *spec.Field(s) = acc }); err != nil {
		if spec.Global {
			if rollbackErr := a.shortcuts.replace(slot, old); rollbackErr != nil {
				log.Printf("openpaste: restore global shortcut %q: %v", old, rollbackErr)
			}
		}
		return err
	}
	return nil
}

// recordingShortcut keeps the system from acting on the keys while the
// settings record them: the global shortcuts let go, and so does macOS's
// app menu, whose Cmd+Q, Cmd+W and Cmd+H never reach the window otherwise.
func (a *openPasteApp) recordingShortcut(active bool) {
	if active {
		a.shortcuts.suspend()
		if runtime.GOOS == "darwin" {
			a.menuBeforeRecording = mygo.App.Menu()
			mygo.App.SetMenu(mygo.NewMenu(nil))
		}
		return
	}
	a.shortcuts.resume()
	if runtime.GOOS == "darwin" {
		mygo.App.SetMenu(a.menuBeforeRecording)
	}
}

func (a *openPasteApp) stopRecordingShortcut() {
	a.settingsState.record(slotNone, a.recordingShortcut)
}

func (a *openPasteApp) syncTray(settings app.Settings) {
	if !settings.ShowTrayIcon {
		if a.tray != nil {
			a.tray.Destroy()
			a.tray = nil
			a.trayPauseItem = nil
		}
		return
	}
	if a.tray != nil {
		a.rebuildTrayMenu(settings)
		return
	}
	a.setupTray(settings)
}

func (a *openPasteApp) buildTrayMenu(settings app.Settings) *mygo.Menu {
	lang := a.currentLang()
	toggleAcc := strings.TrimSpace(settings.ToggleShortcut)
	if toggleAcc == "" {
		toggleAcc = domain.DefaultToggleShortcut
	}

	pauseLabel := i18n.T(lang, i18n.KeyMenuPauseCapture)
	if a.state.Paused {
		pauseLabel = i18n.T(lang, i18n.KeyMenuResumeCapture)
	}
	pauseItem := &mygo.MenuItem{
		Label:       pauseLabel,
		Accelerator: strings.TrimSpace(settings.PauseShortcut),
		Click: func(*mygo.MenuItem, *mygo.Window) {
			a.togglePaused()
		},
	}
	a.trayPauseItem = pauseItem

	return mygo.NewMenu([]*mygo.MenuItem{
		{
			Label:       i18n.T(lang, i18n.KeyTrayShow),
			Accelerator: toggleAcc,
			Click: func(*mygo.MenuItem, *mygo.Window) {
				a.dispatch(domain.ActionSummon{})
			},
		},
		{
			Label:       queueMenuLabel(lang, a.queue.clips.IsOpen()),
			Accelerator: strings.TrimSpace(settings.PasteQueueShortcut),
			Click: func(*mygo.MenuItem, *mygo.Window) {
				a.togglePasteQueue()
			},
		},
		pauseItem,
		mygo.Separator(),
		{
			Label: i18n.T(lang, i18n.KeyTraySettings),
			Click: func(*mygo.MenuItem, *mygo.Window) {
				a.openSettings()
			},
		},
		{
			Label:   i18n.T(lang, i18n.KeyTrayOpenAtLogin),
			Type:    mygo.MenuItemCheckbox,
			Checked: settings.OpenAtLogin,
			Click: func(item *mygo.MenuItem, _ *mygo.Window) {
				checked := item.Checked
				if err := a.updateSettings(func(s *app.Settings) {
					s.OpenAtLogin = checked
				}); err != nil {
					log.Printf("openpaste: failed to update open at login: %v", err)
				}
			},
		},
		mygo.Separator(),
		{Role: mygo.RoleQuit},
	})
}

func (a *openPasteApp) rebuildTrayMenu(settings app.Settings) {
	if a.tray == nil {
		return
	}
	a.tray.SetMenu(a.buildTrayMenu(settings))
	lang := a.currentLang()
	if a.state.Paused {
		a.tray.SetToolTip(i18n.T(lang, i18n.KeyTrayTooltipPaused))
	} else {
		a.tray.SetToolTip(i18n.T(lang, i18n.KeyTrayTooltip))
	}
}

func (a *openPasteApp) setupTray(settings app.Settings) {
	lang := a.currentLang()
	menu := a.buildTrayMenu(settings)

	isMac := runtime.GOOS == "darwin"
	tooltip := i18n.T(lang, i18n.KeyTrayTooltip)
	if a.state.Paused {
		tooltip = i18n.T(lang, i18n.KeyTrayTooltipPaused)
	}
	tray, err := mygo.NewTray(mygo.TrayOptions{
		ID:             "openpaste",
		Icon:           trayIconPNG(isMac, a.state.Paused),
		IconIsTemplate: isMac,
		ToolTip:        tooltip,
		Menu:           menu,
	})
	if err != nil {
		log.Printf("openpaste: failed to create tray icon: %v", err)
		return
	}
	a.tray = tray
}

func (a *openPasteApp) togglePaused() {
	if a.clipboard == nil {
		return
	}
	paused := a.clipboard.TogglePaused()
	a.syncPausedUI(paused)
}

func (a *openPasteApp) syncPausedUI(paused bool) {
	a.dispatch(domain.ActionSetPaused{Paused: paused})
	lang := a.currentLang()

	if a.trayPauseItem != nil {
		if paused {
			a.trayPauseItem.SetLabel(i18n.T(lang, i18n.KeyMenuResumeCapture))
		} else {
			a.trayPauseItem.SetLabel(i18n.T(lang, i18n.KeyMenuPauseCapture))
		}
	}

	if a.tray != nil {
		isMac := runtime.GOOS == "darwin"
		if err := a.tray.SetIcon(trayIconPNG(isMac, paused), isMac); err != nil {
			log.Printf("openpaste: failed to update tray icon: %v", err)
		}
		if paused {
			a.tray.SetToolTip(i18n.T(lang, i18n.KeyTrayTooltipPaused))
		} else {
			a.tray.SetToolTip(i18n.T(lang, i18n.KeyTrayTooltip))
		}
	}
}

func (a *openPasteApp) updateSettings(mutate func(*app.Settings)) error {
	if a.settings == nil {
		return nil
	}
	prev := a.settings.Get()
	next, err := a.settings.Update(mutate)
	if err != nil {
		log.Printf("openpaste: update settings failed: %v", err)
		return err
	}

	if next.ShowDuringScreenSharing != prev.ShowDuringScreenSharing {
		if panel := a.window(); panel != nil {
			panel.SetContentProtection(!next.ShowDuringScreenSharing)
		}
		if preview := a.previewWindow(); preview != nil {
			preview.SetContentProtection(!next.ShowDuringScreenSharing)
		}
		if a.queue.win != nil {
			a.queue.win.SetContentProtection(!next.ShowDuringScreenSharing)
		}
	}
	if next.OpenAtLogin != prev.OpenAtLogin {
		if err := mygo.App.SetOpenAtLogin(next.OpenAtLogin); err != nil {
			log.Printf("openpaste: set open at login (%v) failed: %v", next.OpenAtLogin, err)
			if rolledBack, rbErr := a.settings.Update(func(s *app.Settings) {
				s.OpenAtLogin = prev.OpenAtLogin
			}); rbErr == nil {
				next = rolledBack
			}
			a.rebuildTrayMenu(next)
			return err
		}
	}
	if next.Locale != prev.Locale {
		a.syncLocale(next)
		lang := a.currentLang()
		if win := a.settingsWindow(); win != nil {
			win.SetTitle(i18n.T(lang, i18n.KeySettingsTitle))
		}
		if win := a.onboardingWindow(); win != nil {
			win.SetTitle(i18n.T(lang, i18n.KeyOnboardingTitle))
		}
	}
	if next.ShowTrayIcon != prev.ShowTrayIcon {
		a.syncTray(next)
	} else if next.Locale != prev.Locale || next.OpenAtLogin != prev.OpenAtLogin ||
		next.ToggleShortcut != prev.ToggleShortcut || next.PauseShortcut != prev.PauseShortcut ||
		next.PasteQueueShortcut != prev.PasteQueueShortcut {
		a.rebuildTrayMenu(next)
	}
	if next.Retention != prev.Retention {
		if _, bounded := next.Retention.Duration(); bounded {
			a.pruneExpiredHistoryAsync()
		}
	}

	a.invalidateAllWindows()
	return nil
}

func listInstalledApps() ([]domain.SourceApp, error) {
	installed, err := mygo.Shell.InstalledApps()
	if err != nil {
		return nil, err
	}
	apps := make([]domain.SourceApp, len(installed))
	for i, a := range installed {
		apps[i] = domain.SourceApp{AppID: domain.AppID(a.ID), DisplayName: a.Name, AppPath: a.Path}
	}
	return apps, nil
}

func (a *openPasteApp) openSettings() {
	a.dispatch(domain.ActionHide{})
	a.hidePanel()
	lang := a.currentLang()
	a.settingsState.reset(a.recordingShortcut)
	if !a.settingsState.UpdateChecking && !a.settingsState.UpdateInstalling && a.settingsState.UpdateAvailableVersion == "" {
		a.settingsState.UpdateStatus, a.settingsState.UpdateError = "", ""
	}
	if a.installedApps != nil {
		a.installedApps.refresh()
	}

	win := a.settingsWindow()
	if win == nil {
		options := mygo.WindowOptions{
			Title:             i18n.T(lang, i18n.KeySettingsTitle),
			Width:             settingsWindowWidth,
			Height:            settingsWindowHeight,
			DisableResize:     true,
			DisableMaximize:   true,
			DisableFullScreen: true,
			Content:           mygoui.View(a.settingsView),
		}
		if runtime.GOOS == "darwin" {
			options.Vibrancy = mygo.VibrancyGlass
			options.TitleBarStyle = mygo.TitleBarHiddenInset
			options.TrafficLightPosition = &mygo.Point{X: 20, Y: 20}
		}
		win = mygo.NewWindow(options)
		win.OnBlur(a.stopRecordingShortcut)
		win.OnHide(a.stopRecordingShortcut)
		win.OnClose(func(e *mygo.CloseEvent) {
			if !a.state.Quitting {
				e.PreventDefault()
				win.Hide()
			}
		})
		a.panelMu.Lock()
		a.settingsWin = win
		a.panelMu.Unlock()
	} else {
		win.SetTitle(i18n.T(lang, i18n.KeySettingsTitle))
		win.Invalidate()
	}

	win.Show()
	win.Focus()
	mygo.App.Focus()
}

func (a *openPasteApp) openOnboarding(step onboardingStepID) {
	a.dispatch(domain.ActionHide{})
	a.hidePanel()
	lang := a.currentLang()
	a.onboardingState.StepIndex = max(0, slices.Index(onboardingStepsForOS(runtime.GOOS), step))

	win := a.onboardingWindow()
	if win == nil {
		win = mygo.NewWindow(mygo.WindowOptions{
			Title:     i18n.T(lang, i18n.KeyOnboardingTitle),
			Width:     540,
			Height:    420,
			MinWidth:  480,
			MinHeight: 380,
			Content:   mygoui.View(a.onboardingView),
		})
		win.OnClose(func(e *mygo.CloseEvent) {
			if !a.state.Quitting {
				e.PreventDefault()
				a.completeOnboarding()
			}
		})
		a.panelMu.Lock()
		a.onboardingWin = win
		a.panelMu.Unlock()
	} else {
		win.SetTitle(i18n.T(lang, i18n.KeyOnboardingTitle))
		win.Invalidate()
	}

	win.Show()
	win.Focus()
	mygo.App.Focus()
}

func (a *openPasteApp) completeOnboarding() {
	_ = a.updateSettings(func(s *app.Settings) {
		s.OnboardingCompleted = true
	})
	if win := a.onboardingWindow(); win != nil {
		win.Hide()
	}
}

func (a *openPasteApp) checkForUpdates() {
	lang := a.currentLang()
	if !mygo.Updater.Enabled() {
		a.settingsState.UpdateChecking = false
		a.settingsState.UpdateError = ""
		a.settingsState.UpdateStatus = i18n.T(lang, i18n.KeySettingsUpdaterDisabled)
		a.invalidateAllWindows()
		return
	}
	if a.settingsState.UpdateChecking {
		return
	}
	a.settingsState.UpdateChecking = true
	a.settingsState.UpdateError = ""
	a.settingsState.UpdateStatus = i18n.T(lang, i18n.KeySettingsCheckingUpdates)
	a.invalidateAllWindows()

	go func() {
		ctx, cancel := context.WithTimeout(a.bgCtx, 15*time.Second)
		update, err := mygo.Updater.Check(ctx)
		cancel()

		targetWin := a.settingsWindow()
		if targetWin == nil {
			targetWin = a.window()
		}
		if targetWin == nil {
			return
		}
		targetWin.Update(func() {
			curLang := a.currentLang()
			a.settingsState.UpdateChecking = false
			if err != nil {
				a.pendingUpdate = nil
				a.settingsState.UpdateAvailableVersion = ""
				a.settingsState.UpdateStatus = ""
				a.settingsState.UpdateError = i18n.Tf(curLang, i18n.KeySettingsUpdateFailed, err)
			} else if update == nil {
				a.pendingUpdate = nil
				a.settingsState.UpdateAvailableVersion = ""
				a.settingsState.UpdateError = ""
				a.settingsState.UpdateStatus = i18n.T(curLang, i18n.KeySettingsUpToDate)
			} else {
				a.pendingUpdate = update
				a.settingsState.UpdateAvailableVersion = update.Version
				a.settingsState.UpdateError = ""
				a.settingsState.UpdateStatus = i18n.Tf(curLang, i18n.KeySettingsUpdateAvailable, update.Version)
			}
			a.invalidateAllWindows()
		})
	}()
}

func (a *openPasteApp) installPendingUpdate() {
	if a.pendingUpdate == nil || a.settingsState.UpdateInstalling {
		return
	}
	pending := a.pendingUpdate
	lang := a.currentLang()
	a.settingsState.UpdateInstalling = true
	a.settingsState.UpdateError = ""
	a.settingsState.UpdateStatus = i18n.T(lang, i18n.KeySettingsInstallingUpdate)
	a.invalidateAllWindows()

	go func() {
		ctx, cancel := context.WithTimeout(a.bgCtx, 5*time.Minute)
		err := pending.Install(ctx, nil)
		cancel()

		targetWin := a.settingsWindow()
		if targetWin == nil {
			targetWin = a.window()
		}
		if err != nil {
			if targetWin != nil {
				targetWin.Update(func() {
					a.settingsState.UpdateInstalling = false
					a.settingsState.UpdateStatus = ""
					a.settingsState.UpdateError = i18n.Tf(a.currentLang(), i18n.KeySettingsInstallFailed, err)
					a.invalidateAllWindows()
				})
			}
			return
		}
		mygo.App.Relaunch()
	}()
}

func (a *openPasteApp) settingsView(c *mygoui.Context) {
	hooks := settingsViewHooks{
		GOOS:             runtime.GOOS,
		Version:          AppVersion,
		Settings:         a.settings.Get(),
		SourceApps:       a.sourceApps,
		Installed:        a.installedApps,
		Bitmaps:          a.bitmaps,
		DataDir:          a.dataDir,
		State:            &a.settingsState,
		OnUpdateSettings: a.updateSettings,
		OnApplyShortcut:  a.applyShortcut,
		OnRecording:      a.recordingShortcut,
		OnClearHistory: func() {
			a.runStoreMutationWithNotice("clear history", func(ctx context.Context) error {
				_, err := a.store.ClearHistory(ctx)
				return err
			}, true, false, i18n.T(a.currentLang(), i18n.KeyNoticeHistoryCleared))
		},
		OnOpenDataFolder: func() {
			mygo.Shell.ShowItemInFolder(a.dataDir)
		},
		OnCheckForUpdates: a.checkForUpdates,
		OnInstallUpdate:   a.installPendingUpdate,
		OnOpenOnboarding: func() {
			a.openOnboarding(onboardingStepMacWelcome)
		},
	}
	if storeEdition {
		hooks.OnCheckForUpdates, hooks.OnInstallUpdate = nil, nil
	}
	renderSettingsView(c, hooks)
}

func (a *openPasteApp) onboardingView(c *mygoui.Context) {
	hasAccessibility := false
	if a.system != nil {
		hasAccessibility = a.system.HasAccessibility()
	}
	renderOnboardingView(c, onboardingViewHooks{
		GOOS:                 runtime.GOOS,
		Settings:             a.settings.Get(),
		HasAccessibility:     hasAccessibility,
		State:                &a.onboardingState,
		ChoosesPasteTargets:  platform.ChoosesPasteTargets(),
		OnGuideAccessibility: a.requestAccessibility,
		OnToggleOpenAtLogin: func(enabled bool) {
			_ = a.updateSettings(func(s *app.Settings) {
				s.OpenAtLogin = enabled
			})
		},
		OnComplete: a.completeOnboarding,
		OnSkip:     a.completeOnboarding,
	})
}

func (a *openPasteApp) cleanup() {
	a.cleanupOnce.Do(func() {
		a.panelMu.Lock()
		a.closed = true
		a.panel = nil
		a.settingsWin = nil
		a.onboardingWin = nil
		preview := a.previewWin
		a.previewWin = nil
		a.panelMu.Unlock()
		if preview != nil {
			preview.Close()
		}

		if a.bgCancel != nil {
			a.bgCancel()
		}
		if a.stopClipboard != nil {
			a.stopClipboard()
			a.stopClipboard = nil
		}
		if a.linkFetcher != nil {
			a.linkFetcher.Close()
		}
		if a.store != nil {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			if _, _, err := a.store.PurgeSoftDeleted(ctx); err != nil {
				log.Printf("openpaste: purge soft-deleted on quit failed: %v", err)
			}
			cancel()
			if err := a.store.Close(); err != nil {
				log.Printf("openpaste: close store failed: %v", err)
			}
		}
		if a.bitmaps != nil {
			a.bitmaps.Clear()
		}
		mygo.GlobalShortcut.UnregisterAll()
		if a.tray != nil {
			a.tray.Destroy()
			a.tray = nil
		}
	})
}

func (a *openPasteApp) window() *mygo.Window {
	a.panelMu.RLock()
	defer a.panelMu.RUnlock()
	if a.closed {
		return nil
	}
	return a.panel
}

func (a *openPasteApp) settingsWindow() *mygo.Window {
	a.panelMu.RLock()
	defer a.panelMu.RUnlock()
	if a.closed {
		return nil
	}
	return a.settingsWin
}

func (a *openPasteApp) onboardingWindow() *mygo.Window {
	a.panelMu.RLock()
	defer a.panelMu.RUnlock()
	if a.closed {
		return nil
	}
	return a.onboardingWin
}

func (a *openPasteApp) invalidateAllWindows() {
	if w := a.window(); w != nil {
		w.Invalidate()
	}
	if w := a.settingsWindow(); w != nil {
		w.Invalidate()
	}
	if w := a.onboardingWindow(); w != nil {
		w.Invalidate()
	}
	if w := a.previewWindow(); w != nil {
		w.Invalidate()
	}
	if a.queue.win != nil {
		a.queue.win.Invalidate()
	}
}

func (a *openPasteApp) panelConfig() domain.PanelConfig {
	s := a.settings.Get()
	return domain.PanelConfig{
		AlwaysPastePlainText: s.AlwaysPastePlainText,
		ReopenCyclesPinboard: s.ReopenBehavior == app.ReopenNextPinboard,
	}
}

func (a *openPasteApp) dispatch(action domain.PanelAction) {
	_ = a.reduceAndApply(action)
}

func (a *openPasteApp) reduceAndApply(action domain.PanelAction) []domain.PanelEffect {
	next, effects := domain.ReducePanel(a.state, action, a.panelConfig(), time.Now().UnixMilli())
	relocked := a.state.Unlocked && !next.Unlocked
	a.state = next
	a.applyEffects(effects)
	if relocked {
		a.refreshQueuedClips()
	}
	a.syncPreviewWindow()
	a.syncQueueShortcuts()
	a.syncRelock()
	if a.hasMoreClips && !a.loadingMoreClips && len(a.state.Items) > 0 && a.state.FocusedIndex >= len(a.state.Items)-autoLoadTailThreshold {
		a.loadMoreClipsAsync()
	}
	if panel := a.window(); panel != nil {
		panel.Invalidate()
	}
	return effects
}

func (a *openPasteApp) applyEffects(effects []domain.PanelEffect) {
	for _, ef := range effects {
		switch e := ef.(type) {
		case domain.EffectShowPanel:
			a.showPanel()

		case domain.EffectHidePanel:
			a.hidePanel()

		case domain.EffectQueryClips:
			a.queryClipsAsync()

		case domain.EffectClearHistory:
			a.runStoreMutationWithNotice("clear history", func(ctx context.Context) error {
				_, err := a.store.ClearHistory(ctx)
				return err
			}, true, false, i18n.T(a.currentLang(), i18n.KeyNoticeHistoryCleared))

		case domain.EffectSoftDeleteItems:
			ids := append([]domain.ClipItemID(nil), e.ItemIDs...)
			deletedAt := time.Now().UnixMilli()
			a.runStoreMutation("soft delete clips", func(ctx context.Context) error {
				return a.store.SoftDeleteClipItems(ctx, ids, deletedAt)
			}, true, false)

		case domain.EffectRestoreItems:
			ids := append([]domain.ClipItemID(nil), e.ItemIDs...)
			a.runStoreMutation("restore clips", func(ctx context.Context) error {
				return a.store.RestoreClipItems(ctx, ids)
			}, true, false)

		case domain.EffectRenameItem:
			itemID := e.ItemID
			title := e.CustomTitle
			a.runStoreMutation("rename clip", func(ctx context.Context) error {
				return a.store.RenameClipItem(ctx, itemID, title)
			}, true, false)

		case domain.EffectPinItems:
			pinboardID := e.PinboardID
			ids := append([]domain.ClipItemID(nil), e.ItemIDs...)
			pinnedAt := time.Now().UnixMilli()
			a.runStoreMutation("pin items", func(ctx context.Context) error {
				pin := a.store.PinItem
				if e.Move {
					pin = a.store.MoveItem
				}
				for _, id := range ids {
					if err := pin(ctx, pinboardID, id, pinnedAt); err != nil {
						return err
					}
				}
				return nil
			}, true, false)

		case domain.EffectAuthenticate:
			a.authenticate()

		case domain.EffectSetPinboardLocked:
			a.handleSetPinboardLocked(e)

		case domain.EffectUnpinItem:
			pinboardID := e.PinboardID
			itemID := e.ItemID
			a.runStoreMutation("unpin item", func(ctx context.Context) error {
				return a.store.UnpinItem(ctx, pinboardID, itemID)
			}, true, false)

		case domain.EffectCreatePinboard:
			name := e.Name
			colorHex := e.Color
			createdAt := time.Now().UnixMilli()
			a.runStoreMutation("create pinboard", func(ctx context.Context) error {
				_, err := a.store.CreatePinboard(ctx, name, colorHex, createdAt)
				return err
			}, false, true)

		case domain.EffectRenamePinboard:
			id := e.ID
			name := e.Name
			colorHex := e.Color
			a.runStoreMutation("rename pinboard", func(ctx context.Context) error {
				if err := a.store.RenamePinboard(ctx, id, name); err != nil {
					return err
				}
				return a.store.UpdatePinboardColor(ctx, id, colorHex)
			}, false, true)

		case domain.EffectDeletePinboard:
			id := e.ID
			a.runStoreMutation("delete pinboard", func(ctx context.Context) error {
				return a.store.DeletePinboard(ctx, id)
			}, true, true)

		case domain.EffectReorderPinboards:
			ids := append([]domain.PinboardID(nil), e.OrderedIDs...)
			a.runStoreMutation("reorder pinboards", func(ctx context.Context) error {
				return a.store.ReorderPinboards(ctx, ids)
			}, false, true)

		case domain.EffectReorderPinboardItems:
			pinboardID := e.PinboardID
			ids := append([]domain.ClipItemID(nil), e.OrderedIDs...)
			a.runStoreMutation("reorder pinboard items", func(ctx context.Context) error {
				return a.store.ReorderPinboardItems(ctx, pinboardID, ids)
			}, true, false)

		case domain.EffectPaste:
			a.handlePasteEffect(e)

		case domain.EffectOpenItem:
			a.handleOpenItemEffect(e)

		case domain.EffectCreateTextItem:
			a.handleCreateTextItemEffect(e)

		case domain.EffectLoadPreview:
			a.handleLoadPreviewEffect(e)

		case domain.EffectUpdateClipText:
			a.handleUpdateClipTextEffect(e)

		case domain.EffectRotateImage:
			a.handleRotateImageEffect(e)

		case domain.EffectShareItems:
			a.handleShareEffect(e)
		}
	}
}

func (a *openPasteApp) handlePasteEffect(e domain.EffectPaste) {
	if a.pasteService == nil {
		return
	}
	itemIDs := append([]domain.ClipItemID(nil), e.ItemIDs...)
	plainText := e.PlainText
	copyOnly := e.CopyOnly || !a.settings.Get().PasteDirectly

	go func() {
		ctx, cancel := context.WithTimeout(a.bgCtx, startupShutdownTimeout)
		defer cancel()

		outcome, err := a.pasteService.Paste(ctx, app.PasteRequest{
			ItemIDs:   itemIDs,
			PlainText: plainText,
			CopyOnly:  copyOnly,
			BeforeInject: func() {
				a.onMain(ctx, a.hidePanel)
			},
		})
		if err != nil {
			if a.bgCtx.Err() == nil {
				log.Printf("openpaste: paste failed (%d items, plainText=%v, copyOnly=%v): %v",
					len(itemIDs), plainText, copyOnly, err)
			}
			return
		}

		if outcome.Mode == app.PasteModeFallbackAccessibility {
			if win := a.window(); win != nil {
				win.Update(func() {
					a.dispatch(domain.ActionAskToPaste{Text: i18n.T(a.currentLang(), i18n.KeyNoticeAccessibilityFallb)})
				})
			}
		}
	}()
}

func (a *openPasteApp) handleOpenItemEffect(e domain.EffectOpenItem) {
	if a.pasteService == nil {
		return
	}
	itemID := e.ItemID
	go func() {
		ctx, cancel := context.WithTimeout(a.bgCtx, startupShutdownTimeout)
		err := a.pasteService.OpenItem(ctx, itemID)
		cancel()
		if err != nil {
			if a.bgCtx.Err() == nil {
				log.Printf("openpaste: open item %s failed: %v", itemID, err)
			}
			return
		}
		if win := a.window(); win != nil {
			win.Update(func() {
				a.dispatch(domain.ActionHide{})
			})
		}
	}()
}

func (a *openPasteApp) handleCreateTextItemEffect(e domain.EffectCreateTextItem) {
	if a.pasteService == nil {
		return
	}
	text := e.Text
	var pinboardID *domain.PinboardID
	if e.PinboardID != nil {
		id := *e.PinboardID
		pinboardID = &id
	}
	a.runStoreMutation("create text item", func(ctx context.Context) error {
		_, err := a.pasteService.CreateTextItem(ctx, text, pinboardID)
		return err
	}, true, false)
}

// guideAccessibility helps the user let OpenPaste paste into other apps. Where
// they have to find it in a list themselves, the welcome guide says how.
func (a *openPasteApp) guideAccessibility() {
	if platform.ChoosesPasteTargets() {
		a.openOnboarding(onboardingStepMacAccess)
		return
	}
	a.requestAccessibility()
}

func (a *openPasteApp) requestAccessibility() {
	if a.system == nil {
		return
	}
	if !a.settings.Get().PasteDirectly {
		_ = a.updateSettings(func(s *app.Settings) { s.PasteDirectly = true })
	}
	go func() {
		if !a.system.HasAccessibility() && !a.system.RequestAccessibility() {
			if err := permissionflow.OpenSettings(permissionflow.Accessibility); err != nil {
				log.Printf("openpaste: open the settings for pasting: %v", err)
			}
		}
		if !a.accessibilityGuideActive.CompareAndSwap(false, true) {
			return
		}
		defer a.accessibilityGuideActive.Store(false)
		if a.waitForAccessibility() {
			a.onMain(a.bgCtx, func() {
				a.dispatch(domain.ActionSetNotice{Text: i18n.T(a.currentLang(), i18n.KeyNoticeAccessibilityReady)})
				a.pasteQueueChanged()
				a.invalidateAllWindows()
			})
		}
	}()
}

func (a *openPasteApp) waitForAccessibility() bool {
	ctx, cancel := context.WithTimeout(a.bgCtx, accessibilityWait)
	defer cancel()
	ticker := time.NewTicker(accessibilityPoll)
	defer ticker.Stop()
	for !a.system.HasAccessibility() {
		select {
		case <-ctx.Done():
			return false
		case <-ticker.C:
		}
	}
	return true
}

func (a *openPasteApp) chooseCopyOnly() {
	_ = a.updateSettings(func(s *app.Settings) { s.PasteDirectly = false })
	a.dispatch(domain.ActionSetNotice{})
	a.dispatch(domain.ActionHide{})
}

func (a *openPasteApp) notifyStoreChanged() {
	panel := a.window()
	if panel == nil {
		return
	}
	panel.Update(func() {
		a.refreshLoadedClipsAsync()
		a.reloadSourceAppsAsync()
	})
}

func (a *openPasteApp) reloadSourceAppsAsync() {
	if a.store == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(a.bgCtx, startupShutdownTimeout)
		apps, err := a.store.ListSourceApps(ctx)
		cancel()
		if err != nil {
			if a.bgCtx.Err() == nil {
				log.Printf("openpaste: list source apps failed: %v", err)
			}
			return
		}
		win := a.window()
		if win == nil {
			return
		}
		win.Update(func() {
			a.sourceApps = apps
			a.invalidateAllWindows()
		})
	}()
}

func trimClipsPageLimit(items []domain.ClipCardSummary, limit int) ([]domain.ClipCardSummary, bool) {
	if limit <= 0 {
		limit = maxPanelCards
	}
	if len(items) > limit {
		return items[:limit], true
	}
	return items, false
}

func trimClipsPage(items []domain.ClipCardSummary) ([]domain.ClipCardSummary, bool) {
	return trimClipsPageLimit(items, maxPanelCards)
}

func (a *openPasteApp) queryClipsAsync() {
	a.queryClipsWithLimitAsync(maxPanelCards)
}

func (a *openPasteApp) refreshLoadedClipsAsync() {
	limit := max(maxPanelCards, len(a.state.Items))
	a.queryClipsWithLimitAsync(limit)
	a.refreshQueuedClips()
	a.imageText.Wake()
}

func (a *openPasteApp) queryClipsWithLimitAsync(limit int) {
	if a.store == nil {
		return
	}
	panel := a.window()
	if panel == nil {
		return
	}
	if limit < maxPanelCards {
		limit = maxPanelCards
	}
	seq := a.querySeq.Add(1)
	a.hasMoreClips = false
	a.loadingMoreClips = false
	query := a.state.BuildSearchQuery(time.Now().UnixMilli(), limit+1, 0)

	go func() {
		ctx, cancel := context.WithTimeout(a.bgCtx, startupShutdownTimeout)
		items, err := a.store.SearchClips(ctx, query)
		cancel()
		if err != nil {
			if a.bgCtx.Err() == nil {
				log.Printf("openpaste: query clips failed: %v", err)
			}
			return
		}
		page, hasMore := trimClipsPageLimit(items, limit)
		win := a.window()
		if win == nil {
			return
		}
		win.Update(func() {
			if a.querySeq.Load() != seq {
				return
			}
			a.hasMoreClips = hasMore
			a.loadingMoreClips = false
			a.dispatch(domain.ActionItemsLoaded{Items: page})
		})
	}()
}

func (a *openPasteApp) loadMoreClipsAsync() {
	if !a.hasMoreClips || a.loadingMoreClips || a.store == nil {
		return
	}
	panel := a.window()
	if panel == nil {
		return
	}
	a.loadingMoreClips = true
	panel.Invalidate()

	seq := a.querySeq.Load()
	offset := len(a.state.Items)
	query := a.state.BuildSearchQuery(time.Now().UnixMilli(), maxPanelCards+1, offset)

	go func() {
		ctx, cancel := context.WithTimeout(a.bgCtx, startupShutdownTimeout)
		items, err := a.store.SearchClips(ctx, query)
		cancel()
		if err != nil {
			if a.bgCtx.Err() == nil {
				log.Printf("openpaste: load more clips (offset=%d) failed: %v", offset, err)
			}
			if win := a.window(); win != nil {
				win.Update(func() {
					if a.querySeq.Load() != seq {
						return
					}
					a.loadingMoreClips = false
					win.Invalidate()
				})
			}
			return
		}
		page, hasMore := trimClipsPage(items)
		win := a.window()
		if win == nil {
			return
		}
		win.Update(func() {
			if a.querySeq.Load() != seq {
				return
			}
			a.hasMoreClips = hasMore
			a.loadingMoreClips = false
			a.dispatch(domain.ActionItemsAppended{Items: page})
		})
	}()
}

func (a *openPasteApp) reloadPinboardsAsync() {
	if a.store == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(a.bgCtx, startupShutdownTimeout)
		pinboards, err := a.store.ListPinboards(ctx)
		cancel()
		if err != nil {
			if a.bgCtx.Err() == nil {
				log.Printf("openpaste: list pinboards failed: %v", err)
			}
			return
		}
		win := a.window()
		if win == nil {
			return
		}
		win.Update(func() {
			a.dispatch(domain.ActionPinboardsLoaded{Pinboards: pinboards})
		})
	}()
}

func (a *openPasteApp) runStoreMutation(
	op string,
	fn func(ctx context.Context) error,
	refreshClips bool,
	refreshPinboards bool,
) {
	a.runStoreMutationWithNotice(op, fn, refreshClips, refreshPinboards, "")
}

func (a *openPasteApp) runStoreMutationWithNotice(
	op string,
	fn func(ctx context.Context) error,
	refreshClips bool,
	refreshPinboards bool,
	successNotice string,
) {
	if a.store == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(a.bgCtx, startupShutdownTimeout)
		err := fn(ctx)
		cancel()
		if err != nil {
			if a.bgCtx.Err() == nil {
				log.Printf("openpaste: %s failed: %v", op, err)
			}
			successNotice = ""
		}
		win := a.window()
		if win == nil {
			return
		}
		win.Update(func() {
			if successNotice != "" {
				a.dispatch(domain.ActionSetNotice{Text: successNotice})
			}
			if refreshPinboards {
				a.reloadPinboardsAsync()
			}
			if refreshClips {
				a.refreshLoadedClipsAsync()
			}
		})
	}()
}

func (a *openPasteApp) view(c *mygoui.Context) {
	var blobs *storage.BlobStore
	if a.store != nil {
		blobs = a.store.Blobs()
	}

	var shareServices func([]domain.ClipItemID) []shareMenuEntry
	if platform.ShareSupported {
		shareServices = a.shareServices
	}

	renderPanelView(c, a.state, panelViewHooks{
		Store:                a.store,
		Files:                a.files,
		Blobs:                blobs,
		Bitmaps:              a.bitmaps,
		Settings:             a.settings.Get(),
		SourceApps:           a.sourceApps,
		UIState:              &a.uiState,
		Resizing:             a.resizing,
		HasMoreClips:         a.hasMoreClips,
		LoadingMoreClips:     a.loadingMoreClips,
		MoreMenuOpen:         &a.moreMenuOpen,
		OnFocusedCardBounds:  a.noteFocusedCardBounds,
		PasteTarget:          a.pasteTarget,
		ShareServices:        shareServices,
		OnAction:             a.dispatch,
		OnLoadMore:           a.loadMoreClipsAsync,
		OnTogglePause:        a.togglePaused,
		QueueOpen:            a.queue.clips.IsOpen(),
		OnToggleQueue:        a.togglePasteQueue,
		OnQueueClips:         a.queueClips,
		OnExtractText:        a.extractImageText,
		OnOpenSettings:       a.openSettings,
		OnGuideAccessibility: a.guideAccessibility,
		OnCopyOnly:           a.chooseCopyOnly,
		OnQuit: func() {
			mygo.App.Quit()
		},
		OnResizeStart: a.beginResize,
		OnResizeDrag:  a.updateResize,
		OnResizeEnd:   a.endResize,
	})
}

func trayIconPNG(monochrome bool, paused bool) []byte {
	const size = 32
	img := image.NewNRGBA(image.Rect(0, 0, size, size))

	boardColor := color.NRGBA{R: 37, G: 99, B: 235, A: 255}
	clipColor := color.NRGBA{R: 30, G: 41, B: 59, A: 255}
	lineColor := color.NRGBA{R: 248, G: 250, B: 252, A: 255}
	pauseColor := color.NRGBA{R: 245, G: 158, B: 11, A: 255}
	cutout := color.NRGBA{}

	if monochrome {
		alpha := uint8(255)
		if paused {
			alpha = 140
		}
		boardColor = color.NRGBA{R: 0, G: 0, B: 0, A: alpha}
		clipColor = boardColor
		lineColor = cutout
		pauseColor = color.NRGBA{R: 0, G: 0, B: 0, A: 255}
	} else if paused {
		boardColor = color.NRGBA{R: 100, G: 116, B: 139, A: 255}
		clipColor = color.NRGBA{R: 71, G: 85, B: 105, A: 255}
	}

	fillRoundedRect(img, 6, 6, 26, 29, 3, boardColor)
	if monochrome {
		fillRoundedRect(img, 9, 9, 23, 26, 1, cutout)
		if paused {
			fillRect(img, 12, 13, 15, 23, pauseColor)
			fillRect(img, 17, 13, 20, 23, pauseColor)
		} else {
			fillRect(img, 11, 14, 21, 16, boardColor)
			fillRect(img, 11, 19, 19, 21, boardColor)
		}
	} else {
		if paused {
			fillRect(img, 11, 13, 15, 23, pauseColor)
			fillRect(img, 17, 13, 21, 23, pauseColor)
		} else {
			fillRect(img, 10, 14, 22, 16, lineColor)
			fillRect(img, 10, 19, 19, 21, lineColor)
		}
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

package ui

import (
	"context"
	_ "embed"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/DeepenLau/HamClip/internal/app"
	"github.com/DeepenLau/HamClip/internal/domain"
	"github.com/DeepenLau/HamClip/internal/platform"
	"github.com/DeepenLau/HamClip/internal/storage"
	"github.com/DeepenLau/HamClip/internal/ui/i18n"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/permissionflow"
	mygoui "github.com/egoist/mygo/ui"
)

const (
	startupShutdownTimeout = 5 * time.Second
	autoUpdateInitialDelay = 15 * time.Second
	autoUpdateInterval     = 12 * time.Hour
	autoUpdateTick         = time.Hour
	accessibilityWait      = 10 * time.Minute
	accessibilityPoll      = 500 * time.Millisecond
	autoLoadTailThreshold  = 10
)

// AppVersion is injected at release build time via:
// -ldflags "-X github.com/DeepenLau/HamClip/internal/ui.AppVersion=..."
var AppVersion = "0.1.0"

type hamClipApp struct {
	version      string
	storeManaged bool
	ext          Options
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
	imports      *app.ImportService
	// importSources are the ones found when the settings or the guide opened.
	importSources []app.Located
	bitmaps       *BitmapCache

	bgCtx    context.Context
	bgCancel context.CancelFunc

	panelMu       sync.RWMutex
	panel         *mygo.Window
	settingsWin   *mygo.Window
	onboardingWin *mygo.Window
	previewWin    *mygo.Window
	closed        bool

	stopClipboard       func()
	tray                *mygo.Tray
	trayPauseItem       *mygo.MenuItem
	shortcuts           *globalShortcuts
	queue               pasteQueueState
	authenticating      bool
	relock              *time.Timer
	menuBeforeRecording *mygo.Menu
	cleanupOnce         sync.Once

	state              domain.PanelState
	sourceApps         []domain.SourceApp
	uiState            panelUIState
	settingsState      settingsViewState
	installedApps      *installedApps
	onboardingState    onboardingViewState
	panelHeight        int
	panelWidth         int
	panelBounds        domain.Rect
	panelFocused       bool
	previewClosing     bool
	previewVertical    bool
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
	updater            appUpdaterState

	querySeq                 atomic.Uint64
	accessibilityGuideActive atomic.Bool
	startupPruneDone         atomic.Bool
}

func Run() error {
	return RunWithOptions(Options{})
}

func RunWithOptions(opts Options) error {
	version := strings.TrimSpace(opts.Version)
	if version == "" {
		version = AppVersion
	}
	storeManaged := opts.StoreManagedUpdates || storeEdition

	mygo.App.SetName("HamClip")
	mygo.App.SetVersion(version)
	mygo.App.SetLanguages(string(i18n.LangEn), string(i18n.LangZhHans))
	// The sandbox has no room for the lock, and the store edition does not need
	// one: its Info.plist prohibits a second instance.
	if !storeManaged && !mygo.App.RequestSingleInstanceLock() {
		return nil
	}
	mygo.App.SetActivationPolicy(mygo.ActivationPolicyAccessory)
	mygo.App.OnWindowAllClosed(func() {})

	dataDir, err := resolveDataDir()
	if err != nil {
		return fmt.Errorf("hamclip: resolve data dir: %w", err)
	}
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return fmt.Errorf("hamclip: create data dir %q: %w", dataDir, err)
	}

	initCtx, initCancel := context.WithTimeout(context.Background(), startupShutdownTimeout)
	store, err := storage.Open(initCtx, dataDir)
	initCancel()
	if err != nil {
		return fmt.Errorf("hamclip: open store: %w", err)
	}

	settings, err := app.NewSettingsStore(dataDir)
	if err != nil {
		_ = store.Close()
		return fmt.Errorf("hamclip: load settings: %w", err)
	}

	shareDir := resolveShareExportDir()
	clearShareExports(shareDir, dataDir)

	bgCtx, bgCancel := context.WithCancel(context.Background())

	a := &hamClipApp{
		version:      version,
		storeManaged: storeManaged,
		ext:          opts,
		dataDir:      dataDir,
		shareDir:     shareDir,
		store:        store,
		settings:     settings,
		system:       platform.NewSystem(),
		bitmaps:      NewBitmapCache(DefaultBitmapCacheBytes),
		bgCtx:        bgCtx,
		bgCancel:     bgCancel,
		state:        domain.NewPanelState(),
		panelHeight:  settings.Get().PanelHeight,
		queue:        pasteQueueState{pastes: make(chan []domain.QueuedClip, maxWaitingPastes)},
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
		Source:       app.NewMyGoClipboard(),
		Store:        a.store,
		Settings:     a.settings,
		FrontApp:     a.system,
		IconLoader:   app.MyGoFileIconLoader,
		LinkFetcher:  a.linkFetcher,
		FileAccess:   a.files,
		CanRecord:    a.canRecord,
		CanAutoPrune: a.canAutoPrune,
		OnCaptured: func(res storage.UpsertClipResult) {
			a.queueCaptured(res.ID)
			a.notifyStoreChanged()
		},
	})
	if err != nil {
		a.linkFetcher.Close()
		_ = a.store.Close()
		bgCancel()
		return fmt.Errorf("hamclip: init clipboard service: %w", err)
	}
	a.clipboard = clipSvc

	pasteSvc, err := app.NewPasteService(app.PasteServiceConfig{
		Store:          a.store,
		Writer:         app.NewMyGoClipboardWriter(),
		Opener:         app.NewMyGoShellOpener(),
		Sound:          app.NewMyGoSoundPlayer(),
		System:         pasteSystem{System: a.system, app: a},
		Settings:       a.settings,
		FileAccess:     a.files,
		CanDirectPaste: a.canDirectPaste,
	})
	if err != nil {
		a.linkFetcher.Close()
		_ = a.store.Close()
		bgCancel()
		return fmt.Errorf("hamclip: init paste service: %w", err)
	}
	a.pasteService = pasteSvc
	a.imageText = app.NewImageTextService(a.store, platform.RecognizeText)
	a.imports = app.NewImportService(app.ImportServiceConfig{
		Store: a.store, Settings: a.settings, DataDir: a.dataDir, Sources: opts.ImportSources,
		OnState: func() {
			if win := a.settingsWindow(); win != nil {
				win.Invalidate()
			}
		},
		OnStored: a.importStored,
	})
	shortcuts := app.NewShortcutsService(a.store, a.pasteService, a.notifyStoreChanged)
	if err := platform.ServeShortcuts(func(request []byte) []byte { return shortcuts.Handle(a.bgCtx, request) }); err != nil {
		log.Printf("hamclip: %v", err)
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
	if !a.storeManaged {
		a.registerUpdateNotificationHandler()
	}
	mygo.App.WhenReady(a.onReady)

	err = mygo.App.Run()
	a.cleanup()
	return err
}

// resolveDataDir prefers the folder the system keeps other apps out of, and
// takes the history along the first time it finds one.
func resolveDataDir() (string, error) {
	if envDir := strings.TrimSpace(os.Getenv("HAMCLIP_DATA_DIR")); envDir != "" {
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
		log.Printf("hamclip: move data dir to %q: %v", protected, err)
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

func (a *hamClipApp) onReady() {
	settings := a.settings.Get()

	a.initPanel(settings)
	a.syncLocale(settings)
	a.startExtension()
	a.loadInitialState()

	a.stopClipboard = a.clipboard.Start(app.SubscribeMyGoClipboard)
	a.startBackgroundMaintenance()
	go a.runQueuedPastes()
	go a.imageText.Run(a.bgCtx)
	a.imports.Recover()
	mygo.Power.OnSuspend(func() { a.dispatch(domain.ActionLockNow{}) })
	mygo.Power.OnLockScreen(func() { a.dispatch(domain.ActionLockNow{}) })
	if a.ext.OnResume != nil {
		mygo.Power.OnResume(a.ext.OnResume)
	}
	a.registerGlobalShortcuts(settings)
	a.syncTray(settings)

	if !settings.OnboardingCompleted {
		a.openOnboarding(onboardingStepMacWelcome)
	}
}

func (a *hamClipApp) loadInitialState() {
	ctx, cancel := context.WithTimeout(a.bgCtx, startupShutdownTimeout)
	defer cancel()

	if pinboards, err := a.store.ListPinboards(ctx); err != nil {
		log.Printf("hamclip: list initial pinboards: %v", err)
	} else {
		a.dispatch(domain.ActionPinboardsLoaded{Pinboards: pinboards})
	}

	if sourceApps, err := a.store.ListSourceApps(ctx); err != nil {
		log.Printf("hamclip: list initial source apps: %v", err)
	} else {
		a.sourceApps = sourceApps
	}

	query := a.state.BuildSearchQuery(time.Now().UnixMilli(), maxPanelCards+1, 0)
	if items, err := a.store.SearchClips(ctx, query); err != nil {
		log.Printf("hamclip: load initial clips: %v", err)
	} else {
		page, hasMore := trimClipsPage(items)
		a.hasMoreClips = hasMore
		a.loadingMoreClips = false
		a.dispatch(domain.ActionItemsLoaded{Items: page})
	}
}

func (a *hamClipApp) currentLang() i18n.Lang {
	choice := app.LocaleAuto
	if a.settings != nil {
		choice = a.settings.Get().Locale
	}
	switch choice {
	case app.LocaleZhHans:
		return i18n.LangZhHans
	case app.LocaleEn:
		return i18n.LangEn
	}
	return i18n.Resolve(string(choice), mygo.App.Locale())
}

func (a *hamClipApp) syncLocale(settings app.Settings) {
	switch settings.Locale {
	case app.LocaleZhHans:
		mygo.App.SetLocale(string(i18n.LangZhHans))
	case app.LocaleEn:
		mygo.App.SetLocale(string(i18n.LangEn))
	default:
		mygo.App.SetLocale("")
	}
}

func (a *hamClipApp) startBackgroundMaintenance() {
	if a.canAutoPrune() {
		a.maybeRunStartupPrune(true)
	} else {
		go a.runStartupBlobGC()
	}

	if !a.storeManaged {
		startAutoUpdateLoop(a.bgCtx, autoUpdateInitialDelay, autoUpdateTick, func() {
			a.autoUpdateTick(time.Now())
		})
	}
}

func (a *hamClipApp) runStartupBlobGC() {
	if a.bgCtx == nil || a.bgCtx.Err() != nil || a.store == nil {
		return
	}
	if _, err := a.store.GCOrphanBlobs(a.bgCtx); err != nil && a.bgCtx.Err() == nil {
		log.Printf("hamclip: startup orphan blob gc failed: %v", err)
	}
}

func (a *hamClipApp) maybeRunStartupPrune(runGC bool) {
	if a.clipboard == nil || !a.canAutoPrune() {
		return
	}
	if !a.startupPruneDone.CompareAndSwap(false, true) {
		return
	}
	go func() {
		pruneRes, err := a.clipboard.PruneExpiredHistory(a.bgCtx)
		if err != nil {
			if a.bgCtx.Err() == nil {
				log.Printf("hamclip: startup history prune failed: %v", err)
			}
		} else if pruneRes.DeletedCount > 0 || pruneRes.RetainedInPinboards > 0 {
			a.notifyStoreChanged()
		}
		if runGC {
			a.runStartupBlobGC()
		}
	}()
}

func (a *hamClipApp) canRecord() bool {
	return a.ext.Capabilities.CanRecord == nil || a.ext.Capabilities.CanRecord()
}

func (a *hamClipApp) canDirectPaste() bool {
	return a.ext.Capabilities.CanDirectPaste == nil || a.ext.Capabilities.CanDirectPaste()
}

func (a *hamClipApp) canPasteQueue() bool {
	return a.ext.Capabilities.CanPasteQueue == nil || a.ext.Capabilities.CanPasteQueue()
}

func (a *hamClipApp) canAutoPrune() bool {
	return a.ext.Capabilities.CanAutoPrune == nil || a.ext.Capabilities.CanAutoPrune()
}

func (a *hamClipApp) startExtension() {
	if a.ext.OnStart == nil {
		return
	}
	a.ext.OnStart(a.bgCtx, Runtime{
		DataDir:             a.dataDir,
		Notify:              a.notifyExtensionChanged,
		OpenSettingsSection: a.openSettingsSection,
		OpenURL:             mygo.Shell.OpenExternal,
	})
}

func (a *hamClipApp) applyExtensionChange() {
	if a.isClosed() {
		return
	}
	if !a.canPasteQueue() && a.queue.clips.IsOpen() {
		a.closePasteQueue()
	}
	if a.canAutoPrune() {
		a.maybeRunStartupPrune(false)
	}
	if a.settings != nil {
		a.rebuildTrayMenu(a.settings.Get())
	}
	a.invalidateAllWindows()
}

func (a *hamClipApp) isClosed() bool {
	a.panelMu.RLock()
	defer a.panelMu.RUnlock()
	return a.closed
}

func (a *hamClipApp) notifyExtensionChanged() {
	if a.isClosed() {
		return
	}
	win := a.window()
	if win == nil {
		win = a.settingsWindow()
	}
	if win == nil {
		win = a.onboardingWindow()
	}
	if win != nil {
		win.Update(a.applyExtensionChange)
	}
}

func (a *hamClipApp) openSettingsSection(sectionID string) {
	if idx := settingsSectionIndex(sectionID, a.ext.SettingsSection); idx >= 0 {
		a.settingsState.Section = idx
		if a.ext.SettingsSection != nil && a.ext.SettingsSection.ID == sectionID && a.ext.SettingsSection.OnOpen != nil {
			a.ext.SettingsSection.OnOpen()
		}
	}
	a.openSettings()
}

func (a *hamClipApp) activePanelBanner() *PanelBanner {
	if a.ext.PanelBanner == nil {
		return nil
	}
	b := a.ext.PanelBanner()
	if b == nil || b.Render == nil {
		return nil
	}
	return b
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

func (a *hamClipApp) pruneExpiredHistoryAsync() {
	if a.clipboard == nil {
		return
	}
	go func() {
		pruneRes, err := a.clipboard.PruneExpiredHistory(a.bgCtx)
		if err != nil {
			if a.bgCtx.Err() == nil {
				log.Printf("hamclip: history prune failed: %v", err)
			}
			return
		}
		if pruneRes.DeletedCount > 0 || pruneRes.RetainedInPinboards > 0 {
			a.notifyStoreChanged()
		}
	}()
}

func (a *hamClipApp) registerGlobalShortcuts(settings app.Settings) {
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
func (a *hamClipApp) applyShortcut(slot shortcutSlot, acc string) error {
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
				log.Printf("hamclip: restore global shortcut %q: %v", old, rollbackErr)
			}
		}
		return err
	}
	return nil
}

// recordingShortcut keeps the system from acting on the keys while the
// settings record them: the global shortcuts let go, and so does macOS's
// app menu, whose Cmd+Q, Cmd+W and Cmd+H never reach the window otherwise.
func (a *hamClipApp) recordingShortcut(active bool) {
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

func (a *hamClipApp) stopRecordingShortcut() {
	a.settingsState.record(slotNone, a.recordingShortcut)
}

func (a *hamClipApp) syncTray(settings app.Settings) {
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

func (a *hamClipApp) buildTrayMenu(settings app.Settings) *mygo.Menu {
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

	var items []*mygo.MenuItem
	if updateItem := a.trayUpdateMenuItem(lang); updateItem != nil {
		items = append(items, updateItem, mygo.Separator())
	}
	items = append(items,
		&mygo.MenuItem{
			Label:       i18n.T(lang, i18n.KeyTrayShow),
			Accelerator: toggleAcc,
			Click: func(*mygo.MenuItem, *mygo.Window) {
				a.dispatch(domain.ActionSummon{})
			},
		},
		&mygo.MenuItem{
			Label:       queueMenuLabel(lang, a.queue.clips.IsOpen()),
			Accelerator: strings.TrimSpace(settings.PasteQueueShortcut),
			Click: func(*mygo.MenuItem, *mygo.Window) {
				a.togglePasteQueue()
			},
		},
		pauseItem,
		mygo.Separator(),
	)
	if a.ext.TrayAction != nil && a.ext.TrayAction.Label != nil {
		if label := strings.TrimSpace(a.ext.TrayAction.Label(string(lang))); label != "" {
			onClick := a.ext.TrayAction.OnClick
			items = append(items, &mygo.MenuItem{
				Label: label,
				Click: func(*mygo.MenuItem, *mygo.Window) {
					if onClick != nil {
						onClick()
					}
				},
			})
		}
	}
	items = append(items,
		&mygo.MenuItem{
			Label: i18n.T(lang, i18n.KeyTraySettings),
			Click: func(*mygo.MenuItem, *mygo.Window) {
				a.openSettings()
			},
		},
		&mygo.MenuItem{
			Label:   i18n.T(lang, i18n.KeyTrayOpenAtLogin),
			Type:    mygo.MenuItemCheckbox,
			Checked: settings.OpenAtLogin,
			Click: func(item *mygo.MenuItem, _ *mygo.Window) {
				checked := item.Checked
				if err := a.updateSettings(func(s *app.Settings) {
					s.OpenAtLogin = checked
				}); err != nil {
					log.Printf("hamclip: failed to update open at login: %v", err)
				}
			},
		},
		mygo.Separator(),
		&mygo.MenuItem{Role: mygo.RoleQuit, Label: i18n.T(lang, i18n.KeyMenuQuit)},
	)
	return mygo.NewMenu(items)
}

func (a *hamClipApp) refreshTrayMenu() {
	if a.settings == nil {
		return
	}
	a.rebuildTrayMenu(a.settings.Get())
}

func (a *hamClipApp) rebuildTrayMenu(settings app.Settings) {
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

func (a *hamClipApp) setupTray(settings app.Settings) {
	lang := a.currentLang()
	menu := a.buildTrayMenu(settings)

	isMac := runtime.GOOS == "darwin"
	tooltip := i18n.T(lang, i18n.KeyTrayTooltip)
	if a.state.Paused {
		tooltip = i18n.T(lang, i18n.KeyTrayTooltipPaused)
	}
	tray, err := mygo.NewTray(mygo.TrayOptions{
		ID:             "hamclip",
		Icon:           trayIconPNG(isMac, a.state.Paused),
		IconIsTemplate: isMac,
		ToolTip:        tooltip,
		Menu:           menu,
	})
	if err != nil {
		log.Printf("hamclip: failed to create tray icon: %v", err)
		return
	}
	a.tray = tray
}

func (a *hamClipApp) togglePaused() {
	if a.clipboard == nil {
		return
	}
	paused := a.clipboard.TogglePaused()
	a.syncPausedUI(paused)
}

func (a *hamClipApp) syncPausedUI(paused bool) {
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
			log.Printf("hamclip: failed to update tray icon: %v", err)
		}
		if paused {
			a.tray.SetToolTip(i18n.T(lang, i18n.KeyTrayTooltipPaused))
		} else {
			a.tray.SetToolTip(i18n.T(lang, i18n.KeyTrayTooltip))
		}
	}
}

func (a *hamClipApp) updateSettings(mutate func(*app.Settings)) error {
	if a.settings == nil {
		return nil
	}
	prev := a.settings.Get()
	next, err := a.settings.Update(mutate)
	if err != nil {
		log.Printf("hamclip: update settings failed: %v", err)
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
			log.Printf("hamclip: set open at login (%v) failed: %v", next.OpenAtLogin, err)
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
	if mode := next.PanelMode(); mode != prev.PanelMode() {
		if a.state.Visible {
			a.repositionVisiblePanel(mode)
		}
		if a.previewWindow() != nil {
			a.syncPreviewWindow()
		}
	}

	a.invalidateAllWindows()
	return nil
}

func (a *hamClipApp) togglePanelLayout() {
	next := app.PanelLayoutVertical
	if a.currentPanelMode().IsVertical() {
		next = app.PanelLayoutHorizontal
	}
	_ = a.updateSettings(func(s *app.Settings) {
		s.PanelLayout = next
	})
}

func (a *hamClipApp) setVerticalStyle(style app.VerticalPanelStyle) {
	_ = a.updateSettings(func(s *app.Settings) {
		s.PanelLayout = app.PanelLayoutVertical
		s.VerticalStyle = style
	})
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

func (a *hamClipApp) openSettings() {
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
	a.importSources = a.imports.Locate()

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
		win.OnHide(func() {
			a.stopRecordingShortcut()
			a.imports.Dismiss()
		})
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

// chooseImport reads a source. Unless the user has allowed that before, ask
// opens a panel for its folder, which is what lets the app read it.
func (a *hamClipApp) chooseImport(source app.Located, ask func(app.Located) string) {
	if a.importAllowed(source) {
		a.imports.Scan(source.Source, source.Dir)
		return
	}
	dir := ask(source)
	if dir == "" {
		return
	}
	// The sandbox forgets the permission when the app quits.
	if !a.storeManaged && dir == source.Dir {
		if _, err := a.settings.Update(func(s *app.Settings) { s.ImportAllowedDir = dir }); err != nil {
			log.Printf("hamclip: remember the import folder: %v", err)
		}
	}
	a.imports.Scan(source.Source, dir)
}

// importAllowed only tries to read what the user has allowed before, as macOS
// tells the user of every attempt it refuses.
func (a *hamClipApp) importAllowed(source app.Located) bool {
	if a.storeManaged || a.settings.Get().ImportAllowedDir != source.Dir {
		return false
	}
	// After a failure the user may want another folder.
	if state := a.imports.State(); state.Phase == app.ImportFailed && state.Source == source.ID {
		return false
	}
	_, err := os.ReadDir(source.Dir)
	return err == nil
}

// askImportFolder waits for the user, and returns "" if they cancel.
func (a *hamClipApp) askImportFolder(source app.Located) string {
	lang := a.currentLang()
	name := source.Name(string(lang))
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Title:       i18n.Tf(lang, i18n.KeySettingsImport, name),
		Message:     i18n.Tf(lang, i18n.KeySettingsImportPanelMessage, name),
		ButtonLabel: i18n.T(lang, i18n.KeySettingsImportPanelButton),
		DefaultPath: source.Dir, Directory: true,
	})
	if err != nil {
		log.Printf("hamclip: choose import folder: %v", err)
	}
	if len(paths) != 1 {
		return ""
	}
	return paths[0]
}

// importStored shows what an import has added or taken back.
func (a *hamClipApp) importStored() {
	a.imageText.Wake()
	a.notifyStoreChanged()
	a.reloadPinboardsAsync()
}

func (a *hamClipApp) openOnboarding(step onboardingStepID) {
	a.dispatch(domain.ActionHide{})
	a.hidePanel()
	lang := a.currentLang()
	a.onboardingState.ImportFrom = nil
	if a.importSources = a.imports.Locate(); len(a.importSources) > 0 && !a.settings.Get().OnboardingCompleted {
		a.onboardingState.ImportFrom = &a.importSources[0]
	}
	a.onboardingState.StepIndex = max(0, slices.Index(onboardingStepsFor(runtime.GOOS, a.onboardingState.ImportFrom, a.ext.OnboardingStep), step))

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

func (a *hamClipApp) completeOnboarding() {
	_ = a.updateSettings(func(s *app.Settings) {
		s.OnboardingCompleted = true
	})
	if win := a.onboardingWindow(); win != nil {
		win.Hide()
	}
}

func (a *hamClipApp) settingsView(c *mygoui.Context) {
	hooks := settingsViewHooks{
		GOOS:             runtime.GOOS,
		Version:          a.version,
		Settings:         a.settings.Get(),
		SourceApps:       a.sourceApps,
		Installed:        a.installedApps,
		Bitmaps:          a.bitmaps,
		DataDir:          a.dataDir,
		State:            &a.settingsState,
		ExtSection:       a.ext.SettingsSection,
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
		Import: importHooks{
			State: a.imports.State(), Sources: a.importSources, Allowed: a.canRecord(),
			OnChoose:  func(source app.Located) { go a.chooseImport(source, a.askImportFolder) },
			OnImport:  func(keepAll bool) { a.imports.Import(keepAll) },
			OnCancel:  a.imports.Cancel,
			OnUndo:    func() { a.imports.Undo() },
			OnDismiss: a.imports.Dismiss,
		},
	}
	if a.storeManaged {
		hooks.OnCheckForUpdates, hooks.OnInstallUpdate = nil, nil
	}
	renderSettingsView(c, hooks)
}

func (a *hamClipApp) onboardingView(c *mygoui.Context) {
	hasAccessibility := false
	if a.system != nil {
		hasAccessibility = a.system.HasAccessibility()
	}
	renderOnboardingView(c, onboardingViewHooks{
		GOOS:                 runtime.GOOS,
		Settings:             a.settings.Get(),
		HasAccessibility:     hasAccessibility,
		State:                &a.onboardingState,
		ExtStep:              a.ext.OnboardingStep,
		ChoosesPasteTargets:  platform.ChoosesPasteTargets(),
		OnGuideAccessibility: a.requestAccessibility,
		OnToggleOpenAtLogin: func(enabled bool) {
			_ = a.updateSettings(func(s *app.Settings) {
				s.OpenAtLogin = enabled
			})
		},
		OnOpenImport: func() {
			a.completeOnboarding()
			a.openSettingsSection("data")
			a.settingsState.Focus = settingImport
		},
		OnComplete: a.completeOnboarding,
		OnSkip:     a.completeOnboarding,
	})
}

func (a *hamClipApp) cleanup() {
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
		if a.imports != nil {
			a.imports.Close()
		}
		if a.ext.OnClose != nil {
			a.ext.OnClose()
		}
		if a.linkFetcher != nil {
			a.linkFetcher.Close()
		}
		if a.store != nil {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			if _, _, err := a.store.PurgeSoftDeleted(ctx); err != nil {
				log.Printf("hamclip: purge soft-deleted on quit failed: %v", err)
			}
			cancel()
			if err := a.store.Close(); err != nil {
				log.Printf("hamclip: close store failed: %v", err)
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

func (a *hamClipApp) window() *mygo.Window {
	a.panelMu.RLock()
	defer a.panelMu.RUnlock()
	if a.closed {
		return nil
	}
	return a.panel
}

func (a *hamClipApp) settingsWindow() *mygo.Window {
	a.panelMu.RLock()
	defer a.panelMu.RUnlock()
	if a.closed {
		return nil
	}
	return a.settingsWin
}

func (a *hamClipApp) onboardingWindow() *mygo.Window {
	a.panelMu.RLock()
	defer a.panelMu.RUnlock()
	if a.closed {
		return nil
	}
	return a.onboardingWin
}

func (a *hamClipApp) invalidateAllWindows() {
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

func (a *hamClipApp) panelConfig() domain.PanelConfig {
	s := a.settings.Get()
	return domain.PanelConfig{
		AlwaysPastePlainText: s.AlwaysPastePlainText,
		ReopenCyclesPinboard: s.ReopenBehavior == app.ReopenNextPinboard,
	}
}

func (a *hamClipApp) dispatch(action domain.PanelAction) {
	switch action.(type) {
	case domain.ActionSummon, domain.ActionToggle:
		if a.ext.OnSummon != nil {
			a.ext.OnSummon()
		}
	}
	_ = a.reduceAndApply(action)
}

func (a *hamClipApp) reduceAndApply(action domain.PanelAction) []domain.PanelEffect {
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

func (a *hamClipApp) applyEffects(effects []domain.PanelEffect) {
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

func (a *hamClipApp) handlePasteEffect(e domain.EffectPaste) {
	if a.pasteService == nil {
		return
	}
	itemIDs := append([]domain.ClipItemID(nil), e.ItemIDs...)
	plainText := e.PlainText
	copyOnly := e.CopyOnly || !a.settings.Get().PasteDirectly || !a.canDirectPaste()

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
				log.Printf("hamclip: paste failed (%d items, plainText=%v, copyOnly=%v): %v",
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

func (a *hamClipApp) handleOpenItemEffect(e domain.EffectOpenItem) {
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
				log.Printf("hamclip: open item %s failed: %v", itemID, err)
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

func (a *hamClipApp) handleCreateTextItemEffect(e domain.EffectCreateTextItem) {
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

// guideAccessibility helps the user let HamClip paste into other apps. Where
// they have to find it in a list themselves, the welcome guide says how.
func (a *hamClipApp) guideAccessibility() {
	if platform.ChoosesPasteTargets() {
		a.openOnboarding(onboardingStepMacAccess)
		return
	}
	a.requestAccessibility()
}

func (a *hamClipApp) requestAccessibility() {
	if a.system == nil {
		return
	}
	if !a.settings.Get().PasteDirectly {
		_ = a.updateSettings(func(s *app.Settings) { s.PasteDirectly = true })
	}
	go func() {
		if !a.system.HasAccessibility() && !a.system.RequestAccessibility() {
			// The switch may already be on, but for an app signed differently,
			// such as the other edition. The guide says what to do then.
			a.onMain(a.bgCtx, func() { a.openOnboarding(onboardingStepMacAccess) })
			if err := permissionflow.OpenSettings(permissionflow.Accessibility); err != nil {
				log.Printf("hamclip: open the settings for pasting: %v", err)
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

func (a *hamClipApp) waitForAccessibility() bool {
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

func (a *hamClipApp) chooseCopyOnly() {
	_ = a.updateSettings(func(s *app.Settings) { s.PasteDirectly = false })
	a.dispatch(domain.ActionSetNotice{})
	a.dispatch(domain.ActionHide{})
}

func (a *hamClipApp) notifyStoreChanged() {
	panel := a.window()
	if panel == nil {
		return
	}
	panel.Update(func() {
		a.refreshLoadedClipsAsync()
		a.reloadSourceAppsAsync()
	})
}

func (a *hamClipApp) reloadSourceAppsAsync() {
	if a.store == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(a.bgCtx, startupShutdownTimeout)
		apps, err := a.store.ListSourceApps(ctx)
		cancel()
		if err != nil {
			if a.bgCtx.Err() == nil {
				log.Printf("hamclip: list source apps failed: %v", err)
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

func (a *hamClipApp) queryClipsAsync() {
	a.queryClipsWithLimitAsync(maxPanelCards)
}

func (a *hamClipApp) refreshLoadedClipsAsync() {
	limit := max(maxPanelCards, len(a.state.Items))
	a.queryClipsWithLimitAsync(limit)
	a.refreshQueuedClips()
	a.imageText.Wake()
}

func (a *hamClipApp) queryClipsWithLimitAsync(limit int) {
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
				log.Printf("hamclip: query clips failed: %v", err)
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

func (a *hamClipApp) loadMoreClipsAsync() {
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
				log.Printf("hamclip: load more clips (offset=%d) failed: %v", offset, err)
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

func (a *hamClipApp) reloadPinboardsAsync() {
	if a.store == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(a.bgCtx, startupShutdownTimeout)
		pinboards, err := a.store.ListPinboards(ctx)
		cancel()
		if err != nil {
			if a.bgCtx.Err() == nil {
				log.Printf("hamclip: list pinboards failed: %v", err)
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

func (a *hamClipApp) runStoreMutation(
	op string,
	fn func(ctx context.Context) error,
	refreshClips bool,
	refreshPinboards bool,
) {
	a.runStoreMutationWithNotice(op, fn, refreshClips, refreshPinboards, "")
}

func (a *hamClipApp) runStoreMutationWithNotice(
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
				log.Printf("hamclip: %s failed: %v", op, err)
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

func (a *hamClipApp) view(c *mygoui.Context) {
	var blobs *storage.BlobStore
	if a.store != nil {
		blobs = a.store.Blobs()
	}

	var shareServices func([]domain.ClipItemID) []shareMenuEntry
	if platform.ShareSupported {
		shareServices = a.shareServices
	}

	renderPanelView(c, a.state, panelViewHooks{
		Store:                 a.store,
		Files:                 a.files,
		Blobs:                 blobs,
		Bitmaps:               a.bitmaps,
		Settings:              a.settings.Get(),
		SourceApps:            a.sourceApps,
		UIState:               &a.uiState,
		Resizing:              a.resizing,
		HasMoreClips:          a.hasMoreClips,
		LoadingMoreClips:      a.loadingMoreClips,
		MoreMenuOpen:          &a.moreMenuOpen,
		OnFocusedCardBounds:   a.noteFocusedCardBounds,
		PasteTarget:           a.pasteTarget,
		ShareServices:         shareServices,
		OnAction:              a.dispatch,
		OnLoadMore:            a.loadMoreClipsAsync,
		OnToggleLayout:        a.togglePanelLayout,
		OnSelectVerticalStyle: a.setVerticalStyle,
		OnTogglePause:         a.togglePaused,
		QueueOpen:             a.queue.clips.IsOpen(),
		OnToggleQueue:         a.togglePasteQueue,
		OnQueueClips:          a.queueClips,
		OnExtractText:         a.extractImageText,
		OnOpenSettings:        a.openSettings,
		OnGuideAccessibility:  a.guideAccessibility,
		OnCopyOnly:            a.chooseCopyOnly,
		OnQuit: func() {
			mygo.App.Quit()
		},
		OnResizeStart:      a.beginResize,
		OnResizeDrag:       a.updateResize,
		OnResizeEnd:        a.endResize,
		PanelBanner:        a.activePanelBanner(),
		PanelMenuAction:    a.ext.PanelMenuAction,
		DisableDirectPaste: !a.canDirectPaste(),
		DisablePasteQueue:  !a.canPasteQueue(),
	})
}

// The tray icon: awake while recording, asleep while paused. Drawn by
// scripts/build-icons.sh from packaging/icon.
var (
	//go:embed assets/tray-mono.png
	trayMonoPNG []byte
	//go:embed assets/tray-mono-paused.png
	trayMonoPausedPNG []byte
	//go:embed assets/tray-color.png
	trayColorPNG []byte
	//go:embed assets/tray-color-paused.png
	trayColorPausedPNG []byte
)

func trayIconPNG(monochrome bool, paused bool) []byte {
	switch {
	case monochrome && paused:
		return trayMonoPausedPNG
	case monochrome:
		return trayMonoPNG
	case paused:
		return trayColorPausedPNG
	default:
		return trayColorPNG
	}
}

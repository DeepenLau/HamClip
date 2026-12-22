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
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/DeepenLau/OpenPaste/internal/app"
	"github.com/DeepenLau/OpenPaste/internal/domain"
	"github.com/DeepenLau/OpenPaste/internal/platform"
	"github.com/DeepenLau/OpenPaste/internal/storage"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/permissionflow"
	mygoui "github.com/egoist/mygo/ui"
)

const (
	startupShutdownTimeout = 5 * time.Second
)

type openPasteApp struct {
	dataDir      string
	store        *storage.Store
	settings     *app.SettingsStore
	system       platform.System
	linkFetcher  *app.LinkMetaFetcher
	clipboard    *app.ClipboardService
	pasteService *app.PasteService
	bitmaps      *BitmapCache

	bgCtx    context.Context
	bgCancel context.CancelFunc

	panelMu sync.RWMutex
	panel   *mygo.Window
	closed  bool

	stopClipboard func()
	tray          *mygo.Tray
	trayPauseItem *mygo.MenuItem
	cleanupOnce   sync.Once

	state              domain.PanelState
	uiState            panelUIState
	panelHeight        int
	lastWorkArea       domain.Rect
	resizing           bool
	resizeStartCursorY int
	resizeStartHeight  int
	moreMenuOpen       bool

	querySeq                 atomic.Uint64
	accessibilityGuideActive atomic.Bool
}

func Run() error {
	mygo.App.SetName("OpenPaste")
	if !mygo.App.RequestSingleInstanceLock() {
		return nil
	}
	mygo.App.SetActivationPolicy(mygo.ActivationPolicyAccessory)
	mygo.App.OnWindowAllClosed(func() {})

	dataDir, err := resolveDataDir()
	if err != nil {
		return fmt.Errorf("openpaste: resolve data dir: %w", err)
	}
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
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

	bgCtx, bgCancel := context.WithCancel(context.Background())

	a := &openPasteApp{
		dataDir:     dataDir,
		store:       store,
		settings:    settings,
		system:      platform.NewSystem(),
		bitmaps:     NewBitmapCache(DefaultBitmapCacheBytes),
		bgCtx:       bgCtx,
		bgCancel:    bgCancel,
		state:       domain.NewPanelState(),
		panelHeight: settings.Get().PanelHeight,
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

	clipSvc, err := app.NewClipboardService(app.ClipboardServiceConfig{
		Source:      app.NewMyGoClipboard(),
		Store:       a.store,
		Settings:    a.settings,
		FrontApp:    a.system,
		IconLoader:  app.MyGoFileIconLoader,
		LinkFetcher: a.linkFetcher,
		OnCaptured: func(storage.UpsertClipResult) {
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
		Store:    a.store,
		Writer:   app.NewMyGoClipboardWriter(),
		Opener:   app.NewMyGoShellOpener(),
		Sound:    app.NewMyGoSoundPlayer(),
		System:   a.system,
		Settings: a.settings,
	})
	if err != nil {
		a.linkFetcher.Close()
		_ = a.store.Close()
		bgCancel()
		return fmt.Errorf("openpaste: init paste service: %w", err)
	}
	a.pasteService = pasteSvc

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

func resolveDataDir() (string, error) {
	if envDir := strings.TrimSpace(os.Getenv("OPENPASTE_DATA_DIR")); envDir != "" {
		return envDir, nil
	}
	return mygo.App.Path(mygo.PathUserData)
}

func (a *openPasteApp) onReady() {
	settings := a.settings.Get()

	a.initPanel(settings)
	a.loadInitialState()

	a.stopClipboard = a.clipboard.Start(app.SubscribeMyGoClipboard)
	a.startBackgroundMaintenance()
	a.registerGlobalShortcuts(settings)
	a.setupTray(settings)
}

func (a *openPasteApp) loadInitialState() {
	ctx, cancel := context.WithTimeout(a.bgCtx, startupShutdownTimeout)
	defer cancel()

	if pinboards, err := a.store.ListPinboards(ctx); err != nil {
		log.Printf("openpaste: list initial pinboards: %v", err)
	} else {
		a.dispatch(domain.ActionPinboardsLoaded{Pinboards: pinboards})
	}

	query := a.state.BuildSearchQuery(time.Now().UnixMilli(), maxPanelCards, 0)
	if items, err := a.store.SearchClips(ctx, query); err != nil {
		log.Printf("openpaste: load initial clips: %v", err)
	} else {
		a.dispatch(domain.ActionItemsLoaded{Items: items})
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
}

func (a *openPasteApp) registerGlobalShortcuts(settings app.Settings) {
	toggleAcc := strings.TrimSpace(settings.ToggleShortcut)
	if toggleAcc == "" {
		toggleAcc = domain.DefaultToggleShortcut
	}
	if err := mygo.GlobalShortcut.Register(toggleAcc, func() {
		a.dispatch(domain.ActionToggle{})
	}); err != nil {
		log.Printf("openpaste: global toggle shortcut %q unavailable: %v", toggleAcc, err)
	}

	if pauseAcc := strings.TrimSpace(settings.PauseShortcut); pauseAcc != "" {
		if err := mygo.GlobalShortcut.Register(pauseAcc, func() {
			a.togglePaused()
		}); err != nil {
			log.Printf("openpaste: global pause shortcut %q unavailable: %v", pauseAcc, err)
		}
	}
}

func (a *openPasteApp) setupTray(settings app.Settings) {
	toggleAcc := strings.TrimSpace(settings.ToggleShortcut)
	if toggleAcc == "" {
		toggleAcc = domain.DefaultToggleShortcut
	}

	pauseItem := &mygo.MenuItem{
		Label:       "Pause Capture",
		Accelerator: strings.TrimSpace(settings.PauseShortcut),
		Click: func(*mygo.MenuItem, *mygo.Window) {
			a.togglePaused()
		},
	}
	a.trayPauseItem = pauseItem

	menu := mygo.NewMenu([]*mygo.MenuItem{
		{
			Label:       "Show OpenPaste",
			Accelerator: toggleAcc,
			Click: func(*mygo.MenuItem, *mygo.Window) {
				a.dispatch(domain.ActionSummon{})
			},
		},
		pauseItem,
		mygo.Separator(),
		{
			Label:   "Open at Login",
			Type:    mygo.MenuItemCheckbox,
			Checked: mygo.App.OpenAtLogin(),
			Click: func(item *mygo.MenuItem, _ *mygo.Window) {
				if err := mygo.App.SetOpenAtLogin(item.Checked); err != nil {
					log.Printf("openpaste: failed to set open at login: %v", err)
					item.SetChecked(!item.Checked)
					return
				}
				checked := item.Checked
				go func() {
					_, _ = a.settings.Update(func(s *app.Settings) {
						s.OpenAtLogin = checked
					})
				}()
			},
		},
		mygo.Separator(),
		{Role: mygo.RoleQuit},
	})

	isMac := runtime.GOOS == "darwin"
	tray, err := mygo.NewTray(mygo.TrayOptions{
		ID:             "openpaste",
		Icon:           trayIconPNG(isMac, false),
		IconIsTemplate: isMac,
		ToolTip:        "OpenPaste",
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

	if a.trayPauseItem != nil {
		if paused {
			a.trayPauseItem.SetLabel("Resume Capture")
		} else {
			a.trayPauseItem.SetLabel("Pause Capture")
		}
	}

	if a.tray != nil {
		isMac := runtime.GOOS == "darwin"
		if err := a.tray.SetIcon(trayIconPNG(isMac, paused), isMac); err != nil {
			log.Printf("openpaste: failed to update tray icon: %v", err)
		}
		if paused {
			a.tray.SetToolTip("OpenPaste (Paused)")
		} else {
			a.tray.SetToolTip("OpenPaste")
		}
	}
}

func (a *openPasteApp) cleanup() {
	a.cleanupOnce.Do(func() {
		a.panelMu.Lock()
		a.closed = true
		a.panel = nil
		a.panelMu.Unlock()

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
	a.state = next
	a.applyEffects(effects)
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
			}, true, false, "Clipboard history cleared.")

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
				for _, id := range ids {
					if err := a.store.PinItem(ctx, pinboardID, id, pinnedAt); err != nil {
						return err
					}
				}
				return nil
			}, true, false)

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
		}
	}
}

func (a *openPasteApp) handlePasteEffect(e domain.EffectPaste) {
	if a.pasteService == nil {
		return
	}
	itemIDs := append([]domain.ClipItemID(nil), e.ItemIDs...)
	plainText := e.PlainText
	copyOnly := e.CopyOnly

	go func() {
		ctx, cancel := context.WithTimeout(a.bgCtx, startupShutdownTimeout)
		defer cancel()

		outcome, err := a.pasteService.Paste(ctx, app.PasteRequest{
			ItemIDs:   itemIDs,
			PlainText: plainText,
			CopyOnly:  copyOnly,
			BeforeInject: func() {
				win := a.window()
				if win == nil {
					return
				}
				done := make(chan struct{})
				win.Update(func() {
					a.hidePanel()
					close(done)
				})
				select {
				case <-done:
				case <-ctx.Done():
				}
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
					a.dispatch(domain.ActionSetNotice{
						Text:                 "Copied to clipboard. Enable Accessibility permission for direct paste.",
						ShowAccessibilityCTA: true,
					})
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

func (a *openPasteApp) guideAccessibility() {
	if !a.accessibilityGuideActive.CompareAndSwap(false, true) {
		return
	}
	go func() {
		defer a.accessibilityGuideActive.Store(false)
		status, err := permissionflow.Guide(a.bgCtx, permissionflow.Accessibility, permissionflow.GuideOptions{})
		if err != nil {
			if a.bgCtx.Err() == nil {
				log.Printf("openpaste: accessibility guide failed: %v", err)
			}
			return
		}
		if status == permissionflow.Granted {
			if win := a.window(); win != nil {
				win.Update(func() {
					a.dispatch(domain.ActionSetNotice{
						Text:                 "Accessibility enabled. Direct paste is ready.",
						ShowAccessibilityCTA: false,
					})
				})
			}
		}
	}()
}

func (a *openPasteApp) notifyStoreChanged() {
	panel := a.window()
	if panel == nil {
		return
	}
	panel.Update(func() {
		a.queryClipsAsync()
	})
}

func (a *openPasteApp) queryClipsAsync() {
	if a.store == nil {
		return
	}
	panel := a.window()
	if panel == nil {
		return
	}
	seq := a.querySeq.Add(1)
	query := a.state.BuildSearchQuery(time.Now().UnixMilli(), maxPanelCards, 0)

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
		win := a.window()
		if win == nil {
			return
		}
		win.Update(func() {
			if a.querySeq.Load() != seq {
				return
			}
			a.dispatch(domain.ActionItemsLoaded{Items: items})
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
			return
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
				a.queryClipsAsync()
			}
		})
	}()
}

func (a *openPasteApp) view(c *mygoui.Context) {
	var blobs *storage.BlobStore
	if a.store != nil {
		blobs = a.store.Blobs()
	}

	renderPanelView(c, a.state, panelViewHooks{
		Store:                a.store,
		Blobs:                blobs,
		Bitmaps:              a.bitmaps,
		Settings:             a.settings.Get(),
		UIState:              &a.uiState,
		Resizing:             a.resizing,
		MoreMenuOpen:         &a.moreMenuOpen,
		OnAction:             a.dispatch,
		OnTogglePause:        a.togglePaused,
		OnGuideAccessibility: a.guideAccessibility,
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

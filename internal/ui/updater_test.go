//go:build !appstore

package ui

import (
	"context"
	"errors"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/DeepenLau/HamClip/internal/app"
	"github.com/DeepenLau/HamClip/internal/ui/i18n"
	"github.com/egoist/mygo"
)

type fakeUpdateHandle struct {
	version string
	notes   string
	install func(ctx context.Context, progress func(loaded, size int64)) error
}

func (f fakeUpdateHandle) Version() string { return f.version }

func (f fakeUpdateHandle) Notes() string { return f.notes }

func (f fakeUpdateHandle) Install(ctx context.Context, progress func(loaded, size int64)) error {
	if f.install != nil {
		return f.install(ctx, progress)
	}
	return nil
}

type sentNotification struct {
	id      string
	title   string
	body    string
	onClick func()
}

type updaterHarness struct {
	t      *testing.T
	dir    string
	app    *hamClipApp
	uiMu   sync.Mutex
	notify chan sentNotification
	checks chan struct{}
	done   chan struct{}
}

func newUpdaterHarness(t *testing.T, locale app.LocaleChoice) *updaterHarness {
	t.Helper()
	dir := t.TempDir()
	store, err := app.NewSettingsStore(dir)
	if err != nil {
		t.Fatalf("NewSettingsStore: %v", err)
	}
	if _, err := store.Update(func(s *app.Settings) {
		s.Locale = locale
		s.AutoCheckUpdates = true
	}); err != nil {
		t.Fatalf("update settings: %v", err)
	}
	h := &updaterHarness{
		t:      t,
		dir:    dir,
		notify: make(chan sentNotification, 8),
		checks: make(chan struct{}, 8),
		done:   make(chan struct{}, 8),
	}
	h.app = &hamClipApp{
		settings: store,
		bgCtx:    context.Background(),
		updater: appUpdaterState{
			runOnUI: func(fn func()) {
				h.uiMu.Lock()
				defer h.uiMu.Unlock()
				fn()
			},
		},
	}
	return h
}

func (h *updaterHarness) waitUI(cond func() bool) {
	h.t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		h.uiMu.Lock()
		ok := cond()
		h.uiMu.Unlock()
		if ok {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	h.t.Fatal("timed out waiting for updater condition")
}

func (h *updaterHarness) trayItems() []*mygo.MenuItem {
	h.uiMu.Lock()
	defer h.uiMu.Unlock()
	return h.app.buildTrayMenu(h.app.settings.Get()).Items()
}

func TestAutoUpdateNotifiesOncePerVersionAndSurvivesRestart(t *testing.T) {
	h := newUpdaterHarness(t, app.LocaleZhHans)

	var (
		mu             sync.Mutex
		nextUpdate     updateHandle = fakeUpdateHandle{version: "1.3.0", notes: "- Faster"}
		settingsOpened int
		notifyCalls    int
	)

	h.app.updater.openSettings = func() {
		settingsOpened++
	}
	h.app.updater.driver = updateDriver{
		enabled: func() bool { return true },
		check: func(ctx context.Context) (updateHandle, error) {
			mu.Lock()
			up := nextUpdate
			mu.Unlock()
			return up, nil
		},
		notificationsSupported: func() bool { return true },
		showNotification: func(ctx context.Context, id, title, body string, onClick func()) error {
			mu.Lock()
			notifyCalls++
			mu.Unlock()
			h.notify <- sentNotification{id: id, title: title, body: body, onClick: onClick}
			return nil
		},
	}

	h.app.maybeRunAutoUpdateCheck()
	var note sentNotification
	select {
	case note = <-h.notify:
	case <-time.After(2 * time.Second):
		t.Fatal("expected system notification for 1.3.0")
	}

	if note.id != updateNotificationID {
		t.Fatalf("notification id = %q, want %q", note.id, updateNotificationID)
	}
	if note.title != "HamClip 有新版本 1.3.0" {
		t.Fatalf("notification title = %q, want HamClip 有新版本 1.3.0", note.title)
	}
	if note.body != "点击查看更新内容并安装。" {
		t.Fatalf("notification body = %q", note.body)
	}

	h.waitUI(func() bool {
		return h.app.settings.Get().LastNotifiedUpdateVersion == "1.3.0"
	})

	note.onClick()
	if st := h.app.settingsState; !st.UpdateNotesOpen || st.UpdateNotes != "- Faster" {
		t.Fatalf("the notification opened notes %v with %q", st.UpdateNotesOpen, st.UpdateNotes)
	}
	if settingsOpened != 1 {
		t.Fatalf("settingsOpened = %d, want 1", settingsOpened)
	}
	if got := h.app.settingsState.Section; got != settingsSectionIndex("data", nil) {
		t.Fatalf("settings section = %d, want data section %d", got, settingsSectionIndex("data", nil))
	}
	if h.app.settingsState.Focus != settingVersion {
		t.Fatalf("settings focus = %q, want %q", h.app.settingsState.Focus, settingVersion)
	}

	// The next check for the same version must not notify again.
	h.app.maybeRunAutoUpdateCheck()
	h.waitUI(func() bool { return !h.app.settingsState.UpdateChecking })
	time.Sleep(40 * time.Millisecond)
	mu.Lock()
	gotCalls := notifyCalls
	mu.Unlock()
	if gotCalls != 1 {
		t.Fatalf("same-version daily check notifyCalls = %d, want 1", gotCalls)
	}

	// Simulated restart loading the persisted settings file must not repeat 1.3.0.
	reloaded, err := app.NewSettingsStore(h.dir)
	if err != nil {
		t.Fatalf("reload settings: %v", err)
	}
	if reloaded.Get().LastNotifiedUpdateVersion != "1.3.0" {
		t.Fatalf("persisted LastNotifiedUpdateVersion = %q, want 1.3.0", reloaded.Get().LastNotifiedUpdateVersion)
	}
	restarted := &hamClipApp{
		settings: reloaded,
		bgCtx:    context.Background(),
		updater: appUpdaterState{
			driver:  h.app.updater.driver,
			runOnUI: h.app.updater.runOnUI,
		},
	}
	restarted.maybeRunAutoUpdateCheck()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		h.uiMu.Lock()
		done := !restarted.settingsState.UpdateChecking && restarted.settingsState.UpdateAvailableVersion == "1.3.0"
		h.uiMu.Unlock()
		if done {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	time.Sleep(40 * time.Millisecond)
	mu.Lock()
	gotCalls = notifyCalls
	mu.Unlock()
	if gotCalls != 1 {
		t.Fatalf("post-restart same-version notifyCalls = %d, want 1", gotCalls)
	}

	// Newer version notifies again and persists the new version.
	mu.Lock()
	nextUpdate = fakeUpdateHandle{version: "1.4.0"}
	mu.Unlock()
	restarted.maybeRunAutoUpdateCheck()
	select {
	case note2 := <-h.notify:
		if note2.title != "HamClip 有新版本 1.4.0" {
			t.Fatalf("second notification title = %q", note2.title)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("expected notification for newer version 1.4.0")
	}
	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if reloaded.Get().LastNotifiedUpdateVersion == "1.4.0" {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if got := reloaded.Get().LastNotifiedUpdateVersion; got != "1.4.0" {
		t.Fatalf("LastNotifiedUpdateVersion = %q, want 1.4.0", got)
	}
}

func TestAutoUpdateNotificationDeniedOrUnsupportedStillShowsTrayAndDoesNotRecord(t *testing.T) {
	t.Run("denied notification does not record version and tray still works", func(t *testing.T) {
		h := newUpdaterHarness(t, app.LocaleEn)
		tried := make(chan struct{}, 1)
		h.app.updater.driver = updateDriver{
			enabled: func() bool { return true },
			check: func(ctx context.Context) (updateHandle, error) {
				return fakeUpdateHandle{version: "2.0.0"}, nil
			},
			notificationsSupported: func() bool { return true },
			showNotification: func(ctx context.Context, id, title, body string, onClick func()) error {
				tried <- struct{}{}
				return mygo.ErrNotificationsDenied
			},
		}

		h.app.maybeRunAutoUpdateCheck()
		select {
		case <-tried:
		case <-time.After(2 * time.Second):
			t.Fatal("expected notification attempt")
		}
		h.waitUI(func() bool {
			return !h.app.settingsState.UpdateChecking && h.app.updater.notifyingVersion == ""
		})

		if got := h.app.settings.Get().LastNotifiedUpdateVersion; got != "" {
			t.Fatalf("failed notification must not record version, got %q", got)
		}
		items := h.trayItems()
		if len(items) < 2 || items[0].Label != "New Version 2.0.0…" || items[1].Type != mygo.MenuItemSeparator {
			t.Fatalf("tray items = %+v, want update item + separator", items)
		}
	})

	t.Run("unsupported notifications skip Show and tray still works", func(t *testing.T) {
		h := newUpdaterHarness(t, app.LocaleEn)
		showCalled := false
		h.app.updater.driver = updateDriver{
			enabled: func() bool { return true },
			check: func(ctx context.Context) (updateHandle, error) {
				return fakeUpdateHandle{version: "2.0.0"}, nil
			},
			notificationsSupported: func() bool { return false },
			showNotification: func(ctx context.Context, id, title, body string, onClick func()) error {
				showCalled = true
				return nil
			},
		}

		h.app.maybeRunAutoUpdateCheck()
		h.waitUI(func() bool {
			return !h.app.settingsState.UpdateChecking && h.app.settingsState.UpdateAvailableVersion == "2.0.0"
		})
		if showCalled {
			t.Fatal("showNotification must not be called when notifications are unsupported")
		}
		if got := h.app.settings.Get().LastNotifiedUpdateVersion; got != "" {
			t.Fatalf("unsupported notifications must not record version, got %q", got)
		}
		items := h.trayItems()
		if len(items) < 2 || items[0].Label != "New Version 2.0.0…" {
			t.Fatalf("tray first item = %+v", items[0])
		}
	})
}

func TestManualCheckDoesNotNotify(t *testing.T) {
	h := newUpdaterHarness(t, app.LocaleEn)
	notifyCalled := false
	h.app.updater.driver = updateDriver{
		enabled: func() bool { return true },
		check: func(ctx context.Context) (updateHandle, error) {
			return fakeUpdateHandle{version: "1.5.0"}, nil
		},
		notificationsSupported: func() bool { return true },
		showNotification: func(ctx context.Context, id, title, body string, onClick func()) error {
			notifyCalled = true
			return nil
		},
	}

	h.app.checkForUpdates()
	h.waitUI(func() bool {
		return !h.app.settingsState.UpdateChecking && h.app.settingsState.UpdateAvailableVersion == "1.5.0"
	})
	time.Sleep(40 * time.Millisecond)

	if notifyCalled {
		t.Fatal("manual check from Settings must not show a system notification")
	}
	if got := h.app.settings.Get().LastNotifiedUpdateVersion; got != "" {
		t.Fatalf("manual check must not record notified version, got %q", got)
	}
	items := h.trayItems()
	if items[0].Label != "New Version 1.5.0…" {
		t.Fatalf("manual check should still populate tray item, got %q", items[0].Label)
	}
}

func TestFailedChecksStayQuietAndPreservePendingUpdate(t *testing.T) {
	h := newUpdaterHarness(t, app.LocaleZhHans)

	var (
		mu       sync.Mutex
		checkRes updateHandle
		checkErr error = errors.New("GET update-darwin-arm64.json: 404 Not Found")
		notified int
	)

	h.app.updater.driver = updateDriver{
		enabled: func() bool { return true },
		check: func(ctx context.Context) (updateHandle, error) {
			mu.Lock()
			defer mu.Unlock()
			return checkRes, checkErr
		},
		notificationsSupported: func() bool { return true },
		showNotification: func(ctx context.Context, id, title, body string, onClick func()) error {
			mu.Lock()
			notified++
			mu.Unlock()
			return nil
		},
	}

	// Failed auto-check with no prior update stays completely quiet.
	h.app.maybeRunAutoUpdateCheck()
	h.waitUI(func() bool { return !h.app.settingsState.UpdateChecking })
	time.Sleep(30 * time.Millisecond)
	if h.app.settingsState.UpdateError != "" || h.app.settingsState.UpdateStatus != "" {
		t.Fatalf("auto-check 404 should stay quiet, got status=%q error=%q", h.app.settingsState.UpdateStatus, h.app.settingsState.UpdateError)
	}
	if h.trayItems()[0].ID == trayUpdateMenuItemID {
		t.Fatal("failed auto-check must not show tray update item")
	}

	// Now an update is found.
	mu.Lock()
	checkRes, checkErr = fakeUpdateHandle{version: "1.6.0"}, nil
	mu.Unlock()
	h.app.maybeRunAutoUpdateCheck()
	h.waitUI(func() bool {
		return !h.app.settingsState.UpdateChecking && h.app.settingsState.UpdateAvailableVersion == "1.6.0" && h.app.settings.Get().LastNotifiedUpdateVersion == "1.6.0"
	})

	// Next auto-check fails offline: pending update and tray item MUST be preserved.
	mu.Lock()
	checkRes, checkErr = nil, errors.New("offline")
	mu.Unlock()
	h.app.maybeRunAutoUpdateCheck()
	h.waitUI(func() bool { return !h.app.settingsState.UpdateChecking })
	if h.app.updater.pending == nil || h.app.settingsState.UpdateAvailableVersion != "1.6.0" {
		t.Fatalf("transient auto-check failure dropped pending update: pending=%v version=%q", h.app.updater.pending, h.app.settingsState.UpdateAvailableVersion)
	}
	if h.app.settingsState.UpdateError != "" {
		t.Fatalf("auto-check failure must not show error, got %q", h.app.settingsState.UpdateError)
	}
	if got := h.trayItems()[0].Label; got != "有新版本 1.6.0…" {
		t.Fatalf("tray item after auto-check failure = %q", got)
	}

	// Manual check failure also keeps pending update, shows check error, and does not mark install failed.
	h.app.checkForUpdates()
	h.waitUI(func() bool { return !h.app.settingsState.UpdateChecking && h.app.settingsState.UpdateError != "" })
	if h.app.updater.pending == nil || h.app.settingsState.UpdateAvailableVersion != "1.6.0" {
		t.Fatalf("transient manual-check failure dropped pending update: pending=%v version=%q", h.app.updater.pending, h.app.settingsState.UpdateAvailableVersion)
	}
	if h.app.updater.installFailed {
		t.Fatal("check failure must not mark installFailed")
	}
	if got := h.trayItems()[0].Label; got != "有新版本 1.6.0…" {
		t.Fatalf("tray item after manual check failure = %q", got)
	}

	mu.Lock()
	gotNotified := notified
	mu.Unlock()
	if gotNotified != 1 {
		t.Fatalf("notified = %d, want 1", gotNotified)
	}
}

func TestTrayUpdateItemStatesRetryAndSurvivesMenuRebuilds(t *testing.T) {
	h := newUpdaterHarness(t, app.LocaleZhHans)

	installStart := make(chan struct{}, 2)
	installRelease := make(chan error, 2)
	relaunched := make(chan struct{}, 1)

	h.app.updater.pending = fakeUpdateHandle{
		version: "1.9.0",
		install: func(context.Context, func(loaded, size int64)) error {
			installStart <- struct{}{}
			return <-installRelease
		},
	}
	h.app.updater.driver = updateDriver{
		relaunch: func() { relaunched <- struct{}{} },
	}
	h.app.settingsState.UpdateAvailableVersion = "1.9.0"

	// 1. Available state (zh-Hans) + separator.
	items := h.trayItems()
	if len(items) < 3 {
		t.Fatalf("unexpected tray item count: %d", len(items))
	}
	if items[0].ID != trayUpdateMenuItemID || items[0].Label != "有新版本 1.9.0…" || items[0].Disabled {
		t.Fatalf("available tray item = %+v", items[0])
	}
	if items[1].Type != mygo.MenuItemSeparator {
		t.Fatalf("item[1] = %+v, want separator", items[1])
	}

	// 2. Survives menu rebuilds for language switch, pause toggle, paste queue, and shortcut change.
	_, _ = h.app.settings.Update(func(s *app.Settings) {
		s.Locale = app.LocaleEn
		s.ToggleShortcut = "Cmd+Shift+K"
	})
	h.app.state.Paused = true
	h.app.queue.clips.Open()
	items = h.trayItems()
	if items[0].Label != "New Version 1.9.0…" || items[1].Type != mygo.MenuItemSeparator {
		t.Fatalf("after language/pause/queue/settings rebuild: item0=%q item1=%v", items[0].Label, items[1].Type)
	}
	if items[4].Label != i18n.T(i18n.LangEn, i18n.KeyMenuResumeCapture) {
		t.Fatalf("expected paused item preserved after update item, got %q", items[4].Label)
	}

	// 3. Click shows what is new. Installing disables the item.
	h.app.updater.openSettings = func() {}
	items[0].Click(items[0], nil)
	if !h.app.settingsState.UpdateNotesOpen || h.app.settingsState.UpdateInstalling {
		t.Fatalf("clicking the tray item: %+v, want only the notes", h.app.settingsState)
	}
	h.app.installPendingUpdate()
	if h.app.settingsState.UpdateNotesOpen {
		t.Fatal("the notes stay open while installing")
	}
	select {
	case <-installStart:
	case <-time.After(2 * time.Second):
		t.Fatal("install did not start")
	}
	installingItems := h.trayItems()
	if !installingItems[0].Disabled || installingItems[0].Label != "Installing Update…" {
		t.Fatalf("installing tray item = %+v", installingItems[0])
	}

	// 4. Install fails: item shows failure and is clickable to retry.
	installRelease <- errors.New("bad signature")
	h.waitUI(func() bool { return !h.app.settingsState.UpdateInstalling && h.app.updater.installFailed })
	failedItems := h.trayItems()
	if failedItems[0].Disabled || failedItems[0].Label != "Update 1.9.0 Failed, Click to Retry" {
		t.Fatalf("failed tray item = %+v", failedItems[0])
	}
	if failedItems[0].ToolTip == "" {
		t.Fatal("expected error details in tray tooltip on install failure")
	}

	// Switch back to zh-Hans and check localized failure label.
	_, _ = h.app.settings.Update(func(s *app.Settings) { s.Locale = app.LocaleZhHans })
	failedZh := h.trayItems()
	if failedZh[0].Label != "更新 1.9.0 安装失败，点击重试" {
		t.Fatalf("zh failed tray item = %q", failedZh[0].Label)
	}

	// 5. Clicking failed item retries and relaunches on success.
	failedZh[0].Click(failedZh[0], nil)
	select {
	case <-installStart:
	case <-time.After(2 * time.Second):
		t.Fatal("clicking failed tray item did not retry install")
	}
	installRelease <- nil
	select {
	case <-relaunched:
	case <-time.After(2 * time.Second):
		t.Fatal("expected relaunch after retry succeeded")
	}
}

func TestStoreManagedOptionHidesAllUpdateBehavior(t *testing.T) {
	h := newUpdaterHarness(t, app.LocaleEn)
	h.app.storeManaged = true
	h.app.settingsState.UpdateAvailableVersion = "9.9.9"

	checkCalled := false
	notifyCalled := false
	installCalled := false
	h.app.updater.pending = fakeUpdateHandle{
		version: "9.9.9",
		install: func(context.Context, func(loaded, size int64)) error {
			installCalled = true
			return nil
		},
	}
	h.app.updater.driver = updateDriver{
		enabled: func() bool { return true },
		check: func(ctx context.Context) (updateHandle, error) {
			checkCalled = true
			return fakeUpdateHandle{version: "9.9.9"}, nil
		},
		notificationsSupported: func() bool { return true },
		showNotification: func(ctx context.Context, id, title, body string, onClick func()) error {
			notifyCalled = true
			return nil
		},
	}

	if item := h.app.trayUpdateMenuItem(i18n.LangEn); item != nil {
		t.Fatalf("storeManaged must hide tray update item, got %+v", item)
	}
	for _, it := range h.trayItems() {
		if it.ID == trayUpdateMenuItemID {
			t.Fatalf("storeManaged tray menu must not include update item")
		}
	}
	h.app.maybeRunAutoUpdateCheck()
	h.app.checkForUpdates()
	h.app.installPendingUpdate()
	h.app.maybeNotifyAvailableUpdate("9.9.9")

	if checkCalled || notifyCalled || installCalled {
		t.Fatalf("storeManaged triggered update actions: check=%v notify=%v install=%v", checkCalled, notifyCalled, installCalled)
	}
}

func TestAutoUpdateTickChecksEveryTwelveHoursAndRetriesFailures(t *testing.T) {
	h := newUpdaterHarness(t, app.LocaleEn)
	var (
		mu       sync.Mutex
		checks   int
		checkErr error
	)
	h.app.updater.driver = updateDriver{
		enabled: func() bool { return true },
		check: func(ctx context.Context) (updateHandle, error) {
			mu.Lock()
			defer mu.Unlock()
			checks++
			return nil, checkErr
		},
		notificationsSupported: func() bool { return false },
	}
	tick := func(name string, at time.Time, err error, want int) {
		t.Helper()
		mu.Lock()
		checkErr = err
		mu.Unlock()
		h.app.autoUpdateTick(at)
		h.waitUI(func() bool { return !h.app.settingsState.UpdateChecking })
		mu.Lock()
		defer mu.Unlock()
		if checks != want {
			t.Fatalf("%s: %d checks so far, want %d", name, checks, want)
		}
	}

	offline := errors.New("offline")
	start := time.Now()
	tick("launch, offline", start, offline, 1)
	tick("an hour later, still offline", start.Add(time.Hour), offline, 2)
	tick("retry succeeds", start.Add(2*time.Hour), nil, 3)

	// A successful check is stamped with the real time, so count from here.
	start = time.Now()
	tick("1 hour after a success", start.Add(time.Hour), nil, 3)
	tick("11 hours after a success", start.Add(11*time.Hour), nil, 3)
	tick("12th tick, a few seconds early", start.Add(12*time.Hour-5*time.Second), nil, 4)
	tick("woken after two days", start.Add(48*time.Hour), nil, 5)
	tick("clock set back", start.Add(-time.Hour), nil, 6)

	h.app.checkForUpdates()
	h.waitUI(func() bool { return !h.app.settingsState.UpdateChecking })
	tick("1 hour after a manual check", time.Now().Add(time.Hour), nil, 7)
}

func TestInstallShowsEachPercentAndStartsOver(t *testing.T) {
	h := newUpdaterHarness(t, app.LocaleEn)
	st := &h.app.settingsState
	step, stepped := make(chan func(progress func(loaded, size int64)) error), make(chan struct{})
	h.app.updater.pending = fakeUpdateHandle{version: "2.0.0", install: func(_ context.Context, progress func(loaded, size int64)) error {
		for next := range step {
			if err := next(progress); err != nil {
				return err
			}
			stepped <- struct{}{}
		}
		return nil
	}}
	updates := 0
	runOnUI := h.app.updater.runOnUI
	h.app.updater.runOnUI = func(fn func()) { runOnUI(func() { updates++; fn() }) }
	want := func(loaded, size int64) {
		t.Helper()
		h.uiMu.Lock()
		defer h.uiMu.Unlock()
		if st.UpdateLoaded != loaded || st.UpdateSize != size {
			t.Fatalf("progress = %d of %d, want %d of %d", st.UpdateLoaded, st.UpdateSize, loaded, size)
		}
	}
	load := func(from, to, size int64) {
		step <- func(progress func(loaded, size int64)) error {
			for n := from; n <= to; n++ {
				progress(n, size)
			}
			return nil
		}
		<-stepped
	}

	h.app.installPendingUpdate()
	want(0, 0)
	load(1, 5000, 10000)
	want(5000, 10000)
	if updates != 51 {
		t.Errorf("%d updates of the window for 0%% to 50%%, want 51", updates)
	}
	load(1, 300, 30000) // the whole update, after its delta failed
	want(300, 30000)
	step <- func(func(loaded, size int64)) error { return errors.New("offline") }
	h.waitUI(func() bool { return !st.UpdateInstalling })

	h.app.installPendingUpdate() // a retry starts empty
	want(0, 0)
	step <- func(func(loaded, size int64)) error { return errors.New("offline") }
	h.waitUI(func() bool { return !st.UpdateInstalling })
}

func TestInstallLetsASlowDownloadFinish(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newUpdaterHarness(t, app.LocaleEn)
		relaunched := false
		h.app.updater.driver.relaunch = func() { relaunched = true }
		h.app.updater.pending = fakeUpdateHandle{version: "2.0.0", install: func(ctx context.Context, progress func(loaded, size int64)) error {
			for i := range int64(100) {
				select {
				case <-ctx.Done():
					return ctx.Err()
				case <-time.After(50 * time.Second):
					progress(i+1, 100)
				}
			}
			return nil
		}}
		h.app.installPendingUpdate()
		time.Sleep(2 * time.Hour)
		synctest.Wait()
		if !relaunched {
			t.Errorf("the download was cut off: %q", h.app.settingsState.UpdateError)
		}
	})
}

func TestAnOldNotificationOnlyOpensTheSettings(t *testing.T) {
	h := newUpdaterHarness(t, app.LocaleEn)
	opened := false
	h.app.updater.openSettings = func() { opened = true }
	h.app.showUpdate()
	if !opened || h.app.settingsState.UpdateNotesOpen {
		t.Errorf("opened %v, notes %v, want the settings without notes", opened, h.app.settingsState.UpdateNotesOpen)
	}
}

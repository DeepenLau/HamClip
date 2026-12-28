//go:build !appstore

package ui

import (
	"context"
	"errors"
	"log"
	"strings"
	"sync/atomic"
	"time"

	"github.com/DeepenLau/HamClip/internal/app"
	"github.com/DeepenLau/HamClip/internal/ui/i18n"
	"github.com/egoist/mygo"
)

// storeEdition is set in the build for the Mac App Store, which updates the
// app itself and keeps it in a sandbox.
const storeEdition = false

const (
	trayUpdateMenuItemID = "hamclip-tray-update"
	updateNotificationID = "hamclip-update-available"
)

type updateCheckMode uint8

const (
	updateCheckManual updateCheckMode = iota
	updateCheckAuto
)

type updateHandle interface {
	Version() string
	// Notes is what is new, for updateNotes.
	Notes() string
	// Install calls progress with the bytes downloaded so far. They start
	// over when a delta fails and the whole update is downloaded.
	Install(ctx context.Context, progress func(loaded, size int64)) error
}

type mygoUpdateHandle struct {
	u *mygo.Update
}

func (h mygoUpdateHandle) Version() string { return h.u.Version }

func (h mygoUpdateHandle) Notes() string { return h.u.Notes }

func (h mygoUpdateHandle) Install(ctx context.Context, progress func(loaded, size int64)) error {
	return h.u.Install(ctx, progress)
}

type updateDriver struct {
	enabled                func() bool
	check                  func(ctx context.Context) (updateHandle, error)
	relaunch               func()
	notificationsSupported func() bool
	showNotification       func(ctx context.Context, id, title, body string, onClick func()) error
}

type appUpdaterState struct {
	pending              updateHandle
	installFailed        bool
	notifyingVersion     string
	activeNotificationID string
	// lastChecked is when the last successful check started, in Unix seconds.
	// It is wall-clock time, so the hours the computer sleeps count too.
	lastChecked atomic.Int64

	driver       updateDriver
	runOnUI      func(func())
	openSettings func()
}

func (a *hamClipApp) updaterDriver() updateDriver {
	d := a.updater.driver
	if d.enabled == nil {
		d.enabled = mygo.Updater.Enabled
	}
	if d.check == nil {
		d.check = func(ctx context.Context) (updateHandle, error) {
			up, err := mygo.Updater.Check(ctx)
			if err != nil || up == nil {
				return nil, err
			}
			return mygoUpdateHandle{u: up}, nil
		}
	}
	if d.relaunch == nil {
		d.relaunch = func() { mygo.App.Relaunch() }
	}
	if d.notificationsSupported == nil {
		d.notificationsSupported = mygo.NotificationsSupported
	}
	if d.showNotification == nil {
		d.showNotification = func(ctx context.Context, id, title, body string, onClick func()) error {
			n := mygo.NewNotification(mygo.NotificationOptions{
				ID:    id,
				Title: title,
				Body:  body,
			})
			if onClick != nil {
				n.OnClick(onClick)
			}
			return n.ShowContext(ctx)
		}
	}
	return d
}

func (a *hamClipApp) runUpdaterUI(fn func()) {
	if a.updater.runOnUI != nil {
		a.updater.runOnUI(fn)
		return
	}
	win := a.settingsWindow()
	if win == nil {
		win = a.window()
	}
	if win == nil {
		return
	}
	win.Update(fn)
}

func (a *hamClipApp) registerUpdateNotificationHandler() {
	mygo.App.OnNotificationClick(func(id string) {
		if id != updateNotificationID || a.updater.activeNotificationID == id {
			return
		}
		a.showUpdate()
	})
}

// showUpdate opens the settings with what is new, where the user can install
// it. Without an update they only open.
func (a *hamClipApp) showUpdate() {
	if a.storeManaged {
		return
	}
	a.openUpdateSettings()
	a.settingsState.UpdateNotesOpen = a.updater.pending != nil && !a.settingsState.UpdateInstalling
	a.invalidateAllWindows()
}

func (a *hamClipApp) openUpdateSettings() {
	if a.storeManaged {
		return
	}
	if idx := settingsSectionIndex("data", a.ext.SettingsSection); idx >= 0 {
		a.settingsState.Section = idx
	}
	if a.updater.openSettings != nil {
		a.settingsState.Focus = settingVersion
		a.updater.openSettings()
		return
	}
	a.openSettings()
	a.settingsState.Focus = settingVersion
	if win := a.settingsWindow(); win != nil {
		win.Invalidate()
	}
}

func (a *hamClipApp) trayUpdateMenuItem(lang i18n.Lang) *mygo.MenuItem {
	if a.storeManaged {
		return nil
	}
	version := strings.TrimSpace(a.settingsState.UpdateAvailableVersion)
	if version == "" {
		return nil
	}
	switch {
	case a.settingsState.UpdateInstalling:
		return &mygo.MenuItem{
			ID:       trayUpdateMenuItemID,
			Label:    i18n.T(lang, i18n.KeyTrayUpdateInstalling),
			Disabled: true,
		}
	case a.updater.installFailed:
		return &mygo.MenuItem{
			ID:      trayUpdateMenuItemID,
			Label:   i18n.Tf(lang, i18n.KeyTrayUpdateInstallFailed, version),
			ToolTip: a.settingsState.UpdateError,
			Click: func(*mygo.MenuItem, *mygo.Window) {
				a.installPendingUpdate()
			},
		}
	default:
		return &mygo.MenuItem{
			ID:    trayUpdateMenuItemID,
			Label: i18n.Tf(lang, i18n.KeyTrayUpdateAvailable, version),
			Click: func(*mygo.MenuItem, *mygo.Window) {
				a.showUpdate()
			},
		}
	}
}

// autoUpdateTick checks for updates once autoUpdateInterval has passed since
// the last successful check. A failed check stays due, so the next tick tries
// again. The first tick after launch always checks, because a found update is
// only kept in memory.
func (a *hamClipApp) autoUpdateTick(now time.Time) {
	if last := a.updater.lastChecked.Load(); last != 0 {
		since := now.Sub(time.Unix(last, 0))
		// Half a tick of slack keeps a check from slipping to the next tick
		// by a few seconds. A clock set back must not put checks off.
		if since >= 0 && since < autoUpdateInterval-autoUpdateTick/2 {
			return
		}
	}
	a.maybeRunAutoUpdateCheck()
}

func (a *hamClipApp) maybeRunAutoUpdateCheck() {
	if a.storeManaged || a.settings == nil || !a.settings.Get().AutoCheckUpdates || !a.updaterDriver().enabled() {
		return
	}
	a.runUpdaterUI(func() {
		if a.storeManaged || a.settings == nil || !a.settings.Get().AutoCheckUpdates || !a.updaterDriver().enabled() {
			return
		}
		a.startUpdateCheck(updateCheckAuto)
	})
}

func (a *hamClipApp) checkForUpdates() {
	a.startUpdateCheck(updateCheckManual)
}

func (a *hamClipApp) startUpdateCheck(mode updateCheckMode) {
	if a.storeManaged {
		return
	}
	drv := a.updaterDriver()
	lang := a.currentLang()
	if !drv.enabled() {
		if mode == updateCheckManual {
			a.settingsState.UpdateChecking = false
			a.settingsState.UpdateError = ""
			a.settingsState.UpdateStatus = i18n.T(lang, i18n.KeySettingsUpdaterDisabled)
			a.invalidateAllWindows()
		}
		return
	}
	if a.settingsState.UpdateChecking || a.settingsState.UpdateInstalling {
		return
	}
	a.settingsState.UpdateChecking = true
	if mode == updateCheckManual {
		a.settingsState.UpdateError = ""
		a.settingsState.UpdateStatus = i18n.T(lang, i18n.KeySettingsCheckingUpdates)
	}
	a.invalidateAllWindows()

	bgCtx := a.bgCtx
	if bgCtx == nil {
		bgCtx = context.Background()
	}

	go func() {
		started := time.Now()
		ctx, cancel := context.WithTimeout(bgCtx, 15*time.Second)
		update, err := drv.check(ctx)
		cancel()
		if err == nil {
			a.updater.lastChecked.Store(started.Unix())
		}

		a.runUpdaterUI(func() {
			curLang := a.currentLang()
			a.settingsState.UpdateChecking = false
			if a.settingsState.UpdateInstalling {
				a.invalidateAllWindows()
				return
			}
			if err != nil {
				if mode == updateCheckManual {
					if a.settingsState.UpdateAvailableVersion == "" {
						a.settingsState.UpdateStatus = ""
					}
					a.settingsState.UpdateError = i18n.Tf(curLang, i18n.KeySettingsUpdateFailed, err)
				}
				a.invalidateAllWindows()
				return
			}
			if update == nil || strings.TrimSpace(update.Version()) == "" {
				hadPending := a.updater.pending != nil || a.settingsState.UpdateAvailableVersion != ""
				a.updater.pending = nil
				a.updater.installFailed = false
				a.settingsState.UpdateAvailableVersion = ""
				a.settingsState.UpdateError = ""
				if mode == updateCheckManual {
					a.settingsState.UpdateStatus = i18n.T(curLang, i18n.KeySettingsUpToDate)
				} else {
					a.settingsState.UpdateStatus = ""
				}
				if hadPending {
					a.refreshTrayMenu()
				}
				a.invalidateAllWindows()
				return
			}

			version := strings.TrimSpace(update.Version())
			a.updater.pending = update
			a.updater.installFailed = false
			a.settingsState.UpdateAvailableVersion = version
			a.settingsState.UpdateNotes = update.Notes()
			a.settingsState.UpdateError = ""
			a.settingsState.UpdateStatus = i18n.Tf(curLang, i18n.KeySettingsUpdateAvailable, version)
			a.refreshTrayMenu()
			a.invalidateAllWindows()

			if mode == updateCheckAuto {
				a.maybeNotifyAvailableUpdate(version)
			}
		})
	}()
}

func (a *hamClipApp) maybeNotifyAvailableUpdate(version string) {
	version = strings.TrimSpace(version)
	if a.storeManaged || version == "" || a.settings == nil {
		return
	}
	if strings.TrimSpace(a.settings.Get().LastNotifiedUpdateVersion) == version {
		return
	}
	if a.updater.notifyingVersion == version {
		return
	}
	drv := a.updaterDriver()
	if !drv.notificationsSupported() {
		return
	}

	lang := a.currentLang()
	title := i18n.Tf(lang, i18n.KeyNotifyUpdateAvailableTitle, version)
	body := i18n.T(lang, i18n.KeyNotifyUpdateAvailableBody)
	a.updater.notifyingVersion = version
	a.updater.activeNotificationID = updateNotificationID

	bgCtx := a.bgCtx
	if bgCtx == nil {
		bgCtx = context.Background()
	}

	go func() {
		err := drv.showNotification(bgCtx, updateNotificationID, title, body, func() {
			a.showUpdate()
		})
		a.runUpdaterUI(func() {
			if a.updater.notifyingVersion == version {
				a.updater.notifyingVersion = ""
			}
			if err != nil {
				if a.updater.notifyingVersion == "" && a.updater.activeNotificationID == updateNotificationID {
					a.updater.activeNotificationID = ""
				}
				if !errors.Is(err, mygo.ErrNotificationsDenied) && !errors.Is(err, context.Canceled) {
					log.Printf("hamclip: show update notification failed: %v", err)
				}
				return
			}
			if a.settings != nil {
				if _, saveErr := a.settings.Update(func(s *app.Settings) {
					s.LastNotifiedUpdateVersion = version
				}); saveErr != nil {
					log.Printf("hamclip: save last notified update version failed: %v", saveErr)
				}
			}
		})
	}()
}

func (a *hamClipApp) installPendingUpdate() {
	if a.storeManaged || a.updater.pending == nil || a.settingsState.UpdateInstalling {
		return
	}
	pending := a.updater.pending
	drv := a.updaterDriver()
	lang := a.currentLang()
	a.updater.installFailed = false
	a.settingsState.UpdateInstalling = true
	a.settingsState.UpdateNotesOpen = false
	a.settingsState.UpdateLoaded, a.settingsState.UpdateSize = 0, 0
	a.settingsState.UpdateError = ""
	a.settingsState.UpdateStatus = i18n.T(lang, i18n.KeySettingsInstallingUpdate)
	a.refreshTrayMenu()
	a.invalidateAllWindows()

	bgCtx := a.bgCtx
	if bgCtx == nil {
		bgCtx = context.Background()
	}

	go func() {
		// No limit on the whole: the updater itself gives up a download that
		// gets nothing for a minute, and a slow one may take its time.
		err := pending.Install(bgCtx, a.showUpdateProgress())
		if err != nil {
			a.runUpdaterUI(func() {
				a.settingsState.UpdateInstalling = false
				a.updater.installFailed = true
				a.settingsState.UpdateStatus = ""
				a.settingsState.UpdateError = i18n.Tf(a.currentLang(), i18n.KeySettingsInstallFailed, err)
				a.refreshTrayMenu()
				a.invalidateAllWindows()
			})
			return
		}
		drv.relaunch()
	}()
}

// showUpdateProgress returns what Install reports to. It passes on only whole
// percents, so that the window is not drawn for changes nobody sees.
func (a *hamClipApp) showUpdateProgress() func(loaded, size int64) {
	shown := int64(-1)
	return func(loaded, size int64) {
		if size <= 0 || 100*loaded/size == shown {
			return
		}
		shown = 100 * loaded / size
		a.runUpdaterUI(func() {
			a.settingsState.UpdateLoaded, a.settingsState.UpdateSize = loaded, size
			if win := a.settingsWindow(); win != nil {
				win.Invalidate()
			}
		})
	}
}

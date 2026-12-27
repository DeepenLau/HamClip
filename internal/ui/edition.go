//go:build !appstore

package ui

import (
	"context"
	"time"

	"github.com/DeepenLau/HamClip/internal/ui/i18n"
	"github.com/egoist/mygo"
)

// storeEdition is set in the build for the Mac App Store, which updates the
// app itself and keeps it in a sandbox.
const storeEdition = false

type appUpdaterState struct {
	pending *mygo.Update
}

func (a *hamClipApp) maybeRunAutoUpdateCheck() {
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

func (a *hamClipApp) checkForUpdates() {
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
				a.updater.pending = nil
				a.settingsState.UpdateAvailableVersion = ""
				a.settingsState.UpdateStatus = ""
				a.settingsState.UpdateError = i18n.Tf(curLang, i18n.KeySettingsUpdateFailed, err)
			} else if update == nil {
				a.updater.pending = nil
				a.settingsState.UpdateAvailableVersion = ""
				a.settingsState.UpdateError = ""
				a.settingsState.UpdateStatus = i18n.T(curLang, i18n.KeySettingsUpToDate)
			} else {
				a.updater.pending = update
				a.settingsState.UpdateAvailableVersion = update.Version
				a.settingsState.UpdateError = ""
				a.settingsState.UpdateStatus = i18n.Tf(curLang, i18n.KeySettingsUpdateAvailable, update.Version)
			}
			a.invalidateAllWindows()
		})
	}()
}

func (a *hamClipApp) installPendingUpdate() {
	if a.updater.pending == nil || a.settingsState.UpdateInstalling {
		return
	}
	pending := a.updater.pending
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

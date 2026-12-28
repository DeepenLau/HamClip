//go:build appstore

package ui

import (
	"time"

	"github.com/DeepenLau/HamClip/internal/ui/i18n"
	"github.com/egoist/mygo"
)

const storeEdition = true

type appUpdaterState struct{}

func (a *hamClipApp) registerUpdateNotificationHandler() {}

func (a *hamClipApp) autoUpdateTick(time.Time) {}

func (a *hamClipApp) maybeRunAutoUpdateCheck() {}

func (a *hamClipApp) checkForUpdates() {}

func (a *hamClipApp) installPendingUpdate() {}

func (a *hamClipApp) trayUpdateMenuItem(i18n.Lang) *mygo.MenuItem { return nil }

//go:build appstore

package ui

const storeEdition = true

type appUpdaterState struct{}

func (a *hamClipApp) maybeRunAutoUpdateCheck() {}

func (a *hamClipApp) checkForUpdates() {}

func (a *hamClipApp) installPendingUpdate() {}

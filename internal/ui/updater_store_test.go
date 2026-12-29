package ui

import (
	"testing"

	"github.com/DeepenLau/HamClip/internal/app"
	"github.com/DeepenLau/HamClip/internal/ui/i18n"
)

func TestTrayMenuHidesUpdateItemWhenStoreManaged(t *testing.T) {
	dir := t.TempDir()
	store, err := app.NewSettingsStore(dir)
	if err != nil {
		t.Fatalf("NewSettingsStore: %v", err)
	}
	if _, err := store.Update(func(s *app.Settings) {
		s.Locale = app.LocaleEn
	}); err != nil {
		t.Fatalf("update settings: %v", err)
	}
	a := &hamClipApp{
		storeManaged: true,
		settings:     store,
	}
	a.settingsState.UpdateAvailableVersion = "2.0.0"

	if item := a.trayUpdateMenuItem(i18n.LangEn); item != nil {
		t.Fatalf("expected nil tray update item when storeManaged=true, got %+v", item)
	}
	items := a.buildTrayMenu(store.Get()).Items()
	if len(items) == 0 || items[0].Label != i18n.T(a.currentLang(), i18n.KeyTrayShow) {
		t.Fatalf("first tray item = %+v, want Show HamClip", items)
	}
}

func TestTrayQuitFollowsTheAppLanguage(t *testing.T) {
	store, err := app.NewSettingsStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	a := &hamClipApp{storeManaged: true, settings: store}
	for locale, want := range map[app.LocaleChoice]string{app.LocaleEn: "Quit HamClip", app.LocaleZhHans: "退出 HamClip"} {
		if _, err := store.Update(func(s *app.Settings) { s.Locale = locale }); err != nil {
			t.Fatal(err)
		}
		items := a.buildTrayMenu(store.Get()).Items()
		if got := items[len(items)-1].Label; got != want {
			t.Errorf("%s: the last item is %q, want %q", locale, got, want)
		}
	}
}

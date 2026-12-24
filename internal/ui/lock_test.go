package ui

import (
	"image/png"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"github.com/DeepenLau/OpenPaste/internal/app"
	"github.com/DeepenLau/OpenPaste/internal/domain"
	mygoui "github.com/egoist/mygo/ui"
)

func newLockHarness(t *testing.T, locale app.LocaleChoice) *shortcutHarness {
	t.Helper()
	settings := app.DefaultSettings()
	settings.Locale = locale
	h := newShortcutHarness(true, settings)
	h.act(domain.ActionPinboardsLoaded{Pinboards: []domain.Pinboard{
		{ID: "pb-work", Name: "Work", ColorHex: "#10B981"},
		{ID: "pb-private", Name: "Private", ColorHex: "#8B5CF6", Locked: true},
	}})
	return h
}

func (h *shortcutHarness) act(action domain.PanelAction) {
	h.state, _ = domain.ReducePanel(h.state, action, domain.PanelConfig{}, h.nowMs)
	h.tester.Frame()
}

func (h *shortcutHarness) lastAction() domain.PanelAction {
	if len(h.actions) == 0 {
		return nil
	}
	return h.actions[len(h.actions)-1]
}

func TestLockedPinboardOffersToUnlock(t *testing.T) {
	h := newLockHarness(t, app.LocaleEn)
	if err := h.tester.Click("Private, locked"); err != nil {
		t.Fatal(err)
	}
	if h.tester.HasText("first text snippet") || !h.tester.HasText("This collection is locked") {
		t.Fatal("the locked collection shows clips instead of the way in")
	}
	if err := h.tester.Click("Unlock"); err != nil || h.lastAction() != (domain.ActionUnlock{}) {
		t.Fatalf("Unlock did %#v, %v", h.lastAction(), err)
	}

	h.act(domain.ActionUnlocked{})
	if _, ok := h.tester.Find("Private, unlocked for now"); !ok || h.tester.HasText("This collection is locked") {
		t.Fatal("the collection still looks locked")
	}
	h.tester.Key(mygoui.Cmd|mygoui.Shift, mygoui.KeyL)
	if h.state.Unlocked || !h.tester.HasText("This collection is locked") {
		t.Fatal("the shortcut did not lock the collection")
	}
}

func TestLockIsInTheTabMenu(t *testing.T) {
	h := newLockHarness(t, app.LocaleEn)
	for _, tc := range []struct {
		tab, item, absent string
		want              domain.PanelAction
	}{
		{"Work", "Lock Collection…", "Remove Lock…", domain.ActionLockPinboard{ID: "pb-work"}},
		{"Private, locked", "Remove Lock…", "Lock Collection…", domain.ActionRemovePinboardLock{ID: "pb-private"}},
	} {
		if err := h.tester.RightClick(tc.tab); err != nil {
			t.Fatal(err)
		}
		if slices.Contains(h.tester.Menu(), tc.absent) {
			t.Errorf("%s offers %s", tc.tab, tc.absent)
		}
		if err := h.tester.ChooseMenuItem(tc.item); err != nil || h.lastAction() != tc.want {
			t.Errorf("%s did %#v, %v", tc.item, h.lastAction(), err)
		}
	}
}

func TestPinningToLockedPinboardOffersCopyAndMove(t *testing.T) {
	for button, move := range map[string]bool{"Copy": false, "Move": true} {
		h := newLockHarness(t, app.LocaleEn)
		h.act(domain.ActionPinItemsToPinboard{PinboardID: "pb-private", ItemIDs: []domain.ClipItemID{"clip-1"}})
		if err := h.tester.Click(button); err != nil {
			t.Fatal(err)
		}
		if want := (domain.ActionConfirmPin{Move: move}); !reflect.DeepEqual(h.lastAction(), want) || h.state.Modal.Active() {
			t.Errorf("%s did %#v, want %#v", button, h.lastAction(), want)
		}
	}
}

// TestLockScreenshots writes pictures to OPENPASTE_QUEUE_SHOTS, if set.
func TestLockScreenshots(t *testing.T) {
	dir := os.Getenv("OPENPASTE_QUEUE_SHOTS")
	if dir == "" {
		t.Skip("OPENPASTE_QUEUE_SHOTS is not set")
	}
	for _, locale := range []app.LocaleChoice{app.LocaleZhHans, app.LocaleEn} {
		h := newLockHarness(t, locale)
		shot := func(name string) {
			h.tester.Frame()
			f, err := os.Create(filepath.Join(dir, "lock-"+name+"-"+string(locale)+".png"))
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = f.Close() }()
			if err := png.Encode(f, h.tester.Image()); err != nil {
				t.Fatal(err)
			}
		}
		h.act(domain.ActionPinItemsToPinboard{PinboardID: "pb-private", ItemIDs: []domain.ClipItemID{"clip-1"}})
		shot("pin")
		h.act(domain.ActionEscape{})
		id := domain.PinboardID("pb-private")
		h.act(domain.ActionSelectPinboard{ID: &id})
		shot("shut")
		h.act(domain.ActionUnlocked{})
		h.act(domain.ActionItemsLoaded{Items: sampleShortcutItems(h.nowMs)})
		shot("open")
	}
}

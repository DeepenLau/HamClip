package domain

import (
	"reflect"
	"testing"
)

type lockPanel struct {
	t     *testing.T
	state PanelState
}

func newLockPanel(t *testing.T) *lockPanel {
	p := &lockPanel{t: t, state: NewPanelState()}
	p.state.Visible = true
	p.do(ActionPinboardsLoaded{Pinboards: []Pinboard{{ID: "open", Name: "Work"}, {ID: "shut", Name: "Private", Locked: true}}})
	p.do(ActionItemsLoaded{Items: []ClipCardSummary{{ID: "a", Kind: KindText}, {ID: "b", Kind: KindText}}})
	return p
}

func (p *lockPanel) do(action PanelAction, want ...PanelEffect) {
	p.t.Helper()
	next, effects := ReducePanel(p.state, action, PanelConfig{}, 1)
	p.state = next
	if want != nil && !reflect.DeepEqual(effects, want) {
		p.t.Fatalf("%#v had the effects %#v, want %#v", action, effects, want)
	}
}

func (p *lockPanel) openLocked() {
	p.t.Helper()
	id := PinboardID("shut")
	p.do(ActionSelectPinboard{ID: &id}, EffectQueryClips{}, EffectAuthenticate{})
	p.do(ActionUnlocked{}, EffectQueryClips{})
	p.do(ActionItemsLoaded{Items: []ClipCardSummary{{ID: "secret", Kind: KindText}}})
}

func TestLockedPinboardShowsNothingUntilUnlocked(t *testing.T) {
	p := newLockPanel(t)
	id := PinboardID("shut")
	p.do(ActionSelectPinboard{ID: &id}, EffectQueryClips{}, EffectAuthenticate{})
	if len(p.state.Items) != 0 || p.state.BuildSearchQuery(1, 10, 0).Filters.Unlocked {
		t.Fatal("clips are shown or searched before unlocking")
	}
	p.do(ActionItemsLoaded{Items: []ClipCardSummary{{ID: "late"}}})
	if len(p.state.Items) != 0 {
		t.Fatal("a search that comes back late shows clips")
	}
	p.do(ActionUnlockRefused{})
	p.do(ActionPasteSelected{}, EffectAuthenticate{})
	p.do(ActionUnlocked{}, EffectQueryClips{})
	if !p.state.BuildSearchQuery(1, 10, 0).Filters.Unlocked {
		t.Fatal("clips stay hidden after unlocking")
	}
	p.do(ActionSelectPinboard{ID: nil})
	if p.state.BuildSearchQuery(1, 10, 0).Filters.Unlocked {
		t.Fatal("the history searches locked clips")
	}
}

func TestSteppingToLockedPinboardDoesNotAskAtOnce(t *testing.T) {
	p := newLockPanel(t)
	p.do(ActionPrevPinboard{}, EffectQueryClips{})
	if !p.state.HidesPinboard() || len(p.state.Items) != 0 {
		t.Fatalf("state = %+v, want the locked pinboard with nothing in it", p.state)
	}
}

func TestLockNowClearsWhatIsOnScreen(t *testing.T) {
	p := newLockPanel(t)
	p.openLocked()
	p.do(ActionBeginPreview{ClipID: "secret"})
	p.do(ActionLockNow{}, EffectQueryClips{})
	if p.state.Unlocked || len(p.state.Items) != 0 || p.state.Modal.Active() {
		t.Fatalf("state = %+v, want nothing from the pinboard", p.state)
	}

	p = newLockPanel(t)
	p.openLocked()
	p.do(ActionSelectPinboard{ID: nil})
	p.do(ActionItemsLoaded{Items: []ClipCardSummary{{ID: "a", Kind: KindText}}})
	p.do(ActionBeginCreateText{})
	p.do(ActionUpdateModalDraft{Text: "half a note"})
	p.do(ActionLockNow{})
	if p.state.Modal.DraftText != "half a note" || len(p.state.Items) != 1 {
		t.Fatal("locking disturbed the history")
	}
}

func TestManagingLockedPinboardWaitsForUnlock(t *testing.T) {
	p := newLockPanel(t)
	p.do(ActionBeginDeletePinboard{ID: "shut"}, EffectAuthenticate{})
	p.do(ActionUnlockRefused{})
	p.do(ActionUnlocked{})
	if p.state.Modal.Active() {
		t.Fatal("a refused request came back with a later unlock")
	}
	p.do(ActionLockNow{})

	p.do(ActionBeginDeletePinboard{ID: "shut"}, EffectAuthenticate{})
	p.do(ActionUnlocked{})
	if p.state.Modal.Kind != ModalConfirmDeletePinboard || !p.state.Modal.TargetLocked {
		t.Fatalf("modal = %+v, want the question about the locked pinboard", p.state.Modal)
	}
	p.do(ActionEscape{})
	p.do(ActionRemovePinboardLock{ID: "shut"}, EffectSetPinboardLocked{ID: "shut", Name: "Private", Locked: false})
}

func TestLockingPinboardAsksThenHidesEverything(t *testing.T) {
	p := newLockPanel(t)
	id := PinboardID("open")
	p.do(ActionSelectPinboard{ID: &id})
	p.do(ActionLockPinboard{ID: "open"}, EffectAuthenticate{})
	p.do(ActionUnlocked{}, EffectQueryClips{}, EffectSetPinboardLocked{ID: "open", Name: "Work", Locked: true})
	if !p.state.HidesPinboard() || len(p.state.Items) != 0 {
		t.Fatalf("state = %+v, want the pinboard locked and hidden", p.state)
	}
}

func TestPinningToLockedPinboardAsksCopyOrMove(t *testing.T) {
	p := newLockPanel(t)
	p.do(ActionPinItemsToPinboard{PinboardID: "open", ItemIDs: []ClipItemID{"a"}},
		EffectPinItems{PinboardID: "open", ItemIDs: []ClipItemID{"a"}})
	p.do(ActionPinItemsToPinboard{PinboardID: "shut", ItemIDs: []ClipItemID{"a", "b"}})
	if p.state.Modal.Kind != ModalPinToLocked || p.state.Modal.TargetName != "Private" {
		t.Fatalf("modal = %+v, want the question", p.state.Modal)
	}
	p.do(ActionConfirmPin{Move: true}, EffectPinItems{PinboardID: "shut", ItemIDs: []ClipItemID{"a", "b"}, Move: true})
	if p.state.Modal.Active() {
		t.Fatal("the question stays open")
	}
}

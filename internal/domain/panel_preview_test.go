package domain

import (
	"reflect"
	"testing"
)

func reduce(s PanelState, actions ...PanelAction) (PanelState, []PanelEffect) {
	var effects []PanelEffect
	for _, a := range actions {
		var fx []PanelEffect
		s, fx = ReducePanel(s, a, PanelConfig{}, 1000)
		effects = fx
	}
	return s, effects
}

func previewingState(t *testing.T) PanelState {
	t.Helper()
	s := visibleBrowsingState()
	s, effects := reduce(s, ActionBeginPreview{})
	if s.Modal.Kind != ModalPreviewing {
		t.Fatalf("Modal.Kind = %v, want ModalPreviewing", s.Modal.Kind)
	}
	want := []PanelEffect{EffectLoadPreview{ItemID: "clip-1"}}
	if !reflect.DeepEqual(effects, want) {
		t.Fatalf("effects = %#v, want %#v", effects, want)
	}
	s, _ = reduce(s, ActionPreviewLoaded{ItemID: "clip-1", Text: "hello world"})
	if s.Modal.PreviewStatus != PreviewReady || s.Modal.PreviewText != "hello world" {
		t.Fatalf("modal after load = %+v", s.Modal)
	}
	return s
}

func TestBeginPreviewTargetsFocusedItemAndLoadsOnce(t *testing.T) {
	s := previewingState(t)
	if s.Modal.TargetClipID != "clip-1" || s.Modal.TargetKind != KindText {
		t.Fatalf("modal target = %+v", s.Modal)
	}
	if !s.Modal.ShowsPreview() || !s.Modal.CanEdit() {
		t.Fatalf("ShowsPreview=%v CanEdit=%v, want both true", s.Modal.ShowsPreview(), s.Modal.CanEdit())
	}
}

func TestPreviewLoadedIgnoredWhenTargetMoved(t *testing.T) {
	s := previewingState(t)
	s, effects := reduce(s, ActionStepPreview{Delta: 1})
	if s.Modal.TargetClipID != "clip-2" || s.FocusedIndex != 1 {
		t.Fatalf("after step: target=%q focus=%d", s.Modal.TargetClipID, s.FocusedIndex)
	}
	if !reflect.DeepEqual(effects, []PanelEffect{EffectLoadPreview{ItemID: "clip-2"}}) {
		t.Fatalf("step effects = %#v", effects)
	}
	if s.Modal.PreviewStatus == PreviewReady {
		t.Fatal("stepping must reset the loaded flag")
	}

	// The in-flight load for the previous card arrives late.
	s, _ = reduce(s, ActionPreviewLoaded{ItemID: "clip-1", Text: "stale text"})
	if s.Modal.PreviewStatus == PreviewReady || s.Modal.PreviewText != "" {
		t.Fatalf("stale load applied: %+v", s.Modal)
	}

	s, _ = reduce(s, ActionPreviewLoaded{ItemID: "clip-2", Text: "fresh text"})
	if s.Modal.PreviewText != "fresh text" {
		t.Fatalf("PreviewText = %q, want %q", s.Modal.PreviewText, "fresh text")
	}
}

func TestPreviewLoadFailureLeavesNoSpinner(t *testing.T) {
	s := previewingState(t)
	s, _ = reduce(s, ActionBeginPreview{ClipID: "clip-3"})
	s, _ = reduce(s, ActionPreviewLoaded{ItemID: "clip-3", Text: ""})
	if s.Modal.PreviewStatus != PreviewReady {
		t.Fatal("a failed load must still mark the preview loaded")
	}
	if s.Modal.CanEdit() != true {
		t.Fatal("a loaded link preview should still be editable")
	}
}

func TestFilePreviewIsNotEditable(t *testing.T) {
	for _, tc := range []struct {
		id   ClipItemID
		kind ClipKind
	}{
		{"clip-5", KindFile},
	} {
		s := visibleBrowsingState()
		s, _ = reduce(s,
			ActionBeginPreview{ClipID: tc.id},
			ActionPreviewLoaded{ItemID: tc.id, Text: "whatever"},
			ActionBeginEdit{},
		)
		if s.Modal.Kind != ModalPreviewing {
			t.Fatalf("%v became %v, want it to stay ModalPreviewing", tc.kind, s.Modal.Kind)
		}
		if s.Modal.CanEdit() {
			t.Fatalf("%v reports CanEdit", tc.kind)
		}
	}
}

func TestBeginEditRequiresALoadedPreview(t *testing.T) {
	s := visibleBrowsingState()
	s, _ = reduce(s, ActionBeginPreview{}, ActionBeginEdit{})
	if s.Modal.Kind != ModalPreviewing {
		t.Fatalf("Modal.Kind = %v, want it to stay ModalPreviewing until loaded", s.Modal.Kind)
	}
}

func TestConfirmEditSavesChangedDraftAndReturnsToPreview(t *testing.T) {
	s := previewingState(t)
	s, _ = reduce(s, ActionBeginEdit{})
	if s.Modal.Kind != ModalEditing || s.Modal.DraftText != "hello world" {
		t.Fatalf("modal after begin edit = %+v", s.Modal)
	}

	s, effects := reduce(s, ActionUpdateModalDraft{Text: "hello edited"}, ActionConfirmModal{})
	want := []PanelEffect{EffectUpdateClipText{ItemID: "clip-1", Text: "hello edited"}}
	if !reflect.DeepEqual(effects, want) {
		t.Fatalf("confirm effects = %#v, want %#v", effects, want)
	}
	if s.Modal.Kind != ModalPreviewing {
		t.Fatalf("Modal.Kind = %v, want ModalPreviewing after save", s.Modal.Kind)
	}
	if s.Modal.PreviewText != "hello edited" {
		t.Fatalf("PreviewText = %q, want the saved text", s.Modal.PreviewText)
	}
	if s.Items[0].PreviewText != "hello edited" {
		t.Fatalf("card preview = %q, want the optimistic update", s.Items[0].PreviewText)
	}
}

func TestConfirmEditIsANoOpForBlankOrUnchangedDrafts(t *testing.T) {
	s := previewingState(t)
	s, _ = reduce(s, ActionBeginEdit{})

	blank, effects := reduce(s, ActionUpdateModalDraft{Text: "   \n "}, ActionConfirmModal{})
	if len(effects) != 0 {
		t.Fatalf("blank draft effects = %#v, want none", effects)
	}
	if blank.Modal.Kind != ModalEditing {
		t.Fatalf("blank draft left edit mode: %v", blank.Modal.Kind)
	}

	same, effects := reduce(s, ActionConfirmModal{})
	if len(effects) != 0 {
		t.Fatalf("unchanged draft effects = %#v, want none", effects)
	}
	if same.Modal.Kind != ModalPreviewing {
		t.Fatalf("unchanged draft Modal.Kind = %v, want ModalPreviewing", same.Modal.Kind)
	}
}

func TestEscapeDiscardsDraftThenClosesPreview(t *testing.T) {
	s := previewingState(t)
	s, _ = reduce(s, ActionBeginEdit{}, ActionUpdateModalDraft{Text: "throw me away"})

	s, effects := reduce(s, ActionEscape{})
	if len(effects) != 0 {
		t.Fatalf("discard effects = %#v, want none", effects)
	}
	if s.Modal.Kind != ModalPreviewing || s.Modal.DraftText != "" {
		t.Fatalf("modal after discard = %+v", s.Modal)
	}
	if s.Modal.PreviewText != "hello world" {
		t.Fatalf("PreviewText = %q, want the original", s.Modal.PreviewText)
	}
	if s.Items[0].PreviewText != "hello" {
		t.Fatalf("card preview = %q, want it untouched", s.Items[0].PreviewText)
	}

	s, effects = reduce(s, ActionEscape{})
	if s.Modal.Active() {
		t.Fatalf("Modal.Kind = %v, want it closed", s.Modal.Kind)
	}
	if len(effects) != 0 {
		t.Fatalf("close effects = %#v, want none", effects)
	}
	if !s.Visible {
		t.Fatal("closing the preview must not hide the panel")
	}
}

func TestEveryOtherExitSavesTheDraft(t *testing.T) {
	exits := map[string]PanelAction{
		"popover closed": ActionPreviewWindowClosed{},
		"hide":           ActionHide{},
		"toggle":         ActionToggle{},
		"summon":         ActionSummon{},
		"window close":   ActionWindowCloseRequested{},
	}

	for name, exit := range exits {
		t.Run(name, func(t *testing.T) {
			s := previewingState(t)
			s, _ = reduce(s, ActionBeginEdit{}, ActionUpdateModalDraft{Text: "kept on exit"})

			s, effects := reduce(s, exit)
			if s.Modal.Active() {
				t.Fatalf("Modal.Kind = %v, want it closed", s.Modal.Kind)
			}
			saved := false
			for _, ef := range effects {
				if ef == (EffectUpdateClipText{ItemID: "clip-1", Text: "kept on exit"}) {
					saved = true
				}
			}
			if !saved {
				t.Fatalf("effects = %#v, want an EffectUpdateClipText", effects)
			}
			if s.Items[0].PreviewText != "kept on exit" {
				t.Fatalf("card preview = %q, want the optimistic update", s.Items[0].PreviewText)
			}
		})
	}
}

func TestExitWithoutChangesSavesNothing(t *testing.T) {
	s := previewingState(t)
	s, _ = reduce(s, ActionBeginEdit{})

	s, effects := reduce(s, ActionHide{})
	for _, ef := range effects {
		if _, isSave := ef.(EffectUpdateClipText); isSave {
			t.Fatalf("effects = %#v, want no save for an unchanged draft", effects)
		}
	}
	if s.Modal.Active() {
		t.Fatal("expected the modal to close")
	}
}

func TestPreviewClosesWhenItsCardLeavesTheList(t *testing.T) {
	s := previewingState(t)
	s, _ = reduce(s, ActionBeginEdit{}, ActionUpdateModalDraft{Text: "rescued"})

	remaining := makeTestItems()[1:]
	s, effects := reduce(s, ActionItemsLoaded{Items: remaining})
	if s.Modal.Active() {
		t.Fatalf("Modal.Kind = %v, want it closed when the target is gone", s.Modal.Kind)
	}
	saved := false
	for _, ef := range effects {
		if ef == (EffectUpdateClipText{ItemID: "clip-1", Text: "rescued"}) {
			saved = true
		}
	}
	if !saved {
		t.Fatalf("effects = %#v, want the draft saved before closing", effects)
	}
}

func TestStepPreviewOnlyRunsWhileReadOnlyPreviewIsOpen(t *testing.T) {
	s := visibleBrowsingState()
	s, effects := reduce(s, ActionStepPreview{Delta: 1})
	if len(effects) != 0 || s.FocusedIndex != 0 {
		t.Fatalf("step without a preview changed state: focus=%d effects=%#v", s.FocusedIndex, effects)
	}

	s = previewingState(t)
	s, _ = reduce(s, ActionBeginEdit{})
	s, effects = reduce(s, ActionStepPreview{Delta: 1})
	if len(effects) != 0 || s.Modal.Kind != ModalEditing || s.Modal.TargetClipID != "clip-1" {
		t.Fatalf("step while editing changed state: %+v effects=%#v", s.Modal, effects)
	}
}

func TestStepPreviewClampsAtTheEnds(t *testing.T) {
	s := previewingState(t)
	s, effects := reduce(s, ActionStepPreview{Delta: -1})
	if len(effects) != 0 || s.Modal.TargetClipID != "clip-1" {
		t.Fatalf("step left from the first card: target=%q effects=%#v", s.Modal.TargetClipID, effects)
	}
}

func TestCountTextStats(t *testing.T) {
	cases := []struct {
		text string
		want TextStats
	}{
		{"", TextStats{0, 0, 0}},
		{"hello world", TextStats{11, 2, 1}},
		{"one\ntwo\nthree", TextStats{13, 3, 3}},
		{"a\r\nb", TextStats{4, 2, 2}},
		{"  spaced   out  ", TextStats{16, 2, 1}},
		{"中文内容", TextStats{4, 1, 1}},
	}
	for _, tc := range cases {
		if got := CountTextStats(tc.text); got != tc.want {
			t.Errorf("CountTextStats(%q) = %+v, want %+v", tc.text, got, tc.want)
		}
	}
}

func TestFailedPreviewCannotBeEdited(t *testing.T) {
	id := ClipItemID("clip-1")
	state := NewPanelState()
	state.Visible = true
	state.Items = []ClipCardSummary{{ID: id, Kind: KindText, PreviewText: "original"}}
	state.FocusedIndex = 0
	for _, action := range []PanelAction{
		ActionBeginPreview{},
		ActionPreviewFailed{ItemID: id},
		ActionBeginEdit{},
	} {
		state, _ = ReducePanel(state, action, PanelConfig{}, 1)
	}
	if state.Modal.Kind != ModalPreviewing || state.Modal.CanEdit() {
		t.Fatalf("a preview that failed to load became editable: %+v", state.Modal)
	}
}

func TestBeginPreviewWithEditOpensTheEditorOnceLoaded(t *testing.T) {
	s := visibleBrowsingState()
	s, effects := reduce(s, ActionBeginPreview{Edit: true})
	if s.Modal.Kind != ModalPreviewing || !reflect.DeepEqual(effects, []PanelEffect{EffectLoadPreview{ItemID: "clip-1"}}) {
		t.Fatalf("before load: modal = %+v, effects = %#v", s.Modal, effects)
	}
	s, _ = reduce(s, ActionPreviewLoaded{ItemID: "clip-1", Text: "hello world"})
	if s.Modal.Kind != ModalEditing || s.Modal.DraftText != "hello world" {
		t.Fatalf("after load: modal = %+v, want the editor with the full text", s.Modal)
	}
}

func TestBeginPreviewWithEditDoesNothingForFiles(t *testing.T) {
	s, effects := reduce(visibleBrowsingState(), ActionBeginPreview{ClipID: "clip-5", Edit: true})
	if s.Modal.Active() || len(effects) != 0 {
		t.Fatalf("modal = %+v, effects = %#v, want neither", s.Modal, effects)
	}
}

func editingImageState(t *testing.T) PanelState {
	t.Helper()
	s, _ := reduce(visibleBrowsingState(),
		ActionBeginPreview{ClipID: "clip-4", Edit: true},
		ActionPreviewLoaded{ItemID: "clip-4", ImagePath: "/blobs/old"},
	)
	if s.Modal.Kind != ModalEditing {
		t.Fatalf("modal = %+v, want ModalEditing", s.Modal)
	}
	return s
}

func TestImageRotationIsSavedOnceAndReset(t *testing.T) {
	rotate := func(turns int) []PanelEffect {
		return []PanelEffect{EffectRotateImage{ItemID: "clip-4", QuarterTurns: turns}}
	}

	s, effects := reduce(editingImageState(t), ActionRotateDraft{QuarterTurns: -1}, ActionConfirmModal{})
	if !reflect.DeepEqual(effects, rotate(3)) {
		t.Fatalf("confirm effects = %#v", effects)
	}
	if s.Modal.CanEdit() || s.Modal.DraftTurns != 3 {
		t.Fatalf("while saving: modal = %+v, want the turned image and no editing", s.Modal)
	}
	s, _ = reduce(s, ActionPreviewLoaded{ItemID: "clip-4", ImagePath: "/blobs/new"})
	if s.Modal.DraftTurns != 0 || s.Modal.PreviewImagePath != "/blobs/new" {
		t.Fatalf("after save: modal = %+v", s.Modal)
	}

	s, effects = reduce(editingImageState(t), ActionRotateDraft{QuarterTurns: 1}, ActionPreviewWindowClosed{})
	if s.Modal.Active() || !reflect.DeepEqual(effects, rotate(1)) {
		t.Fatalf("close: modal = %+v, effects = %#v", s.Modal, effects)
	}

	s, effects = reduce(editingImageState(t), ActionRotateDraft{QuarterTurns: 1}, ActionEscape{})
	if s.Modal.DraftTurns != 0 || len(effects) != 0 {
		t.Fatalf("Escape: modal = %+v, effects = %#v, want the turn discarded", s.Modal, effects)
	}

	_, effects = reduce(editingImageState(t),
		ActionRotateDraft{QuarterTurns: 1}, ActionRotateDraft{QuarterTurns: -1}, ActionConfirmModal{})
	if len(effects) != 0 {
		t.Fatalf("a full circle saved %#v", effects)
	}
}

func TestShareSelectedHidesThePanelThenShares(t *testing.T) {
	s := visibleBrowsingState()
	s, _ = reduce(s, ActionMoveRight{Extend: true})
	s, effects := reduce(s, ActionShareSelected{Service: "Notes"})
	want := []PanelEffect{
		EffectHidePanel{},
		EffectShareItems{ItemIDs: []ClipItemID{"clip-1", "clip-2"}, Service: "Notes"},
	}
	if s.Visible || !reflect.DeepEqual(effects, want) {
		t.Fatalf("visible = %v, effects = %#v, want %#v", s.Visible, effects, want)
	}
}

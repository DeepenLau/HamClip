package ui

import (
	"reflect"
	"testing"

	"github.com/DeepenLau/OpenPaste/internal/app"
	"github.com/DeepenLau/OpenPaste/internal/domain"
	mygoui "github.com/egoist/mygo/ui"
)

type previewHarness struct {
	modal   domain.ModalState
	item    domain.ClipCardSummary
	actions []domain.PanelAction
	tester  *mygoui.Tester
}

func newPreviewHarness(item domain.ClipCardSummary, modal domain.ModalState) *previewHarness {
	h := &previewHarness{modal: modal, item: item}
	h.tester = mygoui.NewTester(func(c *mygoui.Context) {
		renderPreviewView(c, previewViewHooks{
			Modal:    h.modal,
			Item:     h.item,
			Settings: app.DefaultSettings(),
			OnAction: func(a domain.PanelAction) {
				h.actions = append(h.actions, a)
			},
		})
	}, previewWidth, previewHeight)
	return h
}

func (h *previewHarness) clear() { h.actions = nil }

func (h *previewHarness) only(t *testing.T, want domain.PanelAction) {
	t.Helper()
	if len(h.actions) != 1 || !reflect.DeepEqual(h.actions[0], want) {
		t.Fatalf("actions = %#v, want [%#v]", h.actions, want)
	}
}

func textClipCard() domain.ClipCardSummary {
	return domain.ClipCardSummary{
		ID:          "clip-1",
		Kind:        domain.KindText,
		PreviewText: "hello popover",
		Metadata:    domain.ClipMetadata{Text: &domain.TextMeta{CharCount: 13, LineCount: 1}},
	}
}

func loadedTextPreview(text string) domain.ModalState {
	return domain.ModalState{
		Kind:          domain.ModalPreviewing,
		TargetClipID:  "clip-1",
		TargetKind:    domain.KindText,
		PreviewText:   text,
		PreviewStatus: domain.PreviewReady,
	}
}

func TestPreviewRendersHeaderBodyAndCountFooter(t *testing.T) {
	h := newPreviewHarness(textClipCard(), loadedTextPreview("alpha beta\ngamma"))

	for _, want := range []string{"Text", "Edit", "alpha beta\ngamma", "16 characters · 3 words · 2 lines"} {
		if !h.tester.HasText(want) {
			t.Fatalf("missing %q in preview (texts: %v)", want, h.tester.Texts())
		}
	}
}

func TestPreviewShowsLoadingThenContent(t *testing.T) {
	modal := loadedTextPreview("")
	modal.PreviewStatus = domain.PreviewLoading
	h := newPreviewHarness(textClipCard(), modal)

	if !h.tester.HasText("Loading…") {
		t.Fatalf("expected a loading hint (texts: %v)", h.tester.Texts())
	}

	h.modal.PreviewStatus = domain.PreviewReady
	h.tester.Frame()
	if h.tester.HasText("Loading…") {
		t.Fatalf("spinner survived a loaded-but-empty preview (texts: %v)", h.tester.Texts())
	}
	if !h.tester.HasText("No content to preview") {
		t.Fatalf("expected an empty-state line (texts: %v)", h.tester.Texts())
	}
}

func TestPreviewKeyboardInReadOnlyMode(t *testing.T) {
	cases := []struct {
		name string
		mods mygoui.Modifiers
		key  mygoui.Key
		want domain.PanelAction
	}{
		{name: "Space closes", key: mygoui.KeySpace, want: domain.ActionEscape{}},
		{name: "Escape closes", key: mygoui.KeyEscape, want: domain.ActionEscape{}},
		{name: "Left steps back", key: mygoui.KeyLeft, want: domain.ActionStepPreview{Delta: -1}},
		{name: "Right steps forward", key: mygoui.KeyRight, want: domain.ActionStepPreview{Delta: 1}},
		{name: "Mod+E edits", mods: mygoui.Cmd, key: mygoui.KeyE, want: domain.ActionBeginEdit{}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := newPreviewHarness(textClipCard(), loadedTextPreview("hello popover"))
			h.clear()
			h.tester.Key(tc.mods, tc.key)
			h.only(t, tc.want)
		})
	}

	t.Run("Return closes then pastes", func(t *testing.T) {
		h := newPreviewHarness(textClipCard(), loadedTextPreview("hello popover"))
		h.clear()
		h.tester.Key(0, mygoui.KeyEnter)
		want := []domain.PanelAction{domain.ActionEscape{}, domain.ActionPasteSelected{}}
		if !reflect.DeepEqual(h.actions, want) {
			t.Fatalf("Return actions = %#v, want %#v", h.actions, want)
		}
	})
}

func TestPreviewEditButtonAndEditModeControls(t *testing.T) {
	h := newPreviewHarness(textClipCard(), loadedTextPreview("hello popover"))

	h.clear()
	if err := h.tester.Click("Edit"); err != nil {
		t.Fatalf("click Edit: %v", err)
	}
	h.only(t, domain.ActionBeginEdit{})

	h.modal.Kind = domain.ModalEditing
	h.modal.DraftText = "hello popover"
	h.tester.Frame()

	if h.tester.HasText("Edit") {
		t.Fatalf("Edit button still shown while editing (texts: %v)", h.tester.Texts())
	}
	for _, want := range []string{"Save", "Cancel"} {
		if !h.tester.HasText(want) {
			t.Fatalf("missing %q in edit mode (texts: %v)", want, h.tester.Texts())
		}
	}

	h.clear()
	h.tester.Type(" edited")
	if len(h.actions) == 0 {
		t.Fatal("typing in the editor dispatched nothing")
	}
	last, ok := h.actions[len(h.actions)-1].(domain.ActionUpdateModalDraft)
	if !ok || last.Text != "hello popover edited" {
		t.Fatalf("last action = %#v, want the updated draft", h.actions[len(h.actions)-1])
	}
	h.modal.DraftText = last.Text
	h.tester.Frame()

	h.clear()
	h.tester.Key(mygoui.Cmd, mygoui.KeyEnter)
	h.only(t, domain.ActionConfirmModal{})

	h.clear()
	if err := h.tester.Click("Save"); err != nil {
		t.Fatalf("click Save: %v", err)
	}
	h.only(t, domain.ActionConfirmModal{})

	h.clear()
	if err := h.tester.Click("Cancel"); err != nil {
		t.Fatalf("click Cancel: %v", err)
	}
	h.only(t, domain.ActionEscape{})
}

func TestPreviewEditModeFooterCountsTheDraft(t *testing.T) {
	modal := loadedTextPreview("hello popover")
	modal.Kind = domain.ModalEditing
	modal.DraftText = "one two three"
	h := newPreviewHarness(textClipCard(), modal)

	if !h.tester.HasText("13 characters · 3 words · 1 lines") {
		t.Fatalf("footer does not count the draft (texts: %v)", h.tester.Texts())
	}
}

func TestPreviewRichTextEditShowsPlainTextHint(t *testing.T) {
	item := textClipCard()
	item.Kind = domain.KindRichText
	item.Metadata = domain.ClipMetadata{RichText: &domain.RichTextMeta{CharCount: 13, LineCount: 1}}

	modal := loadedTextPreview("hello popover")
	modal.TargetKind = domain.KindRichText
	h := newPreviewHarness(item, modal)

	if h.tester.HasText("Saving replaces the formatting with plain text.") {
		t.Fatalf("hint shown outside edit mode (texts: %v)", h.tester.Texts())
	}

	h.modal.Kind = domain.ModalEditing
	h.modal.DraftText = "hello popover"
	h.tester.Frame()
	if !h.tester.HasText("Saving replaces the formatting with plain text.") {
		t.Fatalf("missing rich-text hint while editing (texts: %v)", h.tester.Texts())
	}
}

func TestPreviewOffersEditForImagesButNotFiles(t *testing.T) {
	image := domain.ClipCardSummary{
		ID:       "clip-img",
		Kind:     domain.KindImage,
		Metadata: domain.ClipMetadata{Image: &domain.ImageMeta{PixelWidth: 400, PixelHeight: 300}},
	}
	imageModal := domain.ModalState{
		Kind:          domain.ModalPreviewing,
		TargetClipID:  "clip-img",
		TargetKind:    domain.KindImage,
		PreviewStatus: domain.PreviewReady,
	}
	h := newPreviewHarness(image, imageModal)
	if !h.tester.HasText("Edit") {
		t.Fatalf("image preview lacks Edit (texts: %v)", h.tester.Texts())
	}
	if !h.tester.HasText("400 × 300") {
		t.Fatalf("image footer = %v, want the pixel size", h.tester.Texts())
	}
	h.modal.Kind = domain.ModalEditing
	h.tester.Frame()
	for label, turns := range map[string]int{"Rotate Left": -1, "Rotate Right": 1} {
		h.clear()
		if err := h.tester.Click(label); err != nil {
			t.Fatalf("click %s: %v", label, err)
		}
		h.only(t, domain.ActionRotateDraft{QuarterTurns: turns})
	}

	file := domain.ClipCardSummary{
		ID:   "clip-file",
		Kind: domain.KindFile,
		Metadata: domain.ClipMetadata{File: &domain.FileMeta{
			Paths:       []string{"/Users/someone/Documents/report.pdf", "/tmp/notes.txt"},
			PrimaryName: "report.pdf",
		}},
	}
	fileModal := domain.ModalState{
		Kind:          domain.ModalPreviewing,
		TargetClipID:  "clip-file",
		TargetKind:    domain.KindFile,
		PreviewStatus: domain.PreviewReady,
	}
	hf := newPreviewHarness(file, fileModal)
	if hf.tester.HasText("Edit") {
		t.Fatalf("file preview offers Edit (texts: %v)", hf.tester.Texts())
	}
	for _, path := range file.Metadata.File.Paths {
		if !hf.tester.HasText(path) {
			t.Fatalf("missing full path %q (texts: %v)", path, hf.tester.Texts())
		}
	}
}

func TestPreviewCloseButtonDismisses(t *testing.T) {
	h := newPreviewHarness(textClipCard(), loadedTextPreview("hello popover"))
	h.clear()
	if err := h.tester.Click("Close preview"); err != nil {
		t.Fatalf("click close: %v", err)
	}
	h.only(t, domain.ActionPreviewWindowClosed{})
}

func TestSpacePreviewsFocusedCardButTypesInSearch(t *testing.T) {
	t.Run("Space on a card opens the preview", func(t *testing.T) {
		h := newShortcutHarness(false, app.DefaultSettings())
		h.clearActions()
		h.tester.Key(0, mygoui.KeySpace)
		if len(h.actions) != 1 || !reflect.DeepEqual(h.actions[0], domain.ActionBeginPreview{}) {
			t.Fatalf("Space actions = %#v, want [ActionBeginPreview{}]", h.actions)
		}
	})

	t.Run("Space in the search field stays a space", func(t *testing.T) {
		h := newShortcutHarness(true, app.DefaultSettings())
		h.tester.Key(mygoui.Cmd, mygoui.KeyF)
		if !h.tester.Focused("Search clipboard history") {
			t.Fatal("expected the search input to be focused")
		}

		h.clearActions()
		h.tester.Type("a b")
		for _, a := range h.actions {
			if _, isPreview := a.(domain.ActionBeginPreview); isPreview {
				t.Fatalf("typing a space in search opened the preview: %#v", h.actions)
			}
		}
		if h.state.SearchText != "a b" {
			t.Fatalf("SearchText = %q, want %q", h.state.SearchText, "a b")
		}
	})

	t.Run("Space does nothing while a modal is open", func(t *testing.T) {
		h := newShortcutHarness(true, app.DefaultSettings())
		h.tester.Key(mygoui.Cmd, mygoui.KeyR)
		if h.state.Modal.Kind != domain.ModalRenaming {
			t.Fatalf("Modal.Kind = %v, want ModalRenaming", h.state.Modal.Kind)
		}
		h.clearActions()
		h.tester.Key(0, mygoui.KeySpace)
		for _, a := range h.actions {
			if _, isPreview := a.(domain.ActionBeginPreview); isPreview {
				t.Fatalf("Space during a modal opened the preview: %#v", h.actions)
			}
		}
	})
}

func TestPanelDoesNotDrawTheModalBackdropWhilePreviewing(t *testing.T) {
	h := newShortcutHarness(true, app.DefaultSettings())
	h.tester.Key(0, mygoui.KeySpace)
	if !h.state.Modal.ShowsPreview() {
		t.Fatalf("Modal.Kind = %v, want a preview modal", h.state.Modal.Kind)
	}
	if _, ok := h.tester.Find("modal-card"); ok {
		t.Fatal("panel rendered the modal overlay for a preview modal")
	}
	if !h.tester.HasText("first text snippet") {
		t.Fatalf("panel stopped rendering cards while previewing (texts: %v)", h.tester.Texts())
	}
}

func TestSidewaysScaleKeepsTheTurnedImageInsideItsBox(t *testing.T) {
	box := mygoui.Rect{W: 600, H: 240}
	for _, size := range [][2]float32{{400, 300}, {100, 800}, {1200, 90}} {
		w, h := size[0], size[1]
		fitted := min(box.W/w, box.H/h) * sidewaysScale(box, w, h)
		turnedW, turnedH := h*fitted, w*fitted
		if turnedW > box.W+0.01 || turnedH > box.H+0.01 {
			t.Errorf("%vx%v turned takes %vx%v of %vx%v", w, h, turnedW, turnedH, box.W, box.H)
		}
		if turnedW < box.W-0.01 && turnedH < box.H-0.01 {
			t.Errorf("%vx%v turned does not fill the box: %vx%v", w, h, turnedW, turnedH)
		}
	}
}

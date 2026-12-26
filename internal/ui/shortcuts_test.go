package ui

import (
	"fmt"
	"reflect"
	"testing"
	"time"

	"github.com/DeepenLau/HamClip/internal/app"
	"github.com/DeepenLau/HamClip/internal/domain"
	mygoui "github.com/egoist/mygo/ui"
)

func sampleShortcutItems(nowMs int64) []domain.ClipCardSummary {
	return []domain.ClipCardSummary{
		{
			ID:          "clip-1",
			Kind:        domain.KindText,
			CustomTitle: "Alpha Note",
			PreviewText: "first text snippet",
			Metadata:    domain.ClipMetadata{Text: &domain.TextMeta{CharCount: 18, LineCount: 1}},
			UpdatedAtMs: nowMs - 10_000,
		},
		{
			ID:          "clip-2",
			Kind:        domain.KindLink,
			CustomTitle: "HamClip Docs",
			PreviewText: "https://example.com/docs",
			Metadata: domain.ClipMetadata{
				Link: &domain.LinkMeta{
					URL:       "https://example.com/docs",
					Host:      "example.com",
					PageTitle: "HamClip Documentation",
				},
			},
			UpdatedAtMs: nowMs - 20_000,
		},
		{
			ID:          "clip-3",
			Kind:        domain.KindFile,
			PreviewText: "/tmp/report.pdf",
			Metadata: domain.ClipMetadata{
				File: &domain.FileMeta{
					Paths:       []string{"/tmp/report.pdf"},
					PrimaryName: "report.pdf",
					TotalBytes:  4096,
				},
			},
			UpdatedAtMs: nowMs - 30_000,
		},
	}
}

type shortcutHarness struct {
	state           domain.PanelState
	settings        app.Settings
	uiState         panelUIState
	actions         []domain.PanelAction
	toggleLayouts   int
	selectedVStyles []app.VerticalPanelStyle
	guideCalls      int
	copyOnlyCalls   int
	applyReducer    bool
	nowMs           int64
	moreMenuOpen    bool
	pasteTarget     string
	services        []shareMenuEntry
	extracted       []domain.ClipItemID
	tester          *mygoui.Tester
}

func newShortcutHarness(applyReducer bool, settings app.Settings) *shortcutHarness {
	nowMs := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC).UnixMilli()
	state := domain.NewPanelState()
	state.Visible = true
	state.Pinboards = []domain.Pinboard{
		{ID: "pb-work", Name: "Work", ColorHex: "#10B981"},
		{ID: "pb-code", Name: "Snippets", ColorHex: "#2563EB"},
	}
	state, _ = domain.ReducePanel(state, domain.ActionItemsLoaded{Items: sampleShortcutItems(nowMs)}, domain.PanelConfig{}, nowMs)

	h := &shortcutHarness{
		state:        state,
		settings:     settings,
		applyReducer: applyReducer,
		nowMs:        nowMs,
	}

	h.tester = mygoui.NewTester(func(c *mygoui.Context) {
		renderPanelView(c, h.state, panelViewHooks{
			Settings:     h.settings,
			UIState:      &h.uiState,
			NowMs:        h.nowMs,
			MoreMenuOpen: &h.moreMenuOpen,
			PasteTarget:  h.pasteTarget,
			ShareServices: func([]domain.ClipItemID) []shareMenuEntry {
				return h.services
			},
			OnExtractText: func(id domain.ClipItemID) { h.extracted = append(h.extracted, id) },
			OnToggleLayout: func() {
				h.toggleLayouts++
				if h.settings.PanelLayout == app.PanelLayoutVertical {
					h.settings.PanelLayout = app.PanelLayoutHorizontal
				} else {
					h.settings.PanelLayout = app.PanelLayoutVertical
				}
			},
			OnSelectVerticalStyle: func(style app.VerticalPanelStyle) {
				h.selectedVStyles = append(h.selectedVStyles, style)
				h.settings.PanelLayout = app.PanelLayoutVertical
				h.settings.VerticalStyle = style
			},
			OnAction: func(a domain.PanelAction) {
				h.actions = append(h.actions, a)
				if h.applyReducer {
					cfg := domain.PanelConfig{
						AlwaysPastePlainText: h.settings.AlwaysPastePlainText,
						ReopenCyclesPinboard: h.settings.ReopenBehavior == app.ReopenNextPinboard,
					}
					h.state, _ = domain.ReducePanel(h.state, a, cfg, h.nowMs)
				}
			},
			OnGuideAccessibility: func() {
				h.guideCalls++
			},
			OnCopyOnly: func() { h.copyOnlyCalls++ },
		})
	}, 1400, 340)

	return h
}

func (h *shortcutHarness) clearActions() {
	h.actions = nil
}

func TestPanelKeyboardShortcutsDispatchExpectedActions(t *testing.T) {
	cases := []struct {
		name string
		mods mygoui.Modifiers
		key  mygoui.Key
		want domain.PanelAction
	}{
		{name: "Return pastes selected", mods: 0, key: mygoui.KeyEnter, want: domain.ActionPasteSelected{PlainTextModifier: false}},
		{name: "Shift+Return pastes plain text", mods: mygoui.Shift, key: mygoui.KeyEnter, want: domain.ActionPasteSelected{PlainTextModifier: true}},
		{name: "Mod+C copies selected", mods: mygoui.Cmd, key: mygoui.KeyC, want: domain.ActionCopySelected{}},
		{name: "Mod+O opens selected", mods: mygoui.Cmd, key: mygoui.KeyO, want: domain.ActionOpenSelected{}},
		{name: "Mod+E edits selected", mods: mygoui.Cmd, key: mygoui.KeyE, want: domain.ActionBeginPreview{Edit: true}},
		{name: "Mod+R begins rename", mods: mygoui.Cmd, key: mygoui.KeyR, want: domain.ActionBeginRename{}},
		{name: "Mod+N begins create text", mods: mygoui.Cmd, key: mygoui.KeyN, want: domain.ActionBeginCreateText{}},
		{name: "Delete deletes selected", mods: 0, key: mygoui.KeyDelete, want: domain.ActionDeleteSelected{}},
		{name: "Backspace deletes selected", mods: 0, key: mygoui.KeyBackspace, want: domain.ActionDeleteSelected{}},
		{name: "Mod+Z undoes", mods: mygoui.Cmd, key: mygoui.KeyZ, want: domain.ActionUndo{}},
		{name: "Mod+A selects all", mods: mygoui.Cmd, key: mygoui.KeyA, want: domain.ActionSelectAll{}},
		{name: "Left moves left", mods: 0, key: mygoui.KeyLeft, want: domain.ActionMoveLeft{Extend: false}},
		{name: "Right moves right", mods: 0, key: mygoui.KeyRight, want: domain.ActionMoveRight{Extend: false}},
		{name: "Shift+Left extends selection left", mods: mygoui.Shift, key: mygoui.KeyLeft, want: domain.ActionMoveLeft{Extend: true}},
		{name: "Shift+Right extends selection right", mods: mygoui.Shift, key: mygoui.KeyRight, want: domain.ActionMoveRight{Extend: true}},
		{name: "Mod+Left switches previous pinboard", mods: mygoui.Cmd, key: mygoui.KeyLeft, want: domain.ActionPrevPinboard{}},
		{name: "Mod+Right switches next pinboard", mods: mygoui.Cmd, key: mygoui.KeyRight, want: domain.ActionNextPinboard{}},
		{name: "Mod+Up moves first", mods: mygoui.Cmd, key: mygoui.KeyUp, want: domain.ActionMoveFirst{}},
		{name: "Home moves first", mods: 0, key: mygoui.KeyHome, want: domain.ActionMoveFirst{}},
		{name: "Mod+Down moves last", mods: mygoui.Cmd, key: mygoui.KeyDown, want: domain.ActionMoveLast{}},
		{name: "End moves last", mods: 0, key: mygoui.KeyEnd, want: domain.ActionMoveLast{}},
		{name: "Mod+F focuses search", mods: mygoui.Cmd, key: mygoui.KeyF, want: domain.ActionFocusSearch{}},
		{name: "Tab toggles search focus", mods: 0, key: mygoui.KeyTab, want: domain.ActionToggleSearchFocus{}},
		{name: "Esc dispatches escape", mods: 0, key: mygoui.KeyEscape, want: domain.ActionEscape{}},
	}

	for i, key := range quickPasteDigitKeys {
		slot := i + 1
		cases = append(cases,
			struct {
				name string
				mods mygoui.Modifiers
				key  mygoui.Key
				want domain.PanelAction
			}{
				name: "Mod+digit quick paste",
				mods: mygoui.Cmd,
				key:  key,
				want: domain.ActionQuickPaste{Slot: slot, PlainTextModifier: false},
			},
			struct {
				name string
				mods mygoui.Modifiers
				key  mygoui.Key
				want domain.PanelAction
			}{
				name: "Mod+Shift+digit plain text quick paste",
				mods: mygoui.Cmd | mygoui.Shift,
				key:  key,
				want: domain.ActionQuickPaste{Slot: slot, PlainTextModifier: true},
			},
		)
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := newShortcutHarness(false, app.DefaultSettings())
			h.clearActions()
			h.tester.Key(tc.mods, tc.key)

			if len(h.actions) != 1 {
				t.Fatalf("got %d actions (%#v), want 1 (%#v)", len(h.actions), h.actions, tc.want)
			}
			if !reflect.DeepEqual(h.actions[0], tc.want) {
				t.Fatalf("action = %#v, want %#v", h.actions[0], tc.want)
			}
		})
	}
}

func TestPanelShortcutsRespectCustomModifiers(t *testing.T) {
	settings := app.DefaultSettings()
	settings.PlainTextModifier = app.ModAlt
	settings.QuickPasteModifier = app.ModShift

	h := newShortcutHarness(false, settings)

	h.clearActions()
	h.tester.Key(mygoui.Alt, mygoui.KeyEnter)
	if len(h.actions) != 1 || !reflect.DeepEqual(h.actions[0], domain.ActionPasteSelected{PlainTextModifier: true}) {
		t.Fatalf("Alt+Enter actions = %#v, want ActionPasteSelected{PlainTextModifier: true}", h.actions)
	}

	h.clearActions()
	h.tester.Key(mygoui.Shift, mygoui.KeyEnter)
	if len(h.actions) != 0 {
		t.Fatalf("Shift+Enter should not dispatch when PlainTextModifier=Alt, got %#v", h.actions)
	}

	h.clearActions()
	h.tester.Key(mygoui.Shift, mygoui.Key3)
	if len(h.actions) != 1 || !reflect.DeepEqual(h.actions[0], domain.ActionQuickPaste{Slot: 3, PlainTextModifier: false}) {
		t.Fatalf("Shift+3 actions = %#v, want ActionQuickPaste{Slot: 3, PlainTextModifier: false}", h.actions)
	}

	h.clearActions()
	h.tester.Key(mygoui.Shift|mygoui.Alt, mygoui.Key3)
	if len(h.actions) != 1 || !reflect.DeepEqual(h.actions[0], domain.ActionQuickPaste{Slot: 3, PlainTextModifier: true}) {
		t.Fatalf("Shift+Alt+3 actions = %#v, want ActionQuickPaste{Slot: 3, PlainTextModifier: true}", h.actions)
	}
}

func TestSearchFocusTabEnterAndDirectTypeToSearch(t *testing.T) {
	t.Run("Mod+F focuses search, Enter pastes, Tab returns to card strip", func(t *testing.T) {
		h := newShortcutHarness(true, app.DefaultSettings())
		h.clearActions()

		h.tester.Key(mygoui.Cmd, mygoui.KeyF)
		if !h.state.SearchFocused {
			t.Fatal("expected state.SearchFocused=true after Mod+F")
		}
		if !h.tester.Focused("Search clipboard history") {
			t.Fatal("expected search input to have UI focus after Mod+F")
		}

		h.clearActions()
		h.tester.Key(0, mygoui.KeyRight)
		if len(h.actions) != 0 {
			t.Fatalf("KeyRight while search focused dispatched %#v, want none", h.actions)
		}

		h.clearActions()
		h.tester.Key(0, mygoui.KeyEnter)
		if len(h.actions) != 1 || !reflect.DeepEqual(h.actions[0], domain.ActionPasteSelected{PlainTextModifier: false}) {
			t.Fatalf("Enter in search actions = %#v, want ActionPasteSelected{}", h.actions)
		}

		h.state.Visible = true
		h.tester.Frame()
		h.tester.Key(mygoui.Cmd, mygoui.KeyF)
		if !h.tester.Focused("Search clipboard history") {
			t.Fatal("expected search input to be focused before Tab")
		}

		h.clearActions()
		h.tester.Key(0, mygoui.KeyTab)
		if h.state.SearchFocused {
			t.Fatal("expected state.SearchFocused=false after Tab")
		}
		if h.tester.Focused("Search clipboard history") {
			t.Fatal("expected search input to blur after Tab")
		}

		h.clearActions()
		h.tester.Key(0, mygoui.KeyRight)
		if len(h.actions) != 1 || !reflect.DeepEqual(h.actions[0], domain.ActionMoveRight{Extend: false}) {
			t.Fatalf("KeyRight after Tab actions = %#v, want ActionMoveRight{}", h.actions)
		}
	})

	t.Run("direct type-to-search captures characters and focuses search input", func(t *testing.T) {
		h := newShortcutHarness(true, app.DefaultSettings())
		h.clearActions()

		h.tester.TypeKey(0, mygoui.KeyH, "h")
		if h.state.SearchText != "h" {
			t.Fatalf("SearchText = %q, want %q", h.state.SearchText, "h")
		}
		if !h.state.SearchFocused {
			t.Fatal("expected SearchFocused=true after direct typing")
		}
		if !h.tester.Focused("Search clipboard history") {
			t.Fatal("expected search input to gain focus after direct typing")
		}

		h.tester.Type("ello")
		if h.state.SearchText != "hello" {
			t.Fatalf("SearchText after follow-up typing = %q, want %q", h.state.SearchText, "hello")
		}

		h.state.FilterKinds = []domain.ClipKind{domain.KindText}
		h.tester.Frame()
		h.tester.Key(0, mygoui.KeyEscape)
		if h.state.SearchText != "" || h.state.HasActiveFilters() || h.state.SearchFocused || !h.state.Visible {
			t.Fatalf("after first Esc: search=%q filters=%v searchFocused=%v visible=%v",
				h.state.SearchText, h.state.FilterKinds, h.state.SearchFocused, h.state.Visible)
		}
		h.tester.Key(0, mygoui.KeyEscape)
		if h.state.Visible {
			t.Fatal("expected second Esc to hide panel")
		}
	})
}

func TestAccessibilityNoticeCTAButton(t *testing.T) {
	h := newShortcutHarness(true, app.DefaultSettings())
	h.state.Notice = "Copied. Allow HamClip to paste it for you?"
	h.state.ShowAccessibilityCTA = false
	h.tester.Frame()

	if h.tester.HasText("Allow Direct Paste") {
		t.Fatal("did not expect Allow Direct Paste button when ShowAccessibilityCTA=false")
	}

	h.state.ShowAccessibilityCTA = true
	h.tester.Frame()

	if !h.tester.HasText("Allow Direct Paste") {
		t.Fatalf("expected Allow Direct Paste button to render (texts: %v)", h.tester.Texts())
	}

	if err := h.tester.Click("Allow Direct Paste"); err != nil {
		t.Fatalf("click Allow Direct Paste: %v", err)
	}
	if h.guideCalls != 1 {
		t.Fatalf("OnGuideAccessibility calls = %d, want 1", h.guideCalls)
	}
	if err := h.tester.Click("Just Copy"); err != nil {
		t.Fatal(err)
	}
	if h.copyOnlyCalls != 1 || h.guideCalls != 1 {
		t.Fatalf("Just Copy: %d copy-only calls, %d guide calls", h.copyOnlyCalls, h.guideCalls)
	}
}

func TestModalConfirmationRenamingAndCreatingText(t *testing.T) {
	t.Run("ModalRenaming confirms via Save button and Enter", func(t *testing.T) {
		h := newShortcutHarness(true, app.DefaultSettings())
		h.tester.Key(mygoui.Cmd, mygoui.KeyR)
		if h.state.Modal.Kind != domain.ModalRenaming {
			t.Fatalf("Modal.Kind = %v, want ModalRenaming", h.state.Modal.Kind)
		}

		h.clearActions()
		h.tester.Key(mygoui.Cmd, mygoui.KeyC)
		if len(h.actions) != 0 {
			t.Fatalf("Mod+C during ModalRenaming dispatched %#v, want none", h.actions)
		}

		h.tester.Type(" v2")
		if h.state.Modal.DraftText != "Alpha Note v2" {
			t.Fatalf("Modal.DraftText after typing = %q, want %q", h.state.Modal.DraftText, "Alpha Note v2")
		}
		h.clearActions()
		if err := h.tester.Click("Save"); err != nil {
			t.Fatalf("click Save: %v", err)
		}
		if len(h.actions) != 1 || !reflect.DeepEqual(h.actions[0], domain.ActionConfirmModal{}) {
			t.Fatalf("Save button actions = %#v, want [ActionConfirmModal{}]", h.actions)
		}
		if h.state.Modal.Active() {
			t.Fatal("expected modal to close after confirm")
		}
		if h.state.Items[0].CustomTitle != "Alpha Note v2" {
			t.Fatalf("item title = %q, want %q", h.state.Items[0].CustomTitle, "Alpha Note v2")
		}

		h.tester.Key(mygoui.Cmd, mygoui.KeyR)
		if !h.state.Modal.Active() {
			t.Fatal("expected ModalRenaming active")
		}
		h.tester.Key(0, mygoui.KeyEscape)
		if h.state.Modal.Active() || !h.state.Visible {
			t.Fatalf("after Esc in modal: active=%v visible=%v, want false, true", h.state.Modal.Active(), h.state.Visible)
		}

		h.tester.Key(mygoui.Cmd, mygoui.KeyR)
		h.state.Modal.DraftText = "Second Title"
		h.tester.Frame()
		h.clearActions()
		h.tester.Key(0, mygoui.KeyEnter)
		if len(h.actions) != 1 || !reflect.DeepEqual(h.actions[0], domain.ActionConfirmModal{}) {
			t.Fatalf("Enter in ModalRenaming actions = %#v, want [ActionConfirmModal{}]", h.actions)
		}
		if h.state.Items[0].CustomTitle != "Second Title" {
			t.Fatalf("item title after Enter = %q, want %q", h.state.Items[0].CustomTitle, "Second Title")
		}
	})

	t.Run("ModalCreatingText confirms via Create button and Mod+Enter", func(t *testing.T) {
		h := newShortcutHarness(true, app.DefaultSettings())
		h.tester.Key(mygoui.Cmd, mygoui.KeyN)
		if h.state.Modal.Kind != domain.ModalCreatingText {
			t.Fatalf("Modal.Kind = %v, want ModalCreatingText", h.state.Modal.Kind)
		}

		h.tester.Type("Brand new snippet")
		if h.state.Modal.DraftText != "Brand new snippet" {
			t.Fatalf("Modal.DraftText after typing = %q, want %q", h.state.Modal.DraftText, "Brand new snippet")
		}
		h.clearActions()
		if err := h.tester.Click("Create"); err != nil {
			t.Fatalf("click Create: %v", err)
		}
		if len(h.actions) != 1 || !reflect.DeepEqual(h.actions[0], domain.ActionConfirmModal{}) {
			t.Fatalf("Create button actions = %#v, want [ActionConfirmModal{}]", h.actions)
		}
		if h.state.Modal.Active() {
			t.Fatal("expected ModalCreatingText to close after confirm")
		}

		h.tester.Key(mygoui.Cmd, mygoui.KeyN)
		h.state.Modal.DraftText = "Another snippet"
		h.tester.Frame()
		h.clearActions()
		h.tester.Key(mygoui.Cmd, mygoui.KeyEnter)
		if len(h.actions) != 1 || !reflect.DeepEqual(h.actions[0], domain.ActionConfirmModal{}) {
			t.Fatalf("Mod+Enter in ModalCreatingText actions = %#v, want [ActionConfirmModal{}]", h.actions)
		}
	})
}

func TestCardClickTitleDoubleClickAndContextMenu(t *testing.T) {
	t.Run("clicking card header title opens rename modal", func(t *testing.T) {
		h := newShortcutHarness(true, app.DefaultSettings())
		h.clearActions()

		if err := h.tester.Click("HamClip Docs"); err != nil {
			t.Fatalf("click card title: %v", err)
		}
		want := []domain.PanelAction{
			domain.ActionSelectIndex{Index: 1},
			domain.ActionBeginRename{ClipID: "clip-2"},
		}
		if !reflect.DeepEqual(h.actions, want) {
			t.Fatalf("title click actions = %#v, want %#v", h.actions, want)
		}
		if h.state.Modal.Kind != domain.ModalRenaming || h.state.Modal.TargetClipID != "clip-2" {
			t.Fatalf("modal = %+v, want ModalRenaming for clip-2", h.state.Modal)
		}
	})

	t.Run("double-clicking card body still pastes", func(t *testing.T) {
		h := newShortcutHarness(true, app.DefaultSettings())
		rect, ok := h.tester.Find("first text snippet")
		if !ok {
			t.Fatal("could not locate first card body text")
		}
		cx := rect.X + rect.W/2
		cy := rect.Y + rect.H/2

		h.clearActions()
		h.tester.ClickAt(cx, cy)
		h.tester.Advance(50 * time.Millisecond)
		h.tester.ClickAt(cx, cy)

		foundPaste := false
		for _, a := range h.actions {
			if p, ok := a.(domain.ActionPasteSelected); ok && !p.PlainTextModifier {
				foundPaste = true
				break
			}
		}
		if !foundPaste {
			t.Fatalf("expected double-click on card to dispatch ActionPasteSelected{}, got %#v", h.actions)
		}
	})

	t.Run("right-click context menu on text, link, and pinboard cards", func(t *testing.T) {
		h := newShortcutHarness(true, app.DefaultSettings())

		if err := h.tester.RightClick("first text snippet"); err != nil {
			t.Fatalf("RightClick text card: %v", err)
		}
		menuItems := h.tester.Menu()
		for _, item := range menuItems {
			if item == "Open" {
				t.Fatalf("text card context menu should not include Open: %v", menuItems)
			}
		}
		h.clearActions()
		if err := h.tester.ChooseMenuItem("Paste as Plain Text"); err != nil {
			t.Fatalf("ChooseMenuItem Paste as Plain Text: %v", err)
		}
		if len(h.actions) != 1 || !reflect.DeepEqual(h.actions[0], domain.ActionPasteSelected{PlainTextModifier: true}) {
			t.Fatalf("Paste as Plain Text actions = %#v", h.actions)
		}

		h.state.Visible = true
		h.tester.Frame()
		if err := h.tester.RightClick("HamClip Documentation"); err != nil {
			t.Fatalf("RightClick link card: %v", err)
		}
		h.clearActions()
		if err := h.tester.ChooseMenuItem("Open"); err != nil {
			t.Fatalf("ChooseMenuItem Open on link card: %v", err)
		}
		wantOpen := []domain.PanelAction{
			domain.ActionSelectIndex{Index: 1},
			domain.ActionOpenSelected{},
		}
		if !reflect.DeepEqual(h.actions, wantOpen) {
			t.Fatalf("Open actions = %#v, want %#v", h.actions, wantOpen)
		}

		if err := h.tester.RightClick("HamClip Documentation"); err != nil {
			t.Fatalf("RightClick link card for pin: %v", err)
		}
		h.clearActions()
		if err := h.tester.ChooseMenuItem("Pin", "Work"); err != nil {
			t.Fatalf("ChooseMenuItem Pin to Collection -> Work: %v", err)
		}
		wantPin := []domain.PanelAction{
			domain.ActionPinItemsToPinboard{
				PinboardID: "pb-work",
				ItemIDs:    []domain.ClipItemID{"clip-2"},
			},
		}
		if !reflect.DeepEqual(h.actions, wantPin) {
			t.Fatalf("Pin actions = %#v, want %#v", h.actions, wantPin)
		}

		activePB := domain.PinboardID("pb-work")
		h.state.ActivePinboardID = &activePB
		h.tester.Frame()
		if err := h.tester.RightClick("first text snippet"); err != nil {
			t.Fatalf("RightClick in pinboard view: %v", err)
		}
		h.clearActions()
		if err := h.tester.ChooseMenuItem("Remove from Collection"); err != nil {
			t.Fatalf("ChooseMenuItem Remove from Collection: %v", err)
		}
		wantUnpin := []domain.PanelAction{
			domain.ActionUnpinItem{
				PinboardID: "pb-work",
				ItemID:     "clip-1",
			},
		}
		if !reflect.DeepEqual(h.actions, wantUnpin) {
			t.Fatalf("Remove from Collection actions = %#v, want %#v", h.actions, wantUnpin)
		}

		unlocked := h.state.Pinboards
		h.state.Pinboards = []domain.Pinboard{{ID: activePB, Name: "Work", ColorHex: "#2563EB", Locked: true}}
		h.state.Unlocked = true
		h.tester.Frame()
		if err := h.tester.RightClick("first text snippet"); err != nil {
			t.Fatalf("RightClick in locked pinboard: %v", err)
		}
		if err := h.tester.ChooseMenuItem("Remove from Collection"); err == nil {
			t.Fatal("a locked pinboard offers to remove a clip, which puts it in the history")
		}
		h.tester.Key(0, mygoui.KeyEscape)
		h.state.Pinboards, h.state.Unlocked = unlocked, false

		h.state.ActivePinboardID = nil
		h.state.Pinboards = nil
		h.tester.Frame()
		if err := h.tester.RightClick("first text snippet"); err != nil {
			t.Fatalf("RightClick with no pinboards: %v", err)
		}
		h.clearActions()
		if err := h.tester.ChooseMenuItem("Pin", "New Collection..."); err != nil {
			t.Fatalf("ChooseMenuItem Pin to Collection -> New Collection...: %v", err)
		}
		if len(h.actions) != 1 || !reflect.DeepEqual(h.actions[0], domain.ActionBeginCreatePinboard{}) {
			t.Fatalf("New Collection... actions = %#v, want [ActionBeginCreatePinboard{}]", h.actions)
		}

		h.state.Modal = domain.ModalState{}
		h.tester.Frame()
		if err := h.tester.RightClick("first text snippet"); err != nil {
			t.Fatalf("RightClick for Copy: %v", err)
		}
		h.clearActions()
		if err := h.tester.ChooseMenuItem("Copy"); err != nil {
			t.Fatalf("ChooseMenuItem Copy: %v", err)
		}
		if len(h.actions) == 0 || !reflect.DeepEqual(h.actions[len(h.actions)-1], domain.ActionCopySelected{}) {
			t.Fatalf("Copy actions = %#v, want trailing ActionCopySelected{}", h.actions)
		}

		h.state.Visible = true
		h.tester.Frame()
		if err := h.tester.RightClick("first text snippet"); err != nil {
			t.Fatalf("RightClick for Paste: %v", err)
		}
		h.clearActions()
		if err := h.tester.ChooseMenuItem("Paste"); err != nil {
			t.Fatalf("ChooseMenuItem Paste: %v", err)
		}
		if len(h.actions) == 0 || !reflect.DeepEqual(h.actions[len(h.actions)-1], domain.ActionPasteSelected{PlainTextModifier: false}) {
			t.Fatalf("Paste actions = %#v, want trailing ActionPasteSelected{}", h.actions)
		}

		h.state.Visible = true
		h.tester.Frame()
		if err := h.tester.RightClick("first text snippet"); err != nil {
			t.Fatalf("RightClick for Rename: %v", err)
		}
		h.clearActions()
		if err := h.tester.ChooseMenuItem("Rename"); err != nil {
			t.Fatalf("ChooseMenuItem Rename: %v", err)
		}
		wantRename := []domain.PanelAction{
			domain.ActionSelectIndex{Index: 0},
			domain.ActionBeginRename{ClipID: "clip-1"},
		}
		if !reflect.DeepEqual(h.actions, wantRename) {
			t.Fatalf("Rename actions = %#v, want %#v", h.actions, wantRename)
		}

		h.state.Modal = domain.ModalState{}
		h.tester.Frame()
		if err := h.tester.RightClick("report.pdf"); err != nil {
			t.Fatalf("RightClick file card for Open: %v", err)
		}
		h.clearActions()
		if err := h.tester.ChooseMenuItem("Open"); err != nil {
			t.Fatalf("ChooseMenuItem Open on file card: %v", err)
		}
		if len(h.actions) == 0 || !reflect.DeepEqual(h.actions[len(h.actions)-1], domain.ActionOpenSelected{}) {
			t.Fatalf("File Open actions = %#v, want trailing ActionOpenSelected{}", h.actions)
		}

		if err := h.tester.RightClick("first text snippet"); err != nil {
			t.Fatalf("RightClick for Delete: %v", err)
		}
		h.clearActions()
		if err := h.tester.ChooseMenuItem("Delete"); err != nil {
			t.Fatalf("ChooseMenuItem Delete: %v", err)
		}
		if len(h.actions) == 0 || !reflect.DeepEqual(h.actions[len(h.actions)-1], domain.ActionDeleteSelected{}) {
			t.Fatalf("Delete actions = %#v, want trailing ActionDeleteSelected{}", h.actions)
		}
	})
}

func TestFocusedCardAutoScrollsIntoView(t *testing.T) {
	nowMs := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC).UnixMilli()
	items := make([]domain.ClipCardSummary, 16)
	for i := range items {
		items[i] = domain.ClipCardSummary{
			ID:          domain.ClipItemID(fmt.Sprintf("clip-%02d", i+1)),
			Kind:        domain.KindText,
			CustomTitle: fmt.Sprintf("Card %02d", i+1),
			PreviewText: fmt.Sprintf("Snippet number %02d", i+1),
			Metadata:    domain.ClipMetadata{Text: &domain.TextMeta{CharCount: 17, LineCount: 1}},
			UpdatedAtMs: nowMs - int64(i)*1000,
		}
	}

	state := domain.NewPanelState()
	state.Visible = true
	state, _ = domain.ReducePanel(state, domain.ActionItemsLoaded{Items: items}, domain.PanelConfig{}, nowMs)

	var uiState panelUIState
	moreOpen := false
	const viewportWidth = 640
	tester := mygoui.NewTester(func(c *mygoui.Context) {
		renderPanelView(c, state, panelViewHooks{
			Settings:     app.DefaultSettings(),
			UIState:      &uiState,
			NowMs:        nowMs,
			MoreMenuOpen: &moreOpen,
			OnAction: func(a domain.PanelAction) {
				state, _ = domain.ReducePanel(state, a, domain.PanelConfig{}, nowMs)
			},
		})
	}, viewportWidth, 320)

	initialRect, ok := tester.Find("Card 16")
	if !ok {
		t.Fatal("expected Card 16 to exist in layout")
	}
	if initialRect.X < viewportWidth {
		t.Fatalf("expected Card 16 to start off-screen to the right (x=%.1f, viewport=%d)", initialRect.X, viewportWidth)
	}

	tester.Key(0, mygoui.KeyEnd)
	if state.FocusedIndex != 15 {
		t.Fatalf("FocusedIndex after End = %d, want 15", state.FocusedIndex)
	}
	scrolledRect, ok := tester.Find("Card 16")
	if !ok {
		t.Fatal("expected Card 16 after End")
	}
	if scrolledRect.X+scrolledRect.W > viewportWidth+1 {
		t.Fatalf("expected Card 16 to scroll into viewport [0, %d], got x=%.1f..%.1f",
			viewportWidth, scrolledRect.X, scrolledRect.X+scrolledRect.W)
	}
}

func TestCardContextMenuLayoutAndActions(t *testing.T) {
	settings := app.DefaultSettings()
	h := newShortcutHarness(false, settings)
	h.pasteTarget = "Notes"
	h.services = []shareMenuEntry{{Title: "AirDrop"}, {Title: "Mail"}}

	open := func(card string) {
		t.Helper()
		h.tester.Frame()
		if err := h.tester.RightClick(card); err != nil {
			t.Fatalf("RightClick %s: %v", card, err)
		}
		h.clearActions()
	}
	choose := func(want domain.PanelAction, path ...string) {
		t.Helper()
		if err := h.tester.ChooseMenuItem(path...); err != nil {
			t.Fatalf("choose %v: %v", path, err)
		}
		if len(h.actions) == 0 || !reflect.DeepEqual(h.actions[len(h.actions)-1], want) {
			t.Fatalf("%v dispatched %#v, want it to end with %#v", path, h.actions, want)
		}
	}

	open("first text snippet")
	want := []string{
		"Paste to Notes", "Paste as Plain Text", "Copy", "Add to Paste Queue", "-",
		"Edit", "Rename", "Delete", "-",
		"Pin", "-",
		"Preview", "Share",
	}
	if got := h.tester.Menu(); !reflect.DeepEqual(got, want) {
		t.Fatalf("menu = %v, want %v", got, want)
	}
	choose(domain.ActionPasteSelected{}, "Paste to Notes")

	open("first text snippet")
	choose(domain.ActionBeginPreview{ClipID: "clip-1", Edit: true}, "Edit")
	open("first text snippet")
	choose(domain.ActionShareSelected{Service: "Mail"}, "Share", "Mail")

	open("report.pdf")
	if err := h.tester.ChooseMenuItem("Edit"); err == nil {
		t.Fatal("a file offers Edit")
	}
	if err := h.tester.ChooseMenuItem("Extract Text"); err == nil {
		t.Fatal("a file offers Extract Text")
	}

	h.state.Items = append(h.state.Items, domain.ClipCardSummary{
		ID: "clip-4", Kind: domain.KindImage, CustomTitle: "Screenshot",
		Metadata: domain.ClipMetadata{Image: &domain.ImageMeta{PixelWidth: 4, PixelHeight: 3}},
	})
	open("Screenshot")
	if err := h.tester.ChooseMenuItem("Extract Text"); err != nil || !reflect.DeepEqual(h.extracted, []domain.ClipItemID{"clip-4"}) {
		t.Fatalf("Extract Text ran for %v, %v", h.extracted, err)
	}

	h.settings.AlwaysPastePlainText = true
	open("first text snippet")
	choose(domain.ActionPasteSelected{PlainTextModifier: false}, "Paste as Plain Text")

	h.services = nil
	open("first text snippet")
	if err := h.tester.ChooseMenuItem("Share"); err == nil {
		t.Fatal("Share is enabled with no service to share to")
	}
}

func TestVerticalPanelKeyboardNavigationAndSearchArrows(t *testing.T) {
	for _, style := range []app.VerticalPanelStyle{
		app.VerticalStyleCards,
		app.VerticalStyleSplit,
		app.VerticalStyleAccordion,
	} {
		t.Run(string(style), func(t *testing.T) {
			settings := app.DefaultSettings()
			settings.PanelLayout = app.PanelLayoutVertical
			settings.VerticalStyle = style
			spec := settings.PanelMode().Spec()

			h := newShortcutHarness(true, settings)
			h.tester.SetSize(spec.DefaultWidth, spec.DefaultHeight)
			h.tester.Frame()

			h.clearActions()
			h.tester.Key(0, mygoui.KeyDown)
			if len(h.actions) != 1 || !reflect.DeepEqual(h.actions[0], domain.ActionMoveRight{Extend: false}) {
				t.Fatalf("KeyDown in vertical %s = %#v, want ActionMoveRight{}", style, h.actions)
			}
			if h.state.FocusedIndex != 1 {
				t.Fatalf("FocusedIndex after Down = %d, want 1", h.state.FocusedIndex)
			}

			h.clearActions()
			h.tester.Key(mygoui.Shift, mygoui.KeyDown)
			if len(h.actions) != 1 || !reflect.DeepEqual(h.actions[0], domain.ActionMoveRight{Extend: true}) {
				t.Fatalf("Shift+KeyDown in vertical %s = %#v, want ActionMoveRight{Extend: true}", style, h.actions)
			}

			h.clearActions()
			h.tester.Key(0, mygoui.KeyUp)
			if len(h.actions) != 1 || !reflect.DeepEqual(h.actions[0], domain.ActionMoveLeft{Extend: false}) {
				t.Fatalf("KeyUp in vertical %s = %#v, want ActionMoveLeft{}", style, h.actions)
			}

			// Focusing search still allows Up/Down arrow navigation in vertical mode.
			h.tester.Key(mygoui.Cmd, mygoui.KeyF)
			if !h.tester.Focused("Search clipboard history") {
				t.Fatal("expected search focused after Cmd+F")
			}
			h.clearActions()
			h.tester.Key(0, mygoui.KeyDown)
			if len(h.actions) != 1 || !reflect.DeepEqual(h.actions[0], domain.ActionMoveRight{Extend: false, KeepSearchFocus: true}) {
				t.Fatalf("KeyDown while search focused = %#v, want ActionMoveRight{KeepSearchFocus: true}", h.actions)
			}
			if !h.tester.Focused("Search clipboard history") {
				t.Fatal("search should remain focused after Down in vertical mode")
			}
			h.clearActions()
			h.tester.Key(0, mygoui.KeyEnter)
			if len(h.actions) != 1 || !reflect.DeepEqual(h.actions[0], domain.ActionPasteSelected{}) {
				t.Fatalf("Enter while search focused = %#v, want ActionPasteSelected{}", h.actions)
			}
		})
	}
}

func TestMoreMenuSwitchesVerticalStyle(t *testing.T) {
	h := newShortcutHarness(true, app.DefaultSettings())

	for _, step := range []struct {
		label string
		want  app.VerticalPanelStyle
	}{
		{"Split", app.VerticalStyleSplit},
		{"Accordion", app.VerticalStyleAccordion},
		{"Cards", app.VerticalStyleCards},
	} {
		if err := h.tester.Click("More options"); err != nil {
			t.Fatalf("open More menu before %s: %v", step.label, err)
		}
		if err := h.tester.ChooseMenuItem("Vertical Style", step.label); err != nil {
			t.Fatalf("choose Vertical Style -> %s: %v", step.label, err)
		}
		if h.settings.PanelLayout != app.PanelLayoutVertical || h.settings.VerticalStyle != step.want {
			t.Fatalf("after choosing %s: layout=%q style=%q, want vertical/%q",
				step.label, h.settings.PanelLayout, h.settings.VerticalStyle, step.want)
		}
		spec := h.settings.PanelMode().Spec()
		h.tester.SetSize(spec.DefaultWidth, spec.DefaultHeight)
		h.tester.Frame()
	}

	wantHistory := []app.VerticalPanelStyle{
		app.VerticalStyleSplit,
		app.VerticalStyleAccordion,
		app.VerticalStyleCards,
	}
	if !reflect.DeepEqual(h.selectedVStyles, wantHistory) {
		t.Fatalf("OnSelectVerticalStyle calls = %v, want %v", h.selectedVStyles, wantHistory)
	}
}

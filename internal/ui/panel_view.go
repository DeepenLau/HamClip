package ui

import (
	"cmp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/DeepenLau/HamClip/internal/app"
	"github.com/DeepenLau/HamClip/internal/domain"
	"github.com/DeepenLau/HamClip/internal/storage"
	"github.com/DeepenLau/HamClip/internal/ui/i18n"
	mygoui "github.com/egoist/mygo/ui"
)

const maxPanelCards = 200

// The panel's vertical budget: at 340 DIPs high it is 10 top padding +
// 44 bar + 6 + 10 + 256 card + 14.
const (
	panelCornerRadius float32 = 30
	panelTopPadding   float32 = 10
	panelBarHeight    float32 = 44
	panelBarGap       float32 = 6
	panelCapsuleGap   float32 = 10
	panelSidePadding  float32 = 16
	stripPadTop       float32 = 10
	stripPadBottom    float32 = 14
	stripPadSide      float32 = 20
	cardGap           float32 = 14
	minCardSide       float32 = 120
	focusRingWidth    float32 = 3
	hoverRingWidth    float32 = 1.5

	searchRestWidth float32 = 230
	searchWideWidth float32 = 560

	filterRowHeight   float32 = 26
	filterRowGap      float32 = 5
	extraRowPadBottom float32 = 6
	suggestRowHeight  float32 = 24
	noticeRowHeight   float32 = 30

	verticalSidePadding  float32 = 12
	verticalTopBarHeight float32 = 36
	verticalTabsHeight   float32 = 32
	verticalRowGap       float32 = 8
	verticalStripPadTop  float32 = 8
	verticalStripPadBot  float32 = 12
	verticalCardGap      float32 = 8
)

type panelUIState struct {
	SearchHandle           mygoui.Handle
	CardStripHandle        mygoui.Handle
	Initialized            bool
	PrevStateSearchFocused bool
	MoveSearchCaretToEnd   bool
	HasLastFocused         bool
	LastFocusedIndex       int
	LastFocusedID          domain.ClipItemID
	// HoverLive turns the hover looks on, and only once the pointer has
	// really moved: keyboard browsing never lights the card a resting
	// pointer happens to sit on. Any key press turns it off again.
	HoverLive  bool
	HasPointer bool
	PointerX   float32
	PointerY   float32
}

// notePointer turns hover looks on once the pointer actually moves.
func (s *panelUIState) notePointer(x, y float32, over bool) {
	if !over {
		s.HasPointer = false
		return
	}
	if s.HasPointer && (x != s.PointerX || y != s.PointerY) {
		s.HoverLive = true
	}
	s.HasPointer, s.PointerX, s.PointerY = true, x, y
}

type panelViewHooks struct {
	Store                 *storage.Store
	Files                 *app.FileAccess
	Blobs                 *storage.BlobStore
	Bitmaps               *BitmapCache
	Settings              app.Settings
	SourceApps            []domain.SourceApp
	UIState               *panelUIState
	NowMs                 int64
	Resizing              bool
	HasMoreClips          bool
	LoadingMoreClips      bool
	MoreMenuOpen          *bool
	OnFocusedCardBounds   func(domain.ClipItemID, mygoui.Rect)
	PasteTarget           string
	ShareServices         func([]domain.ClipItemID) []shareMenuEntry
	OnAction              func(domain.PanelAction)
	OnLoadMore            func()
	OnToggleLayout        func()
	OnSelectVerticalStyle func(app.VerticalPanelStyle)
	OnTogglePause         func()
	QueueOpen             bool
	OnToggleQueue         func()
	OnQueueClips          func([]domain.ClipItemID)
	OnExtractText         func(domain.ClipItemID)
	OnOpenSettings        func()
	OnGuideAccessibility  func()
	OnCopyOnly            func()
	OnQuit                func()
	OnResizeStart         func()
	OnResizeDrag          func(dy float32)
	OnResizeEnd           func()
	PanelBanner           *PanelBanner
	PanelMenuAction       *MenuAction
	DisableDirectPaste    bool
	DisablePasteQueue     bool
}

var allFilterKinds = []domain.ClipKind{
	domain.KindText,
	domain.KindRichText,
	domain.KindLink,
	domain.KindImage,
	domain.KindFile,
	domain.KindColor,
}

var allDateRangeFilters = []domain.DateRangeFilter{
	domain.DateRangeAny,
	domain.DateRangeToday,
	domain.DateRange7Days,
	domain.DateRange30Days,
}

func applyAppearanceTheme(c *mygoui.Context, mode app.AppearanceMode) {
	switch mode {
	case app.AppearanceLight:
		c.SetTheme(mygoui.LightTheme())
	case app.AppearanceDark:
		c.SetTheme(mygoui.DarkTheme())
	}
}

func resolveViewLang(c *mygoui.Context, choice app.LocaleChoice) i18n.Lang {
	sysLocale := ""
	if c != nil {
		sysLocale = c.Locale()
	}
	return i18n.Resolve(string(choice), sysLocale)
}

func renderPanelView(c *mygoui.Context, state domain.PanelState, hooks panelViewHooks) {
	if !hooks.Settings.PasteDirectly || hooks.DisableDirectPaste {
		hooks.PasteTarget = "" // a paste only copies
	}
	applyAppearanceTheme(c, hooks.Settings.Appearance)
	lang := resolveViewLang(c, hooks.Settings.Locale)
	theme := c.Theme()
	root := c.Root().Radius(panelCornerRadius).Background(panelSlabColor(c, theme.Dark))
	pointerX, pointerY, pointerOver := root.PointerPosition()
	if hooks.UIState != nil {
		hooks.UIState.notePointer(pointerX, pointerY, pointerOver)
	}
	hoverLive := hooks.UIState != nil && hooks.UIState.HoverLive

	nowMs := hooks.NowMs
	if nowMs <= 0 {
		nowMs = time.Now().UnixMilli()
	}

	dispatch := func(action domain.PanelAction) {
		if hooks.OnAction != nil {
			hooks.OnAction(action)
		}
	}

	if c.Shortcut(0, mygoui.KeyEscape) && !c.ShortcutRepeated() {
		dispatch(domain.ActionEscape{})
	}

	plainMod := modifierFromChoice(hooks.Settings.PlainTextModifier, mygoui.Shift)
	quickMod := modifierFromChoice(hooks.Settings.QuickPasteModifier, mygoui.Cmd)
	quickPlainMod := quickMod | plainMod
	if quickPlainMod == quickMod {
		if quickMod == mygoui.Shift {
			quickPlainMod = quickMod | mygoui.Alt
		} else {
			quickPlainMod = quickMod | mygoui.Shift
		}
	}

	var searchFocused bool
	var searchSubmitted bool

	focusTakesText := c.FocusTakesText()

	rootCol := mygoui.Column(c).Key("panel-root").Fill().Padding(panelTopPadding, 0, 0, 0)
	rootCol.ObserveInput(func(ev mygoui.InputEvent) {
		if ev.Kind == mygoui.InputKeyDown && hooks.UIState != nil {
			hooks.UIState.HoverLive = false
		}
		if ev.Kind != mygoui.InputText {
			return
		}
		if state.Modal.Active() || focusTakesText {
			return
		}
		if ev.Mods&(mygoui.Cmd|mygoui.Ctrl|mygoui.Alt|mygoui.Super) != 0 {
			return
		}
		typed := filterDirectSearchText(ev.Text)
		if typed == "" {
			return
		}
		dispatch(domain.ActionSetSearchText{Text: state.SearchText + typed})
		if hooks.UIState != nil {
			hooks.UIState.MoveSearchCaretToEnd = true
			hooks.UIState.SearchHandle.Focus()
		}
	})

	mode := hooks.Settings.PanelMode()
	vertical := mode.IsVertical()

	_, panelHeight := c.Size()
	cardSide := max(minCardSide, panelHeight-panelTopPadding-panelBarHeight-panelBarGap-
		stripPadTop-stripPadBottom-panelExtrasHeight(lang, state, hooks))

	rootCol.Children(func() {
		switch mode {
		case domain.PanelModeVerticalCards:
			renderVerticalDragHandle(c)
			searchFocused, searchSubmitted = renderVerticalTopChrome(c, lang, state, hooks, hoverLive, dispatch)
		case domain.PanelModeVerticalSplit:
			renderVerticalDragHandle(c)
			searchFocused, searchSubmitted = renderVerticalSplitTopChrome(c, lang, state, hooks, hoverLive, dispatch)
		case domain.PanelModeVerticalAccordion:
			renderVerticalDragHandle(c)
			searchFocused, searchSubmitted = renderVerticalAccordionTopChrome(c, lang, state, hooks, hoverLive, dispatch)
		default:
			renderResizeHandle(c, hooks)
			searchFocused, searchSubmitted = renderTopBar(c, lang, state, hooks, hoverLive, dispatch)
		}

		if state.FilterOpen {
			if vertical {
				renderVerticalFilterStrip(c, lang, state, hooks.SourceApps, hoverLive, dispatch)
			} else {
				renderFilterStrip(c, lang, state, hooks.SourceApps, hoverLive, dispatch)
			}
		} else if strings.TrimSpace(state.SearchText) != "" {
			renderFilterSuggestions(c, lang, state, hooks.SourceApps, vertical, dispatch)
		}

		if hooks.PanelBanner != nil && hooks.PanelBanner.Render != nil {
			hooks.PanelBanner.Render(c, string(lang), theme.Dark, vertical)
		}

		if strings.TrimSpace(state.Notice) != "" {
			renderNoticeBanner(c, lang, state.Notice, state.ShowAccessibilityCTA, vertical, hooks.OnGuideAccessibility, hooks.OnCopyOnly, dispatch)
		}

		bodyWrap := mygoui.Column(c).
			Key("card-strip-focus-host").
			Grow(1).
			FillWidth().
			TabStop(false).
			FocusRing(false)
		if hooks.UIState != nil {
			bodyWrap.Bind(&hooks.UIState.CardStripHandle)
		}
		bodyWrap.Children(func() {
			renderPanelBody(c, lang, state, hooks, nowMs, cardSide, mode, hoverLive, dispatch)
		})
	})

	if state.Modal.Active() && !state.Modal.ShowsPreview() {
		renderModalOverlay(c, lang, state.Modal, dispatch)
	}

	if c.Shortcut(mygoui.Cmd|mygoui.Shift, mygoui.KeyL) && !c.ShortcutRepeated() {
		dispatch(domain.ActionLockNow{})
	}
	if c.Shortcut(mygoui.Cmd, mygoui.KeyF) && !c.ShortcutRepeated() {
		dispatch(domain.ActionFocusSearch{})
		if hooks.UIState != nil {
			hooks.UIState.SearchHandle.Focus(c)
		}
	}

	if !state.Modal.Active() && c.Shortcut(0, mygoui.KeyTab) && !c.ShortcutRepeated() {
		dispatch(domain.ActionToggleSearchFocus{})
		if hooks.UIState != nil {
			if searchFocused {
				hooks.UIState.CardStripHandle.Focus(c)
			} else {
				hooks.UIState.SearchHandle.Focus(c)
			}
		}
	}

	if searchFocused && !state.Modal.Active() {
		if vertical {
			if c.Shortcut(0, mygoui.KeyUp) {
				dispatch(domain.ActionMoveLeft{Extend: false, KeepSearchFocus: true})
			}
			if c.Shortcut(0, mygoui.KeyDown) {
				dispatch(domain.ActionMoveRight{Extend: false, KeepSearchFocus: true})
			}
		}
		if searchSubmitted || (c.Shortcut(0, mygoui.KeyEnter) && !c.ShortcutRepeated()) {
			dispatch(domain.ActionPasteSelected{PlainTextModifier: false})
		} else if c.Shortcut(plainMod, mygoui.KeyEnter) && !c.ShortcutRepeated() {
			dispatch(domain.ActionPasteSelected{PlainTextModifier: true})
		}
	}

	if !searchFocused && !state.Modal.Active() {
		handleBrowsingShortcuts(c, hooks.Settings, vertical, plainMod, quickMod, quickPlainMod, dispatch)
	}

	syncPanelFocus(c, state, searchFocused, hooks.UIState)
}

var quickPasteDigitKeys = [9]mygoui.Key{
	mygoui.Key1,
	mygoui.Key2,
	mygoui.Key3,
	mygoui.Key4,
	mygoui.Key5,
	mygoui.Key6,
	mygoui.Key7,
	mygoui.Key8,
	mygoui.Key9,
}

func modifierFromChoice(choice app.ModifierChoice, fallback mygoui.Modifiers) mygoui.Modifiers {
	switch choice {
	case app.ModShift:
		return mygoui.Shift
	case app.ModAlt:
		return mygoui.Alt
	case app.ModCmdOrCtrl:
		return mygoui.Cmd
	default:
		return fallback
	}
}

func filterDirectSearchText(raw string) string {
	var b strings.Builder
	b.Grow(len(raw))
	for _, r := range raw {
		if unicode.IsControl(r) {
			continue
		}
		b.WriteRune(r)
	}
	s := b.String()
	if strings.TrimSpace(s) == "" {
		return ""
	}
	return s
}

func handleBrowsingShortcuts(
	c *mygoui.Context,
	settings app.Settings,
	vertical bool,
	plainMod mygoui.Modifiers,
	quickMod mygoui.Modifiers,
	quickPlainMod mygoui.Modifiers,
	dispatch func(domain.PanelAction),
) {
	repeated := c.ShortcutRepeated()

	if vertical {
		if c.Shortcut(0, mygoui.KeyUp) {
			dispatch(domain.ActionMoveLeft{Extend: false})
		}
		if c.Shortcut(0, mygoui.KeyDown) {
			dispatch(domain.ActionMoveRight{Extend: false})
		}
		if c.Shortcut(mygoui.Shift, mygoui.KeyUp) {
			dispatch(domain.ActionMoveLeft{Extend: true})
		}
		if c.Shortcut(mygoui.Shift, mygoui.KeyDown) {
			dispatch(domain.ActionMoveRight{Extend: true})
		}
	} else {
		if c.Shortcut(0, mygoui.KeyLeft) {
			dispatch(domain.ActionMoveLeft{Extend: false})
		}
		if c.Shortcut(0, mygoui.KeyRight) {
			dispatch(domain.ActionMoveRight{Extend: false})
		}
		if c.Shortcut(mygoui.Shift, mygoui.KeyLeft) {
			dispatch(domain.ActionMoveLeft{Extend: true})
		}
		if c.Shortcut(mygoui.Shift, mygoui.KeyRight) {
			dispatch(domain.ActionMoveRight{Extend: true})
		}
	}
	if c.Shortcut(mygoui.Cmd, mygoui.KeyUp) || c.Shortcut(0, mygoui.KeyHome) {
		dispatch(domain.ActionMoveFirst{})
	}
	if c.Shortcut(mygoui.Cmd, mygoui.KeyDown) || c.Shortcut(0, mygoui.KeyEnd) {
		dispatch(domain.ActionMoveLast{})
	}
	prevPBMod, prevPBKey := parsePanelShortcut(settings.PrevPinboardShortcut, mygoui.Cmd, mygoui.KeyLeft)
	nextPBMod, nextPBKey := parsePanelShortcut(settings.NextPinboardShortcut, mygoui.Cmd, mygoui.KeyRight)
	if c.Shortcut(prevPBMod, prevPBKey) {
		dispatch(domain.ActionPrevPinboard{})
	}
	if c.Shortcut(nextPBMod, nextPBKey) {
		dispatch(domain.ActionNextPinboard{})
	}

	if repeated {
		return
	}

	if c.Shortcut(mygoui.Cmd, mygoui.KeyA) {
		dispatch(domain.ActionSelectAll{})
	}
	if c.Shortcut(0, mygoui.KeySpace) {
		dispatch(domain.ActionBeginPreview{})
	}
	if c.Shortcut(0, mygoui.KeyEnter) {
		dispatch(domain.ActionPasteSelected{PlainTextModifier: false})
	}
	if c.Shortcut(plainMod, mygoui.KeyEnter) {
		dispatch(domain.ActionPasteSelected{PlainTextModifier: true})
	}
	for i, key := range quickPasteDigitKeys {
		slot := i + 1
		if c.Shortcut(quickMod, key) {
			dispatch(domain.ActionQuickPaste{Slot: slot, PlainTextModifier: false})
		}
		if c.Shortcut(quickPlainMod, key) {
			dispatch(domain.ActionQuickPaste{Slot: slot, PlainTextModifier: true})
		}
	}
	if c.Shortcut(mygoui.Cmd, mygoui.KeyC) {
		dispatch(domain.ActionCopySelected{})
	}
	if c.Shortcut(mygoui.Cmd, mygoui.KeyO) {
		dispatch(domain.ActionOpenSelected{})
	}
	if c.Shortcut(mygoui.Cmd, mygoui.KeyE) {
		dispatch(domain.ActionBeginPreview{Edit: true})
	}
	if c.Shortcut(mygoui.Cmd, mygoui.KeyR) {
		dispatch(domain.ActionBeginRename{})
	}
	if c.Shortcut(mygoui.Cmd, mygoui.KeyN) {
		dispatch(domain.ActionBeginCreateText{})
	}
	if c.Shortcut(0, mygoui.KeyDelete) || c.Shortcut(0, mygoui.KeyBackspace) {
		dispatch(domain.ActionDeleteSelected{})
	}
	if c.Shortcut(mygoui.Cmd, mygoui.KeyZ) {
		dispatch(domain.ActionUndo{})
	}
}

func syncPanelFocus(c *mygoui.Context, state domain.PanelState, searchFocused bool, uiState *panelUIState) {
	if uiState == nil {
		return
	}
	if !uiState.Initialized {
		uiState.Initialized = true
		uiState.PrevStateSearchFocused = state.SearchFocused
		if !state.Modal.Active() {
			if state.SearchFocused {
				uiState.SearchHandle.Focus(c)
			} else {
				uiState.CardStripHandle.Focus(c)
			}
		}
		return
	}
	if state.SearchFocused != uiState.PrevStateSearchFocused {
		uiState.PrevStateSearchFocused = state.SearchFocused
		if !state.Modal.Active() {
			if state.SearchFocused {
				uiState.SearchHandle.Focus(c)
			} else if searchFocused {
				uiState.CardStripHandle.Focus(c)
			}
		}
	}
}

func panelSlabColor(c *mygoui.Context, dark bool) mygoui.Color {
	if c.Vibrancy() {
		if dark {
			return mygoui.Hex("#12161cd4")
		}
		return mygoui.Hex("#eef3f88f")
	}
	if dark {
		return mygoui.Hex("#171b21")
	}
	return mygoui.Hex("#e6ebf1")
}

// panelInk returns the panel chrome's strong and muted text colours.
func panelInk(dark bool) (strong, muted mygoui.Color) {
	if dark {
		return mygoui.Hex("#f7f9fb"), mygoui.Hex("#dbe1e8")
	}
	return mygoui.Hex("#0f1318"), mygoui.Hex("#2f3740")
}

func panelHoverFill(dark bool) mygoui.Color {
	if dark {
		return mygoui.Hex("#ffffff1a")
	}
	return mygoui.Hex("#0f13180f")
}

func panelActiveFill(dark bool) mygoui.Color {
	if dark {
		return mygoui.Hex("#ffffff29")
	}
	return mygoui.Hex("#ffffffc7")
}

func searchHoverFill(dark bool) mygoui.Color {
	if dark {
		return mygoui.Hex("#ffffff26")
	}
	return mygoui.Hex("#ffffffc9")
}

// glassCapsule is one of the rounded groups of the top bar.
func glassCapsuleHeight(c *mygoui.Context, key string, height float32) mygoui.Element {
	fill, rim := mygoui.Hex("#ffffff9e"), mygoui.Hex("#ffffff80")
	if c.Theme().Dark {
		fill, rim = mygoui.Hex("#ffffff17"), mygoui.Hex("#ffffff2e")
	}
	return mygoui.Row(c).
		Key(key).
		Height(height).
		Shrink(0).
		Radius(height/2).
		Background(fill).
		Border(0.5, rim).
		AlignItems(mygoui.Center)
}

func glassCapsule(c *mygoui.Context, key string) mygoui.Element {
	return glassCapsuleHeight(c, key, panelBarHeight)
}

func filterStripHeight(hasApps bool) float32 {
	rows := float32(1)
	if hasApps {
		rows = 2
	}
	return rows*filterRowHeight + (rows-1)*filterRowGap + extraRowPadBottom
}

// panelExtrasHeight is what the filter strip, the suggestion row and the
// notice take from the card strip, so cards stay square without a frame
// at the wrong size.
func panelExtrasHeight(lang i18n.Lang, state domain.PanelState, hooks panelViewHooks) float32 {
	var h float32
	if state.FilterOpen {
		h += filterStripHeight(len(hooks.SourceApps) > 0)
	} else if strings.TrimSpace(state.SearchText) != "" {
		if len(computeFilterSuggestions(state.SearchText, lang, state, hooks.SourceApps)) > 0 {
			h += suggestRowHeight + extraRowPadBottom
		}
	}
	if hooks.PanelBanner != nil && hooks.PanelBanner.Render != nil && hooks.PanelBanner.Height > 0 {
		h += hooks.PanelBanner.Height + extraRowPadBottom
	}
	if strings.TrimSpace(state.Notice) != "" {
		h += noticeRowHeight + extraRowPadBottom
	}
	return h
}

func searchExpanded(c *mygoui.Context, state domain.PanelState, hooks panelViewHooks) bool {
	if strings.TrimSpace(state.SearchText) != "" || state.HasActiveFilters() {
		return true
	}
	return hooks.UIState != nil && hooks.UIState.SearchHandle.Focused(c)
}

// renderResizeHandle sits in the panel's top padding and takes no layout
// height of its own.
func renderResizeHandle(c *mygoui.Context, hooks panelViewHooks) {
	theme := c.Theme()

	handle := mygoui.Row(c).
		Key("resize-handle").
		Absolute().
		Top(0).
		Left(0).
		Right(0).
		Height(panelTopPadding).
		Center().
		Cursor(mygoui.CursorResizeNS)

	pillColor := theme.TextMuted.Alpha(0.32)
	if handle.Hovered() || hooks.Resizing {
		pillColor = theme.Accent.Alpha(0.75)
	}

	handle.Children(func() {
		mygoui.Box(c).Width(36).Height(3).Radius(2).Background(pillColor)
	})

	_, dy, dragged := handle.Dragged()
	_, _, ended := handle.DragEnded()
	canceled := handle.PressCanceled()

	if dragged {
		if !hooks.Resizing && hooks.OnResizeStart != nil {
			hooks.OnResizeStart()
		}
		if hooks.OnResizeDrag != nil {
			hooks.OnResizeDrag(dy)
		}
	}
	if hooks.Resizing && (ended || canceled || !handle.Pressed()) {
		if hooks.OnResizeEnd != nil {
			hooks.OnResizeEnd()
		}
	}
}

func renderVerticalDragHandle(c *mygoui.Context) {
	theme := c.Theme()
	handle := mygoui.Row(c).
		Key("vertical-drag-handle").
		Absolute().
		Top(0).
		Left(0).
		Right(0).
		Height(panelTopPadding).
		Center().
		DragWindow()
	pillColor := theme.TextMuted.Alpha(0.28)
	if handle.Hovered() {
		pillColor = theme.TextMuted.Alpha(0.55)
	}
	handle.Children(func() {
		mygoui.Box(c).Width(32).Height(3).Radius(2).Background(pillColor)
	})
}

func layoutToggleCopy(lang i18n.Lang, vertical bool) (icon *mygoui.SVG, label string) {
	if vertical {
		return layoutHorizontalIcon, i18n.T(lang, i18n.KeySwitchToHorizontal)
	}
	return layoutVerticalIcon, i18n.T(lang, i18n.KeySwitchToVertical)
}

func renderMoreOptionsMenu(
	c *mygoui.Context,
	btn mygoui.Element,
	lang i18n.Lang,
	state domain.PanelState,
	hooks panelViewHooks,
	vertical bool,
	dispatch func(domain.PanelAction),
) {
	_, layoutLabel := layoutToggleCopy(lang, vertical)
	activeStyle := hooks.Settings.VerticalStyle
	if !activeStyle.Valid() {
		activeStyle = app.VerticalStyleCards
	}
	btn.PopoverMenuButton(func(m *mygoui.Menu) {
		if hooks.PanelMenuAction != nil && hooks.PanelMenuAction.Label != nil {
			if label := strings.TrimSpace(hooks.PanelMenuAction.Label(string(lang))); label != "" {
				if m.Item(label).ID("more-menu-extension").Chosen() && hooks.PanelMenuAction.OnClick != nil {
					hooks.PanelMenuAction.OnClick()
				}
			}
		}
		if m.Item(i18n.T(lang, i18n.KeyMenuSettings)).ID("more-menu-settings").Chosen() && hooks.OnOpenSettings != nil {
			hooks.OnOpenSettings()
		}
		if m.Item(layoutLabel).ID("more-menu-layout").Chosen() && hooks.OnToggleLayout != nil {
			hooks.OnToggleLayout()
		}
		m.Submenu(i18n.T(lang, i18n.KeyMenuVerticalStyle), func(sub *mygoui.Menu) {
			for _, opt := range []struct {
				style app.VerticalPanelStyle
				key   i18n.Key
			}{
				{app.VerticalStyleCards, i18n.KeySettingsVStyleCards},
				{app.VerticalStyleSplit, i18n.KeySettingsVStyleSplit},
				{app.VerticalStyleAccordion, i18n.KeySettingsVStyleAccordion},
			} {
				if sub.Item(i18n.T(lang, opt.key)).
					ID("more-menu-vstyle-"+string(opt.style)).
					Checked(activeStyle == opt.style).
					Chosen() && hooks.OnSelectVerticalStyle != nil {
					hooks.OnSelectVerticalStyle(opt.style)
				}
			}
		})
		if m.Item(queueMenuLabel(lang, hooks.QueueOpen)).ID("more-menu-queue").Disabled(hooks.DisablePasteQueue).Chosen() && hooks.OnToggleQueue != nil {
			hooks.OnToggleQueue()
		}
		if state.Unlocked {
			if m.Item(i18n.T(lang, i18n.KeyLockNow)).ID("more-menu-lock").Shortcut(mygoui.Cmd|mygoui.Shift, mygoui.KeyL).Chosen() {
				dispatch(domain.ActionLockNow{})
			}
		}
		pauseLabel := i18n.T(lang, i18n.KeyMenuPauseCapture)
		if state.Paused {
			pauseLabel = i18n.T(lang, i18n.KeyMenuResumeCapture)
		}
		if m.Item(pauseLabel).Chosen() && hooks.OnTogglePause != nil {
			hooks.OnTogglePause()
		}
		m.Separator()
		if m.Item(i18n.T(lang, i18n.KeyMenuClearHistory)).Danger().Chosen() {
			dispatch(domain.ActionBeginClearHistory{})
		}
		m.Separator()
		if m.Item(i18n.T(lang, i18n.KeyMenuQuit)).Chosen() && hooks.OnQuit != nil {
			hooks.OnQuit()
		}
	}, mygoui.PopoverMenuButtonOptions{
		At:   mygoui.AnchorBottomEnd,
		Self: mygoui.AnchorTopEnd,
		Open: hooks.MoreMenuOpen,
	})
}

func renderCompactSearchBox(
	c *mygoui.Context,
	lang i18n.Lang,
	state domain.PanelState,
	hooks panelViewHooks,
	hoverLive bool,
	height float32,
	fixedWidth float32,
	dispatch func(domain.PanelAction),
) (bool, bool) {
	theme := c.Theme()
	_, muted := panelInk(theme.Dark)
	searchDraft := state.SearchText

	box := glassCapsuleHeight(c, "search-box", height).
		Padding(0, 7, 0, 11).
		Gap(6).
		ClipX().
		Cursor(mygoui.CursorText)
	if fixedWidth > 0 {
		box.Width(fixedWidth).Shrink(1).MinWidth(136)
	} else {
		box.Grow(1).Shrink(1).MinWidth(0)
	}
	if hoverLive && box.Hovered() {
		box.Background(searchHoverFill(theme.Dark))
	}

	var in mygoui.Element
	box.Children(func() {
		mygoui.Icon(c, searchIcon).Size(14, 14).Shrink(0).TextColor(muted)
		in = mygoui.TextInputBase(c.Key("search-input"), &searchDraft).
			Grow(1).
			Shrink(1).
			MinWidth(0).
			FontSize(13.5).
			TextColor(theme.Text).
			PlaceholderColor(muted).
			Placeholder(i18n.T(lang, i18n.KeySearchPlaceholder)).
			Label(i18n.T(lang, i18n.KeySearchLabel))

		if hooks.UIState != nil {
			in.Bind(&hooks.UIState.SearchHandle)
			if hooks.UIState.MoveSearchCaretToEnd {
				hooks.UIState.MoveSearchCaretToEnd = false
				end := utf8.RuneCountInString(searchDraft)
				in.SetTextSelection(end, end)
			}
		}

		if searchDraft != "" {
			clearBtn := mygoui.ButtonBase(c).
				Key("search-clear").
				Size(18, 18).
				Radius(9).
				Shrink(0).
				Center().
				Background(muted.Alpha(0.18)).
				Cursor(mygoui.CursorPointer).
				Label(i18n.T(lang, i18n.KeySearchClear)).
				Children(func() {
					mygoui.Text(c, "×").FontSize(12).TextColor(muted)
				})
			if clearBtn.Clicked() {
				dispatch(domain.ActionSetSearchText{Text: ""})
			}
		}

		renderFilterToggle(c, lang, state, hoverLive, dispatch)
	})
	if box.Clicked() && !in.Focused() {
		in.Focus()
	}
	if in.Changed() {
		dispatch(domain.ActionSetSearchText{Text: searchDraft})
	}
	return in.Focused(), in.Submitted()
}

func renderCompactBarButton(
	c *mygoui.Context,
	key string,
	icon *mygoui.SVG,
	label string,
	size float32,
	iconSize float32,
	hoverLive bool,
) mygoui.Element {
	theme := c.Theme()
	strong, _ := panelInk(theme.Dark)
	btn := mygoui.ButtonBase(c).
		Key(key).
		Size(size, size).
		Radius(size / 2).
		Shrink(0).
		Cursor(mygoui.CursorPointer).
		Label(label).
		Tooltip(label).
		Transition(mygoui.ElementTransition{Colors: true, Duration: 140 * time.Millisecond})
	if hoverLive && btn.Hovered() {
		btn.Background(panelHoverFill(theme.Dark))
	}
	btn.Children(func() {
		mygoui.Icon(c, icon).Size(iconSize, iconSize).TextColor(strong)
	})
	return btn
}

func renderVerticalTopChrome(
	c *mygoui.Context,
	lang i18n.Lang,
	state domain.PanelState,
	hooks panelViewHooks,
	hoverLive bool,
	dispatch func(domain.PanelAction),
) (bool, bool) {
	var searchFocused, searchSubmitted bool

	mygoui.Column(c).
		Key("panel-bar").
		FillWidth().
		Shrink(0).
		Padding(2, verticalSidePadding, 6, verticalSidePadding).
		Gap(verticalRowGap).
		Children(func() {
			// Row 1: Search + compact layout/more actions capsule.
			mygoui.Row(c).
				Key("vertical-search-row").
				FillWidth().
				Height(verticalTopBarHeight).
				Gap(6).
				AlignItems(mygoui.Center).
				Children(func() {
					searchFocused, searchSubmitted = renderCompactSearchBox(c, lang, state, hooks, hoverLive, verticalTopBarHeight, 0, dispatch)

					layoutIcon, layoutLabel := layoutToggleCopy(lang, true)
					glassCapsuleHeight(c, "bar-buttons", verticalTopBarHeight).
						Padding(0, 3).
						Gap(2).
						Children(func() {
							if renderCompactBarButton(c, "panel-layout-btn", layoutIcon, layoutLabel, 30, 16, hoverLive).Clicked() && hooks.OnToggleLayout != nil {
								hooks.OnToggleLayout()
							}
							moreBtn := renderCompactBarButton(c, "more-menu-btn", moreIcon, i18n.T(lang, i18n.KeyMoreOptions), 30, 16, hoverLive)
							renderMoreOptionsMenu(c, moreBtn, lang, state, hooks, true, dispatch)
						})
				})

			// Row 2: Collection tabs capsule + optional paused pill + new collection button.
			mygoui.Row(c).
				Key("vertical-tabs-row").
				FillWidth().
				Height(verticalTabsHeight).
				Gap(6).
				AlignItems(mygoui.Center).
				Children(func() {
					renderTabsCapsuleSized(c, lang, state, hoverLive, true, dispatch)
					if state.Paused {
						renderPausedBadge(c, lang, hooks)
					}
					glassCapsuleHeight(c, "new-pinboard-wrap", verticalTabsHeight).
						Width(verticalTabsHeight).
						Center().
						Children(func() {
							if renderCompactBarButton(c, "new-pinboard-btn", plusIcon, i18n.T(lang, i18n.KeyNewPinboard), 28, 15, hoverLive).Clicked() {
								dispatch(domain.ActionBeginCreatePinboard{})
							}
						})
				})
		})

	return searchFocused, searchSubmitted
}

func renderVerticalSplitTopChrome(
	c *mygoui.Context,
	lang i18n.Lang,
	state domain.PanelState,
	hooks panelViewHooks,
	hoverLive bool,
	dispatch func(domain.PanelAction),
) (bool, bool) {
	const splitBarHeight float32 = 34
	var searchFocused, searchSubmitted bool

	mygoui.Row(c).
		Key("panel-bar").
		FillWidth().
		Shrink(0).
		Padding(2, verticalSidePadding, 6, verticalSidePadding).
		Gap(6).
		AlignItems(mygoui.Center).
		Children(func() {
			searchFocused, searchSubmitted = renderCompactSearchBox(c, lang, state, hooks, hoverLive, splitBarHeight, 206, dispatch)

			glassCapsuleHeight(c, "tabs-capsule", splitBarHeight).
				Grow(1).
				Shrink(1).
				MinWidth(0).
				Padding(3).
				Children(func() {
					renderTabsScrollList(c, lang, state, hoverLive, true, dispatch)
				})

			if state.Paused {
				renderPausedBadge(c, lang, hooks)
			}

			layoutIcon, layoutLabel := layoutToggleCopy(lang, true)
			glassCapsuleHeight(c, "bar-buttons", splitBarHeight).
				Padding(0, 3).
				Gap(1).
				Children(func() {
					if renderCompactBarButton(c, "new-pinboard-btn", plusIcon, i18n.T(lang, i18n.KeyNewPinboard), 28, 15, hoverLive).Clicked() {
						dispatch(domain.ActionBeginCreatePinboard{})
					}
					if renderCompactBarButton(c, "panel-layout-btn", layoutIcon, layoutLabel, 28, 15, hoverLive).Clicked() && hooks.OnToggleLayout != nil {
						hooks.OnToggleLayout()
					}
					moreBtn := renderCompactBarButton(c, "more-menu-btn", moreIcon, i18n.T(lang, i18n.KeyMoreOptions), 28, 15, hoverLive)
					renderMoreOptionsMenu(c, moreBtn, lang, state, hooks, true, dispatch)
				})
		})

	return searchFocused, searchSubmitted
}

func renderVerticalAccordionTopChrome(
	c *mygoui.Context,
	lang i18n.Lang,
	state domain.PanelState,
	hooks panelViewHooks,
	hoverLive bool,
	dispatch func(domain.PanelAction),
) (bool, bool) {
	const accBarHeight float32 = 34
	var searchFocused, searchSubmitted bool

	mygoui.Column(c).
		Key("panel-bar").
		FillWidth().
		Shrink(0).
		Padding(2, 10, 4, 10).
		Gap(5).
		Children(func() {
			// Row 1: Search capsule + [Layout Switch, More ...] capsule.
			mygoui.Row(c).
				Key("vertical-search-row").
				FillWidth().
				Height(accBarHeight).
				Gap(5).
				AlignItems(mygoui.Center).
				Children(func() {
					searchFocused, searchSubmitted = renderCompactSearchBox(c, lang, state, hooks, hoverLive, accBarHeight, 0, dispatch)

					layoutIcon, layoutLabel := layoutToggleCopy(lang, true)
					glassCapsuleHeight(c, "bar-buttons", accBarHeight).
						Padding(0, 3).
						Gap(1).
						Children(func() {
							if renderCompactBarButton(c, "panel-layout-btn", layoutIcon, layoutLabel, 28, 15, hoverLive).Clicked() && hooks.OnToggleLayout != nil {
								hooks.OnToggleLayout()
							}
							moreBtn := renderCompactBarButton(c, "more-menu-btn", moreIcon, i18n.T(lang, i18n.KeyMoreOptions), 28, 15, hoverLive)
							renderMoreOptionsMenu(c, moreBtn, lang, state, hooks, true, dispatch)
						})
				})

			// Row 2: Slim inline tabs directly on the glass slab + compact '+' button.
			mygoui.Row(c).
				Key("vertical-tabs-row").
				FillWidth().
				Height(28).
				Padding(0, 2).
				Gap(4).
				AlignItems(mygoui.Center).
				Children(func() {
					renderTabsScrollList(c, lang, state, hoverLive, true, dispatch)
					if state.Paused {
						renderPausedBadge(c, lang, hooks)
					}
					if renderCompactBarButton(c, "new-pinboard-btn", plusIcon, i18n.T(lang, i18n.KeyNewPinboard), 26, 14, hoverLive).Clicked() {
						dispatch(domain.ActionBeginCreatePinboard{})
					}
				})
		})

	return searchFocused, searchSubmitted
}

func renderTopBar(
	c *mygoui.Context,
	lang i18n.Lang,
	state domain.PanelState,
	hooks panelViewHooks,
	hoverLive bool,
	dispatch func(domain.PanelAction),
) (bool, bool) {
	var searchFocused bool
	var searchSubmitted bool

	mygoui.Row(c).
		Key("panel-bar").
		FillWidth().
		Height(panelBarHeight).
		Margin(0, 0, panelBarGap, 0).
		Shrink(0).
		Padding(0, panelSidePadding).
		Gap(panelCapsuleGap).
		Justify(mygoui.Center).
		AlignItems(mygoui.Center).
		Children(func() {
			searchFocused, searchSubmitted = renderSearchCapsule(c, lang, state, hooks, hoverLive, dispatch)
			renderTabsCapsule(c, lang, state, hoverLive, dispatch)
			if state.Paused {
				renderPausedBadge(c, lang, hooks)
			}
			renderButtonsCapsule(c, lang, state, hooks, hoverLive, dispatch)
		})

	return searchFocused, searchSubmitted
}

func renderSearchCapsule(
	c *mygoui.Context,
	lang i18n.Lang,
	state domain.PanelState,
	hooks panelViewHooks,
	hoverLive bool,
	dispatch func(domain.PanelAction),
) (focused bool, submitted bool) {
	theme := c.Theme()
	_, muted := panelInk(theme.Dark)
	searchDraft := state.SearchText

	expanded := searchExpanded(c, state, hooks)
	target := searchRestWidth
	if expanded {
		target = searchWideWidth
	}

	box := glassCapsule(c, "search-box").
		Shrink(1).
		MinWidth(44).
		Padding(0, 14, 0, 15).
		Gap(9).
		ClipX().
		Cursor(mygoui.CursorText)
	box.Width(box.Spring("search-width", target, mygoui.SpringOptions{
		Duration: 420 * time.Millisecond,
		Bounce:   0.18,
	}))
	if hoverLive && box.Hovered() {
		box.Background(searchHoverFill(theme.Dark))
	}

	var in mygoui.Element
	box.Children(func() {
		mygoui.Icon(c, searchIcon).Size(17, 17).Shrink(0).TextColor(muted)
		in = mygoui.TextInputBase(c.Key("search-input"), &searchDraft).
			Grow(1).
			Shrink(1).
			FontSize(15).
			TextColor(theme.Text).
			PlaceholderColor(muted).
			Placeholder(i18n.T(lang, i18n.KeySearchPlaceholder)).
			Label(i18n.T(lang, i18n.KeySearchLabel))

		if hooks.UIState != nil {
			in.Bind(&hooks.UIState.SearchHandle)
			if hooks.UIState.MoveSearchCaretToEnd {
				hooks.UIState.MoveSearchCaretToEnd = false
				end := utf8.RuneCountInString(searchDraft)
				in.SetTextSelection(end, end)
			}
		}

		// The type chips live here while the full filter strip is closed,
		// so they never show in both places at once.
		if expanded && !state.FilterOpen {
			mygoui.Row(c).Key("search-kinds").Shrink(0).AlignItems(mygoui.Center).Gap(1).Children(func() {
				for _, kind := range allFilterKinds {
					k := kind
					chip := renderKindChip(c, cardKindLabelLocalized(lang, k), slices.Contains(state.FilterKinds, k), hoverLive)
					if chip.Clicked() {
						dispatch(domain.ActionToggleKindFilter{Kind: k})
					}
				}
			})
		}

		if searchDraft != "" {
			clearBtn := mygoui.ButtonBase(c).
				Key("search-clear").
				Size(18, 18).
				Radius(9).
				Shrink(0).
				Center().
				Background(muted.Alpha(0.18)).
				Cursor(mygoui.CursorPointer).
				Label(i18n.T(lang, i18n.KeySearchClear)).
				Children(func() {
					mygoui.Text(c, "×").FontSize(12).TextColor(muted)
				})
			if clearBtn.Clicked() {
				dispatch(domain.ActionSetSearchText{Text: ""})
			}
		}

		renderFilterToggle(c, lang, state, hoverLive, dispatch)
	})

	if box.Clicked() && !in.Focused() {
		in.Focus()
	}
	if in.Changed() {
		dispatch(domain.ActionSetSearchText{Text: searchDraft})
	}
	return in.Focused(), in.Submitted()
}

func renderKindChip(c *mygoui.Context, label string, selected bool, hoverLive bool) mygoui.Element {
	theme := c.Theme()
	strong, muted := panelInk(theme.Dark)

	chip := mygoui.ButtonBase(c).
		Key("search-kind-"+label).
		Height(28).
		Padding(0, 9).
		Radius(14).
		Shrink(0).
		Cursor(mygoui.CursorPointer).
		Label(label).
		Transition(mygoui.ElementTransition{Colors: true, Duration: 140 * time.Millisecond})
	fg := muted
	if selected {
		chip.Background(panelActiveFill(theme.Dark))
		fg = strong
	} else if hoverLive && chip.Hovered() {
		chip.Background(panelHoverFill(theme.Dark))
	}
	chip.Children(func() {
		t := mygoui.Text(c, label).FontSize(13).TextColor(fg).SingleLine()
		if selected {
			t.FontWeight(600)
		}
	})
	return chip
}

type tabPillMatch struct{}

var tabPillSpring = mygoui.Animation{Spring: mygoui.SpringOptions{Duration: 400 * time.Millisecond, Bounce: 0.14}}

func renderTabsCapsule(
	c *mygoui.Context,
	lang i18n.Lang,
	state domain.PanelState,
	hoverLive bool,
	dispatch func(domain.PanelAction),
) {
	renderTabsCapsuleSized(c, lang, state, hoverLive, false, dispatch)
}

func renderTabsCapsuleSized(
	c *mygoui.Context,
	lang i18n.Lang,
	state domain.PanelState,
	hoverLive bool,
	compact bool,
	dispatch func(domain.PanelAction),
) {
	height := panelBarHeight
	pad := float32(4)
	if compact {
		height = verticalTabsHeight
		pad = 3
	}
	capEl := glassCapsuleHeight(c, "tabs-capsule", height).
		Shrink(1).
		Padding(pad)
	if compact {
		capEl.Grow(1).MinWidth(0)
	}
	capEl.Children(func() {
		renderTabsScrollList(c, lang, state, hoverLive, compact, dispatch)
	})
}

func renderTabsScrollList(
	c *mygoui.Context,
	lang i18n.Lang,
	state domain.PanelState,
	hoverLive bool,
	compact bool,
	dispatch func(domain.PanelAction),
) {
	mygoui.ScrollHorizontal(c).Key("tabs-scroll").Scrollbars(false).Grow(1).Shrink(1).MinWidth(0).FillHeight().Children(func() {
		mygoui.Row(c).Key("tabs-row").FillHeight().AlignItems(mygoui.Center).Children(func() {
			renderTabButton(c, tabButtonSpec{
				Key:       "tab-history",
				Label:     i18n.T(lang, i18n.KeyClipboardHistory),
				Active:    state.ActivePinboardID == nil,
				HoverLive: hoverLive,
				Compact:   compact,
				OnClick: func() {
					dispatch(domain.ActionSelectPinboard{ID: nil})
				},
			})

			for _, pb := range state.Pinboards {
				pinboard := pb
				idCopy := pinboard.ID
				active := state.ActivePinboardID != nil && *state.ActivePinboardID == pinboard.ID
				tab := renderTabButton(c, tabButtonSpec{
					Key:        "tab-pb-" + string(pinboard.ID),
					Label:      pinboard.Name,
					DotColor:   mygoui.Hex(string(pinboard.ColorHex)),
					HasDot:     true,
					Icon:       pinboardLockIcon(pinboard, state.Unlocked),
					Spoken:     pinboardSpokenLabel(lang, pinboard, state.Unlocked),
					Active:     active,
					HoverLive:  hoverLive,
					Compact:    compact,
					PinboardID: pinboard.ID,
					OnClick: func() {
						dispatch(domain.ActionSelectPinboard{ID: &idCopy})
					},
				})
				tab.ContextMenu(func(m *mygoui.Menu) {
					if m.Item(i18n.T(lang, i18n.KeyPinboardEdit)).Chosen() {
						dispatch(domain.ActionBeginRenamePinboard{ID: pinboard.ID})
					}
					if pinboard.Locked {
						if m.Item(i18n.T(lang, i18n.KeyLockRemove)).ID("remove-lock").Chosen() {
							dispatch(domain.ActionRemovePinboardLock{ID: pinboard.ID})
						}
					} else if m.Item(i18n.T(lang, i18n.KeyLockPinboard)).ID("lock").Chosen() {
						dispatch(domain.ActionLockPinboard{ID: pinboard.ID})
					}
					m.Separator()
					if m.Item(i18n.T(lang, i18n.KeyPinboardDelete)).Danger().Chosen() {
						dispatch(domain.ActionBeginDeletePinboard{ID: pinboard.ID})
					}
				})
				if draggedClipID, ok := mygoui.Drop[domain.ClipItemID](tab); ok && draggedClipID != "" {
					dispatch(domain.ActionPinItemsToPinboard{
						PinboardID: pinboard.ID,
						ItemIDs:    []domain.ClipItemID{draggedClipID},
					})
				}
				if draggedPBID, ok := mygoui.Drop[domain.PinboardID](tab); ok && draggedPBID != "" && draggedPBID != pinboard.ID {
					if ordered := reorderPinboardIDs(state.Pinboards, draggedPBID, pinboard.ID); len(ordered) > 0 {
						dispatch(domain.ActionReorderPinboards{OrderedIDs: ordered})
					}
				}
			}
		})
	})
}

func renderPausedBadge(c *mygoui.Context, lang i18n.Lang, hooks panelViewHooks) {
	theme := c.Theme()
	badge := mygoui.ButtonBase(c).
		Key("paused-badge").
		Height(28).
		Shrink(0).
		Padding(0, 10).
		Radius(14).
		Background(theme.Warning.Alpha(0.18)).
		Border(1, theme.Warning.Alpha(0.5)).
		Cursor(mygoui.CursorPointer).
		Label(i18n.T(lang, i18n.KeyResumeCaptureLabel)).
		Children(func() {
			mygoui.Row(c).AlignItems(mygoui.Center).Gap(5).Children(func() {
				mygoui.Box(c).Size(6, 6).Radius(3).Background(theme.Warning)
				mygoui.Text(c, i18n.T(lang, i18n.KeyPaused)).FontSize(12).Bold().TextColor(theme.Warning)
			})
		})
	if badge.Clicked() && hooks.OnTogglePause != nil {
		hooks.OnTogglePause()
	}
}

func renderButtonsCapsule(
	c *mygoui.Context,
	lang i18n.Lang,
	state domain.PanelState,
	hooks panelViewHooks,
	hoverLive bool,
	dispatch func(domain.PanelAction),
) {
	theme := c.Theme()
	strong, _ := panelInk(theme.Dark)

	barButton := func(key string, icon *mygoui.SVG, label string) mygoui.Element {
		btn := mygoui.ButtonBase(c).
			Key(key).
			Size(38, 36).
			Radius(18).
			Shrink(0).
			Cursor(mygoui.CursorPointer).
			Label(label).
			Tooltip(label).
			Transition(mygoui.ElementTransition{Colors: true, Duration: 140 * time.Millisecond})
		if hoverLive && btn.Hovered() {
			btn.Background(panelHoverFill(theme.Dark))
		}
		btn.Children(func() {
			mygoui.Icon(c, icon).Size(18, 18).TextColor(strong)
		})
		return btn
	}

	layoutIcon, layoutLabel := layoutToggleCopy(lang, false)
	glassCapsule(c, "bar-buttons").
		Padding(0, 4).
		Gap(2).
		Children(func() {
			if barButton("new-pinboard-btn", plusIcon, i18n.T(lang, i18n.KeyNewPinboard)).Clicked() {
				dispatch(domain.ActionBeginCreatePinboard{})
			}
			if barButton("panel-layout-btn", layoutIcon, layoutLabel).Clicked() && hooks.OnToggleLayout != nil {
				hooks.OnToggleLayout()
			}

			moreBtn := barButton("more-menu-btn", moreIcon, i18n.T(lang, i18n.KeyMoreOptions))
			renderMoreOptionsMenu(c, moreBtn, lang, state, hooks, false, dispatch)
		})
}

func renderFilterToggle(
	c *mygoui.Context,
	lang i18n.Lang,
	state domain.PanelState,
	hoverLive bool,
	dispatch func(domain.PanelAction),
) {
	theme := c.Theme()
	strong, muted := panelInk(theme.Dark)
	filterCount := len(state.FilterKinds) + len(state.FilterSourceAppIDs)
	if state.FilterDateRange != domain.DateRangeAny {
		filterCount++
	}

	btn := mygoui.ButtonBase(c).
		Key("filter-toggle").
		Height(28).
		MinWidth(28).
		Padding(0, 7).
		Radius(14).
		Shrink(0).
		Cursor(mygoui.CursorPointer).
		Label(i18n.T(lang, i18n.KeyFilterToggleLabel)).
		Tooltip(i18n.T(lang, i18n.KeyFilterToggleLabel)).
		Transition(mygoui.ElementTransition{Colors: true, Duration: 140 * time.Millisecond})

	fg := muted
	if state.FilterOpen || filterCount > 0 {
		btn.Background(panelActiveFill(theme.Dark))
		fg = strong
	} else if hoverLive && btn.Hovered() {
		btn.Background(panelHoverFill(theme.Dark))
	}
	btn.Children(func() {
		mygoui.Row(c).AlignItems(mygoui.Center).Gap(5).Children(func() {
			mygoui.Icon(c, filterIcon).Size(14, 14).TextColor(fg)
			if filterCount > 0 {
				mygoui.Text(c, i18n.Tf(lang, i18n.KeyFilterCount, filterCount)).FontSize(12).Bold().TextColor(fg)
			}
		})
	})
	if btn.Clicked() {
		dispatch(domain.ActionToggleFilterBar{})
	}
}

type tabButtonSpec struct {
	Key        string
	Label      string
	HasDot     bool
	DotColor   mygoui.Color
	Icon       *mygoui.SVG // in place of the dot
	Spoken     string      // for screen readers, if not the label
	Active     bool
	HoverLive  bool
	Compact    bool
	PinboardID domain.PinboardID
	OnClick    func()
}

func renderTabButton(c *mygoui.Context, spec tabButtonSpec) mygoui.Element {
	theme := c.Theme()
	strong, muted := panelInk(theme.Dark)

	height := float32(36)
	padX := float32(15)
	radius := float32(18)
	fontSize := float32(14)
	gap := float32(7)
	if spec.Compact {
		height = 26
		padX = 11
		radius = 13
		fontSize = 12.5
		gap = 5
	}

	btn := mygoui.ButtonBase(c).
		Key(spec.Key).
		Height(height).
		Padding(0, padX).
		Radius(radius).
		Shrink(0).
		Cursor(mygoui.CursorPointer).
		Label(cmp.Or(spec.Spoken, spec.Label)).
		Transition(mygoui.ElementTransition{Colors: true, Duration: 140 * time.Millisecond})

	if spec.PinboardID != "" {
		btn.Drag(spec.PinboardID)
	}

	fg := muted
	if spec.Active {
		fg = strong
	} else if spec.HoverLive && btn.Hovered() {
		btn.Background(panelHoverFill(theme.Dark))
		fg = strong
	}
	if spec.PinboardID != "" {
		if _, draggingClip := mygoui.DragOver[domain.ClipItemID](btn); draggingClip {
			btn.Background(theme.Accent.Alpha(0.28))
		}
		if draggedPB, draggingPB := mygoui.DragOver[domain.PinboardID](btn); draggingPB && draggedPB != spec.PinboardID {
			btn.Background(theme.Accent.Alpha(0.22))
		}
	}

	btn.Children(func() {
		if spec.Active {
			// The pill slides from the tab that had it: one element with
			// the same Match at a time.
			mygoui.Box(c).
				Key("tab-pill").
				Absolute().
				Top(0).
				Left(0).
				Right(0).
				Bottom(0).
				Radius(radius).
				Background(panelActiveFill(theme.Dark)).
				Shadow(0, 1, 4, 0, mygoui.RGBA(0, 0, 0, 0.12)).
				ZIndex(-1).
				IgnoreInput(true).
				Transition(mygoui.ElementTransition{
					Match:     tabPillMatch{},
					Animation: &tabPillSpring,
				})
		}
		mygoui.Row(c).AlignItems(mygoui.Center).Gap(gap).Children(func() {
			if spec.Icon != nil {
				mygoui.Icon(c, spec.Icon).Size(12, 12).TextColor(spec.DotColor)
			} else if spec.HasDot {
				mygoui.Box(c).Size(7, 7).Radius(4).Background(spec.DotColor)
			}
			t := mygoui.Text(c, spec.Label).FontSize(fontSize).TextColor(fg).SingleLine()
			if spec.Active {
				t.FontWeight(600)
			} else {
				t.FontWeight(500)
			}
		})
	})

	if btn.Clicked() && spec.OnClick != nil {
		spec.OnClick()
	}
	return btn
}

func reorderComparableIDs[T comparable](all []T, draggedID T, targetID T) []T {
	var zero T
	if draggedID == zero || targetID == zero || draggedID == targetID || len(all) < 2 {
		return nil
	}
	fromIdx := -1
	targetIdx := -1
	for i, id := range all {
		if id == draggedID {
			fromIdx = i
		}
		if id == targetID {
			targetIdx = i
		}
	}
	if fromIdx < 0 || targetIdx < 0 || fromIdx == targetIdx {
		return nil
	}
	out := make([]T, 0, len(all))
	for i, id := range all {
		if i == fromIdx {
			continue
		}
		out = append(out, id)
	}
	insertAt := targetIdx
	if insertAt > len(out) {
		insertAt = len(out)
	}
	out = append(out[:insertAt], append([]T{draggedID}, out[insertAt:]...)...)
	return out
}

func reorderPinboardIDs(pinboards []domain.Pinboard, draggedID domain.PinboardID, targetID domain.PinboardID) []domain.PinboardID {
	ids := make([]domain.PinboardID, len(pinboards))
	for i, pb := range pinboards {
		ids[i] = pb.ID
	}
	return reorderComparableIDs(ids, draggedID, targetID)
}

func dateRangeLabel(lang i18n.Lang, r domain.DateRangeFilter) string {
	switch r {
	case domain.DateRangeToday:
		return i18n.T(lang, i18n.KeyDateToday)
	case domain.DateRange7Days:
		return i18n.T(lang, i18n.KeyDate7Days)
	case domain.DateRange30Days:
		return i18n.T(lang, i18n.KeyDate30Days)
	default:
		return i18n.T(lang, i18n.KeyDateAny)
	}
}

func dateRangeKeySuffix(r domain.DateRangeFilter) string {
	if r == domain.DateRangeAny {
		return "any"
	}
	return string(r)
}

func renderFilterStrip(
	c *mygoui.Context,
	lang i18n.Lang,
	state domain.PanelState,
	sourceApps []domain.SourceApp,
	hoverLive bool,
	dispatch func(domain.PanelAction),
) {
	theme := c.Theme()
	_, muted := panelInk(theme.Dark)
	hasApps := len(sourceApps) > 0

	mygoui.Column(c).
		Key("filter-strip").
		FillWidth().
		MaxWidth(900).
		AlignSelf(mygoui.Center).
		Height(filterStripHeight(hasApps)).
		Shrink(0).
		Padding(0, panelSidePadding, extraRowPadBottom, panelSidePadding).
		Gap(filterRowGap).
		Children(func() {
			mygoui.Row(c).
				Key("filter-kinds-row").
				FillWidth().
				Height(filterRowHeight).
				Gap(6).
				AlignItems(mygoui.Center).
				Children(func() {
					mygoui.Text(c, i18n.T(lang, i18n.KeyFilterTypeLabel)).FontSize(12).TextColor(muted)
					for _, kind := range allFilterKinds {
						k := kind
						selected := slices.Contains(state.FilterKinds, k)
						pill := renderFilterChip(c, "filter-kind-"+string(k), cardKindLabelLocalized(lang, k), selected, hoverLive, false, mygoui.Transparent)
						if pill.Clicked() {
							dispatch(domain.ActionToggleKindFilter{Kind: k})
						}
					}

					mygoui.Box(c).Width(1).Height(16).Margin(0, 4).Background(muted.Alpha(0.3))
					mygoui.Text(c, i18n.T(lang, i18n.KeyFilterDateLabel)).FontSize(12).TextColor(muted)
					for _, dr := range allDateRangeFilters {
						r := dr
						selected := state.FilterDateRange == r
						pill := renderFilterChip(c, "filter-date-"+dateRangeKeySuffix(r), dateRangeLabel(lang, r), selected, hoverLive, false, mygoui.Transparent)
						if pill.Clicked() {
							nextRange := r
							if r != domain.DateRangeAny && selected {
								nextRange = domain.DateRangeAny
							}
							dispatch(domain.ActionSetDateRangeFilter{Range: nextRange})
						}
					}

					if state.HasActiveFilters() || state.SearchText != "" {
						mygoui.Spacer(c)
						clearBtn := mygoui.ButtonBase(c).
							Key("filter-clear").
							Height(24).
							Padding(0, 9).
							Radius(12).
							Shrink(0).
							Cursor(mygoui.CursorPointer).
							Children(func() {
								mygoui.Text(c, i18n.T(lang, i18n.KeyFilterClear)).FontSize(12).TextColor(theme.Accent)
							})
						if hoverLive && clearBtn.Hovered() {
							clearBtn.Background(panelHoverFill(theme.Dark))
						}
						if clearBtn.Clicked() {
							dispatch(domain.ActionClearSearchAndFilters{})
						}
					}
				})

			if hasApps {
				mygoui.Row(c).
					Key("filter-apps-row").
					FillWidth().
					Height(filterRowHeight).
					Gap(6).
					AlignItems(mygoui.Center).
					Children(func() {
						mygoui.Text(c, i18n.T(lang, i18n.KeyFilterAppLabel)).FontSize(12).TextColor(muted).Shrink(0)
						mygoui.ScrollHorizontal(c).Grow(1).Shrink(1).Children(func() {
							mygoui.Row(c).AlignItems(mygoui.Center).Gap(6).Children(func() {
								for _, sa := range sourceApps {
									appItem := sa
									selected := slices.Contains(state.FilterSourceAppIDs, appItem.AppID)
									label := strings.TrimSpace(appItem.DisplayName)
									if label == "" {
										label = string(appItem.AppID)
									}
									hasDot := appItem.AccentHex != ""
									dotColor := mygoui.Transparent
									if hasDot {
										dotColor = mygoui.Hex(string(appItem.AccentHex))
									}
									pill := renderFilterChip(c, "filter-app-"+string(appItem.AppID), label, selected, hoverLive, hasDot, dotColor)
									if pill.Clicked() {
										dispatch(domain.ActionToggleSourceAppFilter{AppID: appItem.AppID})
									}
								}
							})
						})
					})
			}
		})
}

func renderVerticalFilterStrip(
	c *mygoui.Context,
	lang i18n.Lang,
	state domain.PanelState,
	sourceApps []domain.SourceApp,
	hoverLive bool,
	dispatch func(domain.PanelAction),
) {
	theme := c.Theme()
	_, muted := panelInk(theme.Dark)
	hasApps := len(sourceApps) > 0

	mygoui.Column(c).
		Key("filter-strip").
		FillWidth().
		Shrink(0).
		Padding(0, verticalSidePadding, extraRowPadBottom, verticalSidePadding).
		Gap(filterRowGap).
		Children(func() {
			mygoui.Row(c).
				Key("filter-kinds-row").
				FillWidth().
				Height(filterRowHeight).
				Gap(5).
				AlignItems(mygoui.Center).
				Children(func() {
					mygoui.ScrollHorizontal(c).Scrollbars(false).Grow(1).Shrink(1).Children(func() {
						mygoui.Row(c).AlignItems(mygoui.Center).Gap(5).Children(func() {
							for _, kind := range allFilterKinds {
								k := kind
								selected := slices.Contains(state.FilterKinds, k)
								pill := renderFilterChip(c, "filter-kind-"+string(k), cardKindLabelLocalized(lang, k), selected, hoverLive, false, mygoui.Transparent)
								if pill.Clicked() {
									dispatch(domain.ActionToggleKindFilter{Kind: k})
								}
							}
						})
					})
				})

			mygoui.Row(c).
				Key("filter-date-row").
				FillWidth().
				Height(filterRowHeight).
				Gap(5).
				AlignItems(mygoui.Center).
				Children(func() {
					mygoui.ScrollHorizontal(c).Scrollbars(false).Grow(1).Shrink(1).Children(func() {
						mygoui.Row(c).AlignItems(mygoui.Center).Gap(5).Children(func() {
							for _, dr := range allDateRangeFilters {
								r := dr
								selected := state.FilterDateRange == r
								pill := renderFilterChip(c, "filter-date-"+dateRangeKeySuffix(r), dateRangeLabel(lang, r), selected, hoverLive, false, mygoui.Transparent)
								if pill.Clicked() {
									nextRange := r
									if r != domain.DateRangeAny && selected {
										nextRange = domain.DateRangeAny
									}
									dispatch(domain.ActionSetDateRangeFilter{Range: nextRange})
								}
							}
						})
					})

					if state.HasActiveFilters() || state.SearchText != "" {
						clearBtn := mygoui.ButtonBase(c).
							Key("filter-clear").
							Height(24).
							Padding(0, 8).
							Radius(12).
							Shrink(0).
							Cursor(mygoui.CursorPointer).
							Children(func() {
								mygoui.Text(c, i18n.T(lang, i18n.KeyFilterClear)).FontSize(12).TextColor(theme.Accent)
							})
						if hoverLive && clearBtn.Hovered() {
							clearBtn.Background(panelHoverFill(theme.Dark))
						}
						if clearBtn.Clicked() {
							dispatch(domain.ActionClearSearchAndFilters{})
						}
					}
				})

			if hasApps {
				mygoui.Row(c).
					Key("filter-apps-row").
					FillWidth().
					Height(filterRowHeight).
					Gap(5).
					AlignItems(mygoui.Center).
					Children(func() {
						mygoui.Text(c, i18n.T(lang, i18n.KeyFilterAppLabel)).FontSize(12).TextColor(muted).Shrink(0)
						mygoui.ScrollHorizontal(c).Scrollbars(false).Grow(1).Shrink(1).Children(func() {
							mygoui.Row(c).AlignItems(mygoui.Center).Gap(5).Children(func() {
								for _, sa := range sourceApps {
									appItem := sa
									selected := slices.Contains(state.FilterSourceAppIDs, appItem.AppID)
									label := strings.TrimSpace(appItem.DisplayName)
									if label == "" {
										label = string(appItem.AppID)
									}
									hasDot := appItem.AccentHex != ""
									dotColor := mygoui.Transparent
									if hasDot {
										dotColor = mygoui.Hex(string(appItem.AccentHex))
									}
									pill := renderFilterChip(c, "filter-app-"+string(appItem.AppID), label, selected, hoverLive, hasDot, dotColor)
									if pill.Clicked() {
										dispatch(domain.ActionToggleSourceAppFilter{AppID: appItem.AppID})
									}
								}
							})
						})
					})
			}
		})
}

func renderFilterChip(
	c *mygoui.Context,
	key string,
	label string,
	selected bool,
	hoverLive bool,
	hasDot bool,
	dotColor mygoui.Color,
) mygoui.Element {
	theme := c.Theme()
	strong, muted := panelInk(theme.Dark)

	chip := mygoui.ButtonBase(c).
		Key(key).
		Height(24).
		Padding(0, 9).
		Radius(12).
		Shrink(0).
		Cursor(mygoui.CursorPointer).
		Label(label).
		Transition(mygoui.ElementTransition{Colors: true, Duration: 140 * time.Millisecond})

	fg := muted
	if selected {
		chip.Background(panelActiveFill(theme.Dark))
		fg = strong
	} else if hoverLive && chip.Hovered() {
		chip.Background(panelHoverFill(theme.Dark))
	}
	chip.Children(func() {
		mygoui.Row(c).AlignItems(mygoui.Center).Gap(5).Children(func() {
			if hasDot {
				mygoui.Box(c).Size(7, 7).Radius(4).Background(dotColor)
			}
			t := mygoui.Text(c, label).FontSize(12.5).TextColor(fg).SingleLine()
			if selected {
				t.FontWeight(600)
			}
		})
	})
	return chip
}

type filterSuggestion struct {
	Key    string
	Label  string
	Action domain.PanelAction
}

func computeFilterSuggestions(
	query string,
	lang i18n.Lang,
	state domain.PanelState,
	sourceApps []domain.SourceApp,
) []filterSuggestion {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return nil
	}

	const maxSuggestions = 6
	suggestions := make([]filterSuggestion, 0, maxSuggestions)

	kindKeywords := map[domain.ClipKind][]string{
		domain.KindText:     {"text", "plain", "文本"},
		domain.KindRichText: {"rich", "html", "rtf", "富文本"},
		domain.KindLink:     {"link", "url", "http", "web", "链接", "网址"},
		domain.KindImage:    {"image", "img", "png", "photo", "screenshot", "图片", "截图"},
		domain.KindFile:     {"file", "folder", "path", "文件", "目录"},
		domain.KindColor:    {"color", "colour", "hex", "rgb", "颜色", "色值"},
	}

	for _, kind := range allFilterKinds {
		if len(suggestions) >= maxSuggestions {
			break
		}
		if slices.Contains(state.FilterKinds, kind) {
			continue
		}
		label := cardKindLabelLocalized(lang, kind)
		matched := strings.Contains(strings.ToLower(label), q)
		if !matched {
			for _, kw := range kindKeywords[kind] {
				if strings.Contains(kw, q) || strings.Contains(q, kw) {
					matched = true
					break
				}
			}
		}
		if matched {
			suggestions = append(suggestions, filterSuggestion{
				Key:    "suggest-kind-" + string(kind),
				Label:  label,
				Action: domain.ActionToggleKindFilter{Kind: kind},
			})
		}
	}

	for _, sa := range sourceApps {
		if len(suggestions) >= maxSuggestions {
			break
		}
		if slices.Contains(state.FilterSourceAppIDs, sa.AppID) {
			continue
		}
		name := strings.TrimSpace(sa.DisplayName)
		if name == "" {
			name = string(sa.AppID)
		}
		if strings.Contains(strings.ToLower(name), q) || strings.Contains(strings.ToLower(string(sa.AppID)), q) {
			suggestions = append(suggestions, filterSuggestion{
				Key:    "suggest-app-" + string(sa.AppID),
				Label:  name,
				Action: domain.ActionToggleSourceAppFilter{AppID: sa.AppID},
			})
		}
	}

	dateKeywords := []struct {
		r        domain.DateRangeFilter
		keywords []string
	}{
		{r: domain.DateRangeToday, keywords: []string{"today", "今天", "今日"}},
		{r: domain.DateRange7Days, keywords: []string{"7d", "week", "7天", "一周", "本周"}},
		{r: domain.DateRange30Days, keywords: []string{"30d", "month", "30天", "一月", "本月"}},
	}
	for _, dk := range dateKeywords {
		if len(suggestions) >= maxSuggestions {
			break
		}
		if state.FilterDateRange == dk.r {
			continue
		}
		label := dateRangeLabel(lang, dk.r)
		matched := strings.Contains(strings.ToLower(label), q)
		if !matched {
			for _, kw := range dk.keywords {
				if strings.Contains(kw, q) || strings.Contains(q, kw) {
					matched = true
					break
				}
			}
		}
		if matched {
			suggestions = append(suggestions, filterSuggestion{
				Key:    "suggest-date-" + string(dk.r),
				Label:  label,
				Action: domain.ActionSetDateRangeFilter{Range: dk.r},
			})
		}
	}

	return suggestions
}

func renderFilterSuggestions(
	c *mygoui.Context,
	lang i18n.Lang,
	state domain.PanelState,
	sourceApps []domain.SourceApp,
	vertical bool,
	dispatch func(domain.PanelAction),
) {
	suggestions := computeFilterSuggestions(state.SearchText, lang, state, sourceApps)
	if len(suggestions) == 0 {
		return
	}
	theme := c.Theme()
	_, muted := panelInk(theme.Dark)
	padSide := panelSidePadding
	if vertical {
		padSide = verticalSidePadding
	}
	renderChips := func() {
		mygoui.Text(c, i18n.T(lang, i18n.KeyFilterSuggestLabel)).FontSize(12).TextColor(muted).Shrink(0)
		for _, s := range suggestions {
			sug := s
			chip := mygoui.ButtonBase(c).
				Key(sug.Key).
				Height(24).
				Padding(0, 9).
				Radius(12).
				Shrink(0).
				Background(theme.Accent.Alpha(0.12)).
				Border(1, theme.Accent.Alpha(0.35)).
				Cursor(mygoui.CursorPointer).
				Label(sug.Label).
				Children(func() {
					mygoui.Text(c, "+ "+sug.Label).FontSize(12).TextColor(theme.Accent).SingleLine()
				})
			if chip.Clicked() {
				dispatch(sug.Action)
			}
		}
	}
	row := mygoui.Row(c).
		Key("filter-suggestions").
		FillWidth().
		Height(suggestRowHeight+extraRowPadBottom).
		Shrink(0).
		Padding(0, padSide, extraRowPadBottom, padSide).
		Gap(6).
		AlignItems(mygoui.Center)
	if vertical {
		row.Children(func() {
			mygoui.ScrollHorizontal(c).Scrollbars(false).Grow(1).Shrink(1).Children(func() {
				mygoui.Row(c).AlignItems(mygoui.Center).Gap(6).Children(renderChips)
			})
		})
		return
	}
	row.Justify(mygoui.Center).Children(renderChips)
}

func renderNoticeBanner(
	c *mygoui.Context,
	lang i18n.Lang,
	notice string,
	showAccessibilityCTA bool,
	vertical bool,
	onGuideAccessibility func(),
	onCopyOnly func(),
	dispatch func(domain.PanelAction),
) {
	theme := c.Theme()
	if vertical {
		mygoui.Row(c).
			Key("notice-banner").
			FillWidth().
			Shrink(0).
			Padding(0, verticalSidePadding, extraRowPadBottom, verticalSidePadding).
			Children(func() {
				mygoui.Column(c).
					FillWidth().
					Padding(8, 11).
					Radius(14).
					Background(theme.Accent.Alpha(0.14)).
					Border(1, theme.Accent.Alpha(0.35)).
					Gap(6).
					Children(func() {
						mygoui.Row(c).FillWidth().AlignItems(mygoui.Center).Gap(6).Children(func() {
							mygoui.Text(c, notice).
								Grow(1).
								Shrink(1).
								MinWidth(0).
								FontSize(12).
								FixedLineHeight(16).
								TextColor(theme.Text).
								MaxLines(2)
							dismiss := mygoui.ButtonBase(c).
								Key("notice-dismiss").
								Size(20, 20).
								Radius(10).
								Shrink(0).
								Center().
								Cursor(mygoui.CursorPointer).
								Label(i18n.T(lang, i18n.KeyDismissNotice)).
								Children(func() {
									mygoui.Text(c, "×").FontSize(13).TextColor(theme.TextMuted)
								})
							if dismiss.Clicked() {
								dispatch(domain.ActionSetNotice{Text: ""})
							}
						})
						if showAccessibilityCTA {
							mygoui.Row(c).FillWidth().Gap(6).Justify(mygoui.End).AlignItems(mygoui.Center).Children(func() {
								copyOnly := mygoui.Button(c, i18n.T(lang, i18n.KeyNoticeCopyOnly)).
									Key("copy-only-btn").
									Height(24).
									Padding(0, 10).
									Radius(12).
									FontSize(11.5).
									Shrink(0)
								if copyOnly.Clicked() && onCopyOnly != nil {
									onCopyOnly()
								}
								cta := mygoui.PrimaryButton(c, i18n.T(lang, i18n.KeyGrantAccessibility)).
									Key("grant-accessibility-btn").
									Height(24).
									Padding(0, 10).
									Radius(12).
									FontSize(11.5).
									Shrink(0)
								if cta.Clicked() && onGuideAccessibility != nil {
									onGuideAccessibility()
								}
							})
						}
					})
			})
		return
	}

	mygoui.Row(c).
		Key("notice-banner").
		FillWidth().
		Height(noticeRowHeight+extraRowPadBottom).
		Shrink(0).
		Padding(0, panelSidePadding, extraRowPadBottom, panelSidePadding).
		Children(func() {
			mygoui.Row(c).
				FillWidth().
				FillHeight().
				Padding(0, 12).
				Radius(noticeRowHeight/2).
				Background(theme.Accent.Alpha(0.14)).
				Border(1, theme.Accent.Alpha(0.35)).
				AlignItems(mygoui.Center).
				Gap(8).
				Children(func() {
					mygoui.Text(c, notice).
						Grow(1).
						Shrink(1).
						FontSize(12).
						TextColor(theme.Text).
						SingleLine()
					if showAccessibilityCTA {
						copyOnly := mygoui.Button(c, i18n.T(lang, i18n.KeyNoticeCopyOnly)).
							Key("copy-only-btn").
							Height(22).
							Padding(0, 10).
							Radius(11).
							FontSize(11.5).
							Shrink(0)
						if copyOnly.Clicked() && onCopyOnly != nil {
							onCopyOnly()
						}
						cta := mygoui.PrimaryButton(c, i18n.T(lang, i18n.KeyGrantAccessibility)).
							Key("grant-accessibility-btn").
							Height(22).
							Padding(0, 10).
							Radius(11).
							FontSize(11.5).
							Shrink(0)
						if cta.Clicked() && onGuideAccessibility != nil {
							onGuideAccessibility()
						}
					}
					dismiss := mygoui.ButtonBase(c).
						Key("notice-dismiss").
						Size(20, 20).
						Radius(10).
						Shrink(0).
						Center().
						Cursor(mygoui.CursorPointer).
						Label(i18n.T(lang, i18n.KeyDismissNotice)).
						Children(func() {
							mygoui.Text(c, "×").FontSize(13).TextColor(theme.TextMuted)
						})
					if dismiss.Clicked() {
						dispatch(domain.ActionSetNotice{Text: ""})
					}
				})
		})
}

var focusRingSpring = mygoui.Animation{Spring: mygoui.SpringOptions{Duration: 380 * time.Millisecond, Bounce: 0.16}}

// cardGroupKey identifies the list the cards come from. The focus ring is
// keyed by it so that it appears in place after a search or a tab change
// instead of flying in from the first card.
func cardGroupKey(state domain.PanelState) string {
	var b strings.Builder
	b.WriteString(state.SearchText)
	b.WriteByte('|')
	if state.ActivePinboardID != nil {
		b.WriteString(string(*state.ActivePinboardID))
	}
	b.WriteByte('|')
	b.WriteString(string(state.FilterDateRange))
	for _, k := range state.FilterKinds {
		b.WriteByte('|')
		b.WriteString(string(k))
	}
	for _, a := range state.FilterSourceAppIDs {
		b.WriteByte('|')
		b.WriteString(string(a))
	}
	return b.String()
}

// renderFocusRing draws the focused card's ring outside the card, behind
// it and inside the scrolled content, so the card never moves and the
// ring never lags behind a scroll.
func renderFocusRing(c *mygoui.Context, state domain.PanelState, cardSide float32, dark bool) {
	tones := cardToneSet(headerAccentHex(state.Items[state.FocusedIndex]), dark)
	left := stripPadSide + float32(state.FocusedIndex)*(cardSide+cardGap) - focusRingWidth
	mygoui.Box(c).
		Key("focus-ring-"+cardGroupKey(state)).
		Absolute().
		Left(left).
		Top(stripPadTop-focusRingWidth).
		Size(cardSide+2*focusRingWidth, cardSide+2*focusRingWidth).
		Radius(cardCornerRadius+focusRingWidth).
		Background(tones.Ring).
		Shadow(0, 10, 26, 0, mygoui.RGBA(0, 0, 0, 0.24)).
		ZIndex(-1).
		IgnoreInput(true).
		Transition(mygoui.ElementTransition{Position: true, Colors: true, Animation: &focusRingSpring})
}

func renderVerticalFocusRing(c *mygoui.Context, state domain.PanelState, dark bool) {
	tones := cardToneSet(headerAccentHex(state.Items[state.FocusedIndex]), dark)
	top := verticalStripPadTop + float32(state.FocusedIndex)*(verticalCardHeight+verticalCardGap) - verticalFocusRingWidth
	mygoui.Box(c).
		Key("focus-ring-v-"+cardGroupKey(state)).
		Absolute().
		Left(verticalSidePadding-verticalFocusRingWidth).
		Right(verticalSidePadding-verticalFocusRingWidth).
		Top(top).
		Height(verticalCardHeight+2*verticalFocusRingWidth).
		Radius(verticalCardRadius+verticalFocusRingWidth).
		Background(tones.Ring).
		Shadow(0, 8, 22, 0, mygoui.RGBA(0, 0, 0, 0.22)).
		ZIndex(-1).
		IgnoreInput(true).
		Transition(mygoui.ElementTransition{Position: true, Colors: true, Animation: &focusRingSpring})
}

func renderPanelBody(
	c *mygoui.Context,
	lang i18n.Lang,
	state domain.PanelState,
	hooks panelViewHooks,
	nowMs int64,
	cardSide float32,
	mode domain.PanelMode,
	hoverLive bool,
	dispatch func(domain.PanelAction),
) {
	theme := c.Theme()
	vertical := mode.IsVertical()

	if state.HidesPinboard() {
		renderLockedCard(c, lang, cardSide, vertical, dispatch)
		return
	}
	if len(state.Items) == 0 {
		renderEmptyStateCard(c, lang, state, cardSide, vertical, dispatch)
		return
	}

	allItemIDs := make([]domain.ClipItemID, len(state.Items))
	for i, item := range state.Items {
		allItemIDs[i] = item.ID
	}

	scrollFocusedCard := false
	if hooks.UIState != nil {
		if state.FocusedIndex >= 0 && state.FocusedIndex < len(state.Items) {
			focusedID := state.Items[state.FocusedIndex].ID
			if !hooks.UIState.HasLastFocused ||
				hooks.UIState.LastFocusedIndex != state.FocusedIndex ||
				hooks.UIState.LastFocusedID != focusedID {
				scrollFocusedCard = true
				hooks.UIState.HasLastFocused = true
				hooks.UIState.LastFocusedIndex = state.FocusedIndex
				hooks.UIState.LastFocusedID = focusedID
			}
		} else {
			hooks.UIState.HasLastFocused = false
			hooks.UIState.LastFocusedIndex = -1
			hooks.UIState.LastFocusedID = ""
		}
	}

	makeCardOpts := func(i int, item domain.ClipCardSummary) cardRenderOptions {
		return cardRenderOptions{
			Index:              i,
			Side:               cardSide,
			Selected:           state.IsSelected(item.ID),
			Focused:            i == state.FocusedIndex,
			HoverLive:          hoverLive,
			SelectedCount:      len(state.SelectedIDs),
			ScrollIntoView:     scrollFocusedCard && i == state.FocusedIndex,
			ReportBounds:       i == state.FocusedIndex,
			OnBounds:           hooks.OnFocusedCardBounds,
			NowMs:              nowMs,
			Lang:               lang,
			Store:              hooks.Store,
			Files:              hooks.Files,
			Blobs:              hooks.Blobs,
			Bitmaps:            hooks.Bitmaps,
			Pinboards:          state.Pinboards,
			ActivePinboardID:   state.ActivePinboardID,
			SelectedIDs:        state.SelectedIDs,
			AllItemIDs:         allItemIDs,
			PasteTarget:        hooks.PasteTarget,
			DisableDirectPaste: hooks.DisableDirectPaste,
			DisablePasteQueue:  hooks.DisablePasteQueue,
			QuickPasteMod:      hooks.Settings.QuickPasteModifier,
			PlainMod:           modifierFromChoice(hooks.Settings.PlainTextModifier, mygoui.Shift),
			AlwaysPlain:        hooks.Settings.AlwaysPastePlainText,
			ShareServices:      hooks.ShareServices,
			OnQueueClips:       hooks.OnQueueClips,
			OnExtractText:      hooks.OnExtractText,
			OnAction:           dispatch,
			OnSelect: func(idx int, toggleMod bool, rangeShift bool) {
				dispatch(domain.ActionSelectIndex{
					Index:      idx,
					ToggleMod:  toggleMod,
					RangeShift: rangeShift,
				})
			},
			OnActivate: func(idx int) {
				dispatch(domain.ActionSelectIndex{Index: idx})
				if hooks.DisableDirectPaste {
					dispatch(domain.ActionCopySelected{})
				} else {
					dispatch(domain.ActionPasteSelected{})
				}
			},
			OnRename: func(idx int, id domain.ClipItemID) {
				dispatch(domain.ActionSelectIndex{Index: idx})
				dispatch(domain.ActionBeginRename{ClipID: id})
			},
		}
	}

	switch mode {
	case domain.PanelModeVerticalCards:
		mygoui.Scroll(c).
			Key("card-stream").
			Scrollbars(false).
			Grow(1).
			FillWidth().
			Children(func() {
				mygoui.Column(c).
					Key("card-strip").
					FillWidth().
					Gap(verticalCardGap).
					Padding(verticalStripPadTop, verticalSidePadding, verticalStripPadBot, verticalSidePadding).
					Children(func() {
						if state.FocusedIndex >= 0 && state.FocusedIndex < len(state.Items) {
							renderVerticalFocusRing(c, state, theme.Dark)
						}
						for i, item := range state.Items {
							renderVerticalClipCard(c, item, makeCardOpts(i, item))
						}
						if hooks.HasMoreClips {
							renderVerticalLoadMoreRow(c, lang, hoverLive, hooks.LoadingMoreClips, hooks.OnLoadMore)
						}
					})
			})
		return

	case domain.PanelModeVerticalSplit:
		mygoui.Row(c).
			Key("split-body").
			Grow(1).
			FillWidth().
			Gap(8).
			Padding(4, verticalSidePadding, verticalStripPadBot, verticalSidePadding).
			AlignItems(mygoui.Stretch).
			Children(func() {
				listSheet := mygoui.Column(c).
					Key("split-list-sheet").
					Width(260).
					Shrink(0).
					FillHeight().
					Radius(verticalCardRadius).
					Clip().
					Background(cardSurfaceColor(c, false)).
					Padding(5)
				applyCardShadow(listSheet)
				listSheet.Children(func() {
					mygoui.Scroll(c).
						Key("card-stream").
						Scrollbars(false).
						Fill().
						Children(func() {
							mygoui.Column(c).
								Key("card-strip").
								FillWidth().
								Gap(2).
								Children(func() {
									for i, item := range state.Items {
										renderSplitListRow(c, item, makeCardOpts(i, item))
									}
									if hooks.HasMoreClips {
										renderSplitLoadMoreRow(c, lang, hoverLive, hooks.LoadingMoreClips, hooks.OnLoadMore)
									}
								})
						})
				})

				mygoui.Column(c).
					Key("split-preview-pane").
					Grow(1).
					Shrink(1).
					MinWidth(0).
					FillHeight().
					Children(func() {
						focusIdx := state.FocusedIndex
						if focusIdx < 0 || focusIdx >= len(state.Items) {
							focusIdx = 0
						}
						focused := state.Items[focusIdx]
						renderSplitPreviewPane(c, focused, makeCardOpts(focusIdx, focused))
					})
			})
		return

	case domain.PanelModeVerticalAccordion:
		mygoui.Scroll(c).
			Key("card-stream").
			Scrollbars(false).
			Grow(1).
			FillWidth().
			Children(func() {
				mygoui.Column(c).
					Key("card-strip").
					FillWidth().
					Gap(5).
					Padding(6, 10, 10, 10).
					Children(func() {
						for i, item := range state.Items {
							opts := makeCardOpts(i, item)
							if i == state.FocusedIndex {
								renderAccordionExpandedCard(c, item, opts)
							} else {
								renderAccordionSlimRow(c, item, opts)
							}
						}
						if hooks.HasMoreClips {
							renderVerticalLoadMoreRow(c, lang, hoverLive, hooks.LoadingMoreClips, hooks.OnLoadMore)
						}
					})
			})
		return
	}

	mygoui.ScrollHorizontal(c).
		Key("card-stream").
		Scrollbars(false).
		Grow(1).
		FillWidth().
		Children(func() {
			mygoui.Row(c).
				Key("card-strip").
				FillHeight().
				Gap(cardGap).
				Padding(stripPadTop, stripPadSide, stripPadBottom, stripPadSide).
				AlignItems(mygoui.Start).
				Children(func() {
					if state.FocusedIndex >= 0 && state.FocusedIndex < len(state.Items) {
						renderFocusRing(c, state, cardSide, theme.Dark)
					}

					for i, item := range state.Items {
						renderClipCard(c, item, makeCardOpts(i, item))
					}

					if hooks.HasMoreClips {
						renderLoadMoreCard(c, lang, cardSide, hoverLive, hooks.LoadingMoreClips, hooks.OnLoadMore)
					}
				})
		})
}

func renderSplitLoadMoreRow(
	c *mygoui.Context,
	lang i18n.Lang,
	hoverLive bool,
	loading bool,
	onLoadMore func(),
) {
	theme := c.Theme()
	label := i18n.T(lang, i18n.KeyLoadMore)
	if loading {
		label = i18n.T(lang, i18n.KeyLoadingMore)
	}
	btn := mygoui.ButtonBase(c).
		Key("load-more-btn").
		FillWidth().
		Height(34).
		Shrink(0).
		Radius(splitListRowRadius).
		Cursor(mygoui.CursorPointer).
		Label(label)
	if hoverLive && !loading && btn.Hovered() {
		btn.Background(panelHoverFill(theme.Dark))
	}
	btn.Children(func() {
		mygoui.Row(c).Fill().Center().Gap(5).Children(func() {
			if !loading {
				mygoui.Text(c, "+").FontSize(14).FontWeight(600).TextColor(theme.Accent)
			}
			mygoui.Text(c, label).FontSize(12).FontWeight(600).TextColor(theme.TextMuted)
		})
	})
	if btn.Clicked() && !loading && onLoadMore != nil {
		onLoadMore()
	}
}

func renderVerticalLoadMoreRow(
	c *mygoui.Context,
	lang i18n.Lang,
	hoverLive bool,
	loading bool,
	onLoadMore func(),
) {
	theme := c.Theme()
	label := i18n.T(lang, i18n.KeyLoadMore)
	if loading {
		label = i18n.T(lang, i18n.KeyLoadingMore)
	}

	btn := mygoui.ButtonBase(c).
		Key("load-more-btn").
		FillWidth().
		Height(44).
		Shrink(0).
		Radius(verticalCardRadius).
		Cursor(mygoui.CursorPointer).
		Label(label)
	btn.Background(cardSurfaceColor(c, hoverLive && !loading && btn.Hovered()))
	applyCardShadow(btn)
	btn.Children(func() {
		mygoui.Row(c).Fill().Center().Gap(6).Children(func() {
			if !loading {
				mygoui.Text(c, "+").FontSize(16).FontWeight(600).TextColor(theme.Accent)
			}
			mygoui.Text(c, label).FontSize(13).FontWeight(600).TextColor(theme.TextMuted)
		})
	})
	if btn.Clicked() && !loading && onLoadMore != nil {
		onLoadMore()
	}
}

func renderEmptyStateCard(
	c *mygoui.Context,
	lang i18n.Lang,
	state domain.PanelState,
	cardSide float32,
	vertical bool,
	dispatch func(domain.PanelAction),
) {
	theme := c.Theme()
	title, subtitle := emptyStateCopy(lang, state)
	renderCenteredCard(c, "empty-state", cardSide, vertical, func() {
		mygoui.Text(c, title).FontSize(17).FontWeight(600).TextColor(theme.Text).TextAlign(mygoui.Center)
		mygoui.Text(c, subtitle).FontSize(13).TextColor(theme.TextMuted).TextAlign(mygoui.Center)
		if state.SearchText != "" || state.HasActiveFilters() {
			if renderCardButton(c, "empty-clear-filters", i18n.T(lang, i18n.KeyFilterClearAll)).Clicked() {
				dispatch(domain.ActionClearSearchAndFilters{})
			}
		}
	})
}

// renderCenteredCard stands where the cards would be when there are none.
func renderCenteredCard(c *mygoui.Context, key string, cardSide float32, vertical bool, children func()) {
	if vertical {
		mygoui.Column(c).
			Key(key+"-strip").
			Grow(1).
			FillWidth().
			Center().
			Padding(verticalStripPadTop, verticalSidePadding, verticalStripPadBot, verticalSidePadding).
			Children(func() {
				card := mygoui.Column(c).
					Key(key + "-card").
					FillWidth().
					MaxWidth(360).
					MinHeight(180).
					Radius(verticalCardRadius).
					Background(cardSurfaceColor(c, false)).
					Center().
					Gap(6).
					Padding(20)
				applyCardShadow(card)
				card.Children(children)
			})
		return
	}
	mygoui.Row(c).
		Key(key+"-strip").
		Grow(1).
		FillWidth().
		Justify(mygoui.Center).
		Padding(stripPadTop, stripPadSide, stripPadBottom, stripPadSide).
		Children(func() {
			card := mygoui.Column(c).
				Key(key + "-card").
				Width(340).
				MaxWidthPercent(100).
				Height(cardSide).
				Shrink(1).
				Radius(cardCornerRadius).
				Background(cardSurfaceColor(c, false)).
				Center().
				Gap(6).
				Padding(16)
			applyCardShadow(card)
			card.Children(children)
		})
}

func renderCardButton(c *mygoui.Context, key, label string) mygoui.Element {
	theme := c.Theme()
	return mygoui.ButtonBase(c).
		Key(key).
		Margin(6, 0, 0, 0).
		Height(28).
		Padding(0, 12).
		Radius(14).
		Background(theme.Accent.Alpha(0.16)).
		Cursor(mygoui.CursorPointer).
		Children(func() {
			mygoui.Text(c, label).FontSize(12.5).FontWeight(600).TextColor(theme.Accent)
		})
}

func renderLoadMoreCard(
	c *mygoui.Context,
	lang i18n.Lang,
	cardSide float32,
	hoverLive bool,
	loading bool,
	onLoadMore func(),
) {
	theme := c.Theme()
	label := i18n.T(lang, i18n.KeyLoadMore)
	if loading {
		label = i18n.T(lang, i18n.KeyLoadingMore)
	}

	btn := mygoui.ButtonBase(c).
		Key("load-more-btn").
		Size(cardSide, cardSide).
		Shrink(0).
		Radius(cardCornerRadius).
		Cursor(mygoui.CursorPointer).
		Label(label)
	btn.Background(cardSurfaceColor(c, hoverLive && !loading && btn.Hovered()))
	applyCardShadow(btn)
	btn.Children(func() {
		mygoui.Column(c).Fill().Center().Gap(8).Padding(12).Children(func() {
			if !loading {
				mygoui.Text(c, "+").FontSize(26).FontWeight(600).TextColor(theme.Accent)
			}
			mygoui.Text(c, label).FontSize(13).FontWeight(600).TextColor(theme.TextMuted)
		})
	})
	if btn.Clicked() && !loading && onLoadMore != nil {
		onLoadMore()
	}
}

func emptyStateCopy(lang i18n.Lang, state domain.PanelState) (title string, subtitle string) {
	if strings.TrimSpace(state.SearchText) != "" || state.HasActiveFilters() {
		return i18n.T(lang, i18n.KeyEmptyNoMatchTitle), i18n.T(lang, i18n.KeyEmptyNoMatchSubtitle)
	}
	if state.ActivePinboardID != nil {
		return i18n.T(lang, i18n.KeyEmptyPinboardTitle), i18n.T(lang, i18n.KeyEmptyPinboardSubtitle)
	}
	return i18n.T(lang, i18n.KeyEmptyHistoryTitle), i18n.T(lang, i18n.KeyEmptyHistorySubtitle)
}

var pinboardPalette = []domain.ColorHex{
	"#2563EB",
	"#10B981",
	"#F59E0B",
	"#EF4444",
	"#8B5CF6",
	"#EC4899",
	"#14B8A6",
	"#64748B",
}

func renderModalOverlay(c *mygoui.Context, lang i18n.Lang, modal domain.ModalState, dispatch func(domain.PanelAction)) {
	theme := c.Theme()
	modalBG := mygoui.RGB(255, 255, 255)
	if theme.Dark {
		modalBG = mygoui.RGB(34, 37, 44)
	}

	cancelLabel := i18n.T(lang, i18n.KeyButtonCancel)
	panelWidth, _ := c.Size()
	modalWidth := float32(380)
	modalPadX := float32(20)
	swatchGap := float32(8)
	if panelWidth > 0 && panelWidth < 360 {
		modalWidth = max(240, panelWidth-24)
		modalPadX = 14
		swatchGap = 6
	}

	mygoui.Overlay(c, func() {
		mygoui.Box(c).
			Key("modal-backdrop").
			Fill().
			Padding(12).
			Background(mygoui.RGBA(0, 0, 0, 0.35)).
			Center().
			Children(func() {
				mygoui.Column(c).
					Key("modal-card").
					Width(modalWidth).
					MaxWidthPercent(100).
					Padding(18, modalPadX).
					Gap(12).
					Radius(12).
					Background(modalBG).
					Border(1, theme.Border).
					Shadow(0, 12, 32, 0, mygoui.RGBA(0, 0, 0, 0.28)).
					Children(func() {
						switch modal.Kind {
						case domain.ModalConfirmClearHistory:
							mygoui.Text(c, i18n.T(lang, i18n.KeyModalClearHistoryTitle)).FontSize(15).Bold().TextColor(theme.Text)
							mygoui.Text(c, i18n.T(lang, i18n.KeyModalClearHistoryBody)).FontSize(12).TextColor(theme.TextMuted)
							renderModalButtons(c, cancelLabel, i18n.T(lang, i18n.KeyModalClearHistoryConfirm), true, dispatch)

						case domain.ModalConfirmDeletePinboard:
							mygoui.Text(c, i18n.T(lang, i18n.KeyModalDeletePBTitle)).FontSize(15).Bold().TextColor(theme.Text)
							body := i18n.KeyModalDeletePBBody
							if modal.TargetLocked {
								body = i18n.KeyLockDeleteBody
							}
							mygoui.Text(c, i18n.Tf(lang, body, modal.TargetName)).FontSize(12).TextColor(theme.TextMuted)
							renderModalButtons(c, cancelLabel, i18n.T(lang, i18n.KeyModalDeletePBConfirm), true, dispatch)

						case domain.ModalPinToLocked:
							renderPinToLockedModal(c, lang, modal, dispatch)

						case domain.ModalRenaming:
							mygoui.Text(c, i18n.T(lang, i18n.KeyModalRenameClipTitle)).FontSize(15).Bold().TextColor(theme.Text)
							draft := modal.DraftText
							inp := mygoui.TextInput(c.Key("modal-text-input"), &draft).AutoFocus().FillWidth().Placeholder(i18n.T(lang, i18n.KeyModalRenameClipPlace))
							if inp.Changed() {
								dispatch(domain.ActionUpdateModalDraft{Text: draft})
							}
							if inp.Submitted() {
								dispatch(domain.ActionConfirmModal{})
							}
							renderModalButtons(c, cancelLabel, i18n.T(lang, i18n.KeyButtonSave), false, dispatch)

						case domain.ModalCreatingText:
							mygoui.Text(c, i18n.T(lang, i18n.KeyModalCreateTextTitle)).FontSize(15).Bold().TextColor(theme.Text)
							draft := modal.DraftText
							area := mygoui.TextArea(c.Key("modal-textarea"), &draft).AutoFocus().FillWidth().Height(96).Placeholder(i18n.T(lang, i18n.KeyModalCreateTextPlace))
							if area.Changed() {
								dispatch(domain.ActionUpdateModalDraft{Text: draft})
							}
							if c.Shortcut(mygoui.Cmd, mygoui.KeyEnter) && !c.ShortcutRepeated() {
								dispatch(domain.ActionConfirmModal{})
							}
							renderModalButtons(c, cancelLabel, i18n.T(lang, i18n.KeyButtonCreate), false, dispatch)

						case domain.ModalCreatingPinboard, domain.ModalRenamingPinboard:
							title := i18n.T(lang, i18n.KeyModalCreatePBTitle)
							confirmLabel := i18n.T(lang, i18n.KeyButtonCreate)
							if modal.Kind == domain.ModalRenamingPinboard {
								title = i18n.T(lang, i18n.KeyModalEditPBTitle)
								confirmLabel = i18n.T(lang, i18n.KeyButtonSave)
							}
							mygoui.Text(c, title).FontSize(15).Bold().TextColor(theme.Text)
							draft := modal.DraftText
							selectedColor := modal.DraftColor
							if selectedColor == "" {
								selectedColor = pinboardPalette[0]
							}
							inp := mygoui.TextInput(c.Key("modal-pinboard-input"), &draft).AutoFocus().FillWidth().Placeholder(i18n.T(lang, i18n.KeyModalPBNamePlace))
							if inp.Changed() {
								dispatch(domain.ActionUpdateModalDraft{Text: draft, Color: selectedColor})
							}
							if inp.Submitted() {
								dispatch(domain.ActionConfirmModal{})
							}
							mygoui.Row(c).Gap(swatchGap).AlignItems(mygoui.Center).Children(func() {
								for _, swatch := range pinboardPalette {
									active := swatch == selectedColor
									btn := mygoui.ButtonBase(c).
										Key("swatch-"+string(swatch)).
										Size(22, 22).
										Radius(11).
										Background(mygoui.Hex(string(swatch))).
										Cursor(mygoui.CursorPointer)
									if active {
										btn.Border(2, theme.Text)
									}
									if btn.Clicked() {
										dispatch(domain.ActionUpdateModalDraft{Text: draft, Color: swatch})
									}
								}
							})
							renderModalButtons(c, cancelLabel, confirmLabel, false, dispatch)
						}
					})
			})
	})
}

func renderModalButtons(
	c *mygoui.Context,
	cancelLabel string,
	confirmLabel string,
	danger bool,
	dispatch func(domain.PanelAction),
) {
	mygoui.Row(c).FillWidth().Gap(8).Justify(mygoui.End).Children(func() {
		if mygoui.Button(c, cancelLabel).Key("modal-cancel").Clicked() {
			dispatch(domain.ActionEscape{})
		}
		if danger {
			if mygoui.PrimaryButton(c, confirmLabel).Key("modal-confirm").Background(mygoui.Hex("#DC2626")).Clicked() {
				dispatch(domain.ActionConfirmModal{})
			}
		} else {
			if mygoui.PrimaryButton(c, confirmLabel).Key("modal-confirm").Clicked() {
				dispatch(domain.ActionConfirmModal{})
			}
		}
	})
}

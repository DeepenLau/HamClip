package ui

import (
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/DeepenLau/OpenPaste/internal/app"
	"github.com/DeepenLau/OpenPaste/internal/domain"
	"github.com/DeepenLau/OpenPaste/internal/storage"
	"github.com/DeepenLau/OpenPaste/internal/ui/i18n"
	mygoui "github.com/egoist/mygo/ui"
)

const maxPanelCards = 200

type panelUIState struct {
	SearchHandle           mygoui.Handle
	CardStripHandle        mygoui.Handle
	Initialized            bool
	PrevStateSearchFocused bool
	MoveSearchCaretToEnd   bool
	HasLastFocused         bool
	LastFocusedIndex       int
	LastFocusedID          domain.ClipItemID
}

type panelViewHooks struct {
	Store                *storage.Store
	Blobs                *storage.BlobStore
	Bitmaps              *BitmapCache
	Settings             app.Settings
	SourceApps           []domain.SourceApp
	UIState              *panelUIState
	NowMs                int64
	Resizing             bool
	HasMoreClips         bool
	LoadingMoreClips     bool
	MoreMenuOpen         *bool
	OnFocusedCardBounds  func(domain.ClipItemID, mygoui.Rect)
	PasteTarget          string
	ShareServices        func([]domain.ClipItemID) []shareMenuEntry
	OnAction             func(domain.PanelAction)
	OnLoadMore           func()
	OnTogglePause        func()
	OnOpenSettings       func()
	OnGuideAccessibility func()
	OnQuit               func()
	OnResizeStart        func()
	OnResizeDrag         func(dy float32)
	OnResizeEnd          func()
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
	applyAppearanceTheme(c, hooks.Settings.Appearance)
	lang := resolveViewLang(c, hooks.Settings.Locale)
	theme := c.Theme()
	if c.Vibrancy() {
		c.Root().Background(mygoui.Transparent)
	} else {
		c.Root().Background(theme.Background)
	}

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

	rootCol := mygoui.Column(c).Key("panel-root").Fill()
	rootCol.ObserveInput(func(ev mygoui.InputEvent) {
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

	rootCol.Children(func() {
		renderResizeHandle(c, hooks)
		searchFocused, searchSubmitted = renderTopBar(c, lang, state, hooks, dispatch)

		if state.FilterOpen {
			renderFilterStrip(c, lang, state, hooks.SourceApps, dispatch)
		} else if strings.TrimSpace(state.SearchText) != "" {
			renderFilterSuggestions(c, lang, state, hooks.SourceApps, dispatch)
		}

		if strings.TrimSpace(state.Notice) != "" {
			renderNoticeBanner(c, lang, state.Notice, state.ShowAccessibilityCTA, hooks.OnGuideAccessibility, dispatch)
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
			renderPanelBody(c, lang, state, hooks, nowMs, dispatch)
		})
	})

	if state.Modal.Active() && !state.Modal.ShowsPreview() {
		renderModalOverlay(c, lang, state.Modal, dispatch)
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
		if searchSubmitted || (c.Shortcut(0, mygoui.KeyEnter) && !c.ShortcutRepeated()) {
			dispatch(domain.ActionPasteSelected{PlainTextModifier: false})
		} else if c.Shortcut(plainMod, mygoui.KeyEnter) && !c.ShortcutRepeated() {
			dispatch(domain.ActionPasteSelected{PlainTextModifier: true})
		}
	}

	if !searchFocused && !state.Modal.Active() {
		handleBrowsingShortcuts(c, hooks.Settings, plainMod, quickMod, quickPlainMod, dispatch)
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
	plainMod mygoui.Modifiers,
	quickMod mygoui.Modifiers,
	quickPlainMod mygoui.Modifiers,
	dispatch func(domain.PanelAction),
) {
	repeated := c.ShortcutRepeated()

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

func renderResizeHandle(c *mygoui.Context, hooks panelViewHooks) {
	theme := c.Theme()

	handle := mygoui.Row(c).
		Key("resize-handle").
		FillWidth().
		Height(6).
		Shrink(0).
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

func renderTopBar(
	c *mygoui.Context,
	lang i18n.Lang,
	state domain.PanelState,
	hooks panelViewHooks,
	dispatch func(domain.PanelAction),
) (bool, bool) {
	theme := c.Theme()
	var searchFocused bool
	var searchSubmitted bool

	mygoui.Row(c).
		FillWidth().
		Shrink(0).
		Padding(4, 16, 8, 16).
		Gap(10).
		AlignItems(mygoui.Center).
		Children(func() {
			mygoui.Spacer(c)
			searchFocused, searchSubmitted = renderSearchInput(c, lang, state, hooks, dispatch)

			mygoui.ScrollHorizontal(c).Shrink(1).Children(func() {
				mygoui.Row(c).AlignItems(mygoui.Center).Gap(6).Padding(0, 2).Children(func() {
					renderTabButton(c, tabButtonSpec{
						Key:    "tab-history",
						Label:  i18n.T(lang, i18n.KeyClipboardHistory),
						Active: state.ActivePinboardID == nil,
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
							Active:     active,
							PinboardID: pinboard.ID,
							OnClick: func() {
								dispatch(domain.ActionSelectPinboard{ID: &idCopy})
							},
						})
						tab.ContextMenu(func(m *mygoui.Menu) {
							if m.Item(i18n.T(lang, i18n.KeyPinboardEdit)).Chosen() {
								dispatch(domain.ActionBeginRenamePinboard{ID: pinboard.ID})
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

			mygoui.Spacer(c)
			mygoui.Row(c).AlignItems(mygoui.Center).Gap(6).Shrink(0).Children(func() {
				if state.Paused {
					pausedBadge := mygoui.ButtonBase(c).
						Key("paused-badge").
						Height(26).
						Padding(0, 9).
						Radius(13).
						Background(theme.Warning.Alpha(0.18)).
						Border(1, theme.Warning.Alpha(0.5)).
						Cursor(mygoui.CursorPointer).
						Label(i18n.T(lang, i18n.KeyResumeCaptureLabel)).
						Children(func() {
							mygoui.Row(c).AlignItems(mygoui.Center).Gap(5).Children(func() {
								mygoui.Box(c).Size(6, 6).Radius(3).Background(theme.Warning)
								mygoui.Text(c, i18n.T(lang, i18n.KeyPaused)).FontSize(11.5).Bold().TextColor(theme.Warning)
							})
						})
					if pausedBadge.Clicked() && hooks.OnTogglePause != nil {
						hooks.OnTogglePause()
					}
				}

				newPB := mygoui.ButtonBase(c).
					Key("new-pinboard-btn").
					Size(28, 28).
					Radius(7).
					Background(theme.Surface.Alpha(0.75)).
					Border(1, theme.Border).
					Cursor(mygoui.CursorPointer).
					Label(i18n.T(lang, i18n.KeyNewPinboard)).
					Tooltip(i18n.T(lang, i18n.KeyNewPinboard)).
					Children(func() {
						mygoui.Text(c, "+").FontSize(15).Bold().TextColor(theme.Text)
					})
				if newPB.Clicked() {
					dispatch(domain.ActionBeginCreatePinboard{})
				}

				moreBtn := mygoui.ButtonBase(c).
					Key("more-menu-btn").
					Size(28, 28).
					Radius(7).
					Background(theme.Surface.Alpha(0.75)).
					Border(1, theme.Border).
					Cursor(mygoui.CursorPointer).
					Label(i18n.T(lang, i18n.KeyMoreOptions)).
					Tooltip(i18n.T(lang, i18n.KeyMoreOptions)).
					Children(func() {
						mygoui.Text(c, "…").FontSize(15).Bold().TextColor(theme.Text)
					})

				menuOpts := mygoui.PopoverMenuButtonOptions{
					At:   mygoui.AnchorBottomEnd,
					Self: mygoui.AnchorTopEnd,
					Open: hooks.MoreMenuOpen,
				}
				moreBtn.PopoverMenuButton(func(m *mygoui.Menu) {
					if m.Item(i18n.T(lang, i18n.KeyMenuSettings)).ID("more-menu-settings").Chosen() && hooks.OnOpenSettings != nil {
						hooks.OnOpenSettings()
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
				}, menuOpts)
			})
		})

	return searchFocused, searchSubmitted
}

func renderSearchInput(
	c *mygoui.Context,
	lang i18n.Lang,
	state domain.PanelState,
	hooks panelViewHooks,
	dispatch func(domain.PanelAction),
) (focused bool, submitted bool) {
	theme := c.Theme()
	searchDraft := state.SearchText

	panelWidth, _ := c.Size()

	borderWidth, borderColor := float32(1), theme.Border
	if hooks.UIState != nil && hooks.UIState.SearchHandle.Focused(c) {
		borderWidth, borderColor = 2, theme.Accent
	}

	box := mygoui.Row(c).
		Key("search-box").
		Width(searchBoxWidth(panelWidth)).
		Height(32).
		Shrink(0).
		Padding(0, 6, 0, 12).
		Gap(8).
		Radius(16).
		AlignItems(mygoui.Center).
		Background(theme.Surface.Alpha(0.85)).
		Border(borderWidth, borderColor).
		Cursor(mygoui.CursorText)

	var in mygoui.Element
	box.Children(func() {
		mygoui.Icon(c, searchIcon).Size(15, 15).Shrink(0).TextColor(theme.TextMuted)
		in = mygoui.TextInputBase(c.Key("search-input"), &searchDraft).
			Grow(1).
			Shrink(1).
			FontSize(13.5).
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
			clearBtn := mygoui.Row(c).
				Key("search-clear").
				Size(16, 16).
				Radius(8).
				Center().
				Background(theme.TextMuted.Alpha(0.2)).
				Cursor(mygoui.CursorPointer).
				Label(i18n.T(lang, i18n.KeySearchClear)).
				Children(func() {
					mygoui.Text(c, "×").FontSize(11).TextColor(theme.TextMuted)
				})
			if clearBtn.Clicked() {
				dispatch(domain.ActionSetSearchText{Text: ""})
			}
		}

		renderFilterToggle(c, lang, state, dispatch)
	})

	if box.Clicked() && !in.Focused() {
		in.Focus()
	}
	if in.Changed() {
		dispatch(domain.ActionSetSearchText{Text: searchDraft})
	}
	return in.Focused(), in.Submitted()
}

func searchBoxWidth(panelWidth float32) float32 {
	return min(640, max(280, panelWidth*0.5))
}

func renderFilterToggle(
	c *mygoui.Context,
	lang i18n.Lang,
	state domain.PanelState,
	dispatch func(domain.PanelAction),
) {
	theme := c.Theme()
	filterCount := len(state.FilterKinds) + len(state.FilterSourceAppIDs)
	if state.FilterDateRange != domain.DateRangeAny {
		filterCount++
	}

	bg, fg := mygoui.Transparent, theme.TextMuted
	if state.FilterOpen || filterCount > 0 {
		bg, fg = theme.Accent.Alpha(0.18), theme.Accent
	}

	btn := mygoui.ButtonBase(c).
		Key("filter-toggle").
		Height(22).
		MinWidth(26).
		Padding(0, 6).
		Radius(11).
		Shrink(0).
		Background(bg).
		Cursor(mygoui.CursorPointer).
		Label(i18n.T(lang, i18n.KeyFilterToggleLabel)).
		Tooltip(i18n.T(lang, i18n.KeyFilterToggleLabel))
	if btn.Hovered() && bg == mygoui.Transparent {
		btn.Background(theme.SurfaceHover)
	}
	btn.Children(func() {
		mygoui.Row(c).AlignItems(mygoui.Center).Gap(5).Children(func() {
			mygoui.Icon(c, filterIcon).Size(14, 14).TextColor(fg)
			if filterCount > 0 {
				mygoui.Text(c, i18n.Tf(lang, i18n.KeyFilterCount, filterCount)).FontSize(11.5).Bold().TextColor(fg)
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
	Active     bool
	PinboardID domain.PinboardID
	OnClick    func()
}

func renderTabButton(c *mygoui.Context, spec tabButtonSpec) mygoui.Element {
	theme := c.Theme()
	bg := mygoui.Transparent
	fg := theme.TextMuted
	border := mygoui.Transparent
	if spec.Active {
		bg = theme.Accent
		fg = mygoui.RGB(255, 255, 255)
		border = theme.Accent
	}

	btn := mygoui.ButtonBase(c).
		Key(spec.Key).
		Height(28).
		Padding(0, 11).
		Radius(7).
		Shrink(0).
		Background(bg).
		Border(1, border).
		Cursor(mygoui.CursorPointer).
		Label(spec.Label)

	if spec.PinboardID != "" {
		btn.Drag(spec.PinboardID)
	}

	if !spec.Active && btn.Hovered() {
		btn.Background(theme.SurfaceHover.Alpha(0.6))
		fg = theme.Text
	}
	if spec.PinboardID != "" {
		if _, draggingClip := mygoui.DragOver[domain.ClipItemID](btn); draggingClip {
			btn.Background(theme.Accent.Alpha(0.28)).Border(1, theme.Accent)
		}
		if draggedPB, draggingPB := mygoui.DragOver[domain.PinboardID](btn); draggingPB && draggedPB != spec.PinboardID {
			btn.Background(theme.Accent.Alpha(0.22)).Border(2, theme.Accent)
		}
	}

	btn.Children(func() {
		mygoui.Row(c).AlignItems(mygoui.Center).Gap(6).Children(func() {
			if spec.HasDot {
				mygoui.Box(c).Size(8, 8).Radius(4).Background(spec.DotColor)
			}
			t := mygoui.Text(c, spec.Label).FontSize(12.5).TextColor(fg).SingleLine()
			if spec.Active {
				t.Bold()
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

func parsePanelShortcut(raw string, fallbackMod mygoui.Modifiers, fallbackKey mygoui.Key) (mygoui.Modifiers, mygoui.Key) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return fallbackMod, fallbackKey
	}
	var mods mygoui.Modifiers
	var key mygoui.Key
	for _, token := range strings.Split(trimmed, "+") {
		part := strings.TrimSpace(token)
		if part == "" {
			continue
		}
		switch strings.ToLower(part) {
		case "cmdorctrl", "cmd", "command", "super", "meta":
			mods |= mygoui.Cmd
		case "ctrl", "control":
			mods |= mygoui.Ctrl
		case "shift":
			mods |= mygoui.Shift
		case "alt", "option":
			mods |= mygoui.Alt
		case "left":
			key = mygoui.KeyLeft
		case "right":
			key = mygoui.KeyRight
		case "up":
			key = mygoui.KeyUp
		case "down":
			key = mygoui.KeyDown
		case "home":
			key = mygoui.KeyHome
		case "end":
			key = mygoui.KeyEnd
		case "tab":
			key = mygoui.KeyTab
		case "enter", "return":
			key = mygoui.KeyEnter
		default:
			if len(part) == 1 {
				ch := strings.ToUpper(part)[0]
				if ch >= 'A' && ch <= 'Z' {
					key = mygoui.KeyA + mygoui.Key(ch-'A')
				} else if ch >= '0' && ch <= '9' {
					key = mygoui.Key0 + mygoui.Key(ch-'0')
				}
			}
		}
	}
	if key == 0 {
		return fallbackMod, fallbackKey
	}
	return mods, key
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
	dispatch func(domain.PanelAction),
) {
	theme := c.Theme()
	mygoui.Column(c).
		Key("filter-strip").
		FillWidth().
		MaxWidth(900).
		AlignSelf(mygoui.Center).
		Shrink(0).
		Padding(0, 16, 6, 16).
		Gap(5).
		Children(func() {
			mygoui.Row(c).
				FillWidth().
				Gap(6).
				AlignItems(mygoui.Center).
				Children(func() {
					mygoui.Text(c, i18n.T(lang, i18n.KeyFilterTypeLabel)).FontSize(11.5).TextColor(theme.TextMuted)
					for _, kind := range allFilterKinds {
						k := kind
						selected := slices.Contains(state.FilterKinds, k)
						pill := renderFilterChip(c, "filter-kind-"+string(k), cardKindLabelLocalized(lang, k), selected, false, mygoui.Transparent)
						if pill.Clicked() {
							dispatch(domain.ActionToggleKindFilter{Kind: k})
						}
					}

					mygoui.Box(c).Width(1).Height(16).Margin(0, 4).Background(theme.Border)
					mygoui.Text(c, i18n.T(lang, i18n.KeyFilterDateLabel)).FontSize(11.5).TextColor(theme.TextMuted)
					for _, dr := range allDateRangeFilters {
						r := dr
						selected := state.FilterDateRange == r
						pill := renderFilterChip(c, "filter-date-"+dateRangeKeySuffix(r), dateRangeLabel(lang, r), selected, false, mygoui.Transparent)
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
							Padding(0, 8).
							Radius(6).
							Cursor(mygoui.CursorPointer).
							Children(func() {
								mygoui.Text(c, i18n.T(lang, i18n.KeyFilterClear)).FontSize(11.5).TextColor(theme.Accent)
							})
						if clearBtn.Clicked() {
							dispatch(domain.ActionClearSearchAndFilters{})
						}
					}
				})

			if len(sourceApps) > 0 {
				mygoui.Row(c).
					Key("filter-apps-row").
					FillWidth().
					Gap(6).
					AlignItems(mygoui.Center).
					Children(func() {
						mygoui.Text(c, i18n.T(lang, i18n.KeyFilterAppLabel)).FontSize(11.5).TextColor(theme.TextMuted).Shrink(0)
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
									pill := renderFilterChip(c, "filter-app-"+string(appItem.AppID), label, selected, hasDot, dotColor)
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
	hasDot bool,
	dotColor mygoui.Color,
) mygoui.Element {
	theme := c.Theme()
	bg := theme.Surface.Alpha(0.65)
	fg := theme.TextMuted
	border := theme.Border
	if selected {
		bg = theme.Accent.Alpha(0.2)
		fg = theme.Accent
		border = theme.Accent.Alpha(0.6)
	}
	return mygoui.ButtonBase(c).
		Key(key).
		Height(24).
		Padding(0, 9).
		Radius(12).
		Shrink(0).
		Background(bg).
		Border(1, border).
		Cursor(mygoui.CursorPointer).
		Label(label).
		Children(func() {
			mygoui.Row(c).AlignItems(mygoui.Center).Gap(5).Children(func() {
				if hasDot {
					mygoui.Box(c).Size(7, 7).Radius(4).Background(dotColor)
				}
				mygoui.Text(c, label).FontSize(11.5).TextColor(fg).SingleLine()
			})
		})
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
	dispatch func(domain.PanelAction),
) {
	suggestions := computeFilterSuggestions(state.SearchText, lang, state, sourceApps)
	if len(suggestions) == 0 {
		return
	}
	theme := c.Theme()
	mygoui.Row(c).
		Key("filter-suggestions").
		FillWidth().
		Justify(mygoui.Center).
		Shrink(0).
		Padding(0, 16, 6, 16).
		Gap(6).
		AlignItems(mygoui.Center).
		Children(func() {
			mygoui.Text(c, i18n.T(lang, i18n.KeyFilterSuggestLabel)).FontSize(11.5).TextColor(theme.TextMuted)
			for _, s := range suggestions {
				sug := s
				chip := mygoui.ButtonBase(c).
					Key(sug.Key).
					Height(23).
					Padding(0, 9).
					Radius(12).
					Background(theme.Accent.Alpha(0.12)).
					Border(1, theme.Accent.Alpha(0.35)).
					Cursor(mygoui.CursorPointer).
					Label(sug.Label).
					Children(func() {
						mygoui.Text(c, "+ "+sug.Label).FontSize(11.5).TextColor(theme.Accent)
					})
				if chip.Clicked() {
					dispatch(sug.Action)
				}
			}
		})
}

func renderNoticeBanner(
	c *mygoui.Context,
	lang i18n.Lang,
	notice string,
	showAccessibilityCTA bool,
	onGuideAccessibility func(),
	dispatch func(domain.PanelAction),
) {
	theme := c.Theme()
	mygoui.Row(c).
		FillWidth().
		Shrink(0).
		Padding(0, 16, 6, 16).
		Children(func() {
			mygoui.Row(c).
				FillWidth().
				Padding(6, 12).
				Radius(8).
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
						cta := mygoui.PrimaryButton(c, i18n.T(lang, i18n.KeyGrantAccessibility)).
							Key("grant-accessibility-btn").
							Height(24).
							Padding(0, 10).
							FontSize(11.5).
							Shrink(0)
						if cta.Clicked() && onGuideAccessibility != nil {
							onGuideAccessibility()
						}
					}
					dismiss := mygoui.ButtonBase(c).
						Key("notice-dismiss").
						Size(20, 20).
						Radius(4).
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

func renderPanelBody(
	c *mygoui.Context,
	lang i18n.Lang,
	state domain.PanelState,
	hooks panelViewHooks,
	nowMs int64,
	dispatch func(domain.PanelAction),
) {
	theme := c.Theme()

	if len(state.Items) == 0 {
		title, subtitle := emptyStateCopy(lang, state)
		mygoui.Column(c).
			Grow(1).
			FillWidth().
			Center().
			Gap(6).
			Padding(16).
			Children(func() {
				mygoui.Text(c, title).FontSize(14).Bold().TextColor(theme.Text)
				mygoui.Text(c, subtitle).FontSize(12).TextColor(theme.TextMuted)
				if state.SearchText != "" || state.HasActiveFilters() {
					resetBtn := mygoui.ButtonBase(c).
						Key("empty-clear-filters").
						Margin(6, 0, 0, 0).
						Height(28).
						Padding(0, 12).
						Radius(7).
						Background(theme.Accent.Alpha(0.16)).
						Border(1, theme.Accent.Alpha(0.45)).
						Cursor(mygoui.CursorPointer).
						Children(func() {
							mygoui.Text(c, i18n.T(lang, i18n.KeyFilterClearAll)).FontSize(12).Bold().TextColor(theme.Accent)
						})
					if resetBtn.Clicked() {
						dispatch(domain.ActionClearSearchAndFilters{})
					}
				}
			})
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

	mygoui.ScrollHorizontal(c).
		Key("card-stream").
		Grow(1).
		FillWidth().
		Children(func() {
			mygoui.Row(c).
				FillHeight().
				Gap(12).
				Padding(4, 16, 14, 16).
				AlignItems(mygoui.Stretch).
				Children(func() {
					for i, item := range state.Items {
						renderClipCard(c, item, cardRenderOptions{
							Index:            i,
							Selected:         state.IsSelected(item.ID),
							Focused:          i == state.FocusedIndex,
							ScrollIntoView:   scrollFocusedCard && i == state.FocusedIndex,
							ReportBounds:     i == state.FocusedIndex,
							OnBounds:         hooks.OnFocusedCardBounds,
							NowMs:            nowMs,
							Lang:             lang,
							Store:            hooks.Store,
							Blobs:            hooks.Blobs,
							Bitmaps:          hooks.Bitmaps,
							Pinboards:        state.Pinboards,
							ActivePinboardID: state.ActivePinboardID,
							SelectedIDs:      state.SelectedIDs,
							AllItemIDs:       allItemIDs,
							PasteTarget:      hooks.PasteTarget,
							PlainMod:         modifierFromChoice(hooks.Settings.PlainTextModifier, mygoui.Shift),
							AlwaysPlain:      hooks.Settings.AlwaysPastePlainText,
							ShareServices:    hooks.ShareServices,
							OnAction:         dispatch,
							OnSelect: func(idx int, toggleMod bool, rangeShift bool) {
								dispatch(domain.ActionSelectIndex{
									Index:      idx,
									ToggleMod:  toggleMod,
									RangeShift: rangeShift,
								})
							},
							OnActivate: func(idx int) {
								dispatch(domain.ActionSelectIndex{Index: idx})
								dispatch(domain.ActionPasteSelected{})
							},
							OnRename: func(idx int, id domain.ClipItemID) {
								dispatch(domain.ActionSelectIndex{Index: idx})
								dispatch(domain.ActionBeginRename{ClipID: id})
							},
						})
					}

					if hooks.HasMoreClips {
						renderLoadMoreCard(c, lang, hooks.LoadingMoreClips, hooks.OnLoadMore)
					}
				})
		})
}

func renderLoadMoreCard(c *mygoui.Context, lang i18n.Lang, loading bool, onLoadMore func()) {
	theme := c.Theme()
	label := i18n.T(lang, i18n.KeyLoadMore)
	if loading {
		label = i18n.T(lang, i18n.KeyLoadingMore)
	}

	cardBG := theme.Surface
	if c.Vibrancy() {
		if theme.Dark {
			cardBG = mygoui.RGB(30, 32, 38)
		} else {
			cardBG = mygoui.RGB(255, 255, 255)
		}
	}

	btn := mygoui.ButtonBase(c).
		Key("load-more-btn").
		Width(140).
		Shrink(0).
		FillHeight().
		Radius(cardCornerRadius).
		Background(cardBG).
		Border(1, theme.Border).
		Cursor(mygoui.CursorPointer).
		Label(label)
	if btn.Hovered() && !loading {
		btn.Background(theme.SurfaceHover).Border(1, theme.Accent.Alpha(0.6))
	}
	btn.Children(func() {
		mygoui.Column(c).Fill().Center().Gap(6).Padding(12).Children(func() {
			if !loading {
				mygoui.Text(c, "+").FontSize(22).Bold().TextColor(theme.Accent)
			}
			mygoui.Text(c, label).FontSize(12.5).Bold().TextColor(theme.TextMuted)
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

	mygoui.Overlay(c, func() {
		mygoui.Box(c).
			Key("modal-backdrop").
			Fill().
			Background(mygoui.RGBA(0, 0, 0, 0.35)).
			Center().
			Children(func() {
				mygoui.Column(c).
					Key("modal-card").
					Width(380).
					Padding(18, 20).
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
							mygoui.Text(c, i18n.Tf(lang, i18n.KeyModalDeletePBBody, modal.TargetName)).FontSize(12).TextColor(theme.TextMuted)
							renderModalButtons(c, cancelLabel, i18n.T(lang, i18n.KeyModalDeletePBConfirm), true, dispatch)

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
							mygoui.Row(c).Gap(8).AlignItems(mygoui.Center).Children(func() {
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

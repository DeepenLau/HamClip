package ui

import (
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/DeepenLau/OpenPaste/internal/domain"
	"github.com/DeepenLau/OpenPaste/internal/storage"
	mygoui "github.com/egoist/mygo/ui"
)

const maxPanelCards = 200

type panelViewHooks struct {
	Store         *storage.Store
	Blobs         *storage.BlobStore
	Bitmaps       *BitmapCache
	NowMs         int64
	Resizing      bool
	MoreMenuOpen  *bool
	OnAction      func(domain.PanelAction)
	OnTogglePause func()
	OnQuit        func()
	OnResizeStart func()
	OnResizeDrag  func(dy float32)
	OnResizeEnd   func()
}

var allFilterKinds = []domain.ClipKind{
	domain.KindText,
	domain.KindRichText,
	domain.KindLink,
	domain.KindImage,
	domain.KindFile,
	domain.KindColor,
}

func renderPanelView(c *mygoui.Context, state domain.PanelState, hooks panelViewHooks) {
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

	var searchFocused bool

	mygoui.Column(c).Fill().Children(func() {
		renderResizeHandle(c, hooks)
		searchFocused = renderTopBar(c, state, hooks, dispatch)

		if state.FilterOpen {
			renderFilterStrip(c, state, dispatch)
		}

		if strings.TrimSpace(state.Notice) != "" {
			renderNoticeBanner(c, state.Notice, dispatch)
		}

		renderPanelBody(c, state, hooks, nowMs, dispatch)
	})

	if state.Modal.Active() {
		renderModalOverlay(c, state.Modal, dispatch)
	}

	if !searchFocused && !state.Modal.Active() {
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
	state domain.PanelState,
	hooks panelViewHooks,
	dispatch func(domain.PanelAction),
) bool {
	theme := c.Theme()
	var searchFocused bool

	mygoui.Row(c).
		FillWidth().
		Shrink(0).
		Padding(4, 16, 8, 16).
		Gap(10).
		AlignItems(mygoui.Center).
		Children(func() {
			mygoui.Row(c).AlignItems(mygoui.Center).Gap(6).Shrink(0).Children(func() {
				searchDraft := state.SearchText
				sf := mygoui.SearchField(c, &searchDraft).
					Key("search-input").
					Width(200).
					Placeholder("Search...").
					Label("Search clipboard history")
				if sf.Changed() {
					dispatch(domain.ActionSetSearchText{Text: searchDraft})
				}
				searchFocused = sf.Focused()

				filterActive := state.FilterOpen || state.HasActiveFilters()
				filterBG := theme.Surface.Alpha(0.75)
				filterFG := theme.TextMuted
				filterBorder := theme.Border
				if filterActive {
					filterBG = theme.Accent.Alpha(0.18)
					filterFG = theme.Accent
					filterBorder = theme.Accent.Alpha(0.55)
				}

				filterLabel := "Filter"
				filterCount := len(state.FilterKinds) + len(state.FilterSourceAppIDs)
				if state.FilterDateRange != domain.DateRangeAny {
					filterCount++
				}
				if filterCount > 0 {
					filterLabel = "Filter · " + strconv.Itoa(filterCount)
				}

				filterBtn := mygoui.ButtonBase(c).
					Key("filter-toggle").
					Height(28).
					Padding(0, 10).
					Radius(7).
					Background(filterBG).
					Border(1, filterBorder).
					Cursor(mygoui.CursorPointer).
					Label("Toggle filters").
					Children(func() {
						mygoui.Text(c, filterLabel).FontSize(12).Bold().TextColor(filterFG)
					})
				if filterBtn.Clicked() {
					dispatch(domain.ActionToggleFilterBar{})
				}
			})

			mygoui.ScrollHorizontal(c).Grow(1).Shrink(1).Children(func() {
				mygoui.Row(c).AlignItems(mygoui.Center).Gap(6).Padding(0, 2).Children(func() {
					renderTabButton(c, tabButtonSpec{
						Key:    "tab-history",
						Label:  "Clipboard History",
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
							Key:      "tab-pb-" + string(pinboard.ID),
							Label:    pinboard.Name,
							DotColor: mygoui.Hex(string(pinboard.ColorHex)),
							HasDot:   true,
							Active:   active,
							OnClick: func() {
								dispatch(domain.ActionSelectPinboard{ID: &idCopy})
							},
						})
						if draggedClipID, ok := mygoui.Drop[domain.ClipItemID](tab); ok && draggedClipID != "" {
							dispatch(domain.ActionPinItemsToPinboard{
								PinboardID: pinboard.ID,
								ItemIDs:    []domain.ClipItemID{draggedClipID},
							})
						}
					}
				})
			})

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
						Label("Resume clipboard capture").
						Children(func() {
							mygoui.Row(c).AlignItems(mygoui.Center).Gap(5).Children(func() {
								mygoui.Box(c).Size(6, 6).Radius(3).Background(theme.Warning)
								mygoui.Text(c, "Paused").FontSize(11.5).Bold().TextColor(theme.Warning)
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
					Label("New Pinboard").
					Tooltip("New Pinboard").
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
					Label("More options").
					Tooltip("More options").
					Children(func() {
						mygoui.Text(c, "…").FontSize(15).Bold().TextColor(theme.Text)
					})

				menuOpts := mygoui.PopoverMenuButtonOptions{
					At:   mygoui.AnchorBottomEnd,
					Self: mygoui.AnchorTopEnd,
					Open: hooks.MoreMenuOpen,
				}
				moreBtn.PopoverMenuButton(func(m *mygoui.Menu) {
					pauseLabel := "Pause Capture"
					if state.Paused {
						pauseLabel = "Resume Capture"
					}
					if m.Item(pauseLabel).Chosen() && hooks.OnTogglePause != nil {
						hooks.OnTogglePause()
					}
					m.Separator()
					if m.Item("Clear History").Danger().Chosen() {
						dispatch(domain.ActionBeginClearHistory{})
					}
					m.Separator()
					if m.Item("Quit OpenPaste").Chosen() && hooks.OnQuit != nil {
						hooks.OnQuit()
					}
				}, menuOpts)
			})
		})

	return searchFocused
}

type tabButtonSpec struct {
	Key      string
	Label    string
	HasDot   bool
	DotColor mygoui.Color
	Active   bool
	OnClick  func()
}

func renderTabButton(c *mygoui.Context, spec tabButtonSpec) mygoui.Element {
	theme := c.Theme()
	bg := mygoui.Transparent
	fg := theme.TextMuted
	border := mygoui.Transparent
	if spec.Active {
		bg = theme.Accent.Alpha(0.18)
		fg = theme.Text
		border = theme.Accent.Alpha(0.45)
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

	if !spec.Active && btn.Hovered() {
		btn.Background(theme.SurfaceHover.Alpha(0.6))
		fg = theme.Text
	}
	if _, draggingOver := mygoui.DragOver[domain.ClipItemID](btn); draggingOver {
		btn.Background(theme.Accent.Alpha(0.28)).Border(1, theme.Accent)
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

func renderFilterStrip(c *mygoui.Context, state domain.PanelState, dispatch func(domain.PanelAction)) {
	theme := c.Theme()
	mygoui.Row(c).
		FillWidth().
		Shrink(0).
		Padding(0, 16, 6, 16).
		Gap(6).
		AlignItems(mygoui.Center).
		Children(func() {
			mygoui.Text(c, "Type:").FontSize(11.5).TextColor(theme.TextMuted)
			for _, kind := range allFilterKinds {
				k := kind
				selected := slices.Contains(state.FilterKinds, k)
				bg := theme.Surface.Alpha(0.65)
				fg := theme.TextMuted
				border := theme.Border
				if selected {
					bg = theme.Accent.Alpha(0.2)
					fg = theme.Accent
					border = theme.Accent.Alpha(0.6)
				}
				pill := mygoui.ButtonBase(c).
					Key("filter-kind-" + string(k)).
					Height(24).
					Padding(0, 9).
					Radius(12).
					Background(bg).
					Border(1, border).
					Cursor(mygoui.CursorPointer).
					Children(func() {
						mygoui.Text(c, cardKindLabel(k)).FontSize(11.5).TextColor(fg)
					})
				if pill.Clicked() {
					dispatch(domain.ActionToggleKindFilter{Kind: k})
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
						mygoui.Text(c, "Clear").FontSize(11.5).TextColor(theme.Accent)
					})
				if clearBtn.Clicked() {
					dispatch(domain.ActionClearSearchAndFilters{})
				}
			}
		})
}

func renderNoticeBanner(c *mygoui.Context, notice string, dispatch func(domain.PanelAction)) {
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
					dismiss := mygoui.ButtonBase(c).
						Key("notice-dismiss").
						Size(20, 20).
						Radius(4).
						Cursor(mygoui.CursorPointer).
						Label("Dismiss notice").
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
	state domain.PanelState,
	hooks panelViewHooks,
	nowMs int64,
	dispatch func(domain.PanelAction),
) {
	theme := c.Theme()

	if len(state.Items) == 0 {
		title, subtitle := emptyStateCopy(state)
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
							mygoui.Text(c, "Clear Search & Filters").FontSize(12).Bold().TextColor(theme.Accent)
						})
					if resetBtn.Clicked() {
						dispatch(domain.ActionClearSearchAndFilters{})
					}
				}
			})
		return
	}

	limit := min(len(state.Items), maxPanelCards)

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
					for i := 0; i < limit; i++ {
						item := state.Items[i]
						renderClipCard(c, item, cardRenderOptions{
							Index:    i,
							Selected: state.IsSelected(item.ID),
							Focused:  i == state.FocusedIndex,
							NowMs:    nowMs,
							Store:    hooks.Store,
							Blobs:    hooks.Blobs,
							Bitmaps:  hooks.Bitmaps,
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
						})
					}
				})
		})
}

func emptyStateCopy(state domain.PanelState) (title string, subtitle string) {
	if strings.TrimSpace(state.SearchText) != "" || state.HasActiveFilters() {
		return "No matching clips", "Try another keyword or clear the active filters."
	}
	if state.ActivePinboardID != nil {
		return "Pinboard is empty", "Drag cards onto this tab to save them permanently."
	}
	return "No clipboard history yet", "Copy text, links, images, files, or colors to see them here."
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

func renderModalOverlay(c *mygoui.Context, modal domain.ModalState, dispatch func(domain.PanelAction)) {
	theme := c.Theme()
	modalBG := mygoui.RGB(255, 255, 255)
	if theme.Dark {
		modalBG = mygoui.RGB(34, 37, 44)
	}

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
							mygoui.Text(c, "Clear Clipboard History?").FontSize(15).Bold().TextColor(theme.Text)
							mygoui.Text(c, "Unpinned history items will be removed. Items saved in Pinboards are kept.").FontSize(12).TextColor(theme.TextMuted)
							renderModalButtons(c, "Cancel", "Clear History", true, dispatch)

						case domain.ModalConfirmDeletePinboard:
							mygoui.Text(c, "Delete Pinboard?").FontSize(15).Bold().TextColor(theme.Text)
							mygoui.Text(c, "Pinboard \""+modal.TargetName+"\" and its pinned entries will be removed.").FontSize(12).TextColor(theme.TextMuted)
							renderModalButtons(c, "Cancel", "Delete", true, dispatch)

						case domain.ModalRenaming:
							mygoui.Text(c, "Rename Clip").FontSize(15).Bold().TextColor(theme.Text)
							draft := modal.DraftText
							inp := mygoui.TextInput(c, &draft).Key("modal-text-input").FillWidth().Placeholder("Custom title")
							if inp.Changed() {
								dispatch(domain.ActionUpdateModalDraft{Text: draft})
							}
							if inp.Submitted() {
								dispatch(domain.ActionConfirmModal{})
							}
							renderModalButtons(c, "Cancel", "Save", false, dispatch)

						case domain.ModalCreatingText:
							mygoui.Text(c, "New Plain Text Item").FontSize(15).Bold().TextColor(theme.Text)
							draft := modal.DraftText
							area := mygoui.TextArea(c, &draft).Key("modal-textarea").FillWidth().Height(96).Placeholder("Enter plain text...")
							if area.Changed() {
								dispatch(domain.ActionUpdateModalDraft{Text: draft})
							}
							renderModalButtons(c, "Cancel", "Create", false, dispatch)

						case domain.ModalCreatingPinboard, domain.ModalRenamingPinboard:
							title := "New Pinboard"
							confirmLabel := "Create"
							if modal.Kind == domain.ModalRenamingPinboard {
								title = "Edit Pinboard"
								confirmLabel = "Save"
							}
							mygoui.Text(c, title).FontSize(15).Bold().TextColor(theme.Text)
							draft := modal.DraftText
							selectedColor := modal.DraftColor
							if selectedColor == "" {
								selectedColor = pinboardPalette[0]
							}
							inp := mygoui.TextInput(c, &draft).Key("modal-pinboard-input").FillWidth().Placeholder("Pinboard name")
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
										Key("swatch-" + string(swatch)).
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
							renderModalButtons(c, "Cancel", confirmLabel, false, dispatch)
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

package domain

import (
	"slices"
	"strings"
	"time"
)

const (
	MaxUndoEntries                = 50
	DefaultPinboardColor ColorHex = "#3B82F6"
	quickPasteMinSlot             = 1
	quickPasteMaxSlot             = 9
	millisPerDay                  = int64(24 * time.Hour / time.Millisecond)
)

type ModalKind int

const (
	ModalNone ModalKind = iota
	ModalRenaming
	ModalCreatingText
	ModalConfirmClearHistory
	ModalConfirmDeletePinboard
	ModalCreatingPinboard
	ModalRenamingPinboard
	ModalPreviewing
	ModalEditing
	ModalPinToLocked
)

type PreviewStatus int

const (
	PreviewLoading PreviewStatus = iota
	PreviewReady
	PreviewFailed
)

type ModalState struct {
	Kind             ModalKind
	TargetClipID     ClipItemID
	TargetPinboardID *PinboardID
	TargetName       string
	TargetLocked     bool
	ClipIDs          []ClipItemID
	TargetKind       ClipKind
	PreviewText      string
	PreviewStatus    PreviewStatus
	PreviewImagePath string
	EditWhenLoaded   bool
	DraftText        string
	DraftColor       ColorHex
	DraftTurns       int // clockwise quarter turns of an image, 0 to 3
}

func (m ModalState) Active() bool {
	return m.Kind != ModalNone
}

func (m ModalState) ShowsPreview() bool {
	return m.Kind == ModalPreviewing || m.Kind == ModalEditing
}

func (m ModalState) CanEdit() bool {
	return m.Kind == ModalPreviewing && m.PreviewStatus == PreviewReady && m.TargetKind.Editable()
}

type DateRangeFilter string

const (
	DateRangeAny    DateRangeFilter = ""
	DateRangeToday  DateRangeFilter = "today"
	DateRange7Days  DateRangeFilter = "7d"
	DateRange30Days DateRangeFilter = "30d"
)

func (f DateRangeFilter) Valid() bool {
	switch f {
	case DateRangeAny, DateRangeToday, DateRange7Days, DateRange30Days:
		return true
	default:
		return false
	}
}

func (f DateRangeFilter) TimeBounds(nowMs int64) (fromMs *int64, toMs *int64) {
	switch f {
	case DateRangeToday:
		now := time.UnixMilli(nowMs)
		from := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location()).UnixMilli()
		to := nowMs
		return &from, &to
	case DateRange7Days:
		from := nowMs - 7*millisPerDay
		to := nowMs
		return &from, &to
	case DateRange30Days:
		from := nowMs - 30*millisPerDay
		to := nowMs
		return &from, &to
	default:
		return nil, nil
	}
}

type UndoKind int

const (
	UndoDelete UndoKind = iota
	UndoRename
)

type UndoEntry struct {
	Kind      UndoKind
	ClipIDs   []ClipItemID
	ClipID    ClipItemID
	PrevTitle string
}

type PanelConfig struct {
	AlwaysPastePlainText bool
	ReopenCyclesPinboard bool
}

type PanelState struct {
	Visible              bool
	Quitting             bool
	Paused               bool
	SearchText           string
	SearchFocused        bool
	FilterOpen           bool
	FilterKinds          []ClipKind
	FilterSourceAppIDs   []AppID
	FilterDateRange      DateRangeFilter
	ActivePinboardID     *PinboardID
	Pinboards            []Pinboard
	Items                []ClipCardSummary
	SelectedIDs          []ClipItemID
	FocusedIndex         int
	AnchorIndex          int
	Modal                ModalState
	UndoStack            []UndoEntry
	Notice               string
	ShowAccessibilityCTA bool

	// Unlocked shows what is in locked pinboards.
	Unlocked bool
	// AfterUnlock is what the user asked for that has to wait until they are
	// unlocked.
	AfterUnlock PanelAction
}

func NewPanelState() PanelState {
	return PanelState{
		FocusedIndex: -1,
		AnchorIndex:  -1,
	}
}

func (s PanelState) HasActiveFilters() bool {
	return len(s.FilterKinds) > 0 ||
		len(s.FilterSourceAppIDs) > 0 ||
		s.FilterDateRange != DateRangeAny
}

func (s PanelState) IsSelected(id ClipItemID) bool {
	return slices.Contains(s.SelectedIDs, id)
}

// HidesPinboard tells whether the active pinboard is locked right now.
func (s PanelState) HidesPinboard() bool {
	return !s.Unlocked && s.InLockedPinboard()
}

// InLockedPinboard tells whether the active pinboard has a lock, open or not.
func (s PanelState) InLockedPinboard() bool {
	return s.ActivePinboardID != nil && s.isLocked(*s.ActivePinboardID)
}

func (s PanelState) isLocked(id PinboardID) bool {
	pb, _ := findPinboard(s.Pinboards, id)
	return pb.Locked
}

func (s PanelState) BuildSearchQuery(nowMs int64, limit int, offset int) SearchQuery {
	fromMs, toMs := s.FilterDateRange.TimeBounds(nowMs)
	hasSearch := strings.TrimSpace(s.SearchText) != ""
	hasFilters := s.HasActiveFilters()
	return SearchQuery{
		RawText: s.SearchText,
		Filters: SearchFilters{
			Kinds:        cloneSlice(s.FilterKinds),
			SourceAppIDs: cloneSlice(s.FilterSourceAppIDs),
			PinboardID:   clonePinboardIDPtr(s.ActivePinboardID),
			OnlyHistory:  s.ActivePinboardID == nil && !hasSearch && !hasFilters,
			Unlocked:     s.Unlocked && s.ActivePinboardID != nil,
			FromMs:       fromMs,
			ToMs:         toMs,
			Limit:        limit,
			Offset:       offset,
		},
	}
}

type PanelAction interface {
	isPanelAction()
}

type ActionSummon struct{}
type ActionHide struct{}
type ActionToggle struct{}
type ActionWindowCloseRequested struct{}
type ActionBeforeQuit struct{}
type ActionQuitCanceled struct{}

type ActionItemsLoaded struct {
	Items []ClipCardSummary
}

type ActionItemsAppended struct {
	Items []ClipCardSummary
}

type ActionPinboardsLoaded struct {
	Pinboards []Pinboard
}

type ActionSetPaused struct {
	Paused bool
}

// ActionAskToPaste brings the panel back after a paste that only got as far as
// the clipboard, to offer the permission for the rest.
type ActionAskToPaste struct {
	Text string
}

type ActionSetNotice struct {
	Text                 string
	ShowAccessibilityCTA bool
}

type ActionMoveLeft struct {
	Extend          bool
	KeepSearchFocus bool
}

type ActionMoveRight struct {
	Extend          bool
	KeepSearchFocus bool
}

type ActionMoveFirst struct{}
type ActionMoveLast struct{}
type ActionSelectAll struct{}

type ActionSelectIndex struct {
	Index      int
	ToggleMod  bool
	RangeShift bool
}

type ActionSelectPinboard struct {
	ID *PinboardID
}

type ActionPrevPinboard struct{}
type ActionNextPinboard struct{}

type ActionFocusSearch struct{}
type ActionToggleSearchFocus struct{}

type ActionSetSearchText struct {
	Text string
}

type ActionToggleFilterBar struct{}

type ActionToggleKindFilter struct {
	Kind ClipKind
}

type ActionToggleSourceAppFilter struct {
	AppID AppID
}

type ActionSetDateRangeFilter struct {
	Range DateRangeFilter
}

type ActionClearSearchAndFilters struct{}

type ActionPasteSelected struct {
	PlainTextModifier bool
}

type ActionQuickPaste struct {
	Slot              int
	PlainTextModifier bool
}

type ActionCopySelected struct{}
type ActionOpenSelected struct{}
type ActionDeleteSelected struct{}
type ActionUndo struct{}

type ActionBeginRename struct {
	ClipID ClipItemID
}

type ActionBeginCreateText struct{}
type ActionBeginClearHistory struct{}

type ActionBeginDeletePinboard struct {
	ID PinboardID
}

type ActionBeginCreatePinboard struct{}

type ActionBeginRenamePinboard struct {
	ID PinboardID
}

type ActionBeginPreview struct {
	ClipID ClipItemID
	Edit   bool
}

type ActionPreviewLoaded struct {
	ItemID    ClipItemID
	Text      string
	ImagePath string
}

type ActionPreviewFailed struct {
	ItemID ClipItemID
}

type ActionStepPreview struct {
	Delta int
}

type ActionBeginEdit struct{}

type ActionRotateDraft struct {
	QuarterTurns int
}

type ActionShareSelected struct {
	Service string
}

type ActionPreviewWindowClosed struct{}

type ActionUpdateModalDraft struct {
	Text  string
	Color ColorHex
}

type ActionConfirmModal struct{}
type ActionEscape struct{}

type ActionPinItemsToPinboard struct {
	PinboardID PinboardID
	ItemIDs    []ClipItemID
}

// ActionConfirmPin answers whether clips pinned to a locked pinboard stay
// where they are as well.
type ActionConfirmPin struct {
	Move bool
}

type ActionLockPinboard struct {
	ID PinboardID
}

type ActionRemovePinboardLock struct {
	ID PinboardID
}

type ActionUnlock struct{}
type ActionUnlocked struct{}
type ActionUnlockRefused struct{}
type ActionLockNow struct{}

type ActionUnpinItem struct {
	PinboardID PinboardID
	ItemID     ClipItemID
}

type ActionReorderPinboards struct {
	OrderedIDs []PinboardID
}

type ActionReorderPinboardItems struct {
	PinboardID PinboardID
	OrderedIDs []ClipItemID
}

func (ActionSummon) isPanelAction()                {}
func (ActionHide) isPanelAction()                  {}
func (ActionToggle) isPanelAction()                {}
func (ActionWindowCloseRequested) isPanelAction()  {}
func (ActionBeforeQuit) isPanelAction()            {}
func (ActionQuitCanceled) isPanelAction()          {}
func (ActionItemsLoaded) isPanelAction()           {}
func (ActionItemsAppended) isPanelAction()         {}
func (ActionPinboardsLoaded) isPanelAction()       {}
func (ActionSetPaused) isPanelAction()             {}
func (ActionSetNotice) isPanelAction()             {}
func (ActionAskToPaste) isPanelAction()            {}
func (ActionMoveLeft) isPanelAction()              {}
func (ActionMoveRight) isPanelAction()             {}
func (ActionMoveFirst) isPanelAction()             {}
func (ActionMoveLast) isPanelAction()              {}
func (ActionSelectAll) isPanelAction()             {}
func (ActionSelectIndex) isPanelAction()           {}
func (ActionSelectPinboard) isPanelAction()        {}
func (ActionPrevPinboard) isPanelAction()          {}
func (ActionNextPinboard) isPanelAction()          {}
func (ActionFocusSearch) isPanelAction()           {}
func (ActionToggleSearchFocus) isPanelAction()     {}
func (ActionSetSearchText) isPanelAction()         {}
func (ActionToggleFilterBar) isPanelAction()       {}
func (ActionToggleKindFilter) isPanelAction()      {}
func (ActionToggleSourceAppFilter) isPanelAction() {}
func (ActionSetDateRangeFilter) isPanelAction()    {}
func (ActionClearSearchAndFilters) isPanelAction() {}
func (ActionPasteSelected) isPanelAction()         {}
func (ActionQuickPaste) isPanelAction()            {}
func (ActionCopySelected) isPanelAction()          {}
func (ActionOpenSelected) isPanelAction()          {}
func (ActionDeleteSelected) isPanelAction()        {}
func (ActionUndo) isPanelAction()                  {}
func (ActionBeginRename) isPanelAction()           {}
func (ActionBeginCreateText) isPanelAction()       {}
func (ActionBeginClearHistory) isPanelAction()     {}
func (ActionBeginDeletePinboard) isPanelAction()   {}
func (ActionBeginCreatePinboard) isPanelAction()   {}
func (ActionBeginRenamePinboard) isPanelAction()   {}
func (ActionBeginPreview) isPanelAction()          {}
func (ActionPreviewLoaded) isPanelAction()         {}
func (ActionPreviewFailed) isPanelAction()         {}
func (ActionStepPreview) isPanelAction()           {}
func (ActionBeginEdit) isPanelAction()             {}
func (ActionRotateDraft) isPanelAction()           {}
func (ActionShareSelected) isPanelAction()         {}
func (ActionPreviewWindowClosed) isPanelAction()   {}
func (ActionUpdateModalDraft) isPanelAction()      {}
func (ActionConfirmModal) isPanelAction()          {}
func (ActionEscape) isPanelAction()                {}
func (ActionPinItemsToPinboard) isPanelAction()    {}
func (ActionConfirmPin) isPanelAction()            {}
func (ActionLockPinboard) isPanelAction()          {}
func (ActionRemovePinboardLock) isPanelAction()    {}
func (ActionUnlock) isPanelAction()                {}
func (ActionUnlocked) isPanelAction()              {}
func (ActionUnlockRefused) isPanelAction()         {}
func (ActionLockNow) isPanelAction()               {}
func (ActionUnpinItem) isPanelAction()             {}
func (ActionReorderPinboards) isPanelAction()      {}
func (ActionReorderPinboardItems) isPanelAction()  {}

type PanelEffect interface {
	isPanelEffect()
}

type EffectShowPanel struct{}
type EffectHidePanel struct{}
type EffectAllowClose struct{}
type EffectQueryClips struct{}

type EffectPaste struct {
	ItemIDs   []ClipItemID
	PlainText bool
	CopyOnly  bool
}

type EffectOpenItem struct {
	ItemID ClipItemID
}

type EffectRenameItem struct {
	ItemID      ClipItemID
	CustomTitle string
}

type EffectCreateTextItem struct {
	Text       string
	PinboardID *PinboardID
}

type EffectLoadPreview struct {
	ItemID ClipItemID
}

type EffectUpdateClipText struct {
	ItemID ClipItemID
	Text   string
}

type EffectRotateImage struct {
	ItemID       ClipItemID
	QuarterTurns int
}

type EffectShareItems struct {
	ItemIDs []ClipItemID
	Service string
}

type EffectSoftDeleteItems struct {
	ItemIDs []ClipItemID
}

type EffectRestoreItems struct {
	ItemIDs []ClipItemID
}

type EffectClearHistory struct{}

type EffectCreatePinboard struct {
	Name  string
	Color ColorHex
}

type EffectRenamePinboard struct {
	ID    PinboardID
	Name  string
	Color ColorHex
}

type EffectDeletePinboard struct {
	ID PinboardID
}

type EffectPinItems struct {
	PinboardID PinboardID
	ItemIDs    []ClipItemID
	Move       bool
}

type EffectSetPinboardLocked struct {
	ID     PinboardID
	Name   string
	Locked bool
}

// EffectAuthenticate has the system ask for the user, and ends in
// ActionUnlocked or ActionUnlockRefused.
type EffectAuthenticate struct{}

type EffectUnpinItem struct {
	PinboardID PinboardID
	ItemID     ClipItemID
}

type EffectReorderPinboards struct {
	OrderedIDs []PinboardID
}

type EffectReorderPinboardItems struct {
	PinboardID PinboardID
	OrderedIDs []ClipItemID
}

func (EffectShowPanel) isPanelEffect()            {}
func (EffectHidePanel) isPanelEffect()            {}
func (EffectAllowClose) isPanelEffect()           {}
func (EffectQueryClips) isPanelEffect()           {}
func (EffectPaste) isPanelEffect()                {}
func (EffectOpenItem) isPanelEffect()             {}
func (EffectRenameItem) isPanelEffect()           {}
func (EffectCreateTextItem) isPanelEffect()       {}
func (EffectLoadPreview) isPanelEffect()          {}
func (EffectUpdateClipText) isPanelEffect()       {}
func (EffectRotateImage) isPanelEffect()          {}
func (EffectShareItems) isPanelEffect()           {}
func (EffectSoftDeleteItems) isPanelEffect()      {}
func (EffectRestoreItems) isPanelEffect()         {}
func (EffectClearHistory) isPanelEffect()         {}
func (EffectCreatePinboard) isPanelEffect()       {}
func (EffectRenamePinboard) isPanelEffect()       {}
func (EffectDeletePinboard) isPanelEffect()       {}
func (EffectPinItems) isPanelEffect()             {}
func (EffectSetPinboardLocked) isPanelEffect()    {}
func (EffectAuthenticate) isPanelEffect()         {}
func (EffectUnpinItem) isPanelEffect()            {}
func (EffectReorderPinboards) isPanelEffect()     {}
func (EffectReorderPinboardItems) isPanelEffect() {}

func ReducePanel(state PanelState, action PanelAction, cfg PanelConfig, nowMs int64) (PanelState, []PanelEffect) {
	switch a := action.(type) {
	case ActionSummon:
		return reduceSummon(state)

	case ActionHide:
		return reduceHide(state)

	case ActionToggle:
		return reduceToggle(state, cfg)

	case ActionWindowCloseRequested:
		state, effects := closeModalSaving(state)
		state.Visible = false
		state.SearchFocused = false
		if state.Quitting {
			return state, append(effects, EffectAllowClose{})
		}
		return state, append(effects, EffectHidePanel{})

	case ActionBeforeQuit:
		state.Quitting = true
		return state, nil

	case ActionQuitCanceled:
		state.Quitting = false
		return state, nil

	case ActionItemsLoaded:
		next, effects := reduceItemsLoaded(state, a.Items)
		if next.Modal.ShowsPreview() && !containsClipItem(next.Items, next.Modal.TargetClipID) {
			var exit []PanelEffect
			next, exit = closeModalSaving(next)
			effects = append(effects, exit...)
		}
		return next, effects

	case ActionItemsAppended:
		return reduceItemsAppended(state, a.Items)

	case ActionPinboardsLoaded:
		return reducePinboardsLoaded(state, a.Pinboards)

	case ActionSetPaused:
		state.Paused = a.Paused
		return state, nil

	case ActionSetNotice:
		state.Notice = a.Text
		state.ShowAccessibilityCTA = a.ShowAccessibilityCTA
		return state, nil

	case ActionAskToPaste:
		if state.Quitting {
			return state, nil
		}
		state.Visible = true
		state.Notice = a.Text
		state.ShowAccessibilityCTA = true
		return state, []PanelEffect{EffectShowPanel{}}

	case ActionEscape:
		return reduceEscape(state)

	case ActionUpdateModalDraft:
		return reduceUpdateModalDraft(state, a)

	case ActionConfirmModal:
		return reduceConfirmModal(state)

	case ActionPreviewLoaded:
		return reducePreviewLoaded(state, a)

	case ActionPreviewFailed:
		if state.Modal.Kind == ModalPreviewing && state.Modal.TargetClipID == a.ItemID {
			state.Modal.PreviewStatus = PreviewFailed
		}
		return state, nil

	case ActionStepPreview:
		return reduceStepPreview(state, a.Delta)

	case ActionBeginEdit:
		return reduceBeginEdit(state)

	case ActionRotateDraft:
		if state.Modal.Kind == ModalEditing && state.Modal.TargetKind == KindImage {
			state.Modal.DraftTurns = ((state.Modal.DraftTurns+a.QuarterTurns)%4 + 4) % 4
		}
		return state, nil

	case ActionUnlocked:
		return reduceUnlocked(state, cfg, nowMs)

	case ActionUnlockRefused:
		state.AfterUnlock = nil
		return state, nil

	case ActionLockNow:
		return reduceLockNow(state)

	case ActionConfirmPin:
		return reduceConfirmPin(state, a.Move)

	case ActionPreviewWindowClosed:
		if !state.Modal.ShowsPreview() {
			return state, nil
		}
		return closeModalSaving(state)
	}

	if state.Modal.Active() {
		return state, nil
	}
	if state.needsUnlock(action) {
		state.AfterUnlock = action
		return state, []PanelEffect{EffectAuthenticate{}}
	}

	switch a := action.(type) {
	case ActionLockPinboard:
		return reduceLockPinboard(state, a.ID)

	case ActionRemovePinboardLock:
		return reduceRemovePinboardLock(state, a.ID)

	case ActionMoveLeft:
		return reduceMoveHorizontal(state, -1, a.Extend, a.KeepSearchFocus)

	case ActionMoveRight:
		return reduceMoveHorizontal(state, 1, a.Extend, a.KeepSearchFocus)

	case ActionMoveFirst:
		return reduceMoveAbsolute(state, 0)

	case ActionMoveLast:
		return reduceMoveAbsolute(state, len(state.Items)-1)

	case ActionSelectAll:
		return reduceSelectAll(state)

	case ActionSelectIndex:
		return reduceSelectIndex(state, a)

	case ActionSelectPinboard:
		return reduceSelectPinboard(state, a.ID)

	case ActionPrevPinboard:
		return reduceStepPinboard(state, -1)

	case ActionNextPinboard:
		return reduceStepPinboard(state, 1)

	case ActionFocusSearch:
		state.SearchFocused = true
		return state, nil

	case ActionToggleSearchFocus:
		state.SearchFocused = !state.SearchFocused
		return state, nil

	case ActionSetSearchText:
		if state.SearchText == a.Text {
			return state, nil
		}
		state.SearchText = a.Text
		state.SearchFocused = true
		return state, []PanelEffect{EffectQueryClips{}}

	case ActionToggleFilterBar:
		state.FilterOpen = !state.FilterOpen
		return state, nil

	case ActionToggleKindFilter:
		if !a.Kind.Valid() {
			return state, nil
		}
		state.FilterKinds = toggleSliceItem(state.FilterKinds, a.Kind)
		return state, []PanelEffect{EffectQueryClips{}}

	case ActionToggleSourceAppFilter:
		appID, err := ParseAppID(string(a.AppID))
		if err != nil {
			return state, nil
		}
		state.FilterSourceAppIDs = toggleSliceItem(state.FilterSourceAppIDs, appID)
		return state, []PanelEffect{EffectQueryClips{}}

	case ActionSetDateRangeFilter:
		if !a.Range.Valid() || state.FilterDateRange == a.Range {
			return state, nil
		}
		state.FilterDateRange = a.Range
		return state, []PanelEffect{EffectQueryClips{}}

	case ActionClearSearchAndFilters:
		return reduceClearSearchAndFilters(state)

	case ActionPasteSelected:
		return reducePasteSelected(state, cfg, a.PlainTextModifier, false)

	case ActionQuickPaste:
		return reduceQuickPaste(state, cfg, a.Slot, a.PlainTextModifier)

	case ActionCopySelected:
		return reducePasteSelected(state, cfg, false, true)

	case ActionOpenSelected:
		return reduceOpenSelected(state)

	case ActionShareSelected:
		return reduceShareSelected(state, a.Service)

	case ActionDeleteSelected:
		return reduceDeleteSelected(state)

	case ActionUndo:
		return reduceUndo(state)

	case ActionBeginRename:
		return reduceBeginRename(state, a.ClipID)

	case ActionBeginPreview:
		return reduceBeginPreview(state, a)

	case ActionBeginCreateText:
		state.Modal = ModalState{
			Kind:             ModalCreatingText,
			TargetPinboardID: clonePinboardIDPtr(state.ActivePinboardID),
		}
		state.SearchFocused = false
		return state, nil

	case ActionBeginClearHistory:
		state.Modal = ModalState{
			Kind: ModalConfirmClearHistory,
		}
		state.SearchFocused = false
		return state, nil

	case ActionBeginDeletePinboard:
		pb, ok := findPinboard(state.Pinboards, a.ID)
		if !ok {
			return state, nil
		}
		id := pb.ID
		state.Modal = ModalState{
			Kind:             ModalConfirmDeletePinboard,
			TargetPinboardID: &id,
			TargetName:       pb.Name,
			TargetLocked:     pb.Locked,
		}
		state.SearchFocused = false
		return state, nil

	case ActionBeginCreatePinboard:
		state.Modal = ModalState{
			Kind:       ModalCreatingPinboard,
			DraftColor: DefaultPinboardColor,
		}
		state.SearchFocused = false
		return state, nil

	case ActionBeginRenamePinboard:
		pb, ok := findPinboard(state.Pinboards, a.ID)
		if !ok {
			return state, nil
		}
		id := pb.ID
		state.Modal = ModalState{
			Kind:             ModalRenamingPinboard,
			TargetPinboardID: &id,
			TargetName:       pb.Name,
			DraftText:        pb.Name,
			DraftColor:       normalizePinboardColor(pb.ColorHex),
		}
		state.SearchFocused = false
		return state, nil

	case ActionPinItemsToPinboard:
		return reducePinItems(state, a)

	case ActionUnpinItem:
		if a.PinboardID == "" || a.ItemID == "" {
			return state, nil
		}
		return state, []PanelEffect{EffectUnpinItem{
			PinboardID: a.PinboardID,
			ItemID:     a.ItemID,
		}}

	case ActionReorderPinboards:
		return reduceReorderPinboards(state, a.OrderedIDs)

	case ActionReorderPinboardItems:
		if a.PinboardID == "" {
			return state, nil
		}
		ids := dedupeClipItemIDs(a.OrderedIDs)
		if len(ids) == 0 {
			return state, nil
		}
		return state, []PanelEffect{EffectReorderPinboardItems{
			PinboardID: a.PinboardID,
			OrderedIDs: ids,
		}}

	default:
		return state, nil
	}
}

func reduceSummon(state PanelState) (PanelState, []PanelEffect) {
	if state.Quitting {
		return state, nil
	}
	wasVisible := state.Visible
	state, effects := closeModalSaving(state)
	state.Visible = true
	state.SearchFocused = false
	if !wasVisible {
		if len(state.Items) > 0 {
			state.FocusedIndex = 0
			state.AnchorIndex = 0
			state.SelectedIDs = []ClipItemID{state.Items[0].ID}
		} else {
			state.FocusedIndex = -1
			state.AnchorIndex = -1
			state.SelectedIDs = nil
		}
	}
	return state, append(effects, EffectShowPanel{}, EffectQueryClips{})
}

func reduceHide(state PanelState) (PanelState, []PanelEffect) {
	if !state.Visible {
		return state, nil
	}
	state, effects := closeModalSaving(state)
	state.Visible = false
	state.SearchFocused = false
	return state, append(effects, EffectHidePanel{})
}

func reduceToggle(state PanelState, cfg PanelConfig) (PanelState, []PanelEffect) {
	if state.Quitting {
		return state, nil
	}
	if !state.Visible {
		return reduceSummon(state)
	}
	if cfg.ReopenCyclesPinboard {
		state, effects := closeModalSaving(state)
		state.SearchFocused = false
		state = showPinboard(state, nextPinboardTab(state.Pinboards, state.ActivePinboardID, 1))
		return state, append(effects, EffectQueryClips{})
	}
	return reduceHide(state)
}

func reduceItemsLoaded(state PanelState, incoming []ClipCardSummary) (PanelState, []PanelEffect) {
	if state.HidesPinboard() {
		incoming = nil
	}
	oldItems := state.Items
	items := cloneSlice(incoming)
	state.Items = items

	if len(items) == 0 {
		state.SelectedIDs = nil
		state.FocusedIndex = -1
		state.AnchorIndex = -1
		return state, nil
	}

	if !state.Visible {
		state.FocusedIndex = 0
		state.AnchorIndex = 0
		state.SelectedIDs = []ClipItemID{items[0].ID}
		return state, nil
	}

	idToIndex := make(map[ClipItemID]int, len(items))
	for i, item := range items {
		idToIndex[item.ID] = i
	}

	kept := make([]ClipItemID, 0, len(state.SelectedIDs))
	seen := make(map[ClipItemID]struct{}, len(state.SelectedIDs))
	for _, id := range state.SelectedIDs {
		if _, exists := idToIndex[id]; !exists {
			continue
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		kept = append(kept, id)
	}

	if len(kept) == 0 {
		state.FocusedIndex = 0
		state.AnchorIndex = 0
		state.SelectedIDs = []ClipItemID{items[0].ID}
		return state, nil
	}

	state.SelectedIDs = kept

	newFocused := -1
	if state.FocusedIndex >= 0 && state.FocusedIndex < len(oldItems) {
		if idx, ok := idToIndex[oldItems[state.FocusedIndex].ID]; ok {
			newFocused = idx
		}
	}
	if newFocused < 0 {
		newFocused = idToIndex[kept[0]]
	}
	state.FocusedIndex = newFocused

	newAnchor := -1
	if state.AnchorIndex >= 0 && state.AnchorIndex < len(oldItems) {
		if idx, ok := idToIndex[oldItems[state.AnchorIndex].ID]; ok {
			newAnchor = idx
		}
	}
	if newAnchor < 0 {
		newAnchor = newFocused
	}
	state.AnchorIndex = newAnchor

	return state, nil
}

func reduceItemsAppended(state PanelState, incoming []ClipCardSummary) (PanelState, []PanelEffect) {
	if len(incoming) == 0 || state.HidesPinboard() {
		return state, nil
	}

	wasEmpty := len(state.Items) == 0
	seen := make(map[ClipItemID]struct{}, len(state.Items)+len(incoming))
	merged := make([]ClipCardSummary, 0, len(state.Items)+len(incoming))
	for _, item := range state.Items {
		seen[item.ID] = struct{}{}
		merged = append(merged, item)
	}

	added := 0
	for _, item := range incoming {
		if _, dup := seen[item.ID]; dup {
			continue
		}
		seen[item.ID] = struct{}{}
		merged = append(merged, item)
		added++
	}
	if added == 0 {
		return state, nil
	}

	state.Items = merged
	if wasEmpty {
		state.FocusedIndex = 0
		state.AnchorIndex = 0
		state.SelectedIDs = []ClipItemID{merged[0].ID}
	}
	return state, nil
}

func reducePinboardsLoaded(state PanelState, incoming []Pinboard) (PanelState, []PanelEffect) {
	state.Pinboards = cloneSlice(incoming)
	if state.ActivePinboardID != nil {
		if _, ok := findPinboard(state.Pinboards, *state.ActivePinboardID); !ok {
			state.ActivePinboardID = nil
			return state, []PanelEffect{EffectQueryClips{}}
		}
	}
	return showPinboard(state, state.ActivePinboardID), nil
}

func reduceEscape(state PanelState) (PanelState, []PanelEffect) {
	if !state.Visible {
		return state, nil
	}
	if state.Modal.Kind == ModalEditing {
		state.Modal.Kind = ModalPreviewing
		state.Modal.DraftText = ""
		state.Modal.DraftTurns = 0
		return state, nil
	}
	if state.Modal.Active() {
		state.Modal = ModalState{}
		return state, nil
	}
	if state.SearchText != "" || state.HasActiveFilters() {
		state.SearchText = ""
		state.SearchFocused = false
		state.FilterOpen = false
		state.FilterKinds = nil
		state.FilterSourceAppIDs = nil
		state.FilterDateRange = DateRangeAny
		return state, []PanelEffect{EffectQueryClips{}}
	}
	state.Visible = false
	state.SearchFocused = false
	state.FilterOpen = false
	return state, []PanelEffect{EffectHidePanel{}}
}

func reduceUpdateModalDraft(state PanelState, a ActionUpdateModalDraft) (PanelState, []PanelEffect) {
	switch state.Modal.Kind {
	case ModalRenaming, ModalCreatingText, ModalEditing:
		state.Modal.DraftText = a.Text
		return state, nil
	case ModalCreatingPinboard, ModalRenamingPinboard:
		state.Modal.DraftText = a.Text
		if a.Color != "" {
			if parsed, err := ParseColorHex(string(a.Color)); err == nil {
				state.Modal.DraftColor = parsed
			}
		}
		return state, nil
	default:
		return state, nil
	}
}

func reduceConfirmModal(state PanelState) (PanelState, []PanelEffect) {
	modal := state.Modal
	switch modal.Kind {
	case ModalRenaming:
		newTitle := strings.TrimSpace(modal.DraftText)
		prevTitle := ""
		itemIdx := -1
		for i, item := range state.Items {
			if item.ID == modal.TargetClipID {
				prevTitle = item.CustomTitle
				itemIdx = i
				break
			}
		}
		state.Modal = ModalState{}
		if modal.TargetClipID == "" || newTitle == prevTitle {
			return state, nil
		}
		state.UndoStack = pushUndo(state.UndoStack, UndoEntry{
			Kind:      UndoRename,
			ClipID:    modal.TargetClipID,
			PrevTitle: prevTitle,
		})
		if itemIdx >= 0 {
			items := cloneSlice(state.Items)
			items[itemIdx].CustomTitle = newTitle
			state.Items = items
		}
		return state, []PanelEffect{EffectRenameItem{
			ItemID:      modal.TargetClipID,
			CustomTitle: newTitle,
		}}

	case ModalCreatingText:
		if strings.TrimSpace(modal.DraftText) == "" {
			return state, nil
		}
		state.Modal = ModalState{}
		return state, []PanelEffect{EffectCreateTextItem{
			Text:       modal.DraftText,
			PinboardID: clonePinboardIDPtr(modal.TargetPinboardID),
		}}

	case ModalEditing:
		if modal.TargetKind == KindImage {
			state.Modal.Kind = ModalPreviewing
			if modal.DraftTurns == 0 {
				return state, nil
			}
			// DraftTurns stays so the preview keeps showing the turned
			// image until ActionPreviewLoaded brings the saved one.
			state.Modal.PreviewStatus = PreviewLoading
			return state, []PanelEffect{EffectRotateImage{
				ItemID:       modal.TargetClipID,
				QuarterTurns: modal.DraftTurns,
			}}
		}
		draft := modal.DraftText
		if strings.TrimSpace(draft) == "" {
			return state, nil
		}
		state.Modal.Kind = ModalPreviewing
		state.Modal.DraftText = ""
		if draft == modal.PreviewText {
			return state, nil
		}
		state.Modal.PreviewText = draft
		state.Items = applyEditedText(state.Items, modal.TargetClipID, draft)
		return state, []PanelEffect{EffectUpdateClipText{
			ItemID: modal.TargetClipID,
			Text:   draft,
		}}

	case ModalConfirmClearHistory:
		state.Modal = ModalState{}
		return state, []PanelEffect{EffectClearHistory{}}

	case ModalConfirmDeletePinboard:
		state.Modal = ModalState{}
		if modal.TargetPinboardID == nil {
			return state, nil
		}
		targetID := *modal.TargetPinboardID
		state.Pinboards = removePinboard(state.Pinboards, targetID)
		effects := []PanelEffect{EffectDeletePinboard{ID: targetID}}
		if state.ActivePinboardID != nil && *state.ActivePinboardID == targetID {
			state.ActivePinboardID = nil
			effects = append(effects, EffectQueryClips{})
		}
		return state, effects

	case ModalCreatingPinboard:
		name := strings.TrimSpace(modal.DraftText)
		if name == "" {
			return state, nil
		}
		color := normalizePinboardColor(modal.DraftColor)
		state.Modal = ModalState{}
		return state, []PanelEffect{EffectCreatePinboard{
			Name:  name,
			Color: color,
		}}

	case ModalRenamingPinboard:
		if modal.TargetPinboardID == nil {
			state.Modal = ModalState{}
			return state, nil
		}
		name := strings.TrimSpace(modal.DraftText)
		if name == "" {
			return state, nil
		}
		color := normalizePinboardColor(modal.DraftColor)
		targetID := *modal.TargetPinboardID
		state.Modal = ModalState{}
		state.Pinboards = updatePinboard(state.Pinboards, targetID, name, color)
		return state, []PanelEffect{EffectRenamePinboard{
			ID:    targetID,
			Name:  name,
			Color: color,
		}}

	default:
		return state, nil
	}
}

func reduceMoveHorizontal(state PanelState, delta int, extend bool, keepSearchFocus bool) (PanelState, []PanelEffect) {
	if len(state.Items) == 0 {
		state.FocusedIndex = -1
		state.AnchorIndex = -1
		state.SelectedIDs = nil
		return state, nil
	}
	cur := effectiveFocus(state)
	next := clampIndex(cur+delta, len(state.Items))
	if !keepSearchFocus {
		state.SearchFocused = false
	}
	if extend {
		anchor := effectiveAnchor(state, cur)
		state.FocusedIndex = next
		state.AnchorIndex = anchor
		state.SelectedIDs = selectRangeOrdered(state.Items, anchor, next)
		return state, nil
	}
	state.FocusedIndex = next
	state.AnchorIndex = next
	state.SelectedIDs = []ClipItemID{state.Items[next].ID}
	return state, nil
}

func reduceMoveAbsolute(state PanelState, target int) (PanelState, []PanelEffect) {
	if len(state.Items) == 0 {
		state.FocusedIndex = -1
		state.AnchorIndex = -1
		state.SelectedIDs = nil
		return state, nil
	}
	idx := clampIndex(target, len(state.Items))
	state.SearchFocused = false
	state.FocusedIndex = idx
	state.AnchorIndex = idx
	state.SelectedIDs = []ClipItemID{state.Items[idx].ID}
	return state, nil
}

func reduceSelectAll(state PanelState) (PanelState, []PanelEffect) {
	if len(state.Items) == 0 {
		state.FocusedIndex = -1
		state.AnchorIndex = -1
		state.SelectedIDs = nil
		return state, nil
	}
	all := make([]ClipItemID, len(state.Items))
	for i, item := range state.Items {
		all[i] = item.ID
	}
	state.SearchFocused = false
	state.SelectedIDs = all
	if state.FocusedIndex < 0 || state.FocusedIndex >= len(state.Items) {
		state.FocusedIndex = 0
	}
	if state.AnchorIndex < 0 || state.AnchorIndex >= len(state.Items) {
		state.AnchorIndex = 0
	}
	return state, nil
}

func reduceSelectIndex(state PanelState, a ActionSelectIndex) (PanelState, []PanelEffect) {
	if a.Index < 0 || a.Index >= len(state.Items) {
		return state, nil
	}
	state.SearchFocused = false
	targetID := state.Items[a.Index].ID

	if a.RangeShift {
		anchor := effectiveAnchor(state, effectiveFocus(state))
		state.FocusedIndex = a.Index
		state.AnchorIndex = anchor
		state.SelectedIDs = selectRangeOrdered(state.Items, anchor, a.Index)
		return state, nil
	}

	if a.ToggleMod {
		state.FocusedIndex = a.Index
		state.AnchorIndex = a.Index
		state.SelectedIDs = toggleSliceItem(state.SelectedIDs, targetID)
		return state, nil
	}

	state.FocusedIndex = a.Index
	state.AnchorIndex = a.Index
	state.SelectedIDs = []ClipItemID{targetID}
	return state, nil
}

func reduceSelectPinboard(state PanelState, id *PinboardID) (PanelState, []PanelEffect) {
	if id == nil {
		if state.ActivePinboardID == nil {
			return state, nil
		}
		state.ActivePinboardID = nil
		return state, []PanelEffect{EffectQueryClips{}}
	}
	if _, ok := findPinboard(state.Pinboards, *id); !ok {
		return state, nil
	}
	var effects []PanelEffect
	if state.ActivePinboardID == nil || *state.ActivePinboardID != *id {
		state = showPinboard(state, clonePinboardIDPtr(id))
		effects = append(effects, EffectQueryClips{})
	}
	if state.HidesPinboard() {
		effects = append(effects, EffectAuthenticate{})
	}
	return state, effects
}

func reduceStepPinboard(state PanelState, delta int) (PanelState, []PanelEffect) {
	if len(state.Pinboards) == 0 && state.ActivePinboardID == nil {
		return state, nil
	}
	next := nextPinboardTab(state.Pinboards, state.ActivePinboardID, delta)
	if equalPinboardIDPtr(state.ActivePinboardID, next) {
		return state, nil
	}
	state = showPinboard(state, next)
	return state, []PanelEffect{EffectQueryClips{}}
}

func reduceClearSearchAndFilters(state PanelState) (PanelState, []PanelEffect) {
	hadQueryChange := state.SearchText != "" || state.HasActiveFilters()
	if !hadQueryChange && !state.FilterOpen && !state.SearchFocused {
		return state, nil
	}
	state.SearchText = ""
	state.SearchFocused = false
	state.FilterOpen = false
	state.FilterKinds = nil
	state.FilterSourceAppIDs = nil
	state.FilterDateRange = DateRangeAny
	if !hadQueryChange {
		return state, nil
	}
	return state, []PanelEffect{EffectQueryClips{}}
}

func reducePasteSelected(state PanelState, cfg PanelConfig, plainTextMod bool, copyOnly bool) (PanelState, []PanelEffect) {
	ids := resolveSelectedIDs(state)
	if len(ids) == 0 {
		return state, nil
	}
	plainText := false
	if !copyOnly {
		plainText = cfg.AlwaysPastePlainText != plainTextMod
	}
	state.Visible = false
	state.SearchFocused = false
	return state, []PanelEffect{
		EffectPaste{
			ItemIDs:   ids,
			PlainText: plainText,
			CopyOnly:  copyOnly,
		},
		EffectHidePanel{},
	}
}

func reduceQuickPaste(state PanelState, cfg PanelConfig, slot int, plainTextMod bool) (PanelState, []PanelEffect) {
	if slot < quickPasteMinSlot || slot > quickPasteMaxSlot {
		return state, nil
	}
	idx := slot - 1
	if idx >= len(state.Items) {
		return state, nil
	}
	itemID := state.Items[idx].ID
	plainText := cfg.AlwaysPastePlainText != plainTextMod
	state.FocusedIndex = idx
	state.AnchorIndex = idx
	state.SelectedIDs = []ClipItemID{itemID}
	state.Visible = false
	state.SearchFocused = false
	return state, []PanelEffect{
		EffectPaste{
			ItemIDs:   []ClipItemID{itemID},
			PlainText: plainText,
			CopyOnly:  false,
		},
		EffectHidePanel{},
	}
}

func reduceOpenSelected(state PanelState) (PanelState, []PanelEffect) {
	item, ok := targetClipItem(state, "")
	if !ok {
		return state, nil
	}
	if item.Kind != KindLink && item.Kind != KindFile {
		return state, nil
	}
	return state, []PanelEffect{EffectOpenItem{ItemID: item.ID}}
}

func reduceShareSelected(state PanelState, service string) (PanelState, []PanelEffect) {
	ids := resolveSelectedIDs(state)
	if len(ids) == 0 || service == "" {
		return state, nil
	}
	state.Visible = false
	state.SearchFocused = false
	return state, []PanelEffect{
		EffectHidePanel{},
		EffectShareItems{ItemIDs: ids, Service: service},
	}
}

func reduceDeleteSelected(state PanelState) (PanelState, []PanelEffect) {
	ids := resolveSelectedIDs(state)
	if len(ids) == 0 {
		return state, nil
	}
	state.UndoStack = pushUndo(state.UndoStack, UndoEntry{
		Kind:    UndoDelete,
		ClipIDs: cloneSlice(ids),
	})

	deleteSet := make(map[ClipItemID]struct{}, len(ids))
	for _, id := range ids {
		deleteSet[id] = struct{}{}
	}
	remaining := make([]ClipCardSummary, 0, len(state.Items))
	for _, item := range state.Items {
		if _, removed := deleteSet[item.ID]; !removed {
			remaining = append(remaining, item)
		}
	}
	state.Items = remaining
	if len(remaining) == 0 {
		state.FocusedIndex = -1
		state.AnchorIndex = -1
		state.SelectedIDs = nil
	} else {
		nextFocus := clampIndex(max(0, state.FocusedIndex), len(remaining))
		state.FocusedIndex = nextFocus
		state.AnchorIndex = nextFocus
		state.SelectedIDs = []ClipItemID{remaining[nextFocus].ID}
	}
	return state, []PanelEffect{EffectSoftDeleteItems{ItemIDs: ids}}
}

func reduceUndo(state PanelState) (PanelState, []PanelEffect) {
	if len(state.UndoStack) == 0 {
		return state, nil
	}
	last := len(state.UndoStack) - 1
	entry := state.UndoStack[last]
	state.UndoStack = cloneSlice(state.UndoStack[:last])

	switch entry.Kind {
	case UndoDelete:
		return state, []PanelEffect{EffectRestoreItems{ItemIDs: cloneSlice(entry.ClipIDs)}}
	case UndoRename:
		for i, item := range state.Items {
			if item.ID == entry.ClipID {
				items := cloneSlice(state.Items)
				items[i].CustomTitle = entry.PrevTitle
				state.Items = items
				break
			}
		}
		return state, []PanelEffect{EffectRenameItem{
			ItemID:      entry.ClipID,
			CustomTitle: entry.PrevTitle,
		}}
	default:
		return state, nil
	}
}

func reduceBeginRename(state PanelState, explicitID ClipItemID) (PanelState, []PanelEffect) {
	item, ok := targetClipItem(state, explicitID)
	if !ok {
		return state, nil
	}
	state.Modal = ModalState{
		Kind:         ModalRenaming,
		TargetClipID: item.ID,
		DraftText:    item.CustomTitle,
	}
	state.SearchFocused = false
	return state, nil
}

func reduceBeginPreview(state PanelState, a ActionBeginPreview) (PanelState, []PanelEffect) {
	item, ok := targetClipItem(state, a.ClipID)
	if !ok || (a.Edit && !item.Kind.Editable()) {
		return state, nil
	}
	state.Modal = ModalState{
		Kind:           ModalPreviewing,
		TargetClipID:   item.ID,
		TargetKind:     item.Kind,
		EditWhenLoaded: a.Edit,
	}
	state.SearchFocused = false
	return state, []PanelEffect{EffectLoadPreview{ItemID: item.ID}}
}

func reducePreviewLoaded(state PanelState, a ActionPreviewLoaded) (PanelState, []PanelEffect) {
	if state.Modal.Kind != ModalPreviewing || state.Modal.TargetClipID != a.ItemID {
		return state, nil
	}
	state.Modal.PreviewText = a.Text
	state.Modal.PreviewImagePath = a.ImagePath
	state.Modal.PreviewStatus = PreviewReady
	state.Modal.DraftTurns = 0
	if state.Modal.EditWhenLoaded {
		state.Modal.EditWhenLoaded = false
		return reduceBeginEdit(state)
	}
	return state, nil
}

func reduceStepPreview(state PanelState, delta int) (PanelState, []PanelEffect) {
	if state.Modal.Kind != ModalPreviewing || len(state.Items) == 0 || delta == 0 {
		return state, nil
	}
	next := clampIndex(effectiveFocus(state)+delta, len(state.Items))
	item := state.Items[next]
	if item.ID == state.Modal.TargetClipID {
		return state, nil
	}
	state.FocusedIndex = next
	state.AnchorIndex = next
	state.SelectedIDs = []ClipItemID{item.ID}
	state.Modal = ModalState{
		Kind:         ModalPreviewing,
		TargetClipID: item.ID,
		TargetKind:   item.Kind,
	}
	return state, []PanelEffect{EffectLoadPreview{ItemID: item.ID}}
}

func reduceBeginEdit(state PanelState) (PanelState, []PanelEffect) {
	if !state.Modal.CanEdit() {
		return state, nil
	}
	state.Modal.Kind = ModalEditing
	state.Modal.DraftText = state.Modal.PreviewText
	return state, nil
}

// closeModalSaving dismisses any modal. Leaving ModalEditing by any route
// other than an explicit discard (Escape or Cancel) keeps a changed,
// non-blank draft, because AppKit's popovers cannot refuse an outside click
// without breaking outside-click dismissal for good.
func closeModalSaving(state PanelState) (PanelState, []PanelEffect) {
	modal := state.Modal
	state.Modal = ModalState{}
	if modal.Kind != ModalEditing {
		return state, nil
	}
	if modal.TargetKind == KindImage {
		if modal.DraftTurns == 0 {
			return state, nil
		}
		return state, []PanelEffect{EffectRotateImage{
			ItemID:       modal.TargetClipID,
			QuarterTurns: modal.DraftTurns,
		}}
	}
	draft := modal.DraftText
	if strings.TrimSpace(draft) == "" || draft == modal.PreviewText {
		return state, nil
	}
	state.Items = applyEditedText(state.Items, modal.TargetClipID, draft)
	return state, []PanelEffect{EffectUpdateClipText{
		ItemID: modal.TargetClipID,
		Text:   draft,
	}}
}

func applyEditedText(items []ClipCardSummary, id ClipItemID, text string) []ClipCardSummary {
	idx := slices.IndexFunc(items, func(item ClipCardSummary) bool { return item.ID == id })
	if idx < 0 {
		return items
	}
	stats := CountTextStats(text)
	out := cloneSlice(items)
	out[idx].PreviewText = TruncatePreview(text, PreviewMaxRunes)
	if out[idx].Metadata.Text != nil {
		out[idx].Metadata.Text = &TextMeta{CharCount: stats.Chars, LineCount: stats.Lines}
	}
	if out[idx].Metadata.RichText != nil {
		rich := *out[idx].Metadata.RichText
		rich.CharCount = stats.Chars
		rich.LineCount = stats.Lines
		out[idx].Metadata.RichText = &rich
	}
	return out
}

func containsClipItem(items []ClipCardSummary, id ClipItemID) bool {
	return slices.ContainsFunc(items, func(item ClipCardSummary) bool { return item.ID == id })
}

func reducePinItems(state PanelState, a ActionPinItemsToPinboard) (PanelState, []PanelEffect) {
	target, ok := findPinboard(state.Pinboards, a.PinboardID)
	if !ok {
		return state, nil
	}
	ids := dedupeClipItemIDs(a.ItemIDs)
	if len(ids) == 0 {
		ids = resolveSelectedIDs(state)
	}
	if len(ids) == 0 {
		return state, nil
	}
	if target.Locked && !state.InLockedPinboard() {
		id := target.ID
		state.Modal = ModalState{
			Kind:             ModalPinToLocked,
			TargetPinboardID: &id,
			TargetName:       target.Name,
			ClipIDs:          ids,
		}
		state.SearchFocused = false
		return state, nil
	}
	return state, []PanelEffect{EffectPinItems{
		PinboardID: a.PinboardID,
		ItemIDs:    ids,
	}}
}

func reduceReorderPinboards(state PanelState, ordered []PinboardID) (PanelState, []PanelEffect) {
	ids := dedupePinboardIDs(ordered)
	if len(ids) == 0 {
		return state, nil
	}
	if len(state.Pinboards) > 0 {
		byID := make(map[PinboardID]Pinboard, len(state.Pinboards))
		for _, pb := range state.Pinboards {
			byID[pb.ID] = pb
		}
		reordered := make([]Pinboard, 0, len(state.Pinboards))
		seen := make(map[PinboardID]struct{}, len(ids))
		for _, id := range ids {
			pb, ok := byID[id]
			if !ok {
				return state, nil
			}
			pb.SortOrder = len(reordered)
			reordered = append(reordered, pb)
			seen[id] = struct{}{}
		}
		for _, pb := range state.Pinboards {
			if _, ok := seen[pb.ID]; !ok {
				pb.SortOrder = len(reordered)
				reordered = append(reordered, pb)
			}
		}
		state.Pinboards = reordered
	}
	return state, []PanelEffect{EffectReorderPinboards{OrderedIDs: ids}}
}

func effectiveFocus(state PanelState) int {
	if state.FocusedIndex >= 0 && state.FocusedIndex < len(state.Items) {
		return state.FocusedIndex
	}
	return 0
}

func effectiveAnchor(state PanelState, fallback int) int {
	if state.AnchorIndex >= 0 && state.AnchorIndex < len(state.Items) {
		return state.AnchorIndex
	}
	return fallback
}

func clampIndex(idx int, n int) int {
	if n <= 0 {
		return -1
	}
	if idx < 0 {
		return 0
	}
	if idx >= n {
		return n - 1
	}
	return idx
}

func selectRangeOrdered(items []ClipCardSummary, anchor int, focus int) []ClipItemID {
	if len(items) == 0 {
		return nil
	}
	anchor = clampIndex(anchor, len(items))
	focus = clampIndex(focus, len(items))
	if anchor <= focus {
		out := make([]ClipItemID, 0, focus-anchor+1)
		for i := anchor; i <= focus; i++ {
			out = append(out, items[i].ID)
		}
		return out
	}
	out := make([]ClipItemID, 0, anchor-focus+1)
	for i := anchor; i >= focus; i-- {
		out = append(out, items[i].ID)
	}
	return out
}

func resolveSelectedIDs(state PanelState) []ClipItemID {
	if len(state.SelectedIDs) > 0 {
		return cloneSlice(state.SelectedIDs)
	}
	if state.FocusedIndex >= 0 && state.FocusedIndex < len(state.Items) {
		return []ClipItemID{state.Items[state.FocusedIndex].ID}
	}
	return nil
}

func targetClipItem(state PanelState, explicitID ClipItemID) (ClipCardSummary, bool) {
	if explicitID != "" {
		for _, item := range state.Items {
			if item.ID == explicitID {
				return item, true
			}
		}
		return ClipCardSummary{}, false
	}
	if state.FocusedIndex >= 0 && state.FocusedIndex < len(state.Items) {
		focused := state.Items[state.FocusedIndex]
		if len(state.SelectedIDs) == 0 || state.IsSelected(focused.ID) {
			return focused, true
		}
	}
	if len(state.SelectedIDs) > 0 {
		firstID := state.SelectedIDs[0]
		for _, item := range state.Items {
			if item.ID == firstID {
				return item, true
			}
		}
	}
	return ClipCardSummary{}, false
}

func nextPinboardTab(pinboards []Pinboard, current *PinboardID, delta int) *PinboardID {
	total := len(pinboards) + 1
	curIdx := 0
	if current != nil {
		found := false
		for i, pb := range pinboards {
			if pb.ID == *current {
				curIdx = i + 1
				found = true
				break
			}
		}
		if !found {
			return nil
		}
	}
	nextIdx := (curIdx + delta%total + total) % total
	if nextIdx == 0 {
		return nil
	}
	id := pinboards[nextIdx-1].ID
	return &id
}

func findPinboard(pinboards []Pinboard, id PinboardID) (Pinboard, bool) {
	for _, pb := range pinboards {
		if pb.ID == id {
			return pb, true
		}
	}
	return Pinboard{}, false
}

func removePinboard(pinboards []Pinboard, id PinboardID) []Pinboard {
	out := make([]Pinboard, 0, len(pinboards))
	for _, pb := range pinboards {
		if pb.ID != id {
			out = append(out, pb)
		}
	}
	return out
}

func updatePinboard(pinboards []Pinboard, id PinboardID, name string, color ColorHex) []Pinboard {
	out := cloneSlice(pinboards)
	for i := range out {
		if out[i].ID == id {
			out[i].Name = name
			out[i].ColorHex = color
			break
		}
	}
	return out
}

func normalizePinboardColor(raw ColorHex) ColorHex {
	parsed, err := ParseColorHex(string(raw))
	if err != nil {
		return DefaultPinboardColor
	}
	return parsed
}

func pushUndo(stack []UndoEntry, entry UndoEntry) []UndoEntry {
	start := 0
	if len(stack) >= MaxUndoEntries {
		start = len(stack) - (MaxUndoEntries - 1)
	}
	next := make([]UndoEntry, len(stack)-start+1)
	copy(next, stack[start:])
	next[len(next)-1] = entry
	return next
}

func toggleSliceItem[T comparable](items []T, target T) []T {
	idx := slices.Index(items, target)
	if idx >= 0 {
		out := make([]T, 0, len(items)-1)
		out = append(out, items[:idx]...)
		out = append(out, items[idx+1:]...)
		if len(out) == 0 {
			return nil
		}
		return out
	}
	out := make([]T, len(items)+1)
	copy(out, items)
	out[len(items)] = target
	return out
}

func dedupeClipItemIDs(ids []ClipItemID) []ClipItemID {
	seen := make(map[ClipItemID]struct{}, len(ids))
	out := make([]ClipItemID, 0, len(ids))
	for _, id := range ids {
		if id == "" {
			continue
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out
}

func dedupePinboardIDs(ids []PinboardID) []PinboardID {
	seen := make(map[PinboardID]struct{}, len(ids))
	out := make([]PinboardID, 0, len(ids))
	for _, id := range ids {
		if id == "" {
			continue
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out
}

func cloneSlice[T any](in []T) []T {
	if len(in) == 0 {
		return nil
	}
	out := make([]T, len(in))
	copy(out, in)
	return out
}

func clonePinboardIDPtr(id *PinboardID) *PinboardID {
	if id == nil {
		return nil
	}
	cp := *id
	return &cp
}

func equalPinboardIDPtr(a, b *PinboardID) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

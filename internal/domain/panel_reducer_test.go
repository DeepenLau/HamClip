package domain

import (
	"reflect"
	"testing"
	"time"
)

func makeTestItems() []ClipCardSummary {
	return []ClipCardSummary{
		{ID: "clip-1", Kind: KindText, CustomTitle: "First Note", PreviewText: "hello"},
		{ID: "clip-2", Kind: KindRichText, CustomTitle: "", PreviewText: "formatted"},
		{ID: "clip-3", Kind: KindLink, CustomTitle: "Docs", PreviewText: "https://example.com"},
		{ID: "clip-4", Kind: KindImage, CustomTitle: "", PreviewText: "image"},
		{ID: "clip-5", Kind: KindFile, CustomTitle: "Report", PreviewText: "/tmp/report.pdf"},
		{ID: "clip-6", Kind: KindColor, CustomTitle: "", PreviewText: "#1F6FEB"},
	}
}

func makeTestPinboards() []Pinboard {
	return []Pinboard{
		{ID: "pb-1", Name: "Snippets", ColorHex: "#1F6FEB", SortOrder: 0},
		{ID: "pb-2", Name: "Prompts", ColorHex: "#10B981", SortOrder: 1},
	}
}

func visibleBrowsingState() PanelState {
	s := NewPanelState()
	s.Visible = true
	s, _ = ReducePanel(s, ActionPinboardsLoaded{Pinboards: makeTestPinboards()}, PanelConfig{}, 1000)
	s, _ = ReducePanel(s, ActionItemsLoaded{Items: makeTestItems()}, PanelConfig{}, 1000)
	return s
}

func ptrPinboardID(id PinboardID) *PinboardID {
	return &id
}

func TestDateRangeFilterTimeBounds(t *testing.T) {
	now := time.Date(2026, time.December, 22, 15, 30, 45, 0, time.Local)
	nowMs := now.UnixMilli()
	midnightMs := time.Date(2026, time.December, 22, 0, 0, 0, 0, time.Local).UnixMilli()

	t.Run("any returns nil bounds", func(t *testing.T) {
		from, to := DateRangeAny.TimeBounds(nowMs)
		if from != nil || to != nil {
			t.Fatalf("DateRangeAny.TimeBounds = (%v, %v), want (nil, nil)", from, to)
		}
	})

	t.Run("today starts at local midnight and ends at nowMs", func(t *testing.T) {
		from, to := DateRangeToday.TimeBounds(nowMs)
		if from == nil || to == nil {
			t.Fatalf("DateRangeToday.TimeBounds returned nil bound: (%v, %v)", from, to)
		}
		if *from != midnightMs || *to != nowMs {
			t.Fatalf("DateRangeToday.TimeBounds = (%d, %d), want (%d, %d)", *from, *to, midnightMs, nowMs)
		}
	})

	t.Run("7 days spans exactly 7*24h ending at nowMs", func(t *testing.T) {
		from, to := DateRange7Days.TimeBounds(nowMs)
		wantFrom := nowMs - 7*24*60*60*1000
		if from == nil || to == nil || *from != wantFrom || *to != nowMs {
			t.Fatalf("DateRange7Days.TimeBounds = (%v, %v), want (%d, %d)", from, to, wantFrom, nowMs)
		}
	})

	t.Run("30 days spans exactly 30*24h ending at nowMs", func(t *testing.T) {
		from, to := DateRange30Days.TimeBounds(nowMs)
		wantFrom := nowMs - 30*24*60*60*1000
		if from == nil || to == nil || *from != wantFrom || *to != nowMs {
			t.Fatalf("DateRange30Days.TimeBounds = (%v, %v), want (%d, %d)", from, to, wantFrom, nowMs)
		}
	})

	t.Run("unknown value returns nil bounds and invalid", func(t *testing.T) {
		invalid := DateRangeFilter("999d")
		if invalid.Valid() {
			t.Fatalf("expected %q to be invalid", invalid)
		}
		from, to := invalid.TimeBounds(nowMs)
		if from != nil || to != nil {
			t.Fatalf("unknown.TimeBounds = (%v, %v), want (nil, nil)", from, to)
		}
	})
}

func TestPanelStateBuildSearchQuery(t *testing.T) {
	nowMs := time.Date(2026, time.December, 22, 12, 0, 0, 0, time.UTC).UnixMilli()

	t.Run("history browse without search or filters sets OnlyHistory true", func(t *testing.T) {
		s := NewPanelState()
		q := s.BuildSearchQuery(nowMs, 200, 0)
		if q.RawText != "" || !q.Filters.OnlyHistory || q.Filters.PinboardID != nil {
			t.Fatalf("query = %+v, want OnlyHistory=true PinboardID=nil", q)
		}
		if q.Filters.Limit != 200 || q.Filters.Offset != 0 {
			t.Fatalf("pagination = (%d, %d), want (200, 0)", q.Filters.Limit, q.Filters.Offset)
		}
	})

	t.Run("whitespace-only search without filters keeps OnlyHistory true", func(t *testing.T) {
		s := NewPanelState()
		s.SearchText = "   \t "
		q := s.BuildSearchQuery(nowMs, 50, 10)
		if !q.Filters.OnlyHistory {
			t.Fatalf("expected OnlyHistory=true for whitespace-only search, got %+v", q)
		}
	})

	t.Run("searching from history sets OnlyHistory false so pinboards are included", func(t *testing.T) {
		s := NewPanelState()
		s.SearchText = "sqlite"
		q := s.BuildSearchQuery(nowMs, 200, 0)
		if q.Filters.OnlyHistory {
			t.Fatalf("expected OnlyHistory=false when searching, got %+v", q)
		}
		if q.RawText != "sqlite" || q.Filters.PinboardID != nil {
			t.Fatalf("query = %+v, want RawText=sqlite PinboardID=nil", q)
		}
	})

	t.Run("filtering from history without search text sets OnlyHistory false", func(t *testing.T) {
		s := NewPanelState()
		s.FilterKinds = []ClipKind{KindLink, KindFile}
		s.FilterSourceAppIDs = []AppID{"com.apple.Safari"}
		s.FilterDateRange = DateRange7Days
		if !s.HasActiveFilters() {
			t.Fatal("expected HasActiveFilters() == true")
		}
		q := s.BuildSearchQuery(nowMs, 100, 20)
		if q.Filters.OnlyHistory {
			t.Fatalf("expected OnlyHistory=false when filters are active")
		}
		if !reflect.DeepEqual(q.Filters.Kinds, []ClipKind{KindLink, KindFile}) {
			t.Fatalf("Kinds = %v, want [link file]", q.Filters.Kinds)
		}
		if !reflect.DeepEqual(q.Filters.SourceAppIDs, []AppID{"com.apple.Safari"}) {
			t.Fatalf("SourceAppIDs = %v, want [com.apple.Safari]", q.Filters.SourceAppIDs)
		}
		if q.Filters.FromMs == nil || q.Filters.ToMs == nil || *q.Filters.ToMs != nowMs {
			t.Fatalf("date bounds = (%v, %v), want non-nil ending at %d", q.Filters.FromMs, q.Filters.ToMs, nowMs)
		}
	})

	t.Run("active pinboard sets PinboardID and OnlyHistory false", func(t *testing.T) {
		s := NewPanelState()
		s.ActivePinboardID = ptrPinboardID("pb-1")
		q := s.BuildSearchQuery(nowMs, 200, 0)
		if q.Filters.OnlyHistory {
			t.Fatal("expected OnlyHistory=false when viewing a pinboard")
		}
		if q.Filters.PinboardID == nil || *q.Filters.PinboardID != "pb-1" {
			t.Fatalf("PinboardID = %v, want pb-1", q.Filters.PinboardID)
		}
	})
}

func TestPanelLifecycleAndReopenCyclesPinboard(t *testing.T) {
	t.Run("summon and hide lifecycle", func(t *testing.T) {
		s := NewPanelState()
		s, eff := ReducePanel(s, ActionHide{}, PanelConfig{}, 1000)
		if s.Visible || len(eff) != 0 {
			t.Fatalf("hide while hidden = (%v, %v), want hidden + no effects", s.Visible, eff)
		}

		s, eff = ReducePanel(s, ActionSummon{}, PanelConfig{}, 1000)
		if !s.Visible {
			t.Fatal("expected visible after summon")
		}
		want := []PanelEffect{EffectShowPanel{}, EffectQueryClips{}}
		if !reflect.DeepEqual(eff, want) {
			t.Fatalf("summon effects = %#v, want %#v", eff, want)
		}

		s, eff = ReducePanel(s, ActionHide{}, PanelConfig{}, 1000)
		if s.Visible {
			t.Fatal("expected hidden after hide")
		}
		if !reflect.DeepEqual(eff, []PanelEffect{EffectHidePanel{}}) {
			t.Fatalf("hide effects = %#v, want [EffectHidePanel]", eff)
		}
	})

	t.Run("toggle hides when ReopenCyclesPinboard is false", func(t *testing.T) {
		cfg := PanelConfig{ReopenCyclesPinboard: false}
		s := NewPanelState()

		s, eff := ReducePanel(s, ActionToggle{}, cfg, 1000)
		if !s.Visible || !reflect.DeepEqual(eff, []PanelEffect{EffectShowPanel{}, EffectQueryClips{}}) {
			t.Fatalf("first toggle = (%v, %#v)", s.Visible, eff)
		}

		s, eff = ReducePanel(s, ActionToggle{}, cfg, 1000)
		if s.Visible || !reflect.DeepEqual(eff, []PanelEffect{EffectHidePanel{}}) {
			t.Fatalf("second toggle = (%v, %#v)", s.Visible, eff)
		}
	})

	t.Run("toggle cycles History -> PB1 -> PB2 -> History when ReopenCyclesPinboard is true", func(t *testing.T) {
		cfg := PanelConfig{ReopenCyclesPinboard: true}
		s := visibleBrowsingState()
		if s.ActivePinboardID != nil {
			t.Fatalf("initial ActivePinboardID = %v, want nil", s.ActivePinboardID)
		}

		s, eff := ReducePanel(s, ActionToggle{}, cfg, 1000)
		if !s.Visible || s.ActivePinboardID == nil || *s.ActivePinboardID != "pb-1" {
			t.Fatalf("after 1st cycle: visible=%v pb=%v, want pb-1", s.Visible, s.ActivePinboardID)
		}
		if !reflect.DeepEqual(eff, []PanelEffect{EffectQueryClips{}}) {
			t.Fatalf("1st cycle effects = %#v, want [EffectQueryClips]", eff)
		}

		s, eff = ReducePanel(s, ActionToggle{}, cfg, 1000)
		if !s.Visible || s.ActivePinboardID == nil || *s.ActivePinboardID != "pb-2" {
			t.Fatalf("after 2nd cycle: visible=%v pb=%v, want pb-2", s.Visible, s.ActivePinboardID)
		}
		if !reflect.DeepEqual(eff, []PanelEffect{EffectQueryClips{}}) {
			t.Fatalf("2nd cycle effects = %#v, want [EffectQueryClips]", eff)
		}

		s, eff = ReducePanel(s, ActionToggle{}, cfg, 1000)
		if !s.Visible || s.ActivePinboardID != nil {
			t.Fatalf("after 3rd cycle: visible=%v pb=%v, want nil (History)", s.Visible, s.ActivePinboardID)
		}
		if !reflect.DeepEqual(eff, []PanelEffect{EffectQueryClips{}}) {
			t.Fatalf("3rd cycle effects = %#v, want [EffectQueryClips]", eff)
		}
	})

	t.Run("window close prevents close until BeforeQuit and restores after QuitCanceled", func(t *testing.T) {
		s := visibleBrowsingState()

		s, eff := ReducePanel(s, ActionWindowCloseRequested{}, PanelConfig{}, 1000)
		if s.Visible || !reflect.DeepEqual(eff, []PanelEffect{EffectHidePanel{}}) {
			t.Fatalf("close while running = (%v, %#v), want hidden + EffectHidePanel", s.Visible, eff)
		}

		s, eff = ReducePanel(s, ActionBeforeQuit{}, PanelConfig{}, 1000)
		if !s.Quitting || len(eff) != 0 {
			t.Fatalf("before quit = (%v, %#v)", s.Quitting, eff)
		}

		s, eff = ReducePanel(s, ActionSummon{}, PanelConfig{}, 1000)
		if s.Visible || len(eff) != 0 {
			t.Fatalf("summon while quitting = (%v, %#v), want no-op", s.Visible, eff)
		}

		s, eff = ReducePanel(s, ActionToggle{}, PanelConfig{}, 1000)
		if s.Visible || len(eff) != 0 {
			t.Fatalf("toggle while quitting = (%v, %#v), want no-op", s.Visible, eff)
		}

		s, eff = ReducePanel(s, ActionWindowCloseRequested{}, PanelConfig{}, 1000)
		if !reflect.DeepEqual(eff, []PanelEffect{EffectAllowClose{}}) {
			t.Fatalf("close while quitting = %#v, want [EffectAllowClose]", eff)
		}

		s, eff = ReducePanel(s, ActionQuitCanceled{}, PanelConfig{}, 1000)
		if s.Quitting || len(eff) != 0 {
			t.Fatalf("quit canceled = (%v, %#v)", s.Quitting, eff)
		}

		s, eff = ReducePanel(s, ActionWindowCloseRequested{}, PanelConfig{}, 1000)
		if !reflect.DeepEqual(eff, []PanelEffect{EffectHidePanel{}}) {
			t.Fatalf("close after cancel = %#v, want [EffectHidePanel]", eff)
		}
	})

	t.Run("paused and notice state updates", func(t *testing.T) {
		s := visibleBrowsingState()
		s, eff := ReducePanel(s, ActionSetPaused{Paused: true}, PanelConfig{}, 1000)
		if !s.Paused || len(eff) != 0 {
			t.Fatalf("set paused = (%v, %#v)", s.Paused, eff)
		}
		s, eff = ReducePanel(s, ActionSetNotice{Text: "Grant Accessibility", ShowAccessibilityCTA: true}, PanelConfig{}, 1000)
		if s.Notice != "Grant Accessibility" || !s.ShowAccessibilityCTA || len(eff) != 0 {
			t.Fatalf("set notice = (%q, %v, %#v)", s.Notice, s.ShowAccessibilityCTA, eff)
		}
	})
}

func TestAskToPasteBringsThePanelBack(t *testing.T) {
	s := visibleBrowsingState()
	s, _ = ReducePanel(s, ActionPasteSelected{}, PanelConfig{}, 1000)
	if s.Visible {
		t.Fatal("a paste leaves the panel open")
	}
	s, eff := ReducePanel(s, ActionAskToPaste{Text: "allow?"}, PanelConfig{}, 1000)
	if !s.Visible || s.Notice != "allow?" || !s.ShowAccessibilityCTA || !reflect.DeepEqual(eff, []PanelEffect{EffectShowPanel{}}) {
		t.Fatalf("asking = (%v, %q, %v, %#v)", s.Visible, s.Notice, s.ShowAccessibilityCTA, eff)
	}
	if _, eff = ReducePanel(s, ActionHide{}, PanelConfig{}, 1000); len(eff) != 1 {
		t.Fatalf("hiding after the question = %#v", eff)
	}
}

func TestLayeredEscape(t *testing.T) {
	s := visibleBrowsingState()
	s, _ = ReducePanel(s, ActionSetSearchText{Text: "hello"}, PanelConfig{}, 1000)
	s, _ = ReducePanel(s, ActionToggleFilterBar{}, PanelConfig{}, 1000)
	s, _ = ReducePanel(s, ActionToggleKindFilter{Kind: KindText}, PanelConfig{}, 1000)
	s, _ = ReducePanel(s, ActionSetDateRangeFilter{Range: DateRangeToday}, PanelConfig{}, 1000)
	s, _ = ReducePanel(s, ActionBeginCreateText{}, PanelConfig{}, 1000)

	if !s.Modal.Active() || s.SearchText != "hello" || !s.HasActiveFilters() {
		t.Fatalf("precondition failed: modal=%v search=%q filters=%v", s.Modal.Kind, s.SearchText, s.HasActiveFilters())
	}

	s, eff := ReducePanel(s, ActionEscape{}, PanelConfig{}, 1000)
	if s.Modal.Active() || !s.Visible {
		t.Fatalf("1st Esc: modal=%v visible=%v, want ModalNone + visible", s.Modal.Kind, s.Visible)
	}
	if s.SearchText != "hello" || !s.HasActiveFilters() {
		t.Fatalf("1st Esc should preserve search/filters, got search=%q filters=%v", s.SearchText, s.HasActiveFilters())
	}
	if len(eff) != 0 {
		t.Fatalf("1st Esc effects = %#v, want none", eff)
	}

	s, eff = ReducePanel(s, ActionEscape{}, PanelConfig{}, 1000)
	if !s.Visible {
		t.Fatal("2nd Esc should stay visible")
	}
	if s.SearchText != "" || s.HasActiveFilters() || s.FilterOpen || s.SearchFocused {
		t.Fatalf("2nd Esc did not clear search/filters: search=%q filters=%v open=%v focused=%v",
			s.SearchText, s.HasActiveFilters(), s.FilterOpen, s.SearchFocused)
	}
	if !reflect.DeepEqual(eff, []PanelEffect{EffectQueryClips{}}) {
		t.Fatalf("2nd Esc effects = %#v, want [EffectQueryClips]", eff)
	}

	s, eff = ReducePanel(s, ActionEscape{}, PanelConfig{}, 1000)
	if s.Visible {
		t.Fatal("3rd Esc should hide panel")
	}
	if !reflect.DeepEqual(eff, []PanelEffect{EffectHidePanel{}}) {
		t.Fatalf("3rd Esc effects = %#v, want [EffectHidePanel]", eff)
	}

	s, eff = ReducePanel(s, ActionEscape{}, PanelConfig{}, 1000)
	if s.Visible || len(eff) != 0 {
		t.Fatalf("Esc while hidden = (%v, %#v), want no-op", s.Visible, eff)
	}
}

func TestModalMutualExclusionAndInputBlocking(t *testing.T) {
	s := visibleBrowsingState()
	s, _ = ReducePanel(s, ActionBeginRename{}, PanelConfig{}, 1000)
	if s.Modal.Kind != ModalRenaming || s.Modal.TargetClipID != "clip-1" || s.Modal.DraftText != "First Note" {
		t.Fatalf("unexpected rename modal = %+v", s.Modal)
	}

	blockedActions := []PanelAction{
		ActionMoveRight{Extend: false},
		ActionMoveLeft{Extend: true},
		ActionMoveFirst{},
		ActionMoveLast{},
		ActionSelectAll{},
		ActionSelectIndex{Index: 3},
		ActionSelectPinboard{ID: ptrPinboardID("pb-1")},
		ActionNextPinboard{},
		ActionPrevPinboard{},
		ActionFocusSearch{},
		ActionToggleSearchFocus{},
		ActionSetSearchText{Text: "blocked"},
		ActionToggleFilterBar{},
		ActionToggleKindFilter{Kind: KindText},
		ActionToggleSourceAppFilter{AppID: "com.apple.Safari"},
		ActionSetDateRangeFilter{Range: DateRange7Days},
		ActionClearSearchAndFilters{},
		ActionPasteSelected{PlainTextModifier: false},
		ActionQuickPaste{Slot: 1},
		ActionCopySelected{},
		ActionOpenSelected{},
		ActionDeleteSelected{},
		ActionUndo{},
		ActionBeginCreateText{},
		ActionBeginClearHistory{},
		ActionBeginDeletePinboard{ID: "pb-1"},
		ActionBeginCreatePinboard{},
		ActionBeginRenamePinboard{ID: "pb-1"},
		ActionPinItemsToPinboard{PinboardID: "pb-1", ItemIDs: []ClipItemID{"clip-1"}},
		ActionUnpinItem{PinboardID: "pb-1", ItemID: "clip-1"},
		ActionReorderPinboards{OrderedIDs: []PinboardID{"pb-2", "pb-1"}},
		ActionReorderPinboardItems{PinboardID: "pb-1", OrderedIDs: []ClipItemID{"clip-1"}},
	}

	for _, act := range blockedActions {
		next, eff := ReducePanel(s, act, PanelConfig{}, 1000)
		if len(eff) != 0 {
			t.Fatalf("action %T emitted effects %#v while modal active", act, eff)
		}
		if !reflect.DeepEqual(next, s) {
			t.Fatalf("action %T mutated state while modal active", act)
		}
	}
}

func TestPastePlainTextTruthTable(t *testing.T) {
	cases := []struct {
		name              string
		alwaysPlainText   bool
		plainTextModifier bool
		wantPlainText     bool
	}{
		{name: "F XOR F = F", alwaysPlainText: false, plainTextModifier: false, wantPlainText: false},
		{name: "F XOR T = T", alwaysPlainText: false, plainTextModifier: true, wantPlainText: true},
		{name: "T XOR F = T", alwaysPlainText: true, plainTextModifier: false, wantPlainText: true},
		{name: "T XOR T = F", alwaysPlainText: true, plainTextModifier: true, wantPlainText: false},
	}

	for _, tc := range cases {
		t.Run("PasteSelected_"+tc.name, func(t *testing.T) {
			s := visibleBrowsingState()
			s, _ = ReducePanel(s, ActionMoveRight{Extend: true}, PanelConfig{}, 1000)
			cfg := PanelConfig{AlwaysPastePlainText: tc.alwaysPlainText}

			next, eff := ReducePanel(s, ActionPasteSelected{PlainTextModifier: tc.plainTextModifier}, cfg, 1000)
			if next.Visible {
				t.Fatal("expected panel hidden after paste")
			}
			want := []PanelEffect{
				EffectPaste{
					ItemIDs:   []ClipItemID{"clip-1", "clip-2"},
					PlainText: tc.wantPlainText,
					CopyOnly:  false,
				},
				EffectHidePanel{},
			}
			if !reflect.DeepEqual(eff, want) {
				t.Fatalf("effects = %#v, want %#v", eff, want)
			}
		})

		t.Run("QuickPaste_"+tc.name, func(t *testing.T) {
			s := visibleBrowsingState()
			cfg := PanelConfig{AlwaysPastePlainText: tc.alwaysPlainText}

			next, eff := ReducePanel(s, ActionQuickPaste{Slot: 3, PlainTextModifier: tc.plainTextModifier}, cfg, 1000)
			if next.Visible || next.FocusedIndex != 2 {
				t.Fatalf("after QuickPaste(3): visible=%v focused=%d, want false, 2", next.Visible, next.FocusedIndex)
			}
			want := []PanelEffect{
				EffectPaste{
					ItemIDs:   []ClipItemID{"clip-3"},
					PlainText: tc.wantPlainText,
					CopyOnly:  false,
				},
				EffectHidePanel{},
			}
			if !reflect.DeepEqual(eff, want) {
				t.Fatalf("effects = %#v, want %#v", eff, want)
			}
		})
	}

	t.Run("QuickPaste out of range is no-op", func(t *testing.T) {
		s := visibleBrowsingState()
		for _, slot := range []int{-1, 0, 7, 9, 10} {
			next, eff := ReducePanel(s, ActionQuickPaste{Slot: slot}, PanelConfig{}, 1000)
			if len(eff) != 0 || !next.Visible {
				t.Fatalf("QuickPaste(%d) = (visible=%v, eff=%#v), want no-op", slot, next.Visible, eff)
			}
		}
	})

	t.Run("CopySelected sets CopyOnly true and preserves original format", func(t *testing.T) {
		s := visibleBrowsingState()
		next, eff := ReducePanel(s, ActionCopySelected{}, PanelConfig{AlwaysPastePlainText: true}, 1000)
		if next.Visible {
			t.Fatal("expected panel hidden after copy")
		}
		want := []PanelEffect{
			EffectPaste{ItemIDs: []ClipItemID{"clip-1"}, PlainText: false, CopyOnly: true},
			EffectHidePanel{},
		}
		if !reflect.DeepEqual(eff, want) {
			t.Fatalf("effects = %#v, want %#v", eff, want)
		}
	})
}

func TestNavigationAndSelectionOrdering(t *testing.T) {
	t.Run("Shift+Right and Shift+Left anchored range preserves selection order", func(t *testing.T) {
		s := visibleBrowsingState()
		s, _ = ReducePanel(s, ActionSelectIndex{Index: 3}, PanelConfig{}, 1000)
		if s.FocusedIndex != 3 || s.AnchorIndex != 3 || !reflect.DeepEqual(s.SelectedIDs, []ClipItemID{"clip-4"}) {
			t.Fatalf("after click 3: focus=%d anchor=%d sel=%v", s.FocusedIndex, s.AnchorIndex, s.SelectedIDs)
		}

		s, _ = ReducePanel(s, ActionMoveLeft{Extend: true}, PanelConfig{}, 1000)
		s, _ = ReducePanel(s, ActionMoveLeft{Extend: true}, PanelConfig{}, 1000)
		wantLeft := []ClipItemID{"clip-4", "clip-3", "clip-2"}
		if s.FocusedIndex != 1 || s.AnchorIndex != 3 || !reflect.DeepEqual(s.SelectedIDs, wantLeft) {
			t.Fatalf("extend left: focus=%d anchor=%d sel=%v, want %v", s.FocusedIndex, s.AnchorIndex, s.SelectedIDs, wantLeft)
		}

		s, _ = ReducePanel(s, ActionMoveRight{Extend: true}, PanelConfig{}, 1000)
		if !reflect.DeepEqual(s.SelectedIDs, []ClipItemID{"clip-4", "clip-3"}) {
			t.Fatalf("retract right: sel=%v, want [clip-4 clip-3]", s.SelectedIDs)
		}

		s, _ = ReducePanel(s, ActionMoveRight{Extend: true}, PanelConfig{}, 1000)
		s, _ = ReducePanel(s, ActionMoveRight{Extend: true}, PanelConfig{}, 1000)
		if !reflect.DeepEqual(s.SelectedIDs, []ClipItemID{"clip-4", "clip-5"}) {
			t.Fatalf("cross anchor right: sel=%v, want [clip-4 clip-5]", s.SelectedIDs)
		}
	})

	t.Run("Mod+A selects all in display order", func(t *testing.T) {
		s := visibleBrowsingState()
		s, _ = ReducePanel(s, ActionSelectAll{}, PanelConfig{}, 1000)
		want := []ClipItemID{"clip-1", "clip-2", "clip-3", "clip-4", "clip-5", "clip-6"}
		if !reflect.DeepEqual(s.SelectedIDs, want) {
			t.Fatalf("SelectAll = %v, want %v", s.SelectedIDs, want)
		}
		if !s.IsSelected("clip-5") || s.IsSelected("missing") {
			t.Fatal("IsSelected returned unexpected result")
		}
	})

	t.Run("Mod+Click toggles preserving click order and Shift+Click extends from anchor", func(t *testing.T) {
		s := visibleBrowsingState()
		s, _ = ReducePanel(s, ActionSelectIndex{Index: 4}, PanelConfig{}, 1000)
		s, _ = ReducePanel(s, ActionSelectIndex{Index: 1, ToggleMod: true}, PanelConfig{}, 1000)
		s, _ = ReducePanel(s, ActionSelectIndex{Index: 3, ToggleMod: true}, PanelConfig{}, 1000)
		want := []ClipItemID{"clip-5", "clip-2", "clip-4"}
		if !reflect.DeepEqual(s.SelectedIDs, want) {
			t.Fatalf("Mod+Click add = %v, want %v", s.SelectedIDs, want)
		}

		s, _ = ReducePanel(s, ActionSelectIndex{Index: 1, ToggleMod: true}, PanelConfig{}, 1000)
		wantAfterToggleOff := []ClipItemID{"clip-5", "clip-4"}
		if !reflect.DeepEqual(s.SelectedIDs, wantAfterToggleOff) {
			t.Fatalf("Mod+Click remove = %v, want %v", s.SelectedIDs, wantAfterToggleOff)
		}

		s, _ = ReducePanel(s, ActionSelectIndex{Index: 4, RangeShift: true}, PanelConfig{}, 1000)
		wantRange := []ClipItemID{"clip-2", "clip-3", "clip-4", "clip-5"}
		if !reflect.DeepEqual(s.SelectedIDs, wantRange) {
			t.Fatalf("Shift+Click range = %v, want %v", s.SelectedIDs, wantRange)
		}
	})

	t.Run("MoveFirst MoveLast and bounds clamping", func(t *testing.T) {
		s := visibleBrowsingState()
		s, _ = ReducePanel(s, ActionMoveLeft{}, PanelConfig{}, 1000)
		if s.FocusedIndex != 0 {
			t.Fatalf("MoveLeft at 0 = %d, want 0", s.FocusedIndex)
		}
		s, _ = ReducePanel(s, ActionMoveLast{}, PanelConfig{}, 1000)
		if s.FocusedIndex != 5 || !reflect.DeepEqual(s.SelectedIDs, []ClipItemID{"clip-6"}) {
			t.Fatalf("MoveLast = (%d, %v)", s.FocusedIndex, s.SelectedIDs)
		}
		s, _ = ReducePanel(s, ActionMoveRight{}, PanelConfig{}, 1000)
		if s.FocusedIndex != 5 {
			t.Fatalf("MoveRight at end = %d, want 5", s.FocusedIndex)
		}
		s, _ = ReducePanel(s, ActionMoveFirst{}, PanelConfig{}, 1000)
		if s.FocusedIndex != 0 || !reflect.DeepEqual(s.SelectedIDs, []ClipItemID{"clip-1"}) {
			t.Fatalf("MoveFirst = (%d, %v)", s.FocusedIndex, s.SelectedIDs)
		}
	})

	t.Run("navigation on empty items is no-op", func(t *testing.T) {
		s := NewPanelState()
		s.Visible = true
		for _, act := range []PanelAction{
			ActionMoveLeft{}, ActionMoveRight{}, ActionMoveFirst{}, ActionMoveLast{}, ActionSelectAll{}, ActionSelectIndex{Index: 0},
		} {
			s, _ = ReducePanel(s, act, PanelConfig{}, 1000)
			if s.FocusedIndex != -1 || s.AnchorIndex != -1 || len(s.SelectedIDs) != 0 {
				t.Fatalf("empty nav %T left invalid indices: focus=%d anchor=%d sel=%v", act, s.FocusedIndex, s.AnchorIndex, s.SelectedIDs)
			}
		}
	})
}

func TestDeleteRenameAndUndoStack(t *testing.T) {
	t.Run("delete pushes UndoDelete and undo restores", func(t *testing.T) {
		s := visibleBrowsingState()
		s, _ = ReducePanel(s, ActionSelectIndex{Index: 1}, PanelConfig{}, 1000)
		s, _ = ReducePanel(s, ActionMoveRight{Extend: true}, PanelConfig{}, 1000)

		s, eff := ReducePanel(s, ActionDeleteSelected{}, PanelConfig{}, 1000)
		wantDel := []PanelEffect{EffectSoftDeleteItems{ItemIDs: []ClipItemID{"clip-2", "clip-3"}}}
		if !reflect.DeepEqual(eff, wantDel) {
			t.Fatalf("delete effects = %#v, want %#v", eff, wantDel)
		}
		if len(s.UndoStack) != 1 || s.UndoStack[0].Kind != UndoDelete ||
			!reflect.DeepEqual(s.UndoStack[0].ClipIDs, []ClipItemID{"clip-2", "clip-3"}) {
			t.Fatalf("undo stack = %+v", s.UndoStack)
		}
		if len(s.Items) != 4 || s.Items[s.FocusedIndex].ID != "clip-5" {
			t.Fatalf("after optimistic delete: len=%d focus=%d", len(s.Items), s.FocusedIndex)
		}

		s, eff = ReducePanel(s, ActionUndo{}, PanelConfig{}, 1000)
		wantRestore := []PanelEffect{EffectRestoreItems{ItemIDs: []ClipItemID{"clip-2", "clip-3"}}}
		if !reflect.DeepEqual(eff, wantRestore) {
			t.Fatalf("undo effects = %#v, want %#v", eff, wantRestore)
		}
		if len(s.UndoStack) != 0 {
			t.Fatalf("expected empty undo stack, got %+v", s.UndoStack)
		}

		s, eff = ReducePanel(s, ActionUndo{}, PanelConfig{}, 1000)
		if len(eff) != 0 {
			t.Fatalf("undo on empty stack emitted %#v", eff)
		}
	})

	t.Run("rename pushes UndoRename and undo restores previous title", func(t *testing.T) {
		s := visibleBrowsingState()
		s, _ = ReducePanel(s, ActionBeginRename{}, PanelConfig{}, 1000)
		s, _ = ReducePanel(s, ActionUpdateModalDraft{Text: "  Updated Title  "}, PanelConfig{}, 1000)
		s, eff := ReducePanel(s, ActionConfirmModal{}, PanelConfig{}, 1000)

		if s.Modal.Active() {
			t.Fatal("expected rename modal closed after confirm")
		}
		wantRename := []PanelEffect{EffectRenameItem{ItemID: "clip-1", CustomTitle: "Updated Title"}}
		if !reflect.DeepEqual(eff, wantRename) {
			t.Fatalf("rename effects = %#v, want %#v", eff, wantRename)
		}
		if s.Items[0].CustomTitle != "Updated Title" {
			t.Fatalf("item title = %q, want Updated Title", s.Items[0].CustomTitle)
		}
		if len(s.UndoStack) != 1 || s.UndoStack[0].Kind != UndoRename || s.UndoStack[0].PrevTitle != "First Note" {
			t.Fatalf("undo stack = %+v", s.UndoStack)
		}

		s, eff = ReducePanel(s, ActionUndo{}, PanelConfig{}, 1000)
		wantUndo := []PanelEffect{EffectRenameItem{ItemID: "clip-1", CustomTitle: "First Note"}}
		if !reflect.DeepEqual(eff, wantUndo) {
			t.Fatalf("undo rename effects = %#v, want %#v", eff, wantUndo)
		}
		if s.Items[0].CustomTitle != "First Note" {
			t.Fatalf("item title after undo = %q, want First Note", s.Items[0].CustomTitle)
		}
	})

	t.Run("rename unchanged title is no-op without undo entry", func(t *testing.T) {
		s := visibleBrowsingState()
		s, _ = ReducePanel(s, ActionBeginRename{}, PanelConfig{}, 1000)
		s, eff := ReducePanel(s, ActionConfirmModal{}, PanelConfig{}, 1000)
		if s.Modal.Active() || len(eff) != 0 || len(s.UndoStack) != 0 {
			t.Fatalf("unchanged rename = (modal=%v, eff=%#v, undo=%d)", s.Modal.Kind, eff, len(s.UndoStack))
		}
	})

	t.Run("undo stack is bounded at MaxUndoEntries", func(t *testing.T) {
		s := visibleBrowsingState()
		for i := 0; i < MaxUndoEntries+5; i++ {
			s, _ = ReducePanel(s, ActionBeginRename{ClipID: "clip-1"}, PanelConfig{}, 1000)
			draft := "title-" + string(rune('a'+(i%26))) + string(rune('0'+(i/26)))
			s, _ = ReducePanel(s, ActionUpdateModalDraft{Text: draft}, PanelConfig{}, 1000)
			s, _ = ReducePanel(s, ActionConfirmModal{}, PanelConfig{}, 1000)
		}
		if len(s.UndoStack) != MaxUndoEntries {
			t.Fatalf("len(UndoStack) = %d, want %d", len(s.UndoStack), MaxUndoEntries)
		}
	})
}

func TestModalsConfirmBehavior(t *testing.T) {
	t.Run("create text item targets active pinboard or history and rejects blank", func(t *testing.T) {
		s := visibleBrowsingState()
		s, _ = ReducePanel(s, ActionSelectPinboard{ID: ptrPinboardID("pb-2")}, PanelConfig{}, 1000)
		s, _ = ReducePanel(s, ActionBeginCreateText{}, PanelConfig{}, 1000)

		if s.Modal.Kind != ModalCreatingText || s.Modal.TargetPinboardID == nil || *s.Modal.TargetPinboardID != "pb-2" {
			t.Fatalf("create text modal = %+v", s.Modal)
		}

		s, _ = ReducePanel(s, ActionUpdateModalDraft{Text: "   \n  "}, PanelConfig{}, 1000)
		s, eff := ReducePanel(s, ActionConfirmModal{}, PanelConfig{}, 1000)
		if !s.Modal.Active() || len(eff) != 0 {
			t.Fatalf("blank text confirm should stay open with no effects, got modal=%v eff=%#v", s.Modal.Kind, eff)
		}

		s, _ = ReducePanel(s, ActionUpdateModalDraft{Text: "hello world"}, PanelConfig{}, 1000)
		s, eff = ReducePanel(s, ActionConfirmModal{}, PanelConfig{}, 1000)
		if s.Modal.Active() {
			t.Fatal("expected modal closed")
		}
		if len(eff) != 1 {
			t.Fatalf("expected 1 effect, got %#v", eff)
		}
		created, ok := eff[0].(EffectCreateTextItem)
		if !ok || created.Text != "hello world" || created.PinboardID == nil || *created.PinboardID != "pb-2" {
			t.Fatalf("effect = %#v, want EffectCreateTextItem{hello world, pb-2}", eff[0])
		}
	})

	t.Run("confirm clear history emits EffectClearHistory", func(t *testing.T) {
		s := visibleBrowsingState()
		s, _ = ReducePanel(s, ActionBeginClearHistory{}, PanelConfig{}, 1000)
		if s.Modal.Kind != ModalConfirmClearHistory {
			t.Fatalf("modal = %+v", s.Modal)
		}
		s, eff := ReducePanel(s, ActionConfirmModal{}, PanelConfig{}, 1000)
		if s.Modal.Active() || !reflect.DeepEqual(eff, []PanelEffect{EffectClearHistory{}}) {
			t.Fatalf("confirm clear history = (modal=%v, eff=%#v)", s.Modal.Kind, eff)
		}
	})

	t.Run("confirm delete active pinboard emits delete and switches back to History with query", func(t *testing.T) {
		s := visibleBrowsingState()
		s, _ = ReducePanel(s, ActionSelectPinboard{ID: ptrPinboardID("pb-1")}, PanelConfig{}, 1000)
		s, _ = ReducePanel(s, ActionBeginDeletePinboard{ID: "pb-1"}, PanelConfig{}, 1000)

		if s.Modal.Kind != ModalConfirmDeletePinboard || s.Modal.TargetName != "Snippets" {
			t.Fatalf("delete pinboard modal = %+v", s.Modal)
		}

		s, eff := ReducePanel(s, ActionConfirmModal{}, PanelConfig{}, 1000)
		if s.Modal.Active() || s.ActivePinboardID != nil {
			t.Fatalf("after deleting active pinboard: modal=%v active=%v", s.Modal.Kind, s.ActivePinboardID)
		}
		want := []PanelEffect{EffectDeletePinboard{ID: "pb-1"}, EffectQueryClips{}}
		if !reflect.DeepEqual(eff, want) {
			t.Fatalf("effects = %#v, want %#v", eff, want)
		}
	})

	t.Run("confirm delete inactive pinboard does not change ActivePinboardID or re-query", func(t *testing.T) {
		s := visibleBrowsingState()
		s, _ = ReducePanel(s, ActionSelectPinboard{ID: ptrPinboardID("pb-2")}, PanelConfig{}, 1000)
		s, _ = ReducePanel(s, ActionBeginDeletePinboard{ID: "pb-1"}, PanelConfig{}, 1000)

		s, eff := ReducePanel(s, ActionConfirmModal{}, PanelConfig{}, 1000)
		if s.ActivePinboardID == nil || *s.ActivePinboardID != "pb-2" {
			t.Fatalf("ActivePinboardID = %v, want pb-2", s.ActivePinboardID)
		}
		if !reflect.DeepEqual(eff, []PanelEffect{EffectDeletePinboard{ID: "pb-1"}}) {
			t.Fatalf("effects = %#v, want [EffectDeletePinboard{pb-1}]", eff)
		}
	})

	t.Run("create and rename pinboard validate name and normalize color", func(t *testing.T) {
		s := visibleBrowsingState()
		s, _ = ReducePanel(s, ActionBeginCreatePinboard{}, PanelConfig{}, 1000)
		s, _ = ReducePanel(s, ActionUpdateModalDraft{Text: "  Work  ", Color: "#ff5500"}, PanelConfig{}, 1000)
		s, eff := ReducePanel(s, ActionConfirmModal{}, PanelConfig{}, 1000)
		wantCreate := []PanelEffect{EffectCreatePinboard{Name: "Work", Color: "#FF5500"}}
		if !reflect.DeepEqual(eff, wantCreate) {
			t.Fatalf("create pinboard = %#v, want %#v", eff, wantCreate)
		}

		s, _ = ReducePanel(s, ActionBeginRenamePinboard{ID: "pb-1"}, PanelConfig{}, 1000)
		if s.Modal.Kind != ModalRenamingPinboard || s.Modal.DraftText != "Snippets" || s.Modal.DraftColor != "#1F6FEB" {
			t.Fatalf("rename pinboard modal = %+v", s.Modal)
		}
		s, _ = ReducePanel(s, ActionUpdateModalDraft{Text: "Code", Color: "invalid"}, PanelConfig{}, 1000)
		if s.Modal.DraftColor != "#1F6FEB" {
			t.Fatalf("invalid color should be ignored, got %q", s.Modal.DraftColor)
		}
		s, _ = ReducePanel(s, ActionUpdateModalDraft{Text: "Code", Color: "#00aa88"}, PanelConfig{}, 1000)
		s, eff = ReducePanel(s, ActionConfirmModal{}, PanelConfig{}, 1000)
		wantRename := []PanelEffect{EffectRenamePinboard{ID: "pb-1", Name: "Code", Color: "#00AA88"}}
		if !reflect.DeepEqual(eff, wantRename) {
			t.Fatalf("rename pinboard = %#v, want %#v", eff, wantRename)
		}
	})
}

func TestOpenSelectedKinds(t *testing.T) {
	tests := []struct {
		index    int
		kind     ClipKind
		wantOpen bool
	}{
		{index: 0, kind: KindText, wantOpen: false},
		{index: 1, kind: KindRichText, wantOpen: false},
		{index: 2, kind: KindLink, wantOpen: true},
		{index: 3, kind: KindImage, wantOpen: false},
		{index: 4, kind: KindFile, wantOpen: true},
		{index: 5, kind: KindColor, wantOpen: false},
	}

	for _, tt := range tests {
		t.Run(string(tt.kind), func(t *testing.T) {
			s := visibleBrowsingState()
			s, _ = ReducePanel(s, ActionSelectIndex{Index: tt.index}, PanelConfig{}, 1000)
			_, eff := ReducePanel(s, ActionOpenSelected{}, PanelConfig{}, 1000)
			if tt.wantOpen {
				want := []PanelEffect{EffectOpenItem{ItemID: s.Items[tt.index].ID}}
				if !reflect.DeepEqual(eff, want) {
					t.Fatalf("effects = %#v, want %#v", eff, want)
				}
			} else if len(eff) != 0 {
				t.Fatalf("expected no effect for kind %s, got %#v", tt.kind, eff)
			}
		})
	}
}

func TestItemsLoadedSelectionReconciliation(t *testing.T) {
	t.Run("preserves valid selection order and tracks moved focused item", func(t *testing.T) {
		s := visibleBrowsingState()
		s, _ = ReducePanel(s, ActionSelectIndex{Index: 4}, PanelConfig{}, 1000)
		s, _ = ReducePanel(s, ActionSelectIndex{Index: 1, ToggleMod: true}, PanelConfig{}, 1000)

		reloaded := []ClipCardSummary{
			{ID: "clip-new", Kind: KindText},
			{ID: "clip-1", Kind: KindText},
			{ID: "clip-2", Kind: KindRichText},
			{ID: "clip-5", Kind: KindFile},
		}
		s, _ = ReducePanel(s, ActionItemsLoaded{Items: reloaded}, PanelConfig{}, 2000)

		wantSel := []ClipItemID{"clip-5", "clip-2"}
		if !reflect.DeepEqual(s.SelectedIDs, wantSel) {
			t.Fatalf("SelectedIDs = %v, want %v", s.SelectedIDs, wantSel)
		}
		if s.FocusedIndex != 2 {
			t.Fatalf("FocusedIndex = %d, want 2 (clip-2)", s.FocusedIndex)
		}
	})

	t.Run("defaults focus to index 0 when previous selection disappears", func(t *testing.T) {
		s := visibleBrowsingState()
		s, _ = ReducePanel(s, ActionSelectIndex{Index: 3}, PanelConfig{}, 1000)

		s, _ = ReducePanel(s, ActionItemsLoaded{Items: []ClipCardSummary{
			{ID: "fresh-1", Kind: KindText},
			{ID: "fresh-2", Kind: KindText},
		}}, PanelConfig{}, 2000)

		if s.FocusedIndex != 0 || s.AnchorIndex != 0 || !reflect.DeepEqual(s.SelectedIDs, []ClipItemID{"fresh-1"}) {
			t.Fatalf("focus=%d anchor=%d sel=%v, want 0, 0, [fresh-1]", s.FocusedIndex, s.AnchorIndex, s.SelectedIDs)
		}
	})

	t.Run("sets indices to -1 when loaded items are empty", func(t *testing.T) {
		s := visibleBrowsingState()
		s, _ = ReducePanel(s, ActionItemsLoaded{Items: nil}, PanelConfig{}, 2000)
		if s.FocusedIndex != -1 || s.AnchorIndex != -1 || len(s.SelectedIDs) != 0 {
			t.Fatalf("empty load: focus=%d anchor=%d sel=%v, want -1, -1, []", s.FocusedIndex, s.AnchorIndex, s.SelectedIDs)
		}
	})
}

func TestPinboardNavigationAndMutations(t *testing.T) {
	t.Run("prev and next pinboard wrap around History", func(t *testing.T) {
		s := visibleBrowsingState()

		s, eff := ReducePanel(s, ActionPrevPinboard{}, PanelConfig{}, 1000)
		if s.ActivePinboardID == nil || *s.ActivePinboardID != "pb-2" || !reflect.DeepEqual(eff, []PanelEffect{EffectQueryClips{}}) {
			t.Fatalf("PrevPinboard from History = (%v, %#v), want pb-2", s.ActivePinboardID, eff)
		}

		s, eff = ReducePanel(s, ActionNextPinboard{}, PanelConfig{}, 1000)
		if s.ActivePinboardID != nil || !reflect.DeepEqual(eff, []PanelEffect{EffectQueryClips{}}) {
			t.Fatalf("NextPinboard from pb-2 = (%v, %#v), want nil", s.ActivePinboardID, eff)
		}
	})

	t.Run("PinboardsLoaded drops deleted active pinboard back to History", func(t *testing.T) {
		s := visibleBrowsingState()
		s, _ = ReducePanel(s, ActionSelectPinboard{ID: ptrPinboardID("pb-2")}, PanelConfig{}, 1000)

		s, eff := ReducePanel(s, ActionPinboardsLoaded{Pinboards: []Pinboard{
			{ID: "pb-1", Name: "Snippets", ColorHex: "#1F6FEB"},
		}}, PanelConfig{}, 1000)
		if s.ActivePinboardID != nil || !reflect.DeepEqual(eff, []PanelEffect{EffectQueryClips{}}) {
			t.Fatalf("PinboardsLoaded missing active = (%v, %#v)", s.ActivePinboardID, eff)
		}
	})

	t.Run("pin unpin and reorder emit exact effects", func(t *testing.T) {
		s := visibleBrowsingState()

		_, eff := ReducePanel(s, ActionPinItemsToPinboard{
			PinboardID: "pb-1",
			ItemIDs:    []ClipItemID{"clip-2", "clip-1", "clip-2"},
		}, PanelConfig{}, 1000)
		wantPin := []PanelEffect{EffectPinItems{PinboardID: "pb-1", ItemIDs: []ClipItemID{"clip-2", "clip-1"}}}
		if !reflect.DeepEqual(eff, wantPin) {
			t.Fatalf("pin effects = %#v, want %#v", eff, wantPin)
		}

		_, eff = ReducePanel(s, ActionUnpinItem{PinboardID: "pb-1", ItemID: "clip-2"}, PanelConfig{}, 1000)
		if !reflect.DeepEqual(eff, []PanelEffect{EffectUnpinItem{PinboardID: "pb-1", ItemID: "clip-2"}}) {
			t.Fatalf("unpin effects = %#v", eff)
		}

		s, eff = ReducePanel(s, ActionReorderPinboards{OrderedIDs: []PinboardID{"pb-2", "pb-1"}}, PanelConfig{}, 1000)
		if !reflect.DeepEqual(eff, []PanelEffect{EffectReorderPinboards{OrderedIDs: []PinboardID{"pb-2", "pb-1"}}}) {
			t.Fatalf("reorder pinboards effects = %#v", eff)
		}
		if s.Pinboards[0].ID != "pb-2" || s.Pinboards[1].ID != "pb-1" {
			t.Fatalf("pinboards not reordered in state: %+v", s.Pinboards)
		}

		_, eff = ReducePanel(s, ActionReorderPinboardItems{
			PinboardID: "pb-1",
			OrderedIDs: []ClipItemID{"clip-3", "clip-1"},
		}, PanelConfig{}, 1000)
		wantReorderItems := []PanelEffect{EffectReorderPinboardItems{
			PinboardID: "pb-1",
			OrderedIDs: []ClipItemID{"clip-3", "clip-1"},
		}}
		if !reflect.DeepEqual(eff, wantReorderItems) {
			t.Fatalf("reorder pinboard items effects = %#v, want %#v", eff, wantReorderItems)
		}
	})
}

func TestSearchAndFilterActions(t *testing.T) {
	s := visibleBrowsingState()

	s, eff := ReducePanel(s, ActionFocusSearch{}, PanelConfig{}, 1000)
	if !s.SearchFocused || len(eff) != 0 {
		t.Fatalf("FocusSearch = (%v, %#v)", s.SearchFocused, eff)
	}

	s, eff = ReducePanel(s, ActionToggleSearchFocus{}, PanelConfig{}, 1000)
	if s.SearchFocused || len(eff) != 0 {
		t.Fatalf("ToggleSearchFocus = (%v, %#v)", s.SearchFocused, eff)
	}

	s, eff = ReducePanel(s, ActionToggleKindFilter{Kind: KindLink}, PanelConfig{}, 1000)
	if !reflect.DeepEqual(s.FilterKinds, []ClipKind{KindLink}) || !reflect.DeepEqual(eff, []PanelEffect{EffectQueryClips{}}) {
		t.Fatalf("add kind filter = (%v, %#v)", s.FilterKinds, eff)
	}

	s, eff = ReducePanel(s, ActionToggleKindFilter{Kind: KindLink}, PanelConfig{}, 1000)
	if len(s.FilterKinds) != 0 || !reflect.DeepEqual(eff, []PanelEffect{EffectQueryClips{}}) {
		t.Fatalf("remove kind filter = (%v, %#v)", s.FilterKinds, eff)
	}

	s, eff = ReducePanel(s, ActionToggleSourceAppFilter{AppID: "  com.apple.Safari  "}, PanelConfig{}, 1000)
	if !reflect.DeepEqual(s.FilterSourceAppIDs, []AppID{"com.apple.Safari"}) || !reflect.DeepEqual(eff, []PanelEffect{EffectQueryClips{}}) {
		t.Fatalf("add app filter = (%v, %#v)", s.FilterSourceAppIDs, eff)
	}

	s, eff = ReducePanel(s, ActionSetDateRangeFilter{Range: DateRange30Days}, PanelConfig{}, 1000)
	if s.FilterDateRange != DateRange30Days || !reflect.DeepEqual(eff, []PanelEffect{EffectQueryClips{}}) {
		t.Fatalf("set date range = (%v, %#v)", s.FilterDateRange, eff)
	}

	s, eff = ReducePanel(s, ActionClearSearchAndFilters{}, PanelConfig{}, 1000)
	if s.HasActiveFilters() || s.SearchText != "" || !reflect.DeepEqual(eff, []PanelEffect{EffectQueryClips{}}) {
		t.Fatalf("clear search and filters = (filters=%v, eff=%#v)", s.HasActiveFilters(), eff)
	}
}

func TestReducePanelImmutability(t *testing.T) {
	orig := visibleBrowsingState()
	orig.FilterKinds = []ClipKind{KindText}
	orig.FilterSourceAppIDs = []AppID{"com.apple.Safari"}
	orig.SelectedIDs = []ClipItemID{"clip-1"}
	orig.UndoStack = []UndoEntry{{Kind: UndoRename, ClipID: "clip-1", PrevTitle: "Old"}}

	snapKinds := append([]ClipKind(nil), orig.FilterKinds...)
	snapApps := append([]AppID(nil), orig.FilterSourceAppIDs...)
	snapSel := append([]ClipItemID(nil), orig.SelectedIDs...)
	snapItems := append([]ClipCardSummary(nil), orig.Items...)
	snapUndo := append([]UndoEntry(nil), orig.UndoStack...)

	_, _ = ReducePanel(orig, ActionToggleKindFilter{Kind: KindLink}, PanelConfig{}, 1000)
	_, _ = ReducePanel(orig, ActionToggleSourceAppFilter{AppID: "com.apple.Notes"}, PanelConfig{}, 1000)
	_, _ = ReducePanel(orig, ActionSelectIndex{Index: 2, ToggleMod: true}, PanelConfig{}, 1000)
	_, _ = ReducePanel(orig, ActionDeleteSelected{}, PanelConfig{}, 1000)

	if !reflect.DeepEqual(orig.FilterKinds, snapKinds) ||
		!reflect.DeepEqual(orig.FilterSourceAppIDs, snapApps) ||
		!reflect.DeepEqual(orig.SelectedIDs, snapSel) ||
		!reflect.DeepEqual(orig.Items, snapItems) ||
		!reflect.DeepEqual(orig.UndoStack, snapUndo) {
		t.Fatal("ReducePanel mutated input state slices")
	}
}

func TestSummonResetsFocusToNewestClip(t *testing.T) {
	s := NewPanelState()
	alpha := ClipCardSummary{ID: "alpha", Kind: KindText, PreviewText: "Alpha"}
	beta := ClipCardSummary{ID: "beta", Kind: KindText, PreviewText: "Beta"}
	gamma := ClipCardSummary{ID: "gamma", Kind: KindText, PreviewText: "Gamma"}

	s, _ = ReducePanel(s, ActionItemsLoaded{Items: []ClipCardSummary{alpha}}, PanelConfig{}, 1000)
	s, _ = ReducePanel(s, ActionItemsLoaded{Items: []ClipCardSummary{beta, alpha}}, PanelConfig{}, 2000)
	s, _ = ReducePanel(s, ActionItemsLoaded{Items: []ClipCardSummary{gamma, beta, alpha}}, PanelConfig{}, 3000)

	s, _ = ReducePanel(s, ActionSummon{}, PanelConfig{}, 4000)
	if s.FocusedIndex != 0 || len(s.SelectedIDs) != 1 || s.SelectedIDs[0] != "gamma" {
		t.Fatalf("after summon expected focus on newest clip gamma (index 0), got focus=%d selected=%v", s.FocusedIndex, s.SelectedIDs)
	}
}

func TestItemsAppendedPaginationAndDeduplication(t *testing.T) {
	makePage := func(start, count int) []ClipCardSummary {
		items := make([]ClipCardSummary, count)
		for i := 0; i < count; i++ {
			id := ClipItemID("clip-" + formatTestInt(start+i))
			items[i] = ClipCardSummary{
				ID:          id,
				Kind:        KindText,
				PreviewText: string(id),
			}
		}
		return items
	}

	t.Run("appending page 2 reaches 400 items while preserving focus and selection", func(t *testing.T) {
		s := NewPanelState()
		s.Visible = true
		page1 := makePage(1, 200)
		s, _ = ReducePanel(s, ActionItemsLoaded{Items: page1}, PanelConfig{}, 1000)
		s, _ = ReducePanel(s, ActionSelectIndex{Index: 195}, PanelConfig{}, 1000)
		s, _ = ReducePanel(s, ActionSelectIndex{Index: 190, ToggleMod: true}, PanelConfig{}, 1000)

		origItems := append([]ClipCardSummary(nil), s.Items...)
		wantSel := append([]ClipItemID(nil), s.SelectedIDs...)
		wantFocus := s.FocusedIndex
		wantAnchor := s.AnchorIndex

		page2 := makePage(201, 200)
		next, eff := ReducePanel(s, ActionItemsAppended{Items: page2}, PanelConfig{}, 2000)
		if len(eff) != 0 {
			t.Fatalf("append effects = %#v, want none", eff)
		}
		if len(next.Items) != 400 {
			t.Fatalf("len(Items) = %d, want 400", len(next.Items))
		}
		if next.Items[0].ID != "clip-1" || next.Items[199].ID != "clip-200" || next.Items[200].ID != "clip-201" || next.Items[399].ID != "clip-400" {
			t.Fatalf("unexpected page boundaries: [0]=%s [199]=%s [200]=%s [399]=%s",
				next.Items[0].ID, next.Items[199].ID, next.Items[200].ID, next.Items[399].ID)
		}
		if next.FocusedIndex != wantFocus || next.AnchorIndex != wantAnchor || !reflect.DeepEqual(next.SelectedIDs, wantSel) {
			t.Fatalf("selection/focus changed: got focus=%d anchor=%d sel=%v, want focus=%d anchor=%d sel=%v",
				next.FocusedIndex, next.AnchorIndex, next.SelectedIDs, wantFocus, wantAnchor, wantSel)
		}
		if !reflect.DeepEqual(s.Items, origItems) {
			t.Fatal("ActionItemsAppended mutated input state.Items")
		}
	})

	t.Run("deduplicates overlapping and duplicate incoming IDs", func(t *testing.T) {
		s := visibleBrowsingState()
		s, _ = ReducePanel(s, ActionSelectIndex{Index: 2}, PanelConfig{}, 1000)

		incoming := []ClipCardSummary{
			{ID: "clip-5", Kind: KindFile, PreviewText: "dup existing"},
			{ID: "clip-7", Kind: KindText, PreviewText: "seven"},
			{ID: "clip-7", Kind: KindText, PreviewText: "dup incoming"},
			{ID: "clip-8", Kind: KindText, PreviewText: "eight"},
		}
		s, eff := ReducePanel(s, ActionItemsAppended{Items: incoming}, PanelConfig{}, 2000)
		if len(eff) != 0 {
			t.Fatalf("effects = %#v, want none", eff)
		}
		if len(s.Items) != 8 {
			t.Fatalf("len(Items) = %d, want 8", len(s.Items))
		}
		if s.Items[6].ID != "clip-7" || s.Items[7].ID != "clip-8" {
			t.Fatalf("appended tail = [%s, %s], want [clip-7, clip-8]", s.Items[6].ID, s.Items[7].ID)
		}
		if s.FocusedIndex != 2 || !reflect.DeepEqual(s.SelectedIDs, []ClipItemID{"clip-3"}) {
			t.Fatalf("focus/selection altered: focus=%d sel=%v", s.FocusedIndex, s.SelectedIDs)
		}
	})

	t.Run("appending to empty state initializes focus to index 0", func(t *testing.T) {
		s := NewPanelState()
		s.Visible = true
		s, eff := ReducePanel(s, ActionItemsAppended{Items: []ClipCardSummary{
			{ID: "clip-1", Kind: KindText},
			{ID: "clip-2", Kind: KindText},
		}}, PanelConfig{}, 1000)
		if len(eff) != 0 {
			t.Fatalf("effects = %#v, want none", eff)
		}
		if s.FocusedIndex != 0 || s.AnchorIndex != 0 || !reflect.DeepEqual(s.SelectedIDs, []ClipItemID{"clip-1"}) {
			t.Fatalf("empty append: focus=%d anchor=%d sel=%v, want 0, 0, [clip-1]", s.FocusedIndex, s.AnchorIndex, s.SelectedIDs)
		}
	})
}

func formatTestInt(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}

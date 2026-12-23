package ui

import (
	"context"
	"fmt"
	"reflect"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/DeepenLau/OpenPaste/internal/app"
	"github.com/DeepenLau/OpenPaste/internal/domain"
	mygoui "github.com/egoist/mygo/ui"
)

func TestPanelLocalizationZhHansAndEn(t *testing.T) {
	nowMs := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC).UnixMilli()
	state := domain.NewPanelState()
	state.Visible = true
	state.FilterOpen = true
	state.Items = sampleShortcutItems(nowMs)
	settings := app.DefaultSettings()
	settings.Locale = app.LocaleZhHans

	moreOpen := false
	var settingsOpened int
	tester := mygoui.NewTester(func(c *mygoui.Context) {
		renderPanelView(c, state, panelViewHooks{
			Settings:       settings,
			NowMs:          nowMs,
			MoreMenuOpen:   &moreOpen,
			OnOpenSettings: func() { settingsOpened++ },
			OnAction: func(a domain.PanelAction) {
				state, _ = domain.ReducePanel(state, a, domain.PanelConfig{}, nowMs)
			},
		})
	}, 1400, 360)

	for _, zh := range []string{"剪贴板历史", "类型：", "文本", "富文本", "链接", "图片", "文件", "颜色", "时间：", "全部时间", "今天", "近 7 天", "近 30 天"} {
		if !tester.HasText(zh) {
			t.Fatalf("expected Chinese panel text %q (rendered: %v)", zh, tester.Texts())
		}
	}

	if err := tester.Click("更多选项"); err != nil {
		t.Fatalf("click more menu in zh-Hans: %v", err)
	}
	if err := tester.ChooseMenuItem("设置…"); err != nil {
		t.Fatalf("choose 设置… in more menu: %v", err)
	}
	if settingsOpened != 1 {
		t.Fatalf("settingsOpened = %d, want 1", settingsOpened)
	}

	settings.Locale = app.LocaleEn
	tester.Frame()
	for _, en := range []string{"Clipboard History", "Type:", "Text", "Rich Text", "Link", "Image", "File", "Color", "Date:", "Any Time", "Today", "7 Days", "30 Days"} {
		if !tester.HasText(en) {
			t.Fatalf("expected English panel text %q (rendered: %v)", en, tester.Texts())
		}
	}

	settings.Locale = app.LocaleAuto
	tester.SetLocale("zh-Hans")
	if !tester.HasText("剪贴板历史") {
		t.Fatalf("expected auto locale with zh-Hans system to render 剪贴板历史 (rendered: %v)", tester.Texts())
	}
	tester.SetLocale("en-US")
	if !tester.HasText("Clipboard History") {
		t.Fatalf("expected auto locale with en-US system to render Clipboard History (rendered: %v)", tester.Texts())
	}
}

func TestOnboardingMacOSThreeStepsWindowsTwoStepsAndSkip(t *testing.T) {
	t.Run("macOS 3-step flow completes and persists OnboardingCompleted", func(t *testing.T) {
		dir := t.TempDir()
		store, err := app.NewSettingsStore(dir)
		if err != nil {
			t.Fatalf("NewSettingsStore: %v", err)
		}

		var st onboardingViewState
		var guideCalls int
		hasAX := false

		tester := mygoui.NewTester(func(c *mygoui.Context) {
			renderOnboardingView(c, onboardingViewHooks{
				GOOS:             "darwin",
				Settings:         store.Get(),
				HasAccessibility: hasAX,
				State:            &st,
				OnGuideAccessibility: func() {
					guideCalls++
					hasAX = true
				},
				OnComplete: func() {
					_, _ = store.Update(func(s *app.Settings) { s.OnboardingCompleted = true })
				},
				OnSkip: func() {
					_, _ = store.Update(func(s *app.Settings) { s.OnboardingCompleted = true })
				},
			})
		}, 560, 440)

		if !tester.HasText("Step 1 of 3") || !tester.HasText("⇧⌘V") {
			t.Fatalf("macOS step 1 missing expected text: %v", tester.Texts())
		}

		if err := tester.Click("Next"); err != nil {
			t.Fatalf("step 1 Next: %v", err)
		}
		if !tester.HasText("Step 2 of 3") || !tester.HasText("Accessibility Permission Not Granted Yet") {
			t.Fatalf("macOS step 2 missing expected text: %v", tester.Texts())
		}

		if err := tester.Click("Open System Settings Guide"); err != nil {
			t.Fatalf("click accessibility guide: %v", err)
		}
		if guideCalls != 1 || !tester.HasText("Accessibility Permission Granted") {
			t.Fatalf("after guide: guideCalls=%d, texts=%v", guideCalls, tester.Texts())
		}

		if err := tester.Click("Next"); err != nil {
			t.Fatalf("step 2 Next: %v", err)
		}
		if !tester.HasText("Step 3 of 3") || !tester.HasText("Background Clipboard Access (macOS 15.4+)") {
			t.Fatalf("macOS step 3 missing expected text: %v", tester.Texts())
		}

		if err := tester.Click("Back"); err != nil {
			t.Fatalf("step 3 Back: %v", err)
		}
		if !tester.HasText("Step 2 of 3") {
			t.Fatalf("expected Step 2 of 3 after Back: %v", tester.Texts())
		}
		if err := tester.Click("Next"); err != nil {
			t.Fatalf("return to step 3: %v", err)
		}

		if err := tester.Click("Get Started"); err != nil {
			t.Fatalf("click Get Started: %v", err)
		}

		reloaded, err := app.NewSettingsStore(dir)
		if err != nil {
			t.Fatalf("reload store: %v", err)
		}
		if !reloaded.Get().OnboardingCompleted {
			t.Fatal("expected OnboardingCompleted=true persisted after macOS finish")
		}
	})

	t.Run("Windows 2-step flow toggles Open at Login and finishes", func(t *testing.T) {
		dir := t.TempDir()
		store, err := app.NewSettingsStore(dir)
		if err != nil {
			t.Fatalf("NewSettingsStore: %v", err)
		}

		var st onboardingViewState
		tester := mygoui.NewTester(func(c *mygoui.Context) {
			renderOnboardingView(c, onboardingViewHooks{
				GOOS:     "windows",
				Settings: store.Get(),
				State:    &st,
				OnToggleOpenAtLogin: func(enabled bool) {
					_, _ = store.Update(func(s *app.Settings) { s.OpenAtLogin = enabled })
				},
				OnComplete: func() {
					_, _ = store.Update(func(s *app.Settings) { s.OnboardingCompleted = true })
				},
				OnSkip: func() {
					_, _ = store.Update(func(s *app.Settings) { s.OnboardingCompleted = true })
				},
			})
		}, 560, 440)

		if !tester.HasText("Step 1 of 2") || !tester.HasText("Ctrl+Shift+V") {
			t.Fatalf("Windows step 1 missing expected text: %v", tester.Texts())
		}

		if err := tester.Click("Next"); err != nil {
			t.Fatalf("Windows step 1 Next: %v", err)
		}
		if !tester.HasText("Step 2 of 2") || !tester.HasText("Startup & Privacy Defaults") {
			t.Fatalf("Windows step 2 missing expected text: %v", tester.Texts())
		}

		if err := tester.Click("Open at Login"); err != nil {
			t.Fatalf("Windows toggle Open at Login: %v", err)
		}
		if err := tester.Click("Get Started"); err != nil {
			t.Fatalf("Windows click Get Started: %v", err)
		}

		reloaded, err := app.NewSettingsStore(dir)
		if err != nil {
			t.Fatalf("reload store: %v", err)
		}
		got := reloaded.Get()
		if !got.OnboardingCompleted || !got.OpenAtLogin {
			t.Fatalf("reloaded Windows onboarding settings = (completed=%v, openAtLogin=%v), want (true, true)",
				got.OnboardingCompleted, got.OpenAtLogin)
		}
	})

	t.Run("Skip on step 1 persists OnboardingCompleted", func(t *testing.T) {
		dir := t.TempDir()
		store, err := app.NewSettingsStore(dir)
		if err != nil {
			t.Fatalf("NewSettingsStore: %v", err)
		}

		var st onboardingViewState
		tester := mygoui.NewTester(func(c *mygoui.Context) {
			renderOnboardingView(c, onboardingViewHooks{
				GOOS:     "darwin",
				Settings: store.Get(),
				State:    &st,
				OnSkip: func() {
					_, _ = store.Update(func(s *app.Settings) { s.OnboardingCompleted = true })
				},
			})
		}, 560, 440)

		if err := tester.Click("Skip"); err != nil {
			t.Fatalf("click Skip on step 1: %v", err)
		}

		reloaded, err := app.NewSettingsStore(dir)
		if err != nil {
			t.Fatalf("reload store: %v", err)
		}
		if !reloaded.Get().OnboardingCompleted {
			t.Fatal("expected OnboardingCompleted=true persisted after Skip")
		}
	})
}

func TestMultiDimensionalFilterStripAndLiveSuggestions(t *testing.T) {
	nowMs := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC).UnixMilli()
	state := domain.NewPanelState()
	state.Visible = true
	state.FilterOpen = true
	state.Items = sampleShortcutItems(nowMs)

	sourceApps := []domain.SourceApp{
		{AppID: "com.apple.Safari", DisplayName: "Safari", AccentHex: "#0EA5E9"},
		{AppID: "com.microsoft.VSCode", DisplayName: "VS Code", AccentHex: "#2563EB"},
	}

	var actions []domain.PanelAction
	moreOpen := false
	tester := mygoui.NewTester(func(c *mygoui.Context) {
		renderPanelView(c, state, panelViewHooks{
			Settings:     app.DefaultSettings(),
			SourceApps:   sourceApps,
			NowMs:        nowMs,
			MoreMenuOpen: &moreOpen,
			OnAction: func(a domain.PanelAction) {
				actions = append(actions, a)
				state, _ = domain.ReducePanel(state, a, domain.PanelConfig{}, nowMs)
			},
		})
	}, 1400, 380)

	actions = nil
	if err := tester.Click("Image"); err != nil {
		t.Fatalf("click Image filter chip: %v", err)
	}
	if len(actions) != 1 || !reflect.DeepEqual(actions[0], domain.ActionToggleKindFilter{Kind: domain.KindImage}) {
		t.Fatalf("kind filter actions = %#v", actions)
	}
	if !slices.Contains(state.FilterKinds, domain.KindImage) {
		t.Fatalf("state.FilterKinds = %v, want Image", state.FilterKinds)
	}

	actions = nil
	if err := tester.Click("7 Days"); err != nil {
		t.Fatalf("click 7 Days filter chip: %v", err)
	}
	if len(actions) != 1 || !reflect.DeepEqual(actions[0], domain.ActionSetDateRangeFilter{Range: domain.DateRange7Days}) {
		t.Fatalf("date range filter actions = %#v", actions)
	}
	if state.FilterDateRange != domain.DateRange7Days {
		t.Fatalf("state.FilterDateRange = %q, want 7d", state.FilterDateRange)
	}

	actions = nil
	if err := tester.Click("Safari"); err != nil {
		t.Fatalf("click Safari filter chip: %v", err)
	}
	if len(actions) != 1 || !reflect.DeepEqual(actions[0], domain.ActionToggleSourceAppFilter{AppID: "com.apple.Safari"}) {
		t.Fatalf("source app filter actions = %#v", actions)
	}
	if !slices.Contains(state.FilterSourceAppIDs, domain.AppID("com.apple.Safari")) {
		t.Fatalf("state.FilterSourceAppIDs = %v, want Safari", state.FilterSourceAppIDs)
	}

	if !tester.HasText("Filter · 3") {
		t.Fatalf("expected Filter · 3 badge (rendered: %v)", tester.Texts())
	}

	actions = nil
	if err := tester.Click("Clear"); err != nil {
		t.Fatalf("click Clear filters: %v", err)
	}
	if len(actions) != 1 || !reflect.DeepEqual(actions[0], domain.ActionClearSearchAndFilters{}) {
		t.Fatalf("clear filter actions = %#v", actions)
	}
	if state.HasActiveFilters() {
		t.Fatalf("expected all filters cleared, got kinds=%v apps=%v date=%q",
			state.FilterKinds, state.FilterSourceAppIDs, state.FilterDateRange)
	}

	state.FilterOpen = false
	state.SearchText = "saf"
	tester.Frame()
	if !tester.HasText("+ Safari") {
		t.Fatalf("expected live suggestion '+ Safari' (rendered: %v)", tester.Texts())
	}
	actions = nil
	if err := tester.Click("+ Safari"); err != nil {
		t.Fatalf("click live suggestion '+ Safari': %v", err)
	}
	if len(actions) != 1 || !reflect.DeepEqual(actions[0], domain.ActionToggleSourceAppFilter{AppID: "com.apple.Safari"}) {
		t.Fatalf("live app suggestion actions = %#v", actions)
	}

	state.SearchText = "link"
	tester.Frame()
	if !tester.HasText("+ Link") {
		t.Fatalf("expected live suggestion '+ Link' (rendered: %v)", tester.Texts())
	}
	actions = nil
	if err := tester.Click("+ Link"); err != nil {
		t.Fatalf("click live suggestion '+ Link': %v", err)
	}
	if len(actions) != 1 || !reflect.DeepEqual(actions[0], domain.ActionToggleKindFilter{Kind: domain.KindLink}) {
		t.Fatalf("live kind suggestion actions = %#v", actions)
	}
}

func TestPinboardManagementContextMenuCreationDeletionAndReorder(t *testing.T) {
	nowMs := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC).UnixMilli()
	state := domain.NewPanelState()
	state.Visible = true
	state.Pinboards = []domain.Pinboard{
		{ID: "pb-work", Name: "Work", ColorHex: "#10B981"},
		{ID: "pb-code", Name: "Snippets", ColorHex: "#2563EB"},
		{ID: "pb-design", Name: "Design", ColorHex: "#EC4899"},
	}
	state, _ = domain.ReducePanel(state, domain.ActionItemsLoaded{Items: sampleShortcutItems(nowMs)}, domain.PanelConfig{}, nowMs)

	var actions []domain.PanelAction
	var effects []domain.PanelEffect
	moreOpen := false

	tester := mygoui.NewTester(func(c *mygoui.Context) {
		renderPanelView(c, state, panelViewHooks{
			Settings:     app.DefaultSettings(),
			NowMs:        nowMs,
			MoreMenuOpen: &moreOpen,
			OnAction: func(a domain.PanelAction) {
				actions = append(actions, a)
				var eff []domain.PanelEffect
				state, eff = domain.ReducePanel(state, a, domain.PanelConfig{}, nowMs)
				effects = append(effects, eff...)
			},
		})
	}, 1400, 360)

	workRect, ok := tester.Find("Work")
	if !ok {
		t.Fatal("could not find Work tab rect")
	}
	designRect, ok := tester.Find("Design")
	if !ok {
		t.Fatal("could not find Design tab rect")
	}
	actions = nil
	tester.Press(workRect.X+workRect.W/2, workRect.Y+workRect.H/2)
	tester.Move(designRect.X+designRect.W/2, designRect.Y+designRect.H/2)
	tester.Release(designRect.X+designRect.W/2, designRect.Y+designRect.H/2)
	wantReorderPB := domain.ActionReorderPinboards{OrderedIDs: []domain.PinboardID{"pb-code", "pb-design", "pb-work"}}
	foundReorderPB := false
	for _, a := range actions {
		if reflect.DeepEqual(a, wantReorderPB) {
			foundReorderPB = true
		}
	}
	if !foundReorderPB {
		t.Fatalf("drag Work onto Design actions = %#v, want %#v", actions, wantReorderPB)
	}

	activePB := domain.PinboardID("pb-work")
	state.ActivePinboardID = &activePB
	tester.Frame()
	if !tester.HasText("first text snippet") || !tester.HasText("report.pdf") {
		t.Fatalf("expected active pinboard cards to render: %v", tester.Texts())
	}

	allClips := []domain.ClipItemID{"clip-1", "clip-2", "clip-3"}
	if got := reorderClipItemIDs(allClips, "clip-1", "clip-3"); !reflect.DeepEqual(got, []domain.ClipItemID{"clip-2", "clip-3", "clip-1"}) {
		t.Fatalf("reorderClipItemIDs(1->3) = %v, want [clip-2 clip-3 clip-1]", got)
	}
	if got := reorderClipItemIDs(allClips, "clip-3", "clip-1"); !reflect.DeepEqual(got, []domain.ClipItemID{"clip-3", "clip-1", "clip-2"}) {
		t.Fatalf("reorderClipItemIDs(3->1) = %v, want [clip-3 clip-1 clip-2]", got)
	}
	if got := reorderClipItemIDs(allClips, "clip-2", "clip-2"); got != nil {
		t.Fatalf("reorderClipItemIDs self-drop = %v, want nil", got)
	}
	if got := reorderPinboardIDs(state.Pinboards, "pb-work", "pb-work"); got != nil {
		t.Fatalf("reorderPinboardIDs self-drop = %v, want nil", got)
	}

	state.ActivePinboardID = nil
	tester.Frame()

	if err := tester.RightClick("Work"); err != nil {
		t.Fatalf("RightClick Work pinboard tab: %v", err)
	}
	actions = nil
	if err := tester.ChooseMenuItem("Edit Collection"); err != nil {
		t.Fatalf("ChooseMenuItem Edit Collection: %v", err)
	}
	if len(actions) != 1 || !reflect.DeepEqual(actions[0], domain.ActionBeginRenamePinboard{ID: "pb-work"}) {
		t.Fatalf("Edit Collection actions = %#v", actions)
	}
	if state.Modal.Kind != domain.ModalRenamingPinboard {
		t.Fatalf("Modal.Kind = %v, want ModalRenamingPinboard", state.Modal.Kind)
	}
	tester.Key(0, mygoui.KeyEscape)

	if err := tester.RightClick("Work"); err != nil {
		t.Fatalf("RightClick Work pinboard tab for delete: %v", err)
	}
	actions = nil
	if err := tester.ChooseMenuItem("Delete Collection"); err != nil {
		t.Fatalf("ChooseMenuItem Delete Collection: %v", err)
	}
	if len(actions) != 1 || !reflect.DeepEqual(actions[0], domain.ActionBeginDeletePinboard{ID: "pb-work"}) {
		t.Fatalf("Delete Collection actions = %#v", actions)
	}
	if state.Modal.Kind != domain.ModalConfirmDeletePinboard || !tester.HasText("Delete Collection?") {
		t.Fatalf("expected ModalConfirmDeletePinboard, modal=%+v texts=%v", state.Modal, tester.Texts())
	}

	effects = nil
	if err := tester.Click("Delete"); err != nil {
		t.Fatalf("click confirm Delete pinboard: %v", err)
	}
	foundDeleteEffect := false
	for _, ef := range effects {
		if del, ok := ef.(domain.EffectDeletePinboard); ok && del.ID == "pb-work" {
			foundDeleteEffect = true
		}
	}
	if !foundDeleteEffect {
		t.Fatalf("expected EffectDeletePinboard{ID: pb-work}, got %#v", effects)
	}

	actions = nil
	effects = nil
	if err := tester.Click("New Collection"); err != nil {
		t.Fatalf("click New Collection button: %v", err)
	}
	if state.Modal.Kind != domain.ModalCreatingPinboard {
		t.Fatalf("Modal.Kind = %v, want ModalCreatingPinboard", state.Modal.Kind)
	}
	tester.Type("Prompts")
	if err := tester.Click("Create"); err != nil {
		t.Fatalf("click Create pinboard: %v", err)
	}
	foundCreateEffect := false
	for _, ef := range effects {
		if cr, ok := ef.(domain.EffectCreatePinboard); ok && cr.Name == "Prompts" {
			foundCreateEffect = true
		}
	}
	if !foundCreateEffect {
		t.Fatalf("expected EffectCreatePinboard{Name: Prompts}, got %#v", effects)
	}
}

func TestPanelLoadMoreButtonAndUnboundedCardStream(t *testing.T) {
	nowMs := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC).UnixMilli()
	state := domain.NewPanelState()
	state.Visible = true
	state.Items = []domain.ClipCardSummary{
		{ID: "clip-1", Kind: domain.KindText, PreviewText: "first clip", UpdatedAtMs: nowMs},
		{ID: "clip-2", Kind: domain.KindText, PreviewText: "second clip", UpdatedAtMs: nowMs - 1000},
	}

	settings := app.DefaultSettings()
	settings.Locale = app.LocaleEn
	hasMore := false
	loadingMore := false
	loadMoreCalls := 0
	moreOpen := false

	tester := mygoui.NewTester(func(c *mygoui.Context) {
		renderPanelView(c, state, panelViewHooks{
			Settings:         settings,
			NowMs:            nowMs,
			MoreMenuOpen:     &moreOpen,
			HasMoreClips:     hasMore,
			LoadingMoreClips: loadingMore,
			OnLoadMore: func() {
				loadMoreCalls++
			},
		})
	}, 1400, 360)

	if tester.HasText("Load more") {
		t.Fatalf("Load more button should be hidden when HasMoreClips=false (texts=%v)", tester.Texts())
	}

	hasMore = true
	tester.Frame()
	if !tester.HasText("Load more") {
		t.Fatalf("expected Load more button when HasMoreClips=true (texts=%v)", tester.Texts())
	}
	if err := tester.Click("Load more"); err != nil {
		t.Fatalf("click Load more button: %v", err)
	}
	if loadMoreCalls != 1 {
		t.Fatalf("loadMoreCalls = %d, want 1", loadMoreCalls)
	}

	loadingMore = true
	tester.Frame()
	if !tester.HasText("Loading…") {
		t.Fatalf("expected Loading… label while LoadingMoreClips=true (texts=%v)", tester.Texts())
	}
	if err := tester.Click("Loading…"); err != nil {
		t.Fatalf("click disabled Loading… button: %v", err)
	}
	if loadMoreCalls != 1 {
		t.Fatalf("clicking while LoadingMoreClips=true should not re-trigger OnLoadMore, got %d", loadMoreCalls)
	}

	settings.Locale = app.LocaleZhHans
	loadingMore = false
	tester.Frame()
	if !tester.HasText("加载更多") {
		t.Fatalf("expected zh-Hans 加载更多 label (texts=%v)", tester.Texts())
	}
	loadingMore = true
	tester.Frame()
	if !tester.HasText("加载中…") {
		t.Fatalf("expected zh-Hans 加载中… label (texts=%v)", tester.Texts())
	}

	many := make([]domain.ClipCardSummary, 205)
	for i := range many {
		many[i] = domain.ClipCardSummary{
			ID:          domain.ClipItemID(fmt.Sprintf("clip-%03d", i+1)),
			Kind:        domain.KindText,
			PreviewText: fmt.Sprintf("item-body-%03d", i+1),
			UpdatedAtMs: nowMs - int64(i)*1000,
		}
	}
	state.Items = many
	hasMore = false
	loadingMore = false
	tester.Frame()
	if !tester.HasText("item-body-205") {
		t.Fatalf("expected card 205 beyond old 200 cap to render")
	}
}

func TestTrimClipsPageAndAutoUpdateLoop(t *testing.T) {
	t.Run("trimClipsPage detects extra sentinel item", func(t *testing.T) {
		exact := make([]domain.ClipCardSummary, maxPanelCards)
		page, hasMore := trimClipsPage(exact)
		if len(page) != maxPanelCards || hasMore {
			t.Fatalf("trimClipsPage(%d) = (%d, %v), want (%d, false)", maxPanelCards, len(page), hasMore, maxPanelCards)
		}

		withSentinel := make([]domain.ClipCardSummary, maxPanelCards+1)
		page, hasMore = trimClipsPage(withSentinel)
		if len(page) != maxPanelCards || !hasMore {
			t.Fatalf("trimClipsPage(%d) = (%d, %v), want (%d, true)", maxPanelCards+1, len(page), hasMore, maxPanelCards)
		}
	})

	t.Run("startAutoUpdateLoop ticks and exits cleanly on cancel", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		var ticks atomic.Int32
		done := make(chan struct{})
		startAutoUpdateLoop(ctx, 5*time.Millisecond, 10*time.Millisecond, func() {
			if ticks.Add(1) == 2 {
				cancel()
				close(done)
			}
		})
		select {
		case <-done:
		case <-time.After(500 * time.Millisecond):
			cancel()
			t.Fatalf("timed out waiting for auto-update loop ticks (got %d)", ticks.Load())
		}
		afterCancel := ticks.Load()
		time.Sleep(30 * time.Millisecond)
		if ticks.Load() > afterCancel+1 {
			t.Fatalf("loop continued ticking after cancel: before=%d after=%d", afterCancel, ticks.Load())
		}
	})

	t.Run("maybeRunAutoUpdateCheck skips cleanly when disabled", func(t *testing.T) {
		dir := t.TempDir()
		settings, err := app.NewSettingsStore(dir)
		if err != nil {
			t.Fatalf("NewSettingsStore: %v", err)
		}
		a := &openPasteApp{settings: settings}
		a.maybeRunAutoUpdateCheck()
		if a.settingsState.UpdateChecking || a.settingsState.UpdateStatus != "" || a.settingsState.UpdateError != "" {
			t.Fatalf("expected no-op when updater disabled, got %+v", a.settingsState)
		}
		_, _ = settings.Update(func(s *app.Settings) { s.AutoCheckUpdates = false })
		a.maybeRunAutoUpdateCheck()
		if a.settingsState.UpdateChecking || a.settingsState.UpdateStatus != "" || a.settingsState.UpdateError != "" {
			t.Fatalf("expected no-op when AutoCheckUpdates=false, got %+v", a.settingsState)
		}
	})
}

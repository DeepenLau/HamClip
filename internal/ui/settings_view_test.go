package ui

import (
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/DeepenLau/HamClip/internal/app"
	"github.com/DeepenLau/HamClip/internal/domain"
	"github.com/DeepenLau/HamClip/internal/ui/i18n"
	mygoui "github.com/egoist/mygo/ui"
)

// settingsWindow is the settings window as a user of the app meets it: the
// view on a real settings file, with the app's own handling of shortcuts
// over a pretend operating system.
type settingsWindow struct {
	*mygoui.Tester
	t     *testing.T
	dir   string
	hooks settingsViewHooks
	app   *hamClipApp

	// registered are the shortcuts the system would act on now.
	registered map[string]bool
	taken      map[string]error
	calls      []string
}

func openSettingsWindow(t *testing.T, mutate func(*app.Settings)) *settingsWindow {
	t.Helper()
	dir := t.TempDir()
	store, err := app.NewSettingsStore(dir)
	if err != nil {
		t.Fatalf("NewSettingsStore: %v", err)
	}
	if _, err := store.Update(func(s *app.Settings) {
		s.Locale = app.LocaleEn
		s.ToggleShortcut = "Cmd+Ctrl+V"
		if mutate != nil {
			mutate(s)
		}
	}); err != nil {
		t.Fatalf("prepare settings: %v", err)
	}
	w := &settingsWindow{t: t, dir: dir, app: &hamClipApp{settings: store}, registered: map[string]bool{}, taken: map[string]error{}}
	w.app.shortcuts = newGlobalShortcuts(store.Get(), map[shortcutSlot]func(){slotToggle: func() {}, slotPause: func() {}},
		func(acc string, _ func()) error {
			if err := w.taken[acc]; err != nil {
				return err
			}
			w.registered[acc] = true
			return nil
		},
		func(acc string) { delete(w.registered, acc) },
	)
	call := func(name string) func() { return func() { w.calls = append(w.calls, name) } }
	w.hooks = settingsViewHooks{
		GOOS: "darwin", Version: "1.2.3", DataDir: dir, State: &w.app.settingsState,
		OnUpdateSettings: func(mutate func(*app.Settings)) error {
			_, err := store.Update(mutate)
			return err
		},
		OnApplyShortcut: w.app.applyShortcut, OnRecording: w.app.recordingShortcut,
		OnClearHistory: call("clear"), OnOpenDataFolder: call("folder"), OnCheckForUpdates: call("check"),
		OnInstallUpdate: call("install"), OnOpenOnboarding: call("guide"),
	}
	w.Tester = mygoui.NewTester(func(c *mygoui.Context) {
		w.hooks.Settings = store.Get()
		renderSettingsView(c, w.hooks)
	}, settingsWindowWidth, settingsWindowHeight)
	return w
}

func (w *settingsWindow) settings() app.Settings { return w.app.settings.Get() }

func (w *settingsWindow) click(names ...string) {
	w.t.Helper()
	for _, name := range names {
		if err := w.Click(name); err != nil {
			w.t.Fatalf("click %q: %v", name, err)
		}
	}
}

func (w *settingsWindow) clickControl(role mygoui.Role, name string) {
	w.t.Helper()
	x, y := w.centre(role, name)
	w.ClickAt(x, y)
}

func (w *settingsWindow) centre(role mygoui.Role, name string) (x, y float32) {
	w.t.Helper()
	info, ok := w.AccessByRole(role, name)
	if !ok {
		w.t.Fatalf("no %v named %q in %v", role, name, w.Texts())
	}
	return info.Bounds.X + info.Bounds.W/2, info.Bounds.Y + info.Bounds.H/2
}

func (w *settingsWindow) wantText(texts ...string) {
	w.t.Helper()
	for _, text := range texts {
		if !w.HasText(text) {
			w.t.Fatalf("missing %q in %q", text, w.Texts())
		}
	}
}

func (w *settingsWindow) wantRegistered(accs ...string) {
	w.t.Helper()
	if got := slices.Sorted(maps.Keys(w.registered)); !slices.Equal(got, accs) {
		w.t.Fatalf("shortcuts live in the system = %q, want %q", got, accs)
	}
}

const recordingPrompt = "Press keys, Esc cancels"

func TestSettingsAllFiveTabsAndPersistence(t *testing.T) {
	w := openSettingsWindow(t, nil)
	w.hooks.SourceApps = []domain.SourceApp{
		{AppID: "com.example.browser", DisplayName: "Browser One"},
		{AppID: "com.example.vault", DisplayName: "Vault"},
	}
	before := w.settings()

	w.wantText("General", "Layout", "Horizontal", "Shortcuts", "Privacy", "Data & Updates")
	for _, name := range []string{"Open at Login", "Menu Bar Icon", "Sound Effects", "Paste Directly", "Always Paste as Plain Text"} {
		w.clickControl(mygoui.RoleSwitch, name)
	}
	w.click("Appearance: Dark", "Language: 简体中文")
	w.wantText("通用", "布局", "横屏", "快捷键", "隐私", "数据与更新", "开机启动", "深色，简体中文")
	w.click("布局", "展示形式：竖屏", "竖屏样式：分栏预览")
	w.wantText("展示形式", "竖屏样式", "分栏预览", "竖屏，分栏预览")
	w.click("通用", "语言：English")
	w.wantText("Open at Login", "Layout", "Vertical, Split", "Dark, English")
	w.click("Layout")
	w.wantText("Panel Layout", "Vertical Style", "Vertical, Split")

	w.click("Shortcuts", "Press Again While Open: Next Collection", "Paste as Plain Text: ⌥ ↩", "Quick Paste First 9: ⌥ 1–9")
	for _, step := range []struct {
		button string
		key    mygoui.Key
	}{
		{"Show Panel shortcut: ⌃ ⌘ V", mygoui.KeyB},
		{"Pause Capture shortcut: Click to set", mygoui.KeyP},
		{"Previous Collection shortcut: ⌘ ←", mygoui.KeyJ},
		{"Next Collection shortcut: ⌘ →", mygoui.KeyK},
		{"Paste Queue shortcut: ⇧ ⌘ C", mygoui.KeyU},
	} {
		w.click(step.button)
		w.Key(mygoui.Super|mygoui.Shift, step.key)
	}

	w.click("Privacy")
	for _, name := range []string{"Show Panel While Sharing Screen", "Ignore Confidential Content", "Ignore Temporary Content", "Fetch Link Previews"} {
		w.clickControl(mygoui.RoleSwitch, name)
	}
	w.click("Add an app to ignore", "Vault", "Add an app to ignore", "Browser One")
	w.wantText("Vault", "Browser One", "Ignored apps: 2")
	w.click("Stop ignoring Browser One")
	w.wantText("Ignored apps: 1")

	w.click("Data & Updates", "Keep History: 1 Week")
	w.wantText("Keeps 1 week", "1.2.3")
	w.clickControl(mygoui.RoleSwitch, "Check for Updates Automatically")
	w.click("Open Folder", "Check Now", "Open Guide", "Clear…")
	if want := []string{"folder", "check", "guide"}; !slices.Equal(w.calls, want) {
		t.Fatalf("actions before the second click = %q, want %q", w.calls, want)
	}
	w.clickControl(mygoui.RoleButton, "Cancel")
	w.click("Clear…")
	w.clickControl(mygoui.RoleButton, "Clear")
	if w.calls[len(w.calls)-1] != "clear" {
		t.Fatalf("history not cleared after the second click: %q", w.calls)
	}
	w.wantText("Cleared", "No history yet")

	reopened, err := app.NewSettingsStore(w.dir)
	if err != nil {
		t.Fatalf("reopen settings: %v", err)
	}
	want := before
	want.OpenAtLogin, want.ShowTrayIcon, want.SoundEnabled, want.AlwaysPastePlainText = true, false, false, true
	want.PasteDirectly = false
	want.PanelLayout = app.PanelLayoutVertical
	want.VerticalStyle = app.VerticalStyleSplit
	want.Appearance, want.Locale = app.AppearanceDark, app.LocaleEn
	want.ReopenBehavior, want.PlainTextModifier, want.QuickPasteModifier = app.ReopenNextPinboard, app.ModAlt, app.ModAlt
	want.ToggleShortcut, want.PauseShortcut = "Cmd+Shift+B", "Cmd+Shift+P"
	want.PrevPinboardShortcut, want.NextPinboardShortcut = "Cmd+Shift+J", "Cmd+Shift+K"
	want.PasteQueueShortcut = "Cmd+Shift+U"
	want.ShowDuringScreenSharing, want.IgnoreConfidential, want.IgnoreTransient, want.FetchLinkPreviews = true, false, false, false
	want.IgnoredApps = []domain.AppID{"com.example.vault"}
	want.Retention, want.AutoCheckUpdates = app.Retention1Week, false
	if got := reopened.Get(); !reflect.DeepEqual(got, want) {
		t.Fatalf("settings after reopening the file:\n got %+v\nwant %+v", got, want)
	}

	// Every setting the window shows was changed.
	changed, was, is := 0, reflect.ValueOf(before), reflect.ValueOf(want)
	for i := range was.NumField() {
		if !reflect.DeepEqual(was.Field(i).Interface(), is.Field(i).Interface()) {
			changed++
		} else if name := was.Type().Field(i).Name; name != "PanelHeight" && name != "OnboardingCompleted" && name != "Locale" && name != "LastNotifiedUpdateVersion" && name != "ImportAllowedDir" {
			t.Errorf("%s was not exercised", name)
		}
	}
	if changed != 23 {
		t.Errorf("changed %d settings, want 23 besides the language", changed)
	}
}

func TestSettingsVerticalStyleActivatesVerticalLayout(t *testing.T) {
	t.Run("clicking Accordion switches Horizontal to Vertical in one click", func(t *testing.T) {
		w := openSettingsWindow(t, nil)
		w.click("Layout")
		w.wantText("Horizontal", "Panel Layout", "Vertical Style")

		w.click("Vertical Style: Accordion")
		got := w.settings()
		if got.PanelLayout != app.PanelLayoutVertical || got.VerticalStyle != app.VerticalStyleAccordion {
			t.Fatalf("after clicking Accordion: layout=%q style=%q, want vertical/accordion", got.PanelLayout, got.VerticalStyle)
		}
		w.wantText("Vertical, Accordion", "Keeps a narrow list and expands only the focused clip.")
	})

	t.Run("clicking already-selected Cards activates Vertical layout", func(t *testing.T) {
		w := openSettingsWindow(t, nil)
		w.click("Layout", "Vertical Style: Cards")
		got := w.settings()
		if got.PanelLayout != app.PanelLayoutVertical || got.VerticalStyle != app.VerticalStyleCards {
			t.Fatalf("after clicking Cards: layout=%q style=%q, want vertical/cards", got.PanelLayout, got.VerticalStyle)
		}
		w.wantText("Vertical, Cards", "Stacks clip cards vertically beside your cursor.")
	})
}

func TestRecordingShortcut(t *testing.T) {
	const toggle = "Show Panel shortcut: ⌃ ⌘ V"
	record := func(t *testing.T) *settingsWindow {
		w := openSettingsWindow(t, nil)
		w.click("Shortcuts", toggle)
		w.wantText(recordingPrompt)
		w.wantRegistered()
		return w
	}
	stillRecording := func(w *settingsWindow) {
		w.t.Helper()
		w.wantText(recordingPrompt)
		w.wantRegistered()
	}
	kept := func(w *settingsWindow) {
		w.t.Helper()
		w.wantRegistered("Cmd+Ctrl+V")
		if got := w.settings().ToggleShortcut; got != "Cmd+Ctrl+V" {
			w.t.Fatalf("stored shortcut = %q, want the old one", got)
		}
	}

	t.Run("works at once", func(t *testing.T) {
		w := record(t)
		w.Key(mygoui.Super|mygoui.Shift, mygoui.KeyB)
		w.wantRegistered("Cmd+Shift+B")
		w.wantText("⇧⌘B to open")
	})
	t.Run("Option with a letter records the letter", func(t *testing.T) {
		w := record(t)
		w.KeyAt(mygoui.Alt, mygoui.KeyP)
		w.wantRegistered("Alt+P")
	})
	t.Run("a function key needs no modifier", func(t *testing.T) {
		w := record(t)
		w.Key(0, mygoui.KeyF5)
		w.wantRegistered("F5")
	})
	t.Run("Esc keeps the old one", func(t *testing.T) {
		w := record(t)
		w.Key(0, mygoui.KeyEscape)
		if w.HasText(recordingPrompt) {
			t.Fatal("still recording")
		}
		kept(w)
	})
	t.Run("a held modifier waits for the key", func(t *testing.T) {
		w := record(t)
		w.CodeDown(mygoui.Super, mygoui.CodeSuperLeft)
		stillRecording(w)
		if alerts := w.Alerts(); len(alerts) > 0 {
			t.Fatalf("alerts = %q", alerts)
		}
	})
	t.Run("a key without a modifier is refused", func(t *testing.T) {
		w := record(t)
		w.Key(0, mygoui.KeyB)
		w.wantText("Include at least one of ⌃, ⌥, ⌘")
		stillRecording(w)
		w.Key(mygoui.Shift, mygoui.KeyB)
		stillRecording(w)
		w.Key(mygoui.Ctrl, mygoui.KeyB)
		w.wantRegistered("Ctrl+B")
	})
	t.Run("another slot's shortcut is refused by name", func(t *testing.T) {
		w := record(t)
		w.Key(mygoui.Super, mygoui.KeyRight)
		w.wantText("⌘ → is already used for “Next Collection”. Try another combination.")
		stillRecording(w)
		w.Key(0, mygoui.KeyEscape)
		kept(w)
	})
	t.Run("quitting cannot be recorded", func(t *testing.T) {
		w := record(t)
		w.Key(mygoui.Super, mygoui.KeyQ)
		w.wantText("⌘ Q closes or quits apps. Try another combination.")
		stillRecording(w)
	})
	t.Run("a shortcut the system refuses leaves the old one", func(t *testing.T) {
		w := record(t)
		w.taken["Cmd+Shift+B"] = errors.New("in use by another app")
		w.Key(mygoui.Super|mygoui.Shift, mygoui.KeyB)
		w.wantText("Could not set ⇧ ⌘ B: in use by another app", toggle)
		kept(w)
	})
}

func TestShortcutsAreLiveAgainHoweverRecordingEnds(t *testing.T) {
	for name, leave := range map[string]func(w *settingsWindow){
		"recorded":            func(w *settingsWindow) { w.Key(mygoui.Super|mygoui.Shift, mygoui.KeyB) },
		"Esc":                 func(w *settingsWindow) { w.Key(0, mygoui.KeyEscape) },
		"the button again":    func(w *settingsWindow) { w.click(recordingPrompt) },
		"a click elsewhere":   func(w *settingsWindow) { w.click("Paste as Plain Text") },
		"another tab":         func(w *settingsWindow) { w.click("Privacy") },
		"the window blurs":    func(w *settingsWindow) { w.SetWindowActive(false) },
		"the window hides":    func(w *settingsWindow) { w.app.stopRecordingShortcut(); w.Frame() },
		"the window reopens":  func(w *settingsWindow) { w.app.settingsState.reset(w.app.recordingShortcut); w.Frame() },
		"focus moves on":      func(w *settingsWindow) { w.SetFocused(false) },
		"hidden, then blurs":  func(w *settingsWindow) { w.app.stopRecordingShortcut(); w.SetWindowActive(false) },
		"blurs, then reopens": func(w *settingsWindow) { w.SetWindowActive(false); w.app.settingsState.reset(w.app.recordingShortcut) },
	} {
		t.Run(name, func(t *testing.T) {
			w := openSettingsWindow(t, func(s *app.Settings) { s.PauseShortcut = "Cmd+Alt+P" })
			w.wantRegistered("Cmd+Alt+P", "Cmd+Ctrl+V")
			w.click("Shortcuts", "Next Collection shortcut: ⌘ →")
			w.wantRegistered()
			leave(w)
			if w.HasText(recordingPrompt) {
				t.Fatal("still recording")
			}
			w.wantRegistered("Cmd+Alt+P", "Cmd+Ctrl+V")
		})
	}

	t.Run("from one shortcut to the next", func(t *testing.T) {
		w := openSettingsWindow(t, nil)
		w.click("Shortcuts", "Next Collection shortcut: ⌘ →", "Previous Collection shortcut: ⌘ ←")
		w.wantRegistered()
		w.Key(0, mygoui.KeyEscape)
		w.wantRegistered("Cmd+Ctrl+V")
	})
}

func TestShortcutsGoBackToDefaultAndPauseToNone(t *testing.T) {
	w := openSettingsWindow(t, func(s *app.Settings) {
		s.PauseShortcut = "Cmd+Alt+P"
		s.NextPinboardShortcut = "Cmd+]"
	})
	w.click("Shortcuts")
	if _, ok := w.Access("Previous Collection: Reset to Default"); ok {
		t.Error("an unchanged shortcut offers a reset")
	}
	w.click("Pause Capture: Clear", "Next Collection: Reset to Default")
	w.wantRegistered("Cmd+Ctrl+V")
	w.wantText("Click to set")
	if got := w.settings(); got.PauseShortcut != "" || got.NextPinboardShortcut != app.DefaultNextPinboardShortcut {
		t.Errorf("stored pause %q and next %q", got.PauseShortcut, got.NextPinboardShortcut)
	}

	w.click("Show Panel shortcut: ⌃ ⌘ V")
	w.Key(mygoui.Super, mygoui.KeyBracketRight)
	w.click("Next Collection shortcut: ⌘ →")
	w.Key(mygoui.Super, mygoui.KeyK)
	w.click("Previous Collection shortcut: ⌘ ←")
	w.Key(mygoui.Super, mygoui.KeyRight)
	w.click("Next Collection: Reset to Default")
	w.wantText("⌘ → is already used for “Previous Collection”. Try another combination.", "Next Collection shortcut: ⌘ K")
}

const (
	captionIdle    = "Point at a setting to see what it does above."
	captionSound   = "A soft sound when you paste or copy from HamClip."
	captionMenuBar = "The icon sits at the right of the menu bar. Open it to pause capture."
)

func TestPreviewWaitsForThePointerToRest(t *testing.T) {
	w := openSettingsWindow(t, nil)
	soundX, soundY := w.centre(mygoui.RoleSwitch, "Sound Effects")
	_, menuY := w.centre(mygoui.RoleSwitch, "Menu Bar Icon")
	labelX := soundX - 300

	w.Move(labelX, menuY)
	w.Advance(60 * time.Millisecond)
	w.Move(labelX, soundY)
	w.Advance(60 * time.Millisecond)
	w.wantText(captionIdle)
	w.Advance(80 * time.Millisecond)
	w.wantText(captionSound)

	w.Press(labelX, menuY)
	w.wantText(captionMenuBar)
	w.Release(labelX, menuY)
	if !w.settings().ShowTrayIcon {
		t.Error("a click on the title changed the setting")
	}
	w.Move(2, 600)
	w.Advance(time.Second)
	w.wantText(captionMenuBar)
}

func TestPreviewFollowsTheKeyboardAtOnce(t *testing.T) {
	w := openSettingsWindow(t, nil)
	for range 20 {
		if w.Focused("Sound Effects") {
			break
		}
		w.Key(0, mygoui.KeyTab)
	}
	w.wantText(captionSound)
	w.Key(0, mygoui.KeySpace)
	w.wantText("No sound when you paste or copy from HamClip.")
}

func TestPreviewScene(t *testing.T) {
	scene := func(focus settingID, mutate func(*app.Settings)) previewScene {
		s := app.DefaultSettings()
		if mutate != nil {
			mutate(&s)
		}
		return buildPreviewScene(previewInput{Settings: s, Focus: focus, Lang: i18n.LangEn, GOOS: "darwin", DataDir: "~/data"})
	}
	shown := func(s previewScene) (n int) {
		for _, card := range s.Cards {
			n += int(unit(card.Shown))
		}
		return n
	}

	for policy, want := range map[app.RetentionPolicy]int{
		app.Retention1Day: 1, app.Retention1Week: 2, app.Retention1Month: 3, app.Retention1Year: 4, app.RetentionForever: 5,
	} {
		if got := shown(scene(settingRetention, func(s *app.Settings) { s.Retention = policy })); got != want {
			t.Errorf("keeping %s shows %d cards, want %d", policy, got, want)
		}
	}
	for _, shares := range []bool{false, true} {
		s := scene(settingScreenSharing, func(s *app.Settings) { s.ShowDuringScreenSharing = shares })
		if s.PanelShown != shares || !s.SharedView {
			t.Errorf("sharing %v: panel shown %v, others' view %v", shares, s.PanelShown, s.SharedView)
		}
	}
	for layout, wantVertical := range map[app.PanelLayout]bool{
		app.PanelLayoutHorizontal: false,
		app.PanelLayoutVertical:   true,
	} {
		s := scene(settingPanelLayout, func(s *app.Settings) { s.PanelLayout = layout })
		if s.Vertical != wantVertical {
			t.Errorf("panel layout %s: Vertical = %v, want %v", layout, s.Vertical, wantVertical)
		}
		if s.Caption == "" {
			t.Errorf("panel layout %s: empty caption", layout)
		}
	}
	seenVStyleCaps := map[string]bool{}
	for _, style := range []app.VerticalPanelStyle{
		app.VerticalStyleCards,
		app.VerticalStyleSplit,
		app.VerticalStyleAccordion,
	} {
		// Focusing Vertical Style demonstrates that vertical style even when PanelLayout is Horizontal.
		s := scene(settingVerticalStyle, func(s *app.Settings) {
			s.PanelLayout = app.PanelLayoutHorizontal
			s.VerticalStyle = style
		})
		if !s.Vertical || s.VerticalStyle != style {
			t.Errorf("vertical style %s: Vertical=%v VerticalStyle=%q, want true/%q", style, s.Vertical, s.VerticalStyle, style)
		}
		if s.Caption == "" || seenVStyleCaps[s.Caption] {
			t.Errorf("vertical style %s: caption %q should be non-empty and distinct", style, s.Caption)
		}
		seenVStyleCaps[s.Caption] = true
	}
	for _, always := range []bool{false, true} {
		set := func(s *app.Settings) { s.AlwaysPastePlainText = always }
		if got := scene(settingAlwaysPlain, set).PlainText; got != always {
			t.Errorf("always plain %v pastes plain %v", always, got)
		}
		if got := scene(settingPlainModifier, set).PlainText; got == always {
			t.Errorf("the modifier does not turn plain text around when always plain is %v", always)
		}
	}
	for direct, says := range map[bool]string{true: "pastes into the app", false: "only copies"} {
		if got := scene(settingPasteDirectly, func(s *app.Settings) { s.PasteDirectly = direct }).Caption; !strings.Contains(got, says) {
			t.Errorf("paste directly %v says %q", direct, got)
		}
	}
	if s := scene(settingNextPinboard, nil); s.Tab != 1 || shown(s) != 1 || !slices.Equal(s.Keys, []string{"⌘", "→"}) {
		t.Errorf("next Collection: tab %d, %d cards, keys %q", s.Tab, shown(s), s.Keys)
	}
	if s := scene(settingPrevPinboard, nil); s.Tab != len(previewTabs)-1 || shown(s) != 1 {
		t.Errorf("previous Collection: tab %d, %d cards", s.Tab, shown(s))
	}
	if s := scene(settingReopen, nil); s.PanelShown {
		t.Error("pressing again leaves the panel open")
	}
	if s := scene(settingReopen, func(s *app.Settings) { s.ReopenBehavior = app.ReopenNextPinboard }); !s.PanelShown || s.Tab != 1 {
		t.Error("pressing again does not go to the next Collection")
	}
	s := scene(settingQuickModifier, func(s *app.Settings) { s.QuickPasteModifier = app.ModAlt })
	if want := quickPasteSlotLabel(app.ModAlt, 1); s.Cards[1].Slot != want || !slices.Equal(s.Keys, []string{"⌥", "1"}) {
		t.Errorf("quick paste: second card %q, want %q; keys %q", s.Cards[1].Slot, want, s.Keys)
	}
	if scene(settingTrayIcon, func(s *app.Settings) { s.ShowTrayIcon = false }).TrayIcon {
		t.Error("hidden menu bar icon is shown")
	}
	if scene(settingLinkPreviews, func(s *app.Settings) { s.FetchLinkPreviews = false }).LinkPreview {
		t.Error("link preview shown without fetching")
	}
	for _, ignores := range []bool{true, false} {
		set := func(s *app.Settings) { s.IgnoreConfidential, s.IgnoreTransient = ignores, ignores }
		for _, id := range []settingID{settingConfidential, settingTransient} {
			if ghost := scene(id, set).Ghost; ghost == nil || ghost.Recorded == ignores {
				t.Errorf("%s with ignoring %v: %+v", id, ignores, ghost)
			}
		}
	}
	if scene(settingIgnoredApps, nil).Ghost != nil {
		t.Error("an app shows as ignored without any")
	}

	in := previewInput{Settings: app.DefaultSettings(), Focus: settingIgnoredApps, Lang: i18n.LangEn, Ignored: &appFace{Name: "Vault"}}
	if ghost := buildPreviewScene(in).Ghost; ghost == nil || ghost.Recorded || ghost.Face.Name != "Vault" {
		t.Errorf("ignored app: %+v", ghost)
	}
	in.Focus, in.Clear = settingClearHistory, clearAsking
	if shown(buildPreviewScene(in)) == 0 {
		t.Error("history is gone before the second click")
	}
	in.Clear = clearDone
	if shown(buildPreviewScene(in)) != 0 {
		t.Error("history still shows after clearing")
	}
	if caption := scene(settingDataFolder, nil).Caption; !strings.Contains(caption, "~/data") {
		t.Errorf("data folder caption = %q", caption)
	}
}

func TestIgnoredAppsShowNamesAndShrinkToIcons(t *testing.T) {
	w := openSettingsWindow(t, func(s *app.Settings) { s.IgnoredApps = []domain.AppID{"COM.EXAMPLE.VAULT", "org.unknown.tool"} })
	w.hooks.SourceApps = []domain.SourceApp{{AppID: "com.example.vault", DisplayName: "Vault"}}
	w.click("Privacy")
	w.wantText("Vault", "org.unknown.tool")

	w.click("Add an app to ignore")
	w.Type("a.exe")
	w.Key(0, mygoui.KeyEnter)
	w.wantText("a.exe")
	w.click("Add an app to ignore")
	w.Type("b.exe")
	w.click("Ignore “b.exe”")
	if chip, _ := w.Access("org.unknown.tool"); chip.Bounds.W > 80 {
		t.Errorf("four ignored apps still show their names: %+v", chip.Bounds)
	}
	for _, name := range []string{"Vault", "org.unknown.tool", "a.exe", "b.exe"} {
		if _, ok := w.Access(name); !ok {
			t.Errorf("no accessible name for %s", name)
		}
	}
	w.click("Stop ignoring org.unknown.tool")
	want := []domain.AppID{"COM.EXAMPLE.VAULT", "a.exe", "b.exe"}
	if got := w.settings().IgnoredApps; !slices.Equal(got, want) {
		t.Errorf("ignored = %q, want %q", got, want)
	}
}

func TestIgnoreAnAppWithTheKeyboard(t *testing.T) {
	w := openSettingsWindow(t, nil)
	w.hooks.SourceApps = []domain.SourceApp{{AppID: "a", DisplayName: "Mail"}, {AppID: "b", DisplayName: "Maps"}, {AppID: "c", DisplayName: "Notes"}}
	w.click("Privacy", "Add an app to ignore")
	w.Type("ma")
	w.Key(0, mygoui.KeyDown)
	w.Key(0, mygoui.KeyEnter)
	if got := w.settings().IgnoredApps; !slices.Equal(got, []domain.AppID{"b"}) {
		t.Errorf("ignored = %q, want the second match", got)
	}
	w.click("Add an app to ignore")
	w.Key(0, mygoui.KeyEscape)
	if w.HasText("Recently copied from") {
		t.Error("Esc leaves the list open")
	}
}

func TestAppChoices(t *testing.T) {
	recent := []domain.SourceApp{{AppID: "com.a.mail", DisplayName: "Mail"}, {AppID: "com.a.vault", DisplayName: "Vault"}}
	installed := []domain.SourceApp{{AppID: "com.a.maps", DisplayName: "Maps"}, {AppID: "com.a.mail", DisplayName: "Mail"}}
	list := func(query string, installed []domain.SourceApp) string {
		var out []string
		for _, choice := range appChoices(query, recent, installed, []domain.AppID{"com.a.VAULT"}, i18n.LangEn) {
			switch {
			case choice.Heading != "":
				out = append(out, "#"+choice.Heading)
			case choice.AsTyped:
				out = append(out, "+"+string(choice.App.AppID))
			default:
				out = append(out, sourceAppName(choice.App))
			}
		}
		return strings.Join(out, " ")
	}
	for _, tt := range []struct {
		query     string
		installed []domain.SourceApp
		want      string
	}{
		{"", installed, "#Recently copied from Mail #Installed apps Maps"},
		{"", nil, "#Recently copied from Mail"},
		{"map", installed, "#Installed apps Maps"},
		{" slack.exe ", nil, "+slack.exe"},
		{"mail", nil, "#Recently copied from Mail"},
		{"a.mail", nil, "#Recently copied from Mail +a.mail"},
		{"COM.A.MAIL", nil, "#Recently copied from Mail"},
		{"com.a.vault", nil, ""},
	} {
		if got := list(tt.query, tt.installed); got != tt.want {
			t.Errorf("search %q = %q, want %q", tt.query, got, tt.want)
		}
	}
}

func TestInstalledAppsArriveLater(t *testing.T) {
	loaded := make(chan struct{}, 1)
	release := make(chan struct{})
	installed := &installedApps{
		list: func() ([]domain.SourceApp, error) {
			<-release
			return []domain.SourceApp{{AppID: "com.a.maps", DisplayName: "Maps"}}, nil
		},
		icon:   func(string, int) ([]byte, error) { return nil, errors.New("no icon") },
		notify: func() { loaded <- struct{}{} },
	}
	w := openSettingsWindow(t, func(s *app.Settings) { s.IgnoredApps = []domain.AppID{"com.a.maps"} })
	w.hooks.Installed = installed
	installed.refresh()
	w.click("Privacy")
	w.wantText("com.a.maps")
	close(release)
	<-loaded
	w.Frame()
	w.wantText("Maps")
}

func TestVersionRowSaysWhatTheUpdaterDoes(t *testing.T) {
	w := openSettingsWindow(t, nil)
	w.click("Data & Updates")
	st := &w.app.settingsState

	st.UpdateChecking = true
	w.Frame()
	w.wantText("1.2.3 · Checking for updates…")
	w.click("Check Now")
	if len(w.calls) != 0 {
		t.Fatalf("a busy button acted: %q", w.calls)
	}
	st.UpdateChecking, st.UpdateError = false, "Update check failed: offline"
	w.Frame()
	w.wantText("1.2.3 · Update check failed: offline")
	if w.HasText("View Update…") {
		t.Error("offers to install nothing")
	}
	st.UpdateError, st.UpdateStatus, st.UpdateAvailableVersion = "", "New version: 1.3.0", "1.3.0"
	w.Frame()
	st.UpdateNotes = "<!-- en -->\n- Faster **search**\n<!-- zh-Hans -->\n- 搜索更快\n<!-- end -->\n- Open the dmg"
	w.click("View Update…")
	w.wantText("What's New in HamClip 1.3.0", "Faster search", "You have 1.2.3")
	if w.HasText("搜索更快") || w.HasText("Open the dmg") {
		t.Errorf("shows notes that are not for this user: %q", w.Texts())
	}
	w.click("Not Now")
	if w.HasText("Faster search") || len(w.calls) != 0 {
		t.Errorf("after Not Now: %q", w.calls)
	}
	w.click("View Update…", "Install & Relaunch")
	if !slices.Equal(w.calls, []string{"install"}) || st.UpdateNotesOpen {
		t.Errorf("calls = %q, notes open: %v", w.calls, st.UpdateNotesOpen)
	}

	// A check that no longer finds the update closes its notes.
	st.UpdateNotesOpen, st.UpdateAvailableVersion = true, ""
	w.Frame()
	if w.HasText("Install & Relaunch") {
		t.Error("offers an update that is gone")
	}
}

// With HAMCLIP_IMPORT_SHOTS set to a folder, the pictures are saved there.
func TestVersionRowShowsTheDownload(t *testing.T) {
	for _, lang := range []app.LocaleChoice{app.LocaleEn, app.LocaleZhHans} {
		w := openImportSettings(t, lang) // the import row makes the page longest
		w.hooks.Version = "10.20.30"
		st := &w.app.settingsState
		st.UpdateAvailableVersion, st.UpdateInstalling, st.Focus = "10.20.31", true, settingVersion
		title := i18n.T(i18n.Lang(lang), i18n.KeySettingsInstallingUpdate)
		show := func(name string, loaded, size int64, value string) mygoui.AccessInfo {
			t.Helper()
			st.UpdateLoaded, st.UpdateSize = loaded, size
			w.Frame()
			w.Advance(time.Second)
			bar, ok := w.AccessByRole(mygoui.RoleProgress, title)
			if !ok || bar.Value != value {
				t.Fatalf("%s %s: bar = %+v, want %q", lang, name, bar, value)
			}
			if text, ok := w.Find(value); !ok || text.Y+text.H > settingsWindowHeight-settingsPageInset {
				t.Errorf("%s %s: text at %+v is out of sight", lang, name, text)
			}
			saveImportShot(t, w.Tester, "update-"+string(lang)+"-"+name)
			return bar
		}
		downloaded := i18n.Tf(i18n.Lang(lang), i18n.KeySettingsUpdateDownloaded, "8 MB", "20 MB")
		finishing := i18n.T(i18n.Lang(lang), i18n.KeySettingsUpdateFinishing)

		if bar := show("starting", 0, 0, title); bar.Now >= bar.Min {
			t.Errorf("%s: a percentage before the download", lang)
		}
		show("running", 8<<20, 20<<20, downloaded)
		w.wantText("40%", "10.20.30")
		if bar := show("finishing", 20<<20, 20<<20, finishing); bar.Now >= bar.Min || w.HasText("100%") {
			t.Errorf("%s: the bar stands full while it still installs", lang)
		}
		st.UpdateInstalling = false
		w.Frame()
		if _, ok := w.AccessByRole(mygoui.RoleProgress, ""); ok {
			t.Errorf("%s: the bar stays", lang)
		}
	}
}

func TestUpdateNotes(t *testing.T) {
	const both = "## v2\n<!-- en -->\n- One\n- `Two`\n\n<!-- zh-Hans -->\n- 一\n<!-- end -->\n- Install the dmg\n"
	for _, tc := range []struct {
		name, markdown string
		lang           i18n.Lang
		want           []string
	}{
		{"its language", both, i18n.LangZhHans, []string{"一"}},
		{"English", both, i18n.LangEn, []string{"One", "Two"}},
		{"English for want of its language", "<!-- en -->\r\n* One\r\n", i18n.LangZhHans, []string{"One"}},
		{"no languages", "# v2\n\n- One\n- 一\n", i18n.LangEn, []string{"One", "一"}},
		{"neither language", "- Install the dmg\n<!-- fr -->\n- Un\n", i18n.LangEn, nil},
		{"nothing", "", i18n.LangEn, nil},
	} {
		if got := updateNotes(tc.markdown, tc.lang); !slices.Equal(got, tc.want) {
			t.Errorf("%s: %q, want %q", tc.name, got, tc.want)
		}
	}
}

// Long notes scroll, and the buttons stay in sight.
func TestUpdateDialogFits(t *testing.T) {
	for _, lang := range []app.LocaleChoice{app.LocaleEn, app.LocaleZhHans} {
		for _, dark := range []bool{false, true} {
			w := openSettingsWindow(t, func(s *app.Settings) {
				s.Locale = lang
				if dark {
					s.Appearance = app.AppearanceDark
				}
			})
			st := &w.app.settingsState
			st.Section, st.UpdateAvailableVersion, st.UpdateNotesOpen = settingsSectionIndex("data", nil), "10.20.30", true
			for name, notes := range map[string]string{
				"none": "",
				"some": "<!-- en -->\n- Importing takes one click: HamClip finds the data, and you only confirm it\n- See how far an update has been downloaded\n- Slow connections no longer cut an update off\n<!-- zh-Hans -->\n- 导入更简单：HamClip 自动找到数据，你只需确认一次\n- 下载更新时可以看到进度\n- 网速较慢时，更新不会再中途失败\n<!-- end -->",
				"long": strings.Repeat("- A point that is long enough to need a second line in a dialog of this width, as some points do\n", 30),
			} {
				st.UpdateNotes = notes
				w.Frame()
				w.Advance(time.Second)
				for _, key := range []i18n.Key{i18n.KeySettingsInstallUpdateBtn, i18n.KeySettingsUpdateNotesLater} {
					button, ok := w.Access(i18n.T(i18n.Lang(lang), key))
					if b := button.Bounds; !ok || b.Y+b.H > settingsWindowHeight-20 || b.X < 20 || b.X+b.W > settingsWindowWidth-20 {
						t.Errorf("%s %s: %s at %+v", lang, name, key, b)
					}
				}
				saveImportShot(t, w.Tester, fmt.Sprintf("notes-%s-%s-dark-%v", lang, name, dark))
			}
		}
	}
}

func TestReopenedSettingsStartFresh(t *testing.T) {
	w := openSettingsWindow(t, nil)
	w.click("Data & Updates", "Clear…")
	w.wantText("Clearing cannot be undone. Collection items stay.")
	w.app.settingsState.reset(w.app.recordingShortcut)
	w.Frame()
	w.wantText("Clear…")
	if w.HasText("Cancel") {
		t.Error("still asks to clear")
	}
}

func TestSettingsOfAnAppTheStoreUpdates(t *testing.T) {
	w := openSettingsWindow(t, nil)
	w.hooks.OnCheckForUpdates = nil
	w.Frame()
	w.click("Data")
	w.wantText("1.2.3", "Keep History")
	for _, text := range []string{"Data & Updates", "Check for Updates Automatically", "Check Now"} {
		if w.HasText(text) {
			t.Errorf("shows %q", text)
		}
	}
}

// TestSettingsFitInBothLanguages looks at every section with the longest
// content its controls can have.
func TestSettingsFitInBothLanguages(t *testing.T) {
	for _, goos := range []string{"darwin", "windows"} {
		for _, locale := range []app.LocaleChoice{app.LocaleEn, app.LocaleZhHans} {
			lang := i18n.Lang(locale)
			w := openSettingsWindow(t, func(s *app.Settings) {
				s.Locale = locale
				s.ToggleShortcut, s.PauseShortcut = "Ctrl+Alt+Shift+Cmd+PageDown", "Ctrl+Alt+Shift+Cmd+PageUp"
				s.PasteQueueShortcut = "Ctrl+Alt+Shift+Cmd+PageUp"
				s.PrevPinboardShortcut, s.NextPinboardShortcut = "Ctrl+Alt+Shift+Left", "Ctrl+Alt+Shift+Right"
				s.IgnoredApps = []domain.AppID{"com.example.a-rather-long-identifier", "com.example.another-long-identifier", "com.example.third"}
			})
			w.hooks.GOOS = goos
			w.app.settingsState.UpdateAvailableVersion = "10.20.30"
			w.app.settingsState.UpdateStatus = i18n.Tf(lang, i18n.KeySettingsUpdateAvailable, "10.20.30")

			for i, section := range settingsSections {
				for _, recording := range []shortcutSlot{slotNone, slotToggle, slotPause, slotPrevPinboard, slotNextPinboard, slotPasteQueue} {
					w.app.settingsState.Section, w.app.settingsState.Recording = i, recording
					w.Frame()
					name := fmt.Sprintf("%s %s %s, recording %d", goos, locale, section.Key, recording)
					checkRowsFit(t, w, section, lang, name)
				}
			}

			measure := func(c *mygoui.Context) {
				check := func(what, text string, size, limit float32) {
					if width, _ := c.MeasureText(0, mygoui.Span{Text: text, Size: size}); width > limit {
						t.Errorf("%s %s: %s needs %.0f of %.0f: %q", goos, locale, what, width, limit, text)
					}
				}
				s := app.DefaultSettings()
				for _, section := range settingsSections {
					check("section state", section.State(s, lang, goos), 12, 194-23-30)
					if section.Key == "layout" {
						for _, style := range []app.VerticalPanelStyle{app.VerticalStyleCards, app.VerticalStyleSplit, app.VerticalStyleAccordion} {
							vs := s
							vs.PanelLayout = app.PanelLayoutVertical
							vs.VerticalStyle = style
							check("layout vertical state", section.State(vs, lang, goos), 12, 194-23-30)
						}
					}
					for _, row := range section.Rows {
						in := previewInput{Settings: s, Focus: row.ID, Lang: lang, GOOS: goos, DataDir: "~/Library/Application Support/HamClip"}
						check("caption", previewCaption(in), 13, settingsPageWidth-48)
					}
				}
				vsLayout := s
				vsLayout.PanelLayout = app.PanelLayoutVertical
				check("vertical layout caption", previewCaption(previewInput{Settings: vsLayout, Focus: settingPanelLayout, Lang: lang, GOOS: goos, DataDir: "~/Library/Application Support/HamClip"}), 13, settingsPageWidth-48)
				for _, style := range []app.VerticalPanelStyle{app.VerticalStyleCards, app.VerticalStyleSplit, app.VerticalStyleAccordion} {
					vs := vsLayout
					vs.VerticalStyle = style
					in := previewInput{Settings: vs, Focus: settingVerticalStyle, Lang: lang, GOOS: goos, DataDir: "~/Library/Application Support/HamClip"}
					check("vertical style caption", previewCaption(in), 13, settingsPageWidth-48)
				}
			}
			mygoui.NewTester(measure, 100, 100)
		}
	}
}

// checkRowsFit checks that each title keeps clear of its controls, and that
// all of them stay inside the row.
func checkRowsFit(t *testing.T, w *settingsWindow, section settingsSection, lang i18n.Lang, name string) {
	t.Helper()
	const left, right = settingsSidebarWidth + 8 + 14, settingsWindowWidth - settingsPageInset - 8 - 14
	top := settingsPageInset + settingsPreviewHeight + 40 + 5
	for _, row := range section.Rows {
		if row.ID == settingImport {
			continue // not shown without a source
		}
		height := settingsRowHeight
		if row.ID == settingIgnoredApps {
			height *= 2
		}
		title, ok := w.Find(settingsRowTitle(row, lang, w.hooks.GOOS))
		if !ok || title.Y < top || title.Y+title.H > top+height {
			t.Errorf("%s: %s title at %+v is not in the row from %.0f", name, row.ID, title, top)
		}
		for _, info := range w.AccessAll() {
			b := info.Bounds
			interactive := slices.Contains([]mygoui.Role{mygoui.RoleButton, mygoui.RoleSwitch, mygoui.RoleRadio}, info.Role)
			if !interactive || b.Y+b.H/2 < top || b.Y+b.H/2 > top+height || b.X < settingsSidebarWidth {
				continue
			}
			// The shortcut buttons reach 5 past the row's padding.
			if b.X < title.X+title.W+8 || b.X < left || b.X+b.W > right+5.5 || b.Y < top || b.Y+b.H > top+height {
				t.Errorf("%s: %s %q at %+v does not fit its row", name, row.ID, info.Name, b)
			}
		}
		top += height
	}
	if limit := float32(settingsWindowHeight) - settingsPageInset; top > limit {
		t.Errorf("%s: rows end at %.0f, below the page's %.0f", name, top, limit)
	}
}

func TestVerticalLayoutCaptionNamesTheAnchorOfTheEdition(t *testing.T) {
	want := map[i18n.Lang]string{
		i18n.LangEn:     "Opens vertically beside the text cursor, or by the pointer if none.",
		i18n.LangZhHans: "以竖屏列表在输入光标旁弹出，无光标时在鼠标旁弹出。",
	}
	if storeEdition {
		want = map[i18n.Lang]string{
			i18n.LangEn:     "Opens vertically beside the pointer.",
			i18n.LangZhHans: "以竖屏列表在鼠标旁弹出。",
		}
	}
	s := app.DefaultSettings()
	s.PanelLayout = app.PanelLayoutVertical
	for lang, caption := range want {
		if got := previewCaption(previewInput{Settings: s, Focus: settingPanelLayout, Lang: lang, GOOS: "darwin"}); got != caption {
			t.Errorf("%s: %q, want %q", lang, got, caption)
		}
	}
}

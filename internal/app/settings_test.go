package app

import (
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/DeepenLau/HamClip/internal/domain"
)

func TestRetentionPolicyDuration(t *testing.T) {
	cases := []struct {
		policy RetentionPolicy
		want   time.Duration
		ok     bool
	}{
		{Retention1Day, 24 * time.Hour, true},
		{Retention1Week, 7 * 24 * time.Hour, true},
		{Retention1Month, 30 * 24 * time.Hour, true},
		{Retention1Year, 365 * 24 * time.Hour, true},
		{RetentionForever, 0, false},
		{RetentionPolicy("invalid"), 0, false},
	}

	for _, tc := range cases {
		got, ok := tc.policy.Duration()
		if ok != tc.ok || got != tc.want {
			t.Errorf("RetentionPolicy(%q).Duration() = (%v, %v), want (%v, %v)", tc.policy, got, ok, tc.want, tc.ok)
		}
	}
}

func TestDefaultSettings(t *testing.T) {
	s := DefaultSettings()
	if s.OpenAtLogin {
		t.Error("expected OpenAtLogin=false")
	}
	if !s.ShowTrayIcon {
		t.Error("expected ShowTrayIcon=true")
	}
	if s.Retention != Retention1Month {
		t.Errorf("Retention = %q, want %q", s.Retention, Retention1Month)
	}
	if !s.SoundEnabled {
		t.Error("expected SoundEnabled=true")
	}
	if s.Appearance != AppearanceSystem {
		t.Errorf("Appearance = %q, want %q", s.Appearance, AppearanceSystem)
	}
	if s.PanelLayout != PanelLayoutHorizontal {
		t.Errorf("PanelLayout = %q, want %q", s.PanelLayout, PanelLayoutHorizontal)
	}
	if s.VerticalStyle != VerticalStyleCards {
		t.Errorf("VerticalStyle = %q, want %q", s.VerticalStyle, VerticalStyleCards)
	}
	if s.AlwaysPastePlainText {
		t.Error("expected AlwaysPastePlainText=false")
	}
	if s.ReopenBehavior != ReopenClose {
		t.Errorf("ReopenBehavior = %q, want %q", s.ReopenBehavior, ReopenClose)
	}
	if s.PanelHeight != domain.DefaultPanelHeight {
		t.Errorf("PanelHeight = %d, want %d", s.PanelHeight, domain.DefaultPanelHeight)
	}
	if s.Locale != LocaleAuto {
		t.Errorf("Locale = %q, want %q", s.Locale, LocaleAuto)
	}
	if s.OnboardingCompleted {
		t.Error("expected OnboardingCompleted=false")
	}
	if s.ToggleShortcut != domain.DefaultToggleShortcut {
		t.Errorf("ToggleShortcut = %q, want %q", s.ToggleShortcut, domain.DefaultToggleShortcut)
	}
	if s.PauseShortcut != "" {
		t.Errorf("PauseShortcut = %q, want empty", s.PauseShortcut)
	}
	if s.PrevPinboardShortcut != "CmdOrCtrl+Left" {
		t.Errorf("PrevPinboardShortcut = %q, want CmdOrCtrl+Left", s.PrevPinboardShortcut)
	}
	if s.NextPinboardShortcut != "CmdOrCtrl+Right" {
		t.Errorf("NextPinboardShortcut = %q, want CmdOrCtrl+Right", s.NextPinboardShortcut)
	}
	if s.PlainTextModifier != ModShift {
		t.Errorf("PlainTextModifier = %q, want %q", s.PlainTextModifier, ModShift)
	}
	if s.QuickPasteModifier != ModCmdOrCtrl {
		t.Errorf("QuickPasteModifier = %q, want %q", s.QuickPasteModifier, ModCmdOrCtrl)
	}
	if !s.IgnoreConfidential || !s.IgnoreTransient {
		t.Error("expected IgnoreConfidential and IgnoreTransient true")
	}
	if s.ShowDuringScreenSharing {
		t.Error("expected ShowDuringScreenSharing=false")
	}
	if !s.FetchLinkPreviews {
		t.Error("expected FetchLinkPreviews=true")
	}
	if !s.AutoCheckUpdates {
		t.Error("expected AutoCheckUpdates=true")
	}
}

func TestSettingsStorePersistAndReload(t *testing.T) {
	dir := t.TempDir()
	store, err := NewSettingsStore(dir)
	if err != nil {
		t.Fatalf("NewSettingsStore: %v", err)
	}

	updated, err := store.Update(func(s *Settings) {
		s.OpenAtLogin = true
		s.Retention = Retention1Week
		s.Appearance = AppearanceDark
		s.PanelLayout = PanelLayoutVertical
		s.VerticalStyle = VerticalStyleSplit
		s.ReopenBehavior = ReopenNextPinboard
		s.PanelHeight = 420
		s.Locale = LocaleZhHans
		s.OnboardingCompleted = true
		s.PauseShortcut = "CmdOrCtrl+Shift+P"
		s.PlainTextModifier = ModAlt
		s.QuickPasteModifier = ModShift
		s.FetchLinkPreviews = false
		s.ShowDuringScreenSharing = true
		s.LastNotifiedUpdateVersion = " 1.4.0 "
		s.IgnoredApps = []domain.AppID{" com.1password.1password ", "COM.1PASSWORD.1PASSWORD", "", "keepassxc.exe"}
	})
	if err != nil {
		t.Fatalf("Update: %v", err)
	}

	if len(updated.IgnoredApps) != 2 || updated.IgnoredApps[0] != "com.1password.1password" || updated.IgnoredApps[1] != "keepassxc.exe" {
		t.Fatalf("IgnoredApps normalized = %v", updated.IgnoredApps)
	}
	if updated.LastNotifiedUpdateVersion != "1.4.0" {
		t.Fatalf("LastNotifiedUpdateVersion = %q, want 1.4.0", updated.LastNotifiedUpdateVersion)
	}

	reloaded, err := NewSettingsStore(dir)
	if err != nil {
		t.Fatalf("reload NewSettingsStore: %v", err)
	}
	got := reloaded.Get()
	if !got.OpenAtLogin || got.Retention != Retention1Week || got.Appearance != AppearanceDark ||
		got.PanelLayout != PanelLayoutVertical || got.VerticalStyle != VerticalStyleSplit ||
		got.ReopenBehavior != ReopenNextPinboard || got.PanelHeight != 420 || got.Locale != LocaleZhHans ||
		!got.OnboardingCompleted || got.PauseShortcut != "CmdOrCtrl+Shift+P" ||
		got.PlainTextModifier != ModAlt || got.QuickPasteModifier != ModShift ||
		got.FetchLinkPreviews || !got.ShowDuringScreenSharing || got.LastNotifiedUpdateVersion != "1.4.0" {
		t.Fatalf("reloaded settings mismatch: %+v", got)
	}

	rules := reloaded.PrivacyRules()
	if !rules.IgnoreConfidential || !rules.IgnoreTransient || len(rules.IgnoredApps) != 2 {
		t.Fatalf("unexpected privacy rules: %+v", rules)
	}
	got.IgnoredApps[0] = "mutated"
	rules.IgnoredApps[0] = "mutated"
	if reloaded.Get().IgnoredApps[0] != "com.1password.1password" {
		t.Fatal("store state was mutated through returned slice")
	}
}

func TestSettingsStoreNormalizesInvalidEnumsAndClampsPanelHeight(t *testing.T) {
	dir := t.TempDir()
	raw := `{
		"retention": "100_years",
		"appearance": "neon",
		"panel_layout": "diagonal",
		"vertical_style": "spiral",
		"reopen_behavior": "explode",
		"locale": "fr-FR",
		"plain_text_modifier": "hyper",
		"quick_paste_modifier": "super",
		"panel_height": 120,
		"toggle_shortcut": "   "
	}`
	if err := os.WriteFile(filepath.Join(dir, settingsFileName), []byte(raw), 0o644); err != nil {
		t.Fatalf("write raw settings: %v", err)
	}

	store, err := NewSettingsStore(dir)
	if err != nil {
		t.Fatalf("NewSettingsStore: %v", err)
	}
	s := store.Get()
	if s.Retention != Retention1Month {
		t.Errorf("Retention = %q, want %q", s.Retention, Retention1Month)
	}
	if s.Appearance != AppearanceSystem {
		t.Errorf("Appearance = %q, want %q", s.Appearance, AppearanceSystem)
	}
	if s.PanelLayout != PanelLayoutHorizontal {
		t.Errorf("PanelLayout = %q, want %q", s.PanelLayout, PanelLayoutHorizontal)
	}
	if s.VerticalStyle != VerticalStyleCards {
		t.Errorf("VerticalStyle = %q, want %q", s.VerticalStyle, VerticalStyleCards)
	}
	if s.ReopenBehavior != ReopenClose {
		t.Errorf("ReopenBehavior = %q, want %q", s.ReopenBehavior, ReopenClose)
	}
	if s.Locale != LocaleAuto {
		t.Errorf("Locale = %q, want %q", s.Locale, LocaleAuto)
	}
	if s.PlainTextModifier != ModShift {
		t.Errorf("PlainTextModifier = %q, want %q", s.PlainTextModifier, ModShift)
	}
	if s.QuickPasteModifier != ModCmdOrCtrl {
		t.Errorf("QuickPasteModifier = %q, want %q", s.QuickPasteModifier, ModCmdOrCtrl)
	}
	if s.PanelHeight != domain.MinPanelHeight {
		t.Errorf("PanelHeight = %d, want clamped min %d", s.PanelHeight, domain.MinPanelHeight)
	}
	if s.ToggleShortcut != domain.DefaultToggleShortcut {
		t.Errorf("ToggleShortcut = %q, want default %q", s.ToggleShortcut, domain.DefaultToggleShortcut)
	}
	if !s.ShowTrayIcon || !s.FetchLinkPreviews || !s.AutoCheckUpdates {
		t.Errorf("omitted fields should keep defaults: %+v", s)
	}

	updated, err := store.Update(func(s *Settings) {
		s.PanelHeight = 9999
	})
	if err != nil {
		t.Fatalf("Update upper clamp: %v", err)
	}
	if updated.PanelHeight != MaxPanelHeight {
		t.Errorf("PanelHeight = %d, want clamped max %d", updated.PanelHeight, MaxPanelHeight)
	}
}

func TestSettingsStoreErrorsAndConcurrency(t *testing.T) {
	if _, err := NewSettingsStore("   "); !errors.Is(err, ErrInvalidDataDir) {
		t.Fatalf("expected ErrInvalidDataDir, got %v", err)
	}

	badDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(badDir, settingsFileName), []byte("{not-json"), 0o644); err != nil {
		t.Fatalf("write bad json: %v", err)
	}
	if _, err := NewSettingsStore(badDir); err == nil {
		t.Fatal("expected error for malformed settings.json")
	}

	dir := t.TempDir()
	store, err := NewSettingsStore(dir)
	if err != nil {
		t.Fatalf("NewSettingsStore: %v", err)
	}

	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(height int) {
			defer wg.Done()
			for j := 0; j < 5; j++ {
				if _, err := store.Update(func(s *Settings) {
					s.PanelHeight = domain.MinPanelHeight + height*10 + j
				}); err != nil {
					t.Errorf("concurrent Update failed: %v", err)
				}
				_ = store.Get()
				_ = store.PrivacyRules()
			}
		}(i)
	}
	wg.Wait()
}

func TestSettingsPanelMode(t *testing.T) {
	for _, tc := range []struct {
		layout PanelLayout
		style  VerticalPanelStyle
		want   domain.PanelMode
	}{
		{PanelLayoutHorizontal, VerticalStyleCards, domain.PanelModeHorizontal},
		{PanelLayoutHorizontal, VerticalStyleSplit, domain.PanelModeHorizontal},
		{PanelLayoutVertical, VerticalStyleCards, domain.PanelModeVerticalCards},
		{PanelLayoutVertical, VerticalStyleSplit, domain.PanelModeVerticalSplit},
		{PanelLayoutVertical, VerticalStyleAccordion, domain.PanelModeVerticalAccordion},
	} {
		if got := (Settings{PanelLayout: tc.layout, VerticalStyle: tc.style}).PanelMode(); got != tc.want {
			t.Errorf("PanelMode(%s, %s) = %d, want %d", tc.layout, tc.style, got, tc.want)
		}
	}
}

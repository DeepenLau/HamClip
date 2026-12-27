package hamclip

import (
	"context"
	"testing"

	"github.com/DeepenLau/HamClip/internal/ui"
	mygoui "github.com/egoist/mygo/ui"
)

func TestToUIOptionsZeroValue(t *testing.T) {
	got := toUIOptions(Options{})
	if got.StoreManagedUpdates || got.Version != "" {
		t.Fatalf("unexpected zero-value flags: %+v", got)
	}
	if got.OnStart != nil || got.PanelBanner != nil || got.SettingsSection != nil || got.OnboardingStep != nil || got.TrayAction != nil || got.PanelMenuAction != nil {
		t.Fatalf("expected nil callbacks on zero-value options")
	}
}

func TestToUIOptionsForwardsCallbacksAndSlots(t *testing.T) {
	startedDir := ""
	bannerCalled := false
	trayClicked := false

	opts := toUIOptions(Options{
		Version:             "1.2.0",
		StoreManagedUpdates: true,
		Capabilities: Capabilities{
			CanRecord:      func() bool { return false },
			CanDirectPaste: func() bool { return false },
			CanPasteQueue:  func() bool { return false },
			CanAutoPrune:   func() bool { return false },
		},
		OnStart: func(_ context.Context, rt Runtime) {
			startedDir = rt.DataDir
		},
		PanelBanner: func() *PanelBanner {
			return &PanelBanner{
				Height: 34,
				Render: func(_ *mygoui.Context, _ string, _ bool, _ bool) {
					bannerCalled = true
				},
			}
		},
		SettingsSection: &SettingsSection{
			ID:     "ext",
			Title:  func(string) string { return "Ext" },
			Render: func(*mygoui.Context, string, bool) {},
		},
		OnboardingStep: &OnboardingStep{
			ID:     "step",
			Active: func() bool { return true },
			Render: func(*mygoui.Context, string, bool) {},
		},
		TrayAction: &MenuAction{
			Label:   func(string) string { return "Status" },
			OnClick: func() { trayClicked = true },
		},
		PanelMenuAction: &MenuAction{
			Label: func(string) string { return "Menu" },
		},
	})

	if opts.Version != "1.2.0" || !opts.StoreManagedUpdates {
		t.Fatalf("metadata not forwarded: %+v", opts)
	}
	if opts.Capabilities.CanRecord() || opts.Capabilities.CanDirectPaste() || opts.Capabilities.CanPasteQueue() || opts.Capabilities.CanAutoPrune() {
		t.Fatal("capability callbacks not forwarded")
	}
	opts.OnStart(context.Background(), ui.Runtime{DataDir: "/tmp/hamclip"})
	if startedDir != "/tmp/hamclip" {
		t.Fatalf("OnStart dataDir = %q, want /tmp/hamclip", startedDir)
	}
	b := opts.PanelBanner()
	if b == nil || b.Height != 34 {
		t.Fatalf("unexpected banner: %+v", b)
	}
	b.Render(nil, "en", false, false)
	if !bannerCalled {
		t.Fatal("banner render not forwarded")
	}
	opts.TrayAction.OnClick()
	if !trayClicked {
		t.Fatal("tray action not forwarded")
	}
	if opts.SettingsSection == nil || opts.SettingsSection.ID != "ext" || opts.OnboardingStep == nil || !opts.OnboardingStep.Active() {
		t.Fatal("UI slots not forwarded")
	}
}

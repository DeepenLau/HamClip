package ui

import (
	"slices"
	"testing"

	"github.com/DeepenLau/HamClip/internal/app"
	"github.com/DeepenLau/HamClip/internal/domain"
	mygoui "github.com/egoist/mygo/ui"
)

func TestZeroValueExtensionLeavesCapabilitiesAndUIUnrestricted(t *testing.T) {
	a := &hamClipApp{}
	if !a.canRecord() || !a.canDirectPaste() || !a.canPasteQueue() || !a.canAutoPrune() {
		t.Fatalf("zero-value options must leave all capabilities enabled")
	}
	if a.activePanelBanner() != nil {
		t.Fatalf("zero-value options must have no panel banner")
	}

	w := openSettingsWindow(t, nil)
	if got := len(settingsSections); got != 5 {
		t.Fatalf("expected 5 built-in settings sections, got %d", got)
	}
	w.wantText("General", "Layout", "Shortcuts", "Privacy", "Data & Updates")

	macSteps := onboardingStepsFor("darwin", nil, nil)
	winSteps := onboardingStepsFor("windows", nil, nil)
	if len(macSteps) != 3 || len(winSteps) != 2 {
		t.Fatalf("unexpected default onboarding steps: mac=%d win=%d", len(macSteps), len(winSteps))
	}
}

func TestPanelExtensionBannerAndCapabilityDegradation(t *testing.T) {
	item := domain.ClipCardSummary{
		ID:          "clip-1",
		Kind:        domain.KindText,
		PreviewText: "hello world",
		UpdatedAtMs: 1_700_000_000_000,
	}

	for _, layout := range []app.PanelLayout{app.PanelLayoutHorizontal, app.PanelLayoutVertical} {
		t.Run(string(layout), func(t *testing.T) {
			state := domain.NewPanelState()
			state.Visible = true
			state.Items = []domain.ClipCardSummary{item}
			state.FocusedIndex = 0
			state.SelectedIDs = []domain.ClipItemID{item.ID}

			settings := app.DefaultSettings()
			settings.Locale = app.LocaleEn
			settings.PanelLayout = layout

			var actions []domain.PanelAction
			bannerClicked := false

			width, height := 960, 340
			if layout == app.PanelLayoutVertical {
				width, height = 380, 560
			}

			tester := mygoui.NewTester(func(c *mygoui.Context) {
				renderPanelView(c, state, panelViewHooks{
					Settings:           settings,
					UIState:            &panelUIState{},
					NowMs:              1_700_000_010_000,
					DisableDirectPaste: true,
					DisablePasteQueue:  true,
					PanelBanner: &PanelBanner{
						Height: 34,
						Render: func(c *mygoui.Context, lang string, dark bool, vertical bool) {
							mygoui.Row(c).Key("ext-banner").FillWidth().Height(34).Children(func() {
								mygoui.Text(c, "Extension status notice")
								if mygoui.Button(c, "Open Extension").Clicked() {
									bannerClicked = true
								}
							})
						},
					},
					OnAction: func(a domain.PanelAction) {
						actions = append(actions, a)
					},
				})
			}, width, height)

			if !tester.HasText("Extension status notice") {
				t.Fatalf("expected extension banner text in %v", tester.Texts())
			}
			if !tester.HasText("Copy ↩") {
				t.Fatalf("expected Copy primary label when direct paste disabled, got %v", tester.Texts())
			}
			if err := tester.Click("Open Extension"); err != nil {
				t.Fatalf("click banner button: %v", err)
			}
			if !bannerClicked {
				t.Fatal("expected banner button click callback")
			}

			if err := tester.Click("Copy ↩"); err != nil {
				t.Fatalf("click Copy button: %v", err)
			}
			if !slices.ContainsFunc(actions, func(a domain.PanelAction) bool {
				_, ok := a.(domain.ActionCopySelected)
				return ok
			}) {
				t.Fatalf("expected ActionCopySelected when clicking card action while direct paste disabled, got %#v", actions)
			}
		})
	}
}

func TestSettingsAndOnboardingExtensionSlots(t *testing.T) {
	opened := 0
	w := openSettingsWindow(t, nil)
	w.hooks.ExtSection = &SettingsSectionExtension{
		ID:    "ext-tab",
		Title: func(lang string) string { return "Custom Tab" },
		State: func(lang string) string { return "Active" },
		OnOpen: func() {
			opened++
		},
		Render: func(c *mygoui.Context, lang string, dark bool) {
			mygoui.Column(c).Key("ext-page").Fill().Children(func() {
				mygoui.Text(c, "Custom extension panel body")
			})
		},
	}
	w.Frame()
	w.wantText("Custom Tab", "Active")
	w.click("Custom Tab")
	w.wantText("Custom extension panel body")
	if opened != 1 {
		t.Fatalf("expected OnOpen called once on tab switch, got %d", opened)
	}

	active := true
	extStep := &OnboardingStepExtension{
		ID:     "ext-step",
		Active: func() bool { return active },
		Render: func(c *mygoui.Context, lang string, dark bool) {
			mygoui.Column(c).Key("ext-onboarding").FillWidth().Children(func() {
				mygoui.Text(c, "Optional extension onboarding step")
			})
		},
	}

	for _, goos := range []string{"darwin", "windows"} {
		steps := onboardingStepsFor(goos, nil, extStep)
		if steps[len(steps)-1] != onboardingStepExtension {
			t.Fatalf("%s: expected extension step appended, got %v", goos, steps)
		}

		skipped := false
		state := &onboardingViewState{StepIndex: len(steps) - 1}
		settings := app.DefaultSettings()
		settings.Locale = app.LocaleEn
		tester := mygoui.NewTester(func(c *mygoui.Context) {
			renderOnboardingView(c, onboardingViewHooks{
				GOOS:     goos,
				Settings: settings,
				State:    state,
				ExtStep:  extStep,
				OnSkip:   func() { skipped = true },
			})
		}, 540, 420)
		if !tester.HasText("Optional extension onboarding step") {
			t.Fatalf("%s: expected extension step content in %v", goos, tester.Texts())
		}
		if err := tester.Click("Skip"); err != nil {
			t.Fatalf("%s: skip button must stay clickable: %v", goos, err)
		}
		if !skipped {
			t.Fatalf("%s: skip callback did not fire", goos)
		}
	}

	active = false
	if steps := onboardingStepsFor("darwin", nil, extStep); slices.Contains(steps, onboardingStepExtension) {
		t.Fatalf("expected inactive extension step omitted, got %v", steps)
	}
}

func TestPasteQueueClosesWhenCapabilityRevoked(t *testing.T) {
	allowQueue := true
	a := &hamClipApp{
		ext: Options{
			Capabilities: Capabilities{
				CanPasteQueue: func() bool { return allowQueue },
			},
		},
	}
	a.queue.clips.Open()
	a.queue.clips.Add("clip-1")
	if !a.queue.clips.IsOpen() || a.queue.clips.Len() != 1 {
		t.Fatal("expected paste queue open with 1 clip")
	}

	allowQueue = false
	a.applyExtensionChange()
	if a.queue.clips.IsOpen() || a.queue.clips.Len() != 0 {
		t.Fatal("expected paste queue closed and cleared after capability revoked")
	}

	a.togglePasteQueue()
	if a.queue.clips.IsOpen() {
		t.Fatal("expected togglePasteQueue blocked while capability disabled")
	}
	a.queueClips([]domain.ClipItemID{"clip-2"})
	if a.queue.clips.IsOpen() || a.queue.clips.Len() != 0 {
		t.Fatal("expected queueClips blocked while capability disabled")
	}
}

package ui

import (
	"runtime"

	"github.com/DeepenLau/HamClip/internal/app"
	"github.com/DeepenLau/HamClip/internal/ui/i18n"
	mygoui "github.com/egoist/mygo/ui"
)

type onboardingStepID string

const (
	onboardingStepMacWelcome     onboardingStepID = "mac_welcome"
	onboardingStepMacAccess      onboardingStepID = "mac_access"
	onboardingStepMacClipboard   onboardingStepID = "mac_clipboard"
	onboardingStepWinWelcome     onboardingStepID = "win_welcome"
	onboardingStepWinStartupPriv onboardingStepID = "win_startup_privacy"
	onboardingStepImport         onboardingStepID = "import"
	onboardingStepExtension      onboardingStepID = "extension"
)

func onboardingStepsForOS(goos string) []onboardingStepID {
	if goos == "darwin" {
		return []onboardingStepID{
			onboardingStepMacWelcome,
			onboardingStepMacAccess,
			onboardingStepMacClipboard,
		}
	}
	return []onboardingStepID{
		onboardingStepWinWelcome,
		onboardingStepWinStartupPriv,
	}
}

func onboardingStepsFor(goos string, importFrom *app.Located, ext *OnboardingStepExtension) []onboardingStepID {
	steps := onboardingStepsForOS(goos)
	if importFrom != nil {
		steps = append(steps, onboardingStepImport)
	}
	if ext != nil && ext.Render != nil && (ext.Active == nil || ext.Active()) {
		steps = append(steps, onboardingStepExtension)
	}
	return steps
}

type onboardingViewState struct {
	StepIndex int
	// ImportFrom is offered on a step of its own, if not nil.
	ImportFrom *app.Located
}

type onboardingViewHooks struct {
	GOOS             string
	Settings         app.Settings
	HasAccessibility bool
	State            *onboardingViewState
	ExtStep          *OnboardingStepExtension
	// ChoosesPasteTargets is for a macOS where the user adds HamClip to the
	// list of allowed apps themselves.
	ChoosesPasteTargets  bool
	OnGuideAccessibility func()
	OnToggleOpenAtLogin  func(enabled bool)
	OnOpenImport         func()
	OnComplete           func()
	OnSkip               func()
}

func renderOnboardingView(c *mygoui.Context, hooks onboardingViewHooks) {
	applyAppearanceTheme(c, hooks.Settings.Appearance)
	lang := resolveViewLang(c, hooks.Settings.Locale)
	theme := c.Theme()
	c.Root().Background(theme.Background)

	goos := hooks.GOOS
	if goos == "" {
		goos = runtime.GOOS
	}
	st := hooks.State
	if st == nil {
		st = &onboardingViewState{}
	}
	steps := onboardingStepsFor(goos, st.ImportFrom, hooks.ExtStep)
	if st.StepIndex < 0 {
		st.StepIndex = 0
	}
	if st.StepIndex >= len(steps) {
		st.StepIndex = len(steps) - 1
	}

	currentStep := steps[st.StepIndex]
	isFirst := st.StepIndex == 0
	isLast := st.StepIndex == len(steps)-1

	mygoui.Column(c).Key("onboarding-root").Fill().Padding(24, 28).Gap(18).Children(func() {
		mygoui.Row(c).FillWidth().AlignItems(mygoui.Center).Justify(mygoui.SpaceBetween).Children(func() {
			mygoui.Text(c, i18n.Tf(lang, i18n.KeyOnboardingStepProgress, st.StepIndex+1, len(steps))).
				FontSize(12).
				Bold().
				TextColor(theme.TextMuted)

			mygoui.Row(c).Gap(6).AlignItems(mygoui.Center).Children(func() {
				for idx := range steps {
					dotColor := theme.Border
					dotWidth := float32(8)
					if idx == st.StepIndex {
						dotColor = theme.Accent
						dotWidth = 20
					}
					mygoui.Box(c).Size(dotWidth, 8).Radius(4).Background(dotColor)
				}
			})
		})

		mygoui.Column(c).Grow(1).FillWidth().Center().Gap(14).Children(func() {
			switch currentStep {
			case onboardingStepMacWelcome:
				renderOnboardingWelcomeStep(
					c,
					i18n.T(lang, i18n.KeyOnboardingMacWelcomeTitle),
					i18n.T(lang, i18n.KeyOnboardingMacWelcomeBody),
					i18n.T(lang, i18n.KeyOnboardingMacShortcutHint),
				)

			case onboardingStepMacAccess:
				renderOnboardingMacAccessStep(c, lang, hooks)

			case onboardingStepMacClipboard:
				renderOnboardingMacClipboardStep(c, lang)

			case onboardingStepWinWelcome:
				renderOnboardingWelcomeStep(
					c,
					i18n.T(lang, i18n.KeyOnboardingWinWelcomeTitle),
					i18n.T(lang, i18n.KeyOnboardingWinWelcomeBody),
					i18n.T(lang, i18n.KeyOnboardingWinShortcutHint),
				)

			case onboardingStepWinStartupPriv:
				renderOnboardingWinSetupStep(c, lang, hooks)

			case onboardingStepImport:
				renderOnboardingImportStep(c, lang, st.ImportFrom.Name(string(lang)), hooks)

			case onboardingStepExtension:
				if hooks.ExtStep != nil && hooks.ExtStep.Render != nil {
					hooks.ExtStep.Render(c, string(lang), theme.Dark)
				}
			}
		})

		mygoui.Row(c).
			FillWidth().
			Padding(12, 0, 0, 0).
			BorderWidth(1, 0, 0, 0).
			BorderColor(theme.Border).
			AlignItems(mygoui.Center).
			Justify(mygoui.SpaceBetween).
			Children(func() {
				if mygoui.Button(c, i18n.T(lang, i18n.KeyOnboardingSkip)).
					Key("onboarding-skip").
					Clicked() {
					if hooks.OnSkip != nil {
						hooks.OnSkip()
					}
				}

				mygoui.Row(c).Gap(8).AlignItems(mygoui.Center).Children(func() {
					if !isFirst {
						if mygoui.Button(c, i18n.T(lang, i18n.KeyOnboardingBack)).
							Key("onboarding-back").
							Clicked() {
							st.StepIndex--
						}
					}

					if !isLast {
						if mygoui.PrimaryButton(c, i18n.T(lang, i18n.KeyOnboardingNext)).
							Key("onboarding-next").
							Clicked() {
							st.StepIndex++
						}
					} else {
						if mygoui.PrimaryButton(c, i18n.T(lang, i18n.KeyOnboardingFinish)).
							Key("onboarding-finish").
							Clicked() {
							if hooks.OnComplete != nil {
								hooks.OnComplete()
							}
						}
					}
				})
			})
	})
}

func renderOnboardingWelcomeStep(c *mygoui.Context, title, body, shortcutHint string) {
	theme := c.Theme()
	mygoui.Column(c).FillWidth().Padding(18, 22).Gap(12).Radius(12).Background(theme.Surface).Border(1, theme.Border).Children(func() {
		mygoui.Text(c, title).FontSize(18).Bold().TextColor(theme.Text)
		mygoui.Text(c, body).FontSize(13).LineHeight(1.45).TextColor(theme.TextMuted)
		mygoui.Box(c).
			Padding(10, 14).
			Radius(8).
			Background(theme.Accent.Alpha(0.14)).
			Border(1, theme.Accent.Alpha(0.4)).
			Children(func() {
				mygoui.Text(c, shortcutHint).FontSize(13).Bold().TextColor(theme.Accent)
			})
	})
}

func renderOnboardingMacAccessStep(c *mygoui.Context, lang i18n.Lang, hooks onboardingViewHooks) {
	theme := c.Theme()
	statusColor := mygoui.Hex("#D97706")
	statusText := i18n.T(lang, i18n.KeyOnboardingMacAccessNotGranted)
	if hooks.HasAccessibility {
		statusColor = mygoui.Hex("#059669")
		statusText = i18n.T(lang, i18n.KeyOnboardingMacAccessGranted)
	}

	mygoui.Column(c).FillWidth().Padding(18, 22).Gap(12).Radius(12).Background(theme.Surface).Border(1, theme.Border).Children(func() {
		mygoui.Text(c, i18n.T(lang, i18n.KeyOnboardingMacAccessTitle)).FontSize(18).Bold().TextColor(theme.Text)
		mygoui.Text(c, i18n.T(lang, i18n.KeyOnboardingMacAccessBody)).FontSize(13).LineHeight(1.45).TextColor(theme.TextMuted)

		mygoui.Row(c).
			Key("onboarding-accessibility-status").
			AlignItems(mygoui.Center).
			Gap(8).
			Padding(8, 12).
			Radius(8).
			Background(statusColor.Alpha(0.14)).
			Border(1, statusColor.Alpha(0.45)).
			Children(func() {
				mygoui.Box(c).Size(8, 8).Radius(4).Background(statusColor)
				mygoui.Text(c, statusText).FontSize(12.5).Bold().TextColor(statusColor)
			})

		mygoui.Row(c).AlignItems(mygoui.Center).Gap(10).Children(func() {
			if mygoui.PrimaryButton(c, i18n.T(lang, i18n.KeyOnboardingMacAccessGuideBtn)).
				Key("onboarding-guide-accessibility").
				Clicked() && hooks.OnGuideAccessibility != nil {
				hooks.OnGuideAccessibility()
			}
		})

		if hooks.ChoosesPasteTargets && !hooks.HasAccessibility {
			mygoui.Text(c, i18n.T(lang, i18n.KeyOnboardingMacAccessSteps)).FontSize(13).LineHeight(1.45).TextColor(theme.Text)
			return // no room for more in the smallest window
		}
		if !hooks.HasAccessibility {
			mygoui.Text(c, i18n.T(lang, i18n.KeyOnboardingMacAccessStale)).FontSize(13).LineHeight(1.45).TextColor(theme.Text)
		}
		mygoui.Text(c, i18n.T(lang, i18n.KeyOnboardingMacAccessFallback)).FontSize(12).TextColor(theme.TextMuted)
	})
}

func renderOnboardingMacClipboardStep(c *mygoui.Context, lang i18n.Lang) {
	theme := c.Theme()
	mygoui.Column(c).FillWidth().Padding(18, 22).Gap(12).Radius(12).Background(theme.Surface).Border(1, theme.Border).Children(func() {
		mygoui.Text(c, i18n.T(lang, i18n.KeyOnboardingMacClipboardTitle)).FontSize(18).Bold().TextColor(theme.Text)
		mygoui.Text(c, i18n.T(lang, i18n.KeyOnboardingMacClipboardBody)).FontSize(13).LineHeight(1.45).TextColor(theme.TextMuted)
		mygoui.Box(c).
			Padding(10, 14).
			Radius(8).
			Background(theme.Background).
			Border(1, theme.Border).
			Children(func() {
				mygoui.Text(c, i18n.T(lang, i18n.KeyOnboardingMacClipboardNote)).FontSize(12).LineHeight(1.4).TextColor(theme.TextMuted)
			})
	})
}

func renderOnboardingWinSetupStep(c *mygoui.Context, lang i18n.Lang, hooks onboardingViewHooks) {
	theme := c.Theme()
	mygoui.Column(c).FillWidth().Padding(18, 22).Gap(12).Radius(12).Background(theme.Surface).Border(1, theme.Border).Children(func() {
		mygoui.Text(c, i18n.T(lang, i18n.KeyOnboardingWinSetupTitle)).FontSize(18).Bold().TextColor(theme.Text)
		mygoui.Text(c, i18n.T(lang, i18n.KeyOnboardingWinSetupBody)).FontSize(13).LineHeight(1.45).TextColor(theme.TextMuted)

		openAtLogin := hooks.Settings.OpenAtLogin
		mygoui.Row(c).FillWidth().AlignItems(mygoui.Center).Gap(14).Children(func() {
			title := i18n.T(lang, i18n.KeySettingsOpenAtLogin)
			label := mygoui.Column(c).Key("onboarding-open-at-login-label").Grow(1).Shrink(1).Gap(2).Cursor(mygoui.CursorPointer)
			label.Children(func() {
				mygoui.Text(c, title).FontSize(13).Bold().TextColor(theme.Text)
				mygoui.Text(c, i18n.T(lang, i18n.KeySettingsCapLoginOn)).FontSize(11.5).TextColor(theme.TextMuted)
			})
			toggle := mygoui.Switch(c.Key("onboarding-open-at-login"), &openAtLogin).Label(title)
			if label.Clicked() {
				openAtLogin = !openAtLogin
				toggle.SetChanged()
			}
			if toggle.Changed() && hooks.OnToggleOpenAtLogin != nil {
				hooks.OnToggleOpenAtLogin(openAtLogin)
			}
		})

		mygoui.Box(c).
			Padding(10, 14).
			Radius(8).
			Background(theme.Background).
			Border(1, theme.Border).
			Children(func() {
				mygoui.Text(c, i18n.T(lang, i18n.KeyOnboardingWinPrivacySummary)).FontSize(12).LineHeight(1.4).TextColor(theme.TextMuted)
			})
	})
}

func renderOnboardingImportStep(c *mygoui.Context, lang i18n.Lang, name string, hooks onboardingViewHooks) {
	theme := c.Theme()
	mygoui.Column(c).FillWidth().Padding(18, 22).Gap(12).Radius(12).Background(theme.Surface).Border(1, theme.Border).Children(func() {
		mygoui.Text(c, i18n.Tf(lang, i18n.KeyOnboardingImportTitle, name)).FontSize(18).Bold().TextColor(theme.Text)
		mygoui.Text(c, i18n.Tf(lang, i18n.KeyOnboardingImportBody, name)).FontSize(13).LineHeight(1.45).TextColor(theme.TextMuted)
		mygoui.Row(c).Children(func() {
			if mygoui.PrimaryButton(c, i18n.T(lang, i18n.KeyOnboardingImportButton)).Key("onboarding-import").Clicked() {
				hooks.OnOpenImport()
			}
		})
		mygoui.Text(c, i18n.T(lang, i18n.KeyOnboardingImportNote)).FontSize(12).TextColor(theme.TextMuted)
	})
}

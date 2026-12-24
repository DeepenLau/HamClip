package ui

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/DeepenLau/OpenPaste/internal/app"
	"github.com/DeepenLau/OpenPaste/internal/ui/i18n"
	mygoui "github.com/egoist/mygo/ui"
)

// The steps for the list of allowed apps are the longest text of the guide.
func TestOnboardingAccessStepFitsItsSmallestWindow(t *testing.T) {
	const width, height = 480, 380
	for _, locale := range []app.LocaleChoice{app.LocaleEn, app.LocaleZhHans} {
		for name, allowed := range map[string]bool{"steps": false, "allowed": true} {
			settings := app.DefaultSettings()
			settings.Locale = locale
			tester := mygoui.NewTester(func(c *mygoui.Context) {
				renderOnboardingView(c, onboardingViewHooks{
					GOOS: "darwin", Settings: settings, HasAccessibility: allowed, ChoosesPasteTargets: true,
					State: &onboardingViewState{StepIndex: 1},
				})
			}, width, height)
			lang := i18n.LangEn
			if locale == app.LocaleZhHans {
				lang = i18n.LangZhHans
			}
			if got := tester.HasText(i18n.T(lang, i18n.KeyOnboardingMacAccessSteps)); got == allowed {
				t.Errorf("%s %s: shows the steps = %v", locale, name, got)
			}
			last := i18n.KeyOnboardingMacAccessFallback
			if !allowed {
				last = i18n.KeyOnboardingMacAccessSteps
			}
			text, okText := tester.Find(i18n.T(lang, last))
			buttons, okButtons := tester.Find(i18n.T(lang, i18n.KeyOnboardingSkip))
			if !okText || !okButtons || text.Y+text.H > buttons.Y-8 {
				t.Errorf("%s %s: the text ends at %v, the buttons start at %v", locale, name, text.Y+text.H, buttons.Y)
			}
			if dir := os.Getenv("OPENPASTE_ONBOARDING_SHOTS"); dir != "" {
				f, err := os.Create(filepath.Join(dir, string(locale)+"-"+name+".png"))
				if err != nil {
					t.Fatal(err)
				}
				defer f.Close()
				if err := png.Encode(f, tester.Image()); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
}

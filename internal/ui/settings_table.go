package ui

import (
	"slices"
	"strings"

	"github.com/DeepenLau/HamClip/internal/app"
	"github.com/DeepenLau/HamClip/internal/domain"
	"github.com/DeepenLau/HamClip/internal/ui/i18n"
	mygoui "github.com/egoist/mygo/ui"
)

// settingID names one setting: what a row controls and the preview shows.
type settingID string

const (
	settingNone           settingID = ""
	settingOpenAtLogin    settingID = "open-at-login"
	settingTrayIcon       settingID = "tray-icon"
	settingSound          settingID = "sound"
	settingPasteDirectly  settingID = "paste-directly"
	settingAlwaysPlain    settingID = "always-plain"
	settingPanelLayout    settingID = "panel-layout"
	settingVerticalStyle  settingID = "vertical-style"
	settingAppearance     settingID = "appearance"
	settingLanguage       settingID = "language"
	settingToggleShortcut settingID = "toggle-shortcut"
	settingReopen         settingID = "reopen"
	settingPrevPinboard   settingID = "prev-pinboard"
	settingNextPinboard   settingID = "next-pinboard"
	settingPlainModifier  settingID = "plain-modifier"
	settingQuickModifier  settingID = "quick-modifier"
	settingPauseShortcut  settingID = "pause-shortcut"
	settingQueueShortcut  settingID = "queue-shortcut"
	settingScreenSharing  settingID = "screen-sharing"
	settingConfidential   settingID = "confidential"
	settingTransient      settingID = "transient"
	settingLinkPreviews   settingID = "link-previews"
	settingIgnoredApps    settingID = "ignored-apps"
	settingRetention      settingID = "retention"
	settingClearHistory   settingID = "clear-history"
	settingImport         settingID = "import"
	settingDataFolder     settingID = "data-folder"
	settingAutoUpdates    settingID = "auto-updates"
	settingVersion        settingID = "version"
	settingGuide          settingID = "guide"
)

type settingsSection struct {
	Key   string
	Title i18n.Key
	Icon  *mygoui.SVG
	// State is the line under the title that sums the section up.
	State func(settings app.Settings, lang i18n.Lang, goos string) string
	Rows  []settingsRow
}

type settingsRow struct {
	ID      settingID
	Title   i18n.Key
	Control func(v *settingsView, row settingsRow, title string)
}

var settingsSections = []settingsSection{
	{
		Key: "general", Title: i18n.KeySettingsTabGeneral, Icon: slidersIcon,
		State: func(s app.Settings, lang i18n.Lang, _ string) string {
			language := choiceLabel(languageChoices, string(s.Locale), lang)
			if s.Locale == app.LocaleAuto {
				language = i18n.T(lang, i18n.KeySettingsStateAutoLanguage)
			}
			return i18n.Tf(lang, i18n.KeySettingsStateGeneral, choiceLabel(appearanceChoices, string(s.Appearance), lang), language)
		},
		Rows: []settingsRow{
			{settingOpenAtLogin, i18n.KeySettingsOpenAtLogin, switchControl(func(s *app.Settings) *bool { return &s.OpenAtLogin })},
			{settingTrayIcon, i18n.KeySettingsMenuBarIcon, switchControl(func(s *app.Settings) *bool { return &s.ShowTrayIcon })},
			{settingSound, i18n.KeySettingsSoundEffects, switchControl(func(s *app.Settings) *bool { return &s.SoundEnabled })},
			{settingPasteDirectly, i18n.KeySettingsPasteDirectly, switchControl(func(s *app.Settings) *bool { return &s.PasteDirectly })},
			{settingAlwaysPlain, i18n.KeySettingsAlwaysPlainText, switchControl(func(s *app.Settings) *bool { return &s.AlwaysPastePlainText })},
			{settingAppearance, i18n.KeySettingsAppearance, choiceControl(appearanceChoices, func(s *app.Settings) *app.AppearanceMode { return &s.Appearance })},
			{settingLanguage, i18n.KeySettingsLanguage, choiceControl(languageChoices, func(s *app.Settings) *app.LocaleChoice { return &s.Locale })},
		},
	},
	{
		Key: "layout", Title: i18n.KeySettingsTabLayout, Icon: layoutTabIcon,
		State: func(s app.Settings, lang i18n.Lang, _ string) string {
			layout := choiceLabel(panelLayoutChoices, string(s.PanelLayout), lang)
			if s.PanelLayout != app.PanelLayoutVertical {
				return layout
			}
			return i18n.Tf(lang, i18n.KeySettingsStateLayoutVertical, layout, choiceLabel(verticalStyleChoices, string(s.VerticalStyle), lang))
		},
		Rows: []settingsRow{
			{settingPanelLayout, i18n.KeySettingsPanelLayout, choiceControl(panelLayoutChoices, func(s *app.Settings) *app.PanelLayout { return &s.PanelLayout })},
			{settingVerticalStyle, i18n.KeySettingsVerticalStyle, choiceControlSet(
				verticalStyleChoices,
				func(s app.Settings) app.VerticalPanelStyle { return s.VerticalStyle },
				func(s *app.Settings, v app.VerticalPanelStyle) {
					s.VerticalStyle = v
					s.PanelLayout = app.PanelLayoutVertical
				},
			)},
		},
	},
	{
		Key: "shortcuts", Title: i18n.KeySettingsTabShortcuts, Icon: keyboardIcon,
		State: func(s app.Settings, lang i18n.Lang, goos string) string {
			return i18n.Tf(lang, i18n.KeySettingsStateShortcuts, tightShortcutText(s.ToggleShortcut, goos))
		},
		Rows: []settingsRow{
			{settingToggleShortcut, i18n.KeySettingsToggleShortcut, shortcutControl(slotToggle)},
			{settingReopen, i18n.KeySettingsReopenBehavior, choiceControl(reopenChoices, func(s *app.Settings) *app.ReopenAction { return &s.ReopenBehavior })},
			{settingNextPinboard, i18n.KeySettingsPinboardShortcuts, shortcutControl(slotPrevPinboard, slotNextPinboard)},
			{settingPlainModifier, i18n.KeySettingsPlainTextModifier, choiceControl(plainModifierChoices, func(s *app.Settings) *app.ModifierChoice { return &s.PlainTextModifier })},
			{settingQuickModifier, i18n.KeySettingsQuickPasteModifier, choiceControl(quickModifierChoices, func(s *app.Settings) *app.ModifierChoice { return &s.QuickPasteModifier })},
			{settingQueueShortcut, i18n.KeySettingsQueueShortcut, shortcutControl(slotPasteQueue)},
			{settingPauseShortcut, i18n.KeySettingsPauseShortcut, shortcutControl(slotPause)},
		},
	},
	{
		Key: "privacy", Title: i18n.KeySettingsTabPrivacy, Icon: shieldIcon,
		State: func(s app.Settings, lang i18n.Lang, _ string) string {
			if len(s.IgnoredApps) == 0 {
				return i18n.T(lang, i18n.KeySettingsStateIgnoredNone)
			}
			return i18n.Tf(lang, i18n.KeySettingsStateIgnored, len(s.IgnoredApps))
		},
		Rows: []settingsRow{
			{settingScreenSharing, i18n.KeySettingsScreenSharing, switchControl(func(s *app.Settings) *bool { return &s.ShowDuringScreenSharing })},
			{settingConfidential, i18n.KeySettingsIgnoreConfidential, switchControl(func(s *app.Settings) *bool { return &s.IgnoreConfidential })},
			{settingTransient, i18n.KeySettingsIgnoreTransient, switchControl(func(s *app.Settings) *bool { return &s.IgnoreTransient })},
			{settingLinkPreviews, i18n.KeySettingsFetchLinkPreviews, switchControl(func(s *app.Settings) *bool { return &s.FetchLinkPreviews })},
			{settingIgnoredApps, i18n.KeySettingsIgnoredApps, (*settingsView).ignoredAppsControl},
		},
	},
	{
		Key: "data", Title: i18n.KeySettingsTabData, Icon: databaseIcon,
		State: func(s app.Settings, lang i18n.Lang, _ string) string {
			if s.Retention == app.RetentionForever {
				return i18n.T(lang, i18n.KeySettingsStateKeepForever)
			}
			return i18n.Tf(lang, i18n.KeySettingsStateKeep, retentionPeriod(s.Retention, lang))
		},
		Rows: []settingsRow{
			{settingRetention, i18n.KeySettingsRetention, choiceControl(retentionChoices, func(s *app.Settings) *app.RetentionPolicy { return &s.Retention })},
			{settingClearHistory, i18n.KeySettingsClearHistory, (*settingsView).clearHistoryControl},
			{ID: settingImport},
			{settingDataFolder, i18n.KeySettingsDataFolder, buttonControl(i18n.KeySettingsOpenDataFolder, func(h settingsViewHooks) func() { return h.OnOpenDataFolder })},
			{settingAutoUpdates, i18n.KeySettingsAutoCheckUpdates, switchControl(func(s *app.Settings) *bool { return &s.AutoCheckUpdates })},
			{settingVersion, i18n.KeySettingsVersion, (*settingsView).versionControl},
			{settingGuide, i18n.KeySettingsWelcomeGuide, buttonControl(i18n.KeySettingsOpenWelcomeGuide, func(h settingsViewHooks) func() { return h.OnOpenOnboarding })},
		},
	},
}

type settingChoice struct {
	Value string
	Label i18n.Key
	// Key stands in for Label where the value is a modifier: the choice
	// shows the shortcut the modifier makes with this key.
	Key string
}

var (
	panelLayoutChoices = []settingChoice{
		{Value: string(app.PanelLayoutHorizontal), Label: i18n.KeySettingsLayoutHorizontal},
		{Value: string(app.PanelLayoutVertical), Label: i18n.KeySettingsLayoutVertical},
	}
	verticalStyleChoices = []settingChoice{
		{Value: string(app.VerticalStyleCards), Label: i18n.KeySettingsVStyleCards},
		{Value: string(app.VerticalStyleSplit), Label: i18n.KeySettingsVStyleSplit},
		{Value: string(app.VerticalStyleAccordion), Label: i18n.KeySettingsVStyleAccordion},
	}
	appearanceChoices = []settingChoice{
		{Value: string(app.AppearanceSystem), Label: i18n.KeySettingsAppearanceSystem},
		{Value: string(app.AppearanceLight), Label: i18n.KeySettingsAppearanceLight},
		{Value: string(app.AppearanceDark), Label: i18n.KeySettingsAppearanceDark},
	}
	languageChoices = []settingChoice{
		{Value: string(app.LocaleAuto), Label: i18n.KeySettingsLanguageAuto},
		{Value: string(app.LocaleZhHans), Label: i18n.KeySettingsLanguageZhHans},
		{Value: string(app.LocaleEn), Label: i18n.KeySettingsLanguageEn},
	}
	reopenChoices = []settingChoice{
		{Value: string(app.ReopenClose), Label: i18n.KeySettingsReopenClose},
		{Value: string(app.ReopenNextPinboard), Label: i18n.KeySettingsReopenNextPinboard},
	}
	retentionChoices = []settingChoice{
		{Value: string(app.Retention1Day), Label: i18n.KeySettingsRetention1Day},
		{Value: string(app.Retention1Week), Label: i18n.KeySettingsRetention1Week},
		{Value: string(app.Retention1Month), Label: i18n.KeySettingsRetention1Month},
		{Value: string(app.Retention1Year), Label: i18n.KeySettingsRetention1Year},
		{Value: string(app.RetentionForever), Label: i18n.KeySettingsRetentionForever},
	}
	plainModifierChoices = []settingChoice{
		{Value: string(app.ModShift), Key: "Enter"},
		{Value: string(app.ModAlt), Key: "Enter"},
		{Value: string(app.ModCmdOrCtrl), Key: "Enter"},
	}
	quickModifierChoices = []settingChoice{
		{Value: string(app.ModCmdOrCtrl), Key: "1–9"},
		{Value: string(app.ModAlt), Key: "1–9"},
	}
)

func (o settingChoice) text(lang i18n.Lang, goos string) string {
	if o.Key != "" {
		return keycapText(modifierKeycaps(app.ModifierChoice(o.Value), o.Key, goos), goos)
	}
	return i18n.T(lang, o.Label)
}

func choiceLabel(choices []settingChoice, value string, lang i18n.Lang) string {
	i := slices.IndexFunc(choices, func(o settingChoice) bool { return o.Value == value })
	if i < 0 {
		return value
	}
	return i18n.T(lang, choices[i].Label)
}

// retentionPeriod is how long history stays, as said within a sentence.
func retentionPeriod(policy app.RetentionPolicy, lang i18n.Lang) string {
	return strings.ToLower(choiceLabel(retentionChoices, string(policy), lang))
}

// modifierKeycaps spells the shortcut a modifier setting makes with key.
func modifierKeycaps(choice app.ModifierChoice, key, goos string) []string {
	mod := domain.AccelShift
	switch choice {
	case app.ModAlt:
		mod = domain.AccelAlt
	case app.ModCmdOrCtrl:
		mod = domain.PrimaryAcceleratorMod(goos)
	}
	return domain.Accelerator{Mods: mod, Key: key}.Keycaps(goos)
}

// shortcutKeycaps spells a stored shortcut, or shows it as it is when it is
// not one HamClip can read.
func shortcutKeycaps(raw, goos string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	acc, err := domain.ParseAccelerator(raw, goos)
	if err != nil {
		return []string{raw}
	}
	return acc.Keycaps(goos)
}

func shortcutText(raw, goos string) string {
	return keycapText(shortcutKeycaps(raw, goos), goos)
}

// tightShortcutText leaves out the spaces, for where there is little room.
func tightShortcutText(raw, goos string) string {
	return strings.ReplaceAll(shortcutText(raw, goos), " ", "")
}

// keycapText writes keycaps in a sentence the way each system does.
func keycapText(caps []string, goos string) string {
	if goos == "darwin" {
		return strings.Join(caps, " ")
	}
	return strings.Join(caps, "+")
}

// settingsRowTitle is the row's name: the icon by the clock lives in another
// place on each system.
func settingsRowTitle(row settingsRow, lang i18n.Lang, goos string) string {
	if row.ID == settingTrayIcon && goos != "darwin" {
		return i18n.T(lang, i18n.KeySettingsTaskbarIcon)
	}
	return i18n.T(lang, row.Title)
}
